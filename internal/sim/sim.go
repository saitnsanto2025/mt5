// Package sim replays the strategy's signals the way a trader following the
// bot's Telegram alerts would actually trade them: long AND short, entry at the
// next candle's open, exit at the signal's stop loss or take profit, with
// trading costs. It replaces the old backtester's long-only, cost-free model.
package sim

import (
	"math"
	"sort"

	"okrin-mt5/internal/data"
	"okrin-mt5/internal/strategy"
)

// Signaler is what the simulator needs from a strategy: the direction for a
// bar and the stop/target levels that go out with the alert.
type Signaler interface {
	Signal(index int) int
	DetailedSignal(index int) strategy.DetailedSignal
}

// Params controls how signals are turned into trades.
type Params struct {
	// MaxHoldBars closes a trade at the bar's close after this many bars.
	// 0 means no time limit.
	MaxHoldBars int
	// CloseOnOpposite closes an open trade at the close of a bar that
	// produces an opposite signal.
	CloseOnOpposite bool
	// UseTP2 targets the extended take profit instead of TP1.
	UseTP2 bool
	// WarmupBars ignores signals before this index.
	WarmupBars int
}

// Exit reasons.
const (
	ExitStop     = "stop"
	ExitTarget   = "target"
	ExitTime     = "time"
	ExitOpposite = "opposite"
	ExitEnd      = "end_of_data"
)

// Trade is one simulated trade. R values are in multiples of the initial
// risk (distance from entry to stop), so they don't depend on position size.
type Trade struct {
	Symbol     string  `json:"symbol,omitempty"`
	Direction  int     `json:"direction"` // 1 long, -1 short
	SignalIdx  int     `json:"signal_idx"`
	EntryIdx   int     `json:"entry_idx"`
	ExitIdx    int     `json:"exit_idx"`
	EntryTime  int64   `json:"entry_time"`
	ExitTime   int64   `json:"exit_time"`
	Entry      float64 `json:"entry"`
	Exit       float64 `json:"exit"`
	Stop       float64 `json:"stop"`
	Target     float64 `json:"target"`
	ExitReason string  `json:"exit_reason"`
	Confidence float64 `json:"confidence"`
	// GrossR is the price result before costs, in R.
	GrossR float64 `json:"gross_r"`
	// CostScale converts a round-trip cost (fraction of notional) into R:
	// costR = costPct * CostScale. It equals entry / stop distance.
	CostScale float64 `json:"cost_scale"`
}

// NetR returns the trade's result in R after a round-trip cost expressed as
// a fraction of notional (0.001 = 0.1%).
func (t Trade) NetR(costPct float64) float64 { return t.GrossR - costPct*t.CostScale }

// Result holds the trades plus signals that could not be traded.
type Result struct {
	Trades []Trade `json:"trades"`
	// Skipped counts signals whose next-bar open had already passed the stop
	// or the target, so a follower could not have taken them as sent.
	Skipped int `json:"skipped"`
	// Ignored counts signals that arrived while a trade was already open.
	Ignored int `json:"ignored"`
	Signals int `json:"signals"`
}

// Run simulates one symbol. Signals are evaluated bar by bar in order, the
// same way the live bot evaluates each newly closed candle. At most one trade
// is open at a time. When a bar touches both the stop and the target, the
// stop is assumed to have been hit first.
func Run(candles []data.Candle, s Signaler, p Params) Result {
	var res Result
	n := len(candles)
	inTrade := false
	var cur Trade

	closeTrade := func(idx int, price float64, reason string) {
		cur.ExitIdx = idx
		cur.ExitTime = candles[idx].Epoch
		cur.Exit = price
		cur.ExitReason = reason
		risk := math.Abs(cur.Entry - cur.Stop)
		cur.GrossR = float64(cur.Direction) * (cur.Exit - cur.Entry) / risk
		res.Trades = append(res.Trades, cur)
		inTrade = false
	}

	for i := 0; i < n; i++ {
		c := candles[i]

		// 1. Manage an open trade against this bar's range.
		if inTrade && i >= cur.EntryIdx {
			hitStop, hitTarget := false, false
			if cur.Direction == 1 {
				hitStop = c.Low <= cur.Stop
				hitTarget = c.High >= cur.Target
			} else {
				hitStop = c.High >= cur.Stop
				hitTarget = c.Low <= cur.Target
			}
			switch {
			case hitStop:
				price := cur.Stop
				// A gap through the stop fills at the open, not the stop.
				if i > cur.EntryIdx && ((cur.Direction == 1 && c.Open < cur.Stop) || (cur.Direction == -1 && c.Open > cur.Stop)) {
					price = c.Open
				}
				closeTrade(i, price, ExitStop)
			case hitTarget:
				price := cur.Target
				if i > cur.EntryIdx && ((cur.Direction == 1 && c.Open > cur.Target) || (cur.Direction == -1 && c.Open < cur.Target)) {
					price = c.Open
				}
				closeTrade(i, price, ExitTarget)
			case p.MaxHoldBars > 0 && i-cur.EntryIdx+1 >= p.MaxHoldBars:
				closeTrade(i, c.Close, ExitTime)
			}
		}

		// 2. Evaluate this bar's closing signal (every bar, like the live loop).
		if i < p.WarmupBars {
			continue
		}
		dir := s.Signal(i)
		if dir == 0 {
			continue
		}
		res.Signals++

		if inTrade {
			if p.CloseOnOpposite && dir == -cur.Direction && i >= cur.EntryIdx {
				closeTrade(i, c.Close, ExitOpposite)
			} else {
				res.Ignored++
				continue
			}
		}
		if i+1 >= n {
			break // no next bar to enter on
		}

		d := s.DetailedSignal(i)
		target := d.TakeProfit1
		if p.UseTP2 {
			target = d.TakeProfit2
		}
		entry := candles[i+1].Open
		stopOK := (dir == 1 && entry > d.StopLoss) || (dir == -1 && entry < d.StopLoss)
		targetOK := (dir == 1 && entry < target) || (dir == -1 && entry > target)
		if !stopOK || !targetOK || d.StopLoss <= 0 {
			res.Skipped++
			continue
		}
		cur = Trade{
			Direction:  dir,
			SignalIdx:  i,
			EntryIdx:   i + 1,
			EntryTime:  candles[i+1].Epoch,
			Entry:      entry,
			Stop:       d.StopLoss,
			Target:     target,
			Confidence: d.Confidence,
			CostScale:  entry / math.Abs(entry-d.StopLoss),
		}
		inTrade = true
	}

	if inTrade {
		closeTrade(n-1, candles[n-1].Close, ExitEnd)
	}
	return res
}

// Stats summarises trades at a given cost and risk per trade.
type Stats struct {
	Trades       int            `json:"trades"`
	Longs        int            `json:"longs"`
	Shorts       int            `json:"shorts"`
	WinRate      float64        `json:"win_rate"`
	AvgR         float64        `json:"avg_r"`
	TotalR       float64        `json:"total_r"`
	ProfitFactor float64        `json:"profit_factor"`
	LongAvgR     float64        `json:"long_avg_r"`
	ShortAvgR    float64        `json:"short_avg_r"`
	AvgCostR     float64        `json:"avg_cost_r"`
	FirstHalfR   float64        `json:"first_half_avg_r"`
	SecondHalfR  float64        `json:"second_half_avg_r"`
	FinalEquity  float64        `json:"final_equity"`
	ReturnPct    float64        `json:"return_pct"`
	MaxDDPct     float64        `json:"max_drawdown_pct"`
	MaxLossRun   int            `json:"max_losing_streak"`
	ExitReasons  map[string]int `json:"exit_reasons"`
}

// Evaluate computes statistics for trades (from one or many symbols) at a
// round-trip cost (fraction of notional) and fixed-fractional risk per trade.
// Trades are processed in exit-time order for the equity curve.
func Evaluate(trades []Trade, costPct, riskPct, initialEquity float64) Stats {
	st := Stats{Trades: len(trades), ExitReasons: map[string]int{}, FinalEquity: initialEquity}
	if len(trades) == 0 {
		return st
	}
	ts := append([]Trade(nil), trades...)
	sort.SliceStable(ts, func(i, j int) bool { return ts[i].ExitTime < ts[j].ExitTime })

	var wins int
	var gain, loss, longR, shortR, costR float64
	equity, peak := initialEquity, initialEquity
	run := 0
	half := len(ts) / 2
	var firstR, secondR float64
	for i, t := range ts {
		r := t.NetR(costPct)
		st.TotalR += r
		costR += costPct * t.CostScale
		if r > 0 {
			wins++
			gain += r
			run = 0
		} else {
			loss -= r
			run++
			if run > st.MaxLossRun {
				st.MaxLossRun = run
			}
		}
		if t.Direction == 1 {
			st.Longs++
			longR += r
		} else {
			st.Shorts++
			shortR += r
		}
		if i < half {
			firstR += r
		} else {
			secondR += r
		}
		st.ExitReasons[t.ExitReason]++

		equity += equity * riskPct * r
		if equity < 0 {
			equity = 0
		}
		if equity > peak {
			peak = equity
		}
		if peak > 0 {
			if dd := (peak - equity) / peak; dd > st.MaxDDPct {
				st.MaxDDPct = dd
			}
		}
	}
	nf := float64(len(ts))
	st.WinRate = float64(wins) / nf
	st.AvgR = st.TotalR / nf
	st.AvgCostR = costR / nf
	if loss > 0 {
		st.ProfitFactor = gain / loss
	} else if gain > 0 {
		st.ProfitFactor = math.Inf(1)
	}
	if st.Longs > 0 {
		st.LongAvgR = longR / float64(st.Longs)
	}
	if st.Shorts > 0 {
		st.ShortAvgR = shortR / float64(st.Shorts)
	}
	if half > 0 {
		st.FirstHalfR = firstR / float64(half)
	}
	if len(ts)-half > 0 {
		st.SecondHalfR = secondR / float64(len(ts)-half)
	}
	st.FinalEquity = equity
	st.ReturnPct = equity/initialEquity - 1
	return st
}

// BreakEvenCost returns the round-trip cost (fraction of notional) at which
// the trades' total R is zero. A negative value means the trades lose money
// even with no costs at all.
func BreakEvenCost(trades []Trade) float64 {
	var gross, scale float64
	for _, t := range trades {
		gross += t.GrossR
		scale += t.CostScale
	}
	if scale == 0 {
		return 0
	}
	return gross / scale
}
