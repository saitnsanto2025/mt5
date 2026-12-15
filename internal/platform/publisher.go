package platform

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// Publisher ties the client and tracker to the live trader's events.
// A nil *Publisher is valid and does nothing.
type Publisher struct {
	client  *Client
	tracker *Tracker
	period  int64 // candle length in seconds
	cfg     TrackerConfig
}

// NewPublisher returns nil if the client is nil (publishing disabled).
func NewPublisher(client *Client, cfg TrackerConfig, candleSeconds int) *Publisher {
	if client == nil {
		return nil
	}
	return &Publisher{client: client, tracker: NewTracker(cfg), period: int64(candleSeconds), cfg: cfg}
}

// Close flushes queued payloads.
func (p *Publisher) Close() {
	if p == nil {
		return
	}
	p.client.Close(15 * time.Second)
}

func (p *Publisher) intradayOK() bool { return p.period == 300 }

// OnHistory publishes the candles loaded at start-up and the current progress.
func (p *Publisher) OnHistory(symbol string, candles []Candle) {
	if p == nil {
		return
	}
	if p.intradayOK() {
		p.client.PublishCandles(symbol, candles)
	}
	p.PublishReadiness()
}

// OnCandle publishes a newly closed candle and resolves any open signal.
func (p *Publisher) OnCandle(symbol string, c Candle) {
	if p == nil {
		return
	}
	if p.intradayOK() {
		p.client.PublishCandles(symbol, []Candle{c})
	}
	if res := p.tracker.OnCandle(symbol, c.T, c.O, c.H, c.L, c.C, p.period); res != nil {
		p.publishOutcome(*res)
		p.PublishReadiness()
	}
}

// SignalInput is what the strategy produced for one candle.
type SignalInput struct {
	Symbol     string
	Direction  int // 1 buy, -1 sell
	CandleOpen int64
	Entry      float64
	Stop       float64
	Target1    float64
	Target2    float64
	Confidence float64 // 0..1
	Strength   float64
	RiskLevel  string
	Category   string
	Reasoning  string
	RSI        float64
	ATRPct     float64
}

// OnSignal publishes a signal unless the same symbol already has a live one
// in the same direction. Returns whether it was published.
func (p *Publisher) OnSignal(s SignalInput) bool {
	if p == nil || s.Direction == 0 {
		return false
	}
	if s.Entry <= 0 || s.Stop <= 0 || s.Target1 <= 0 {
		return false
	}
	if (s.Direction == 1 && (s.Stop >= s.Entry || s.Target1 <= s.Entry)) ||
		(s.Direction == -1 && (s.Stop <= s.Entry || s.Target1 >= s.Entry)) {
		return false
	}
	if p.tracker.HasOpen(s.Symbol, s.Direction) {
		return false
	}
	issued := s.CandleOpen + p.period // the signal is known when its candle closes
	id := SignalID(s.Symbol, s.CandleOpen)
	deadline := issued + int64(p.cfg.HoldMinutes)*60
	if flipped := p.tracker.Add(Open{
		ID: id, Symbol: s.Symbol, Dir: s.Direction, Entry: s.Entry, Stop: s.Stop,
		Target: s.Target1, Issued: s.CandleOpen, Deadline: deadline,
	}); flipped != nil {
		p.publishOutcome(*flipped)
	}

	side, action := "buy", "BUY"
	if s.Direction == -1 {
		side, action = "sell", "SELL"
	}
	analytics := map[string]any{"reasons": reasons(s)}
	if s.RSI > 0 {
		analytics["rsi"] = round(s.RSI, 1)
	}
	if s.ATRPct > 0 {
		analytics["atrPct"] = round(s.ATRPct, 3)
	}
	if s.Category != "" {
		analytics["trend"] = s.Category
	}
	item := map[string]any{
		"externalId":     id,
		"market":         Market,
		"symbol":         s.Symbol,
		"name":           DisplayName(s.Symbol),
		"side":           side,
		"action":         action,
		"strategy":       "Advanced scalping, 5-minute",
		"entry":          s.Entry,
		"stop":           s.Stop,
		"target1":        s.Target1,
		"confidence":     round(math.Max(0, math.Min(1, s.Confidence))*100, 1),
		"confidenceNote": fmt.Sprintf("Strategy confidence, signal strength %.2f, risk %s. Not a calibrated win probability.", s.Strength, strings.ToLower(s.RiskLevel)),
		"holdMinutes":    p.cfg.HoldMinutes,
		"holdLabel":      holdLabel(p.cfg.HoldMinutes),
		"validFrom":      issued,
		"validUntil":     deadline,
		"currency":       "USD",
		"analytics":      analytics,
	}
	if s.Target2 > 0 && ((s.Direction == 1 && s.Target2 > s.Target1) || (s.Direction == -1 && s.Target2 < s.Target1)) {
		item["target2"] = s.Target2
	}
	p.client.Enqueue(map[string]any{"kind": "signals", "source": "mt5", "items": []any{item}})
	p.PublishReadiness()
	return true
}

// PublishReadiness sends the current validation progress.
func (p *Publisher) PublishReadiness() {
	if p == nil {
		return
	}
	p.client.Enqueue(map[string]any{"kind": "readiness", "items": []any{p.tracker.Readiness(time.Now())}})
}

func (p *Publisher) publishOutcome(r Resolved) {
	p.client.Enqueue(map[string]any{
		"kind": "outcomes",
		"items": []any{map[string]any{
			"externalId":   r.ID,
			"status":       r.Status,
			"outcomePrice": r.Exit,
			"outcomeR":     round(r.R, 3),
			"closedAt":     r.ClosedAt,
		}},
	})
}

func reasons(s SignalInput) []string {
	text := strings.TrimSpace(strings.TrimPrefix(s.Reasoning, "Advanced scalping:"))
	text = strings.Trim(text, " []")
	var out []string
	// The strategy joins its conditions with "; ".
	for _, part := range strings.FieldsFunc(text, func(r rune) bool { return r == ';' || r == '|' || r == ',' }) {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 && text != "" {
		out = []string{text}
	}
	if len(out) > 6 {
		out = out[:6]
	}
	return out
}

func holdLabel(minutes int) string {
	switch {
	case minutes < 60:
		return fmt.Sprintf("Up to %d minutes", minutes)
	case minutes%60 == 0 && minutes < 48*60:
		h := minutes / 60
		if h == 1 {
			return "Up to 1 hour"
		}
		return fmt.Sprintf("Up to %d hours", h)
	default:
		return fmt.Sprintf("Up to %.1f days", float64(minutes)/1440)
	}
}

func round(v float64, digits int) float64 {
	m := math.Pow(10, float64(digits))
	return math.Round(v*m) / m
}

// RSI returns Wilder's 14-period RSI of the closes, or 0 if too short.
func RSI(closes []float64) float64 {
	const n = 14
	if len(closes) <= n {
		return 0
	}
	var gain, loss float64
	for i := 1; i <= n; i++ {
		d := closes[i] - closes[i-1]
		if d > 0 {
			gain += d
		} else {
			loss -= d
		}
	}
	gain /= n
	loss /= n
	for i := n + 1; i < len(closes); i++ {
		d := closes[i] - closes[i-1]
		gain = (gain*(n-1) + math.Max(d, 0)) / n
		loss = (loss*(n-1) + math.Max(-d, 0)) / n
	}
	if loss == 0 {
		return 100
	}
	return 100 - 100/(1+gain/loss)
}

// ATRPct returns the 14-period average true range as a percent of the last close.
func ATRPct(h, l, c []float64) float64 {
	const n = 14
	if len(c) <= n || len(h) != len(c) || len(l) != len(c) {
		return 0
	}
	var sum float64
	for i := len(c) - n; i < len(c); i++ {
		tr := math.Max(h[i]-l[i], math.Max(math.Abs(h[i]-c[i-1]), math.Abs(l[i]-c[i-1])))
		sum += tr
	}
	return sum / n / c[len(c)-1] * 100
}
