package strategy

import (
	"math"
	"testing"
	"time"

	"github.com/sdcoffey/big"
	"github.com/sdcoffey/techan"
)

func makeSeries(closes []float64) *techan.TimeSeries {
	s := techan.NewTimeSeries()
	t0 := time.Unix(1_700_000_000, 0).UTC()
	prev := closes[0]
	for i, c := range closes {
		cd := techan.NewCandle(techan.NewTimePeriod(t0.Add(time.Duration(i)*5*time.Minute), 5*time.Minute))
		cd.OpenPrice = big.NewDecimal(prev)
		cd.ClosePrice = big.NewDecimal(c)
		cd.MaxPrice = big.NewDecimal(math.Max(prev, c) * 1.0005)
		cd.MinPrice = big.NewDecimal(math.Min(prev, c) * 0.9995)
		s.AddCandle(cd)
		prev = c
	}
	return s
}

// Regression: one strategy instance serves every symbol in live mode. When two
// symbols signalled on the same candle index, the second was silently dropped.
func TestSignalWithSeriesDoesNotSuppressOtherSymbols(t *testing.T) {
	var closes []float64
	p := 100.0
	for i := 0; i < 120; i++ {
		p += math.Sin(float64(i)/5) * 0.2
		closes = append(closes, p)
	}
	for i := 0; i < 12; i++ { // sharp sell-off -> oversold buy signal
		p *= 0.985
		closes = append(closes, p)
	}

	probe, _ := NewAdvancedScalpingStrategyWithConfig(makeSeries(closes), 14, 20, 2.0, 20, 50)
	idx := -1
	for i := len(closes) - 1; i >= 60; i-- {
		probe.lastSignalIndex = -1
		if probe.Signal(i) != 0 {
			idx = i
			break
		}
	}
	if idx < 0 {
		t.Fatal("test data produced no signal")
	}

	a := makeSeries(closes[:idx+1])
	b := makeSeries(closes[:idx+1])
	strat, _ := NewAdvancedScalpingStrategyWithConfig(a, 14, 20, 2.0, 20, 50)

	sa := strat.SignalWithSeries(a, idx)
	sb := strat.SignalWithSeries(b, idx)
	if sa == 0 || sb == 0 {
		t.Fatalf("both symbols should signal on the same candle: got %d and %d", sa, sb)
	}
	// Same symbol, same candle again: still suppressed as before.
	if again := strat.SignalWithSeries(a, idx); again != 0 {
		t.Fatalf("repeat signal on the same candle for the same series should be suppressed, got %d", again)
	}
}
