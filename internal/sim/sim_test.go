package sim

import (
	"math"
	"testing"

	"okrin-mt5/internal/data"
	"okrin-mt5/internal/strategy"
)

// fake emits pre-set signals at given bar indexes.
type fake map[int]strategy.DetailedSignal

func (f fake) Signal(i int) int                             { return f[i].Direction }
func (f fake) DetailedSignal(i int) strategy.DetailedSignal { return f[i] }

func bar(epoch int64, o, h, l, c float64) data.Candle {
	return data.Candle{Epoch: epoch, Open: o, High: h, Low: l, Close: c}
}

func flat(n int) []data.Candle {
	cs := make([]data.Candle, n)
	for i := range cs {
		cs[i] = bar(int64(i*60), 100, 100.5, 99.5, 100)
	}
	return cs
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestLongTargetHitEntersNextOpen(t *testing.T) {
	cs := flat(6)
	cs[1] = bar(60, 100, 100.5, 99.5, 100)
	cs[2] = bar(120, 100, 103, 99.5, 102.5) // target 102 hit
	sig := fake{0: {Direction: 1, StopLoss: 99, TakeProfit1: 102}}
	res := Run(cs, sig, Params{})
	if len(res.Trades) != 1 {
		t.Fatalf("want 1 trade, got %d", len(res.Trades))
	}
	tr := res.Trades[0]
	if tr.EntryIdx != 1 || tr.Entry != 100 || tr.ExitReason != ExitTarget || tr.Exit != 102 || !near(tr.GrossR, 2) {
		t.Fatalf("unexpected trade %+v", tr)
	}
	if !near(tr.NetR(0.001), 2-0.001*100) { // cost 0.1% of 100 = 0.1 price = 0.1R
		t.Fatalf("net R wrong: %v", tr.NetR(0.001))
	}
}

func TestStopAssumedFirstWhenBothHit(t *testing.T) {
	cs := flat(5)
	cs[2] = bar(120, 100, 103, 98, 100)
	sig := fake{0: {Direction: 1, StopLoss: 99, TakeProfit1: 102}}
	tr := Run(cs, sig, Params{}).Trades[0]
	if tr.ExitReason != ExitStop || !near(tr.GrossR, -1) {
		t.Fatalf("want stop at -1R, got %+v", tr)
	}
}

func TestShortTargetAndGapThroughStop(t *testing.T) {
	cs := flat(8)
	cs[2] = bar(120, 100, 100.2, 97, 97.5) // short target 98 hit
	sig := fake{
		0: {Direction: -1, StopLoss: 101, TakeProfit1: 98},
		4: {Direction: -1, StopLoss: 101, TakeProfit1: 98},
	}
	cs[6] = bar(360, 102, 102.5, 101.5, 102) // gaps above stop -> fills at open 102
	res := Run(cs, sig, Params{})
	if len(res.Trades) != 2 {
		t.Fatalf("want 2 trades, got %d", len(res.Trades))
	}
	if r := res.Trades[0]; r.ExitReason != ExitTarget || !near(r.GrossR, 2) {
		t.Fatalf("short target wrong: %+v", r)
	}
	if r := res.Trades[1]; r.ExitReason != ExitStop || r.Exit != 102 || !near(r.GrossR, -2) {
		t.Fatalf("gap stop wrong: %+v", r)
	}
}

func TestSkipWhenNextOpenAlreadyPastStop(t *testing.T) {
	cs := flat(5)
	cs[1] = bar(60, 98.5, 99, 98, 98.5)
	sig := fake{0: {Direction: 1, StopLoss: 99, TakeProfit1: 102}}
	res := Run(cs, sig, Params{})
	if len(res.Trades) != 0 || res.Skipped != 1 {
		t.Fatalf("want skipped signal, got %+v", res)
	}
}

func TestMaxHoldAndIgnoreWhileOpen(t *testing.T) {
	cs := flat(10)
	sig := fake{
		0: {Direction: 1, StopLoss: 90, TakeProfit1: 110},
		2: {Direction: 1, StopLoss: 90, TakeProfit1: 110},
	}
	res := Run(cs, sig, Params{MaxHoldBars: 3})
	if len(res.Trades) != 1 || res.Ignored != 1 {
		t.Fatalf("want 1 trade and 1 ignored, got %+v", res)
	}
	if tr := res.Trades[0]; tr.ExitReason != ExitTime || tr.ExitIdx != 3 {
		t.Fatalf("time exit wrong: %+v", tr)
	}
}

func TestEvaluateAndBreakEven(t *testing.T) {
	trades := []Trade{
		{Direction: 1, GrossR: 2, CostScale: 100, ExitTime: 1, ExitReason: ExitTarget},
		{Direction: -1, GrossR: -1, CostScale: 100, ExitTime: 2, ExitReason: ExitStop},
	}
	st := Evaluate(trades, 0, 0.01, 10000)
	if !near(st.TotalR, 1) || !near(st.WinRate, 0.5) || !near(st.ProfitFactor, 2) {
		t.Fatalf("stats wrong: %+v", st)
	}
	if !near(st.FinalEquity, 10000*1.02*0.99) {
		t.Fatalf("equity wrong: %v", st.FinalEquity)
	}
	if be := BreakEvenCost(trades); !near(be, 1.0/200) {
		t.Fatalf("break-even wrong: %v", be)
	}
	if st := Evaluate(trades, 1.0/200, 0.01, 10000); !near(st.TotalR, 0) {
		t.Fatalf("total R at break-even should be 0, got %v", st.TotalR)
	}
}
