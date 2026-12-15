package platform

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// TrackerConfig controls how signals are followed to an outcome and when the
// Deriv market counts as validated.
type TrackerConfig struct {
	HoldMinutes     int     // trade window after a signal; unresolved trades close at the window's end
	CostPct         float64 // round-trip trading cost as a fraction of notional (0.001 = 0.1%)
	RequiredSignals int     // resolved signals needed before a pass/fail decision
	StateFile       string  // where open and resolved signals survive restarts
}

// Open is a published signal that has not resolved yet.
type Open struct {
	ID       string  `json:"id"`
	Symbol   string  `json:"symbol"`
	Dir      int     `json:"dir"` // 1 buy, -1 sell
	Entry    float64 `json:"entry"`
	Stop     float64 `json:"stop"`
	Target   float64 `json:"target"`
	Issued   int64   `json:"issued"`   // unix seconds, open time of the signal candle
	Deadline int64   `json:"deadline"` // unix seconds
}

// Resolved is a signal with a final result.
type Resolved struct {
	ID       string  `json:"id"`
	Symbol   string  `json:"symbol"`
	Dir      int     `json:"dir"`
	Status   string  `json:"status"` // won, lost, closed
	Exit     float64 `json:"exit"`
	R        float64 `json:"r"` // net of costs
	ClosedAt int64   `json:"closed_at"`
}

// Tracker follows each published signal candle by candle until it hits its
// stop or target or its window ends, the same rules as the -sim mode (stop is
// assumed first when one candle touches both).
type Tracker struct {
	cfg      TrackerConfig
	mu       sync.Mutex
	open     map[string]*Open // by symbol: one live signal per symbol
	resolved []Resolved
	started  int64
}

type trackerState struct {
	Open     []*Open    `json:"open"`
	Resolved []Resolved `json:"resolved"`
	Started  int64      `json:"started"`
}

// NewTracker loads previous state from cfg.StateFile if it exists.
func NewTracker(cfg TrackerConfig) *Tracker {
	if cfg.HoldMinutes <= 0 {
		cfg.HoldMinutes = 240
	}
	if cfg.RequiredSignals <= 0 {
		cfg.RequiredSignals = 200
	}
	t := &Tracker{cfg: cfg, open: map[string]*Open{}, started: time.Now().Unix()}
	if cfg.StateFile != "" {
		if b, err := os.ReadFile(cfg.StateFile); err == nil {
			var st trackerState
			if json.Unmarshal(b, &st) == nil {
				for _, o := range st.Open {
					t.open[o.Symbol] = o
				}
				t.resolved = st.Resolved
				if st.Started > 0 {
					t.started = st.Started
				}
			}
		}
	}
	return t
}

// HasOpen reports whether a symbol already has a live tracked signal in the
// given direction (repeat signals on following candles are not republished).
func (t *Tracker) HasOpen(symbol string, dir int) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	o, ok := t.open[symbol]
	return ok && o.Dir == dir
}

// Add starts tracking a signal. If the symbol has an open signal in the other
// direction, that one is closed at the new entry price and returned.
func (t *Tracker) Add(o Open) *Resolved {
	t.mu.Lock()
	defer t.mu.Unlock()
	var flipped *Resolved
	if prev, ok := t.open[o.Symbol]; ok {
		r := t.resolve(prev, o.Entry, o.Issued, "closed")
		flipped = &r
	}
	cp := o
	t.open[o.Symbol] = &cp
	t.save()
	return flipped
}

func (t *Tracker) resolve(o *Open, exit float64, at int64, status string) Resolved {
	risk := math.Abs(o.Entry - o.Stop)
	r := 0.0
	if risk > 0 {
		r = float64(o.Dir)*(exit-o.Entry)/risk - t.cfg.CostPct*o.Entry/risk
	}
	if status == "closed" {
		if r > 0 {
			status = "won"
		} else {
			status = "lost"
		}
	}
	res := Resolved{ID: o.ID, Symbol: o.Symbol, Dir: o.Dir, Status: status, Exit: exit, R: r, ClosedAt: at}
	t.resolved = append(t.resolved, res)
	delete(t.open, o.Symbol)
	return res
}

// OnCandle checks a symbol's open signal against a newly closed candle
// (t = open time, unix seconds) and returns its outcome if it resolved.
func (t *Tracker) OnCandle(symbol string, ts int64, o, h, l, c float64, period int64) *Resolved {
	t.mu.Lock()
	defer t.mu.Unlock()
	op, ok := t.open[symbol]
	if !ok || ts <= op.Issued {
		return nil
	}
	closeAt := ts + period
	var res Resolved
	switch {
	case (op.Dir == 1 && l <= op.Stop) || (op.Dir == -1 && h >= op.Stop):
		exit := op.Stop
		if (op.Dir == 1 && o < op.Stop) || (op.Dir == -1 && o > op.Stop) {
			exit = o // gapped through the stop
		}
		res = t.resolve(op, exit, closeAt, "lost")
	case (op.Dir == 1 && h >= op.Target) || (op.Dir == -1 && l <= op.Target):
		exit := op.Target
		if (op.Dir == 1 && o > op.Target) || (op.Dir == -1 && o < op.Target) {
			exit = o
		}
		res = t.resolve(op, exit, closeAt, "won")
	case closeAt >= op.Deadline:
		res = t.resolve(op, c, closeAt, "closed")
	default:
		return nil
	}
	t.save()
	return &res
}

// Readiness summarises validation progress for the platform.
func (t *Tracker) Readiness(now time.Time) map[string]any {
	t.mu.Lock()
	defer t.mu.Unlock()
	rs := append([]Resolved(nil), t.resolved...)
	sort.Slice(rs, func(i, j int) bool { return rs[i].ClosedAt < rs[j].ClosedAt })
	n := len(rs)
	req := t.cfg.RequiredSignals
	var total, first, second float64
	wins := 0
	for i, r := range rs {
		total += r.R
		if r.R > 0 {
			wins++
		}
		if i < n/2 {
			first += r.R
		} else {
			second += r.R
		}
	}
	avg := func(sum float64, k int) float64 {
		if k == 0 {
			return 0
		}
		return sum / float64(k)
	}
	avgR, firstR, secondR := avg(total, n), avg(first, n/2), avg(second, n-n/2)

	decision := "continue"
	stage := "Forward test on live signals"
	if n == 0 && len(t.open) == 0 {
		stage = "Waiting for the first signal"
	}
	if n >= req {
		if avgR > 0 && firstR > 0 && secondR > 0 {
			decision = "pass"
			stage = "Validated on live signals"
		} else {
			decision = "fail"
			stage = "Failed: not profitable after costs"
		}
	}
	countPct := math.Min(1, float64(n)/float64(req)) * 100

	out := map[string]any{
		"market":   Market,
		"stage":    stage,
		"percent":  math.Round(countPct*10) / 10,
		"decision": decision,
		"criteria": fmt.Sprintf(
			"Every live signal is followed to its stop, first target or %d-minute limit, net of %.2f%% trading costs. "+
				"Passes after %d resolved signals if the average result is positive overall and in both the first and second half.",
			t.cfg.HoldMinutes, t.cfg.CostPct*100, req),
		"tracks": []map[string]any{
			{"name": "Resolved live signals", "current": n, "required": req, "unit": "signals"},
			{"name": "Wins so far", "current": wins, "required": n, "unit": "signals",
				"note": fmt.Sprintf("Average %+.2fR per signal after costs", avgR)},
		},
		"notes": []string{},
	}
	if n > 0 {
		notes := []string{fmt.Sprintf("First half %+.2fR, second half %+.2fR per signal.", firstR, secondR)}
		if avgR <= 0 {
			notes = append(notes, "Currently losing after costs: it will fail unless results improve.")
		}
		out["notes"] = notes
	}
	if decision == "continue" && n >= 5 {
		days := math.Max(1, float64(now.Unix()-t.started)/86400)
		rate := float64(n) / days
		if rate > 0 {
			eta := now.Add(time.Duration(float64(req-n)/rate*24) * time.Hour)
			out["etaDate"] = eta.Unix()
		}
	}
	return out
}

// OpenCount returns the number of signals still being followed.
func (t *Tracker) OpenCount() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.open)
}

func (t *Tracker) save() {
	if t.cfg.StateFile == "" {
		return
	}
	st := trackerState{Resolved: t.resolved, Started: t.started}
	for _, o := range t.open {
		st.Open = append(st.Open, o)
	}
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(t.cfg.StateFile), 0o755)
	tmp := t.cfg.StateFile + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		_ = os.Rename(tmp, t.cfg.StateFile)
	}
}

// SignalID builds a stable id for a signal.
func SignalID(symbol string, issued int64) string {
	return fmt.Sprintf("mt5:%s:%d", strings.ReplaceAll(symbol, ":", "_"), issued)
}
