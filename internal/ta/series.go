// internal/ta/series.go
package ta

import (
	"time"

	"github.com/sdcoffey/big"
	"github.com/sdcoffey/techan"
)

// Series wraps techan.TimeSeries and helpers.
type Series struct {
	S *techan.TimeSeries
	period time.Duration
}

func NewSeries(candlePeriod time.Duration) *Series {
	return &Series{S: techan.NewTimeSeries(), period: candlePeriod}
}

func (s *Series) AddCandle(ts time.Time, open, high, low, close, volume float64) {
	p := techan.NewTimePeriod(ts, s.period) // adjust period as needed
	c := techan.NewCandle(p)
	c.OpenPrice = big.NewDecimal(open)
	c.MaxPrice = big.NewDecimal(high)
	c.MinPrice = big.NewDecimal(low)
	c.ClosePrice = big.NewDecimal(close)
	c.Volume = big.NewDecimal(volume)
	s.S.AddCandle(c)
}
