package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"okrin-mt5/internal/data"
	"okrin-mt5/internal/deriv"
	"okrin-mt5/internal/sim"
	"okrin-mt5/internal/strategy"
	"okrin-mt5/internal/ta"
)

// SimFlags are the command-line options for -sim mode.
type SimFlags struct {
	DataDir   string
	Fetch     bool
	Symbols   string
	Timeframe string
	Start     string
	End       string
	Cost      float64
	CostSweep string
	Risk      float64
	UseTP2    bool
	Opposite  bool
	Output    string
}

type simSymbolReport struct {
	Symbol        string               `json:"symbol"`
	Candles       int                  `json:"candles"`
	From          string               `json:"from"`
	To            string               `json:"to"`
	Signals       int                  `json:"signals"`
	Skipped       int                  `json:"skipped"`
	Ignored       int                  `json:"ignored"`
	BreakEvenCost float64              `json:"break_even_cost_pct"`
	Stats         sim.Stats            `json:"stats"`
	Sweep         map[string]sim.Stats `json:"cost_sweep"`
	Trades        []sim.Trade          `json:"trades"`
}

type simReport struct {
	Timeframe   string               `json:"timeframe"`
	Granularity int                  `json:"granularity"`
	CostPct     float64              `json:"cost_pct"`
	RiskPct     float64              `json:"risk_pct"`
	Params      sim.Params           `json:"params"`
	Symbols     []simSymbolReport    `json:"symbols"`
	Portfolio   sim.Stats            `json:"portfolio"`
	Sweep       map[string]sim.Stats `json:"portfolio_cost_sweep"`
	BreakEven   float64              `json:"portfolio_break_even_cost_pct"`
}

// runSim replays the strategy's Telegram signals as real trades. Candles come
// from CSV files in DataDir (<SYMBOL>_<granularity>.csv); with -fetch, missing
// files are downloaded from Deriv and cached there.
func runSim(cfg AppConfig, f SimFlags) {
	fmt.Println("\n=== SIGNAL SIMULATION MODE ===")

	tfName := f.Timeframe
	if tfName == "" {
		tfName = cfg.DefaultTimeframe
	}
	var tf *TimeframeConfig
	for i := range cfg.Timeframes {
		if cfg.Timeframes[i].Name == tfName {
			tf = &cfg.Timeframes[i]
		}
	}
	if tf == nil || len(tf.Strategies) == 0 {
		fail("timeframe %q not found in config (or has no strategy)", tfName)
	}
	sc := tf.Strategies[0]

	symbols := cfg.LiveTrading.Symbols
	if f.Symbols != "" {
		symbols = splitList(f.Symbols)
	}
	start := firstNonEmpty(f.Start, cfg.Backtest.Start)
	end := firstNonEmpty(f.End, cfg.Backtest.End)
	startT, err := time.Parse(time.RFC3339, start)
	if err != nil {
		fail("bad start time %q: %v", start, err)
	}
	endT, err := time.Parse(time.RFC3339, end)
	if err != nil {
		fail("bad end time %q: %v", end, err)
	}

	sweep := []float64{0, 0.0002, 0.0005, 0.001, 0.002}
	if f.CostSweep != "" {
		sweep = nil
		for _, s := range splitList(f.CostSweep) {
			v, err := strconv.ParseFloat(s, 64)
			if err != nil {
				fail("bad -cost-sweep value %q", s)
			}
			sweep = append(sweep, v)
		}
	}

	maxHold := 0
	if cfg.LiveTrading.MaxTradeHoldTime > 0 {
		maxHold = cfg.LiveTrading.MaxTradeHoldTime / tf.Granularity
	}
	params := sim.Params{
		MaxHoldBars:     maxHold,
		CloseOnOpposite: f.Opposite,
		UseTP2:          f.UseTP2,
	}
	initial := cfg.BacktestRisk.InitialEquity
	if initial <= 0 {
		initial = 10000
	}

	var client *deriv.DerivClient
	report := simReport{Timeframe: tf.Name, Granularity: tf.Granularity, CostPct: f.Cost, RiskPct: f.Risk, Params: params}
	var all []sim.Trade

	for _, sym := range symbols {
		path := data.FileName(f.DataDir, sym, tf.Granularity)
		candles, err := data.LoadCSV(path)
		if err != nil {
			if !f.Fetch {
				fmt.Printf("⚠️  %s: no data (%v). Add %s or run with -fetch.\n", sym, err, path)
				continue
			}
			if client == nil {
				client = deriv.NewClient(cfg.Deriv.Token, cfg.Deriv.AppID)
				if err := client.Connect(); err != nil {
					fail("connecting to Deriv: %v", err)
				}
				defer client.Close()
			}
			fmt.Printf("⬇️  %s: fetching %s → %s from Deriv...\n", sym, start, end)
			raw, err := client.FetchCandlesRange(sym, tf.Granularity, startT.Unix(), endT.Unix())
			if err != nil {
				fmt.Printf("⚠️  %s: fetch failed: %v\n", sym, err)
				continue
			}
			candles = make([]data.Candle, len(raw))
			for i, c := range raw {
				candles[i] = data.Candle{Epoch: c.Epoch, Open: c.Open, High: c.High, Low: c.Low, Close: c.Close, Volume: c.Volume}
			}
			if err := data.SaveCSV(path, candles); err != nil {
				fmt.Printf("⚠️  %s: could not cache data: %v\n", sym, err)
			}
		}
		candles = filterRange(candles, startT.Unix(), endT.Unix())
		if len(candles) < 200 {
			fmt.Printf("⚠️  %s: only %d candles in range, skipping\n", sym, len(candles))
			continue
		}

		series := ta.NewSeries(time.Duration(tf.Granularity) * time.Second)
		for _, c := range candles {
			series.AddCandle(time.Unix(c.Epoch, 0).UTC(), c.Open, c.High, c.Low, c.Close, c.Volume)
		}
		strat, err := strategy.NewAdvancedScalpingStrategyWithConfig(series.S,
			sc.RSIPeriod, sc.BBPeriod, sc.BBStdDev, sc.VolumeSMAPeriod, sc.SupportResistancePeriod)
		if err != nil {
			fail("strategy: %v", err)
		}

		res := sim.Run(candles, strat, params)
		for i := range res.Trades {
			res.Trades[i].Symbol = sym
		}
		all = append(all, res.Trades...)

		sr := simSymbolReport{
			Symbol:        sym,
			Candles:       len(candles),
			From:          time.Unix(candles[0].Epoch, 0).UTC().Format(time.RFC3339),
			To:            time.Unix(candles[len(candles)-1].Epoch, 0).UTC().Format(time.RFC3339),
			Signals:       res.Signals,
			Skipped:       res.Skipped,
			Ignored:       res.Ignored,
			BreakEvenCost: sim.BreakEvenCost(res.Trades),
			Stats:         sim.Evaluate(res.Trades, f.Cost, f.Risk, initial),
			Sweep:         map[string]sim.Stats{},
			Trades:        res.Trades,
		}
		for _, c := range sweep {
			sr.Sweep[pct(c)] = sim.Evaluate(res.Trades, c, f.Risk, initial)
		}
		report.Symbols = append(report.Symbols, sr)
	}

	if len(report.Symbols) == 0 {
		fail("no symbols had data to simulate")
	}

	report.Portfolio = sim.Evaluate(all, f.Cost, f.Risk, initial)
	report.BreakEven = sim.BreakEvenCost(all)
	report.Sweep = map[string]sim.Stats{}
	for _, c := range sweep {
		report.Sweep[pct(c)] = sim.Evaluate(all, c, f.Risk, initial)
	}

	printSimReport(report, sweep)

	if f.Output != "" {
		b, _ := json.MarshalIndent(report, "", "  ")
		if err := os.WriteFile(f.Output, b, 0o644); err != nil {
			fail("writing %s: %v", f.Output, err)
		}
		fmt.Printf("\n💾 Full report with every trade written to %s\n", f.Output)
	}
}

func printSimReport(r simReport, sweep []float64) {
	fmt.Printf("\nTimeframe %s | round-trip cost %s of notional | risk %.2f%% per trade | max hold %d bars\n",
		r.Timeframe, pct(r.CostPct), r.RiskPct*100, r.Params.MaxHoldBars)
	fmt.Println("Entry at next candle open; exit at signal stop/target (stop assumed first if both hit in one candle).")
	fmt.Println()
	fmt.Printf("%-10s %6s %5s %5s %6s %7s %6s %7s %7s %7s %8s %9s\n",
		"symbol", "days", "trades", "win%", "avgR", "PF", "costR", "longR", "shortR", "maxDD%", "return%", "breakeven")
	for _, s := range r.Symbols {
		from, _ := time.Parse(time.RFC3339, s.From)
		to, _ := time.Parse(time.RFC3339, s.To)
		days := to.Sub(from).Hours() / 24
		st := s.Stats
		fmt.Printf("%-10s %6.0f %6d %5.1f %6.3f %7.2f %6.3f %7.3f %7.3f %7.1f %8.1f %9s\n",
			s.Symbol, days, st.Trades, st.WinRate*100, st.AvgR, st.ProfitFactor, st.AvgCostR,
			st.LongAvgR, st.ShortAvgR, st.MaxDDPct*100, st.ReturnPct*100, pct(s.BreakEvenCost))
	}
	p := r.Portfolio
	fmt.Printf("%-10s %6s %6d %5.1f %6.3f %7.2f %6.3f %7.3f %7.3f %7.1f %8.1f %9s\n",
		"ALL", "", p.Trades, p.WinRate*100, p.AvgR, p.ProfitFactor, p.AvgCostR,
		p.LongAvgR, p.ShortAvgR, p.MaxDDPct*100, p.ReturnPct*100, pct(r.BreakEven))

	fmt.Printf("\nStability (avg R per trade, all symbols): first half %.3f | second half %.3f\n", p.FirstHalfR, p.SecondHalfR)
	fmt.Printf("Exit reasons: %v\n", p.ExitReasons)

	fmt.Println("\nCost sensitivity (all symbols):")
	fmt.Printf("  %-8s %7s %6s %8s %8s\n", "cost", "avgR", "PF", "return%", "maxDD%")
	for _, c := range sweep {
		st := r.Sweep[pct(c)]
		fmt.Printf("  %-8s %7.3f %6.2f %8.1f %8.1f\n", pct(c), st.AvgR, st.ProfitFactor, st.ReturnPct*100, st.MaxDDPct*100)
	}

	verdict := "❌ NOT VALID: loses money at the chosen cost."
	switch {
	case p.Trades < 100:
		verdict = "⚠️  INCONCLUSIVE: fewer than 100 trades; test a longer period."
	case p.AvgR > 0 && p.FirstHalfR > 0 && p.SecondHalfR > 0 && p.ProfitFactor >= 1.2:
		verdict = "✅ PROMISING: profitable after costs in both halves. Next step: demo account."
	case p.AvgR > 0:
		verdict = "⚠️  WEAK: profitable after costs overall but not consistently."
	}
	fmt.Println("\nVerdict:", verdict)
}

func filterRange(c []data.Candle, from, to int64) []data.Candle {
	i := sort.Search(len(c), func(i int) bool { return c[i].Epoch >= from })
	j := sort.Search(len(c), func(i int) bool { return c[i].Epoch > to })
	return c[i:j]
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func pct(v float64) string { return strconv.FormatFloat(math.Round(v*1e6)/1e4, 'f', -1, 64) + "%" }

func fail(format string, a ...any) {
	fmt.Fprintf(os.Stderr, "Error: "+format+"\n", a...)
	os.Exit(1)
}
