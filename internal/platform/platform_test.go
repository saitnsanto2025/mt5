package platform

import (
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestTrackerResolvesStopTargetAndTime(t *testing.T) {
	tr := NewTracker(TrackerConfig{HoldMinutes: 30, CostPct: 0, RequiredSignals: 3})
	tr.Add(Open{ID: "a", Symbol: "R_75", Dir: 1, Entry: 100, Stop: 99, Target: 102, Issued: 0, Deadline: 300 + 1800})
	if tr.OnCandle("R_75", 0, 100, 103, 98, 100, 300) != nil {
		t.Fatal("signal candle itself must not resolve the trade")
	}
	// Both touched in one candle: stop assumed first.
	r := tr.OnCandle("R_75", 300, 100, 103, 98.5, 101, 300)
	if r == nil || r.Status != "lost" || !near(r.R, -1) {
		t.Fatalf("want stop at -1R, got %+v", r)
	}

	tr.Add(Open{ID: "b", Symbol: "R_75", Dir: -1, Entry: 100, Stop: 101, Target: 98, Issued: 600, Deadline: 900})
	r = tr.OnCandle("R_75", 900, 99.5, 99.8, 97.5, 98, 300)
	if r == nil || r.Status != "won" || !near(r.R, 2) {
		t.Fatalf("want short target at +2R, got %+v", r)
	}

	tr.Add(Open{ID: "c", Symbol: "R_75", Dir: 1, Entry: 100, Stop: 99, Target: 105, Issued: 1200, Deadline: 1800})
	r = tr.OnCandle("R_75", 1500, 100, 100.6, 99.5, 100.5, 300)
	if r == nil || r.Status != "won" || !near(r.R, 0.5) {
		t.Fatalf("want time exit at +0.5R, got %+v", r)
	}
}

func TestCostsAndFlipAndPersistence(t *testing.T) {
	file := filepath.Join(t.TempDir(), "state.json")
	tr := NewTracker(TrackerConfig{HoldMinutes: 240, CostPct: 0.001, RequiredSignals: 2, StateFile: file})
	tr.Add(Open{ID: "a", Symbol: "X", Dir: 1, Entry: 100, Stop: 99, Target: 103, Issued: 0, Deadline: 1e9})
	if !tr.HasOpen("X", 1) || tr.HasOpen("X", -1) {
		t.Fatal("HasOpen wrong")
	}
	// Opposite signal closes the long at the new entry.
	flipped := tr.Add(Open{ID: "b", Symbol: "X", Dir: -1, Entry: 101, Stop: 102, Target: 99, Issued: 300, Deadline: 1e9})
	if flipped == nil || flipped.ID != "a" || !near(flipped.R, 1-0.1) {
		t.Fatalf("flip close wrong: %+v", flipped)
	}
	again := NewTracker(TrackerConfig{StateFile: file, RequiredSignals: 2})
	if again.OpenCount() != 1 || len(again.resolved) != 1 {
		t.Fatalf("state not restored: open=%d resolved=%d", again.OpenCount(), len(again.resolved))
	}
}

func TestReadinessDecision(t *testing.T) {
	tr := NewTracker(TrackerConfig{RequiredSignals: 4})
	add := func(r float64) { tr.resolved = append(tr.resolved, Resolved{R: r, ClosedAt: int64(len(tr.resolved))}) }
	add(1)
	add(-0.5)
	if got := tr.Readiness(time.Now()); got["decision"] != "continue" || got["percent"] != 50.0 {
		t.Fatalf("want continue at 50%%, got %v %v", got["decision"], got["percent"])
	}
	add(2)
	add(0.5)
	if got := tr.Readiness(time.Now()); got["decision"] != "pass" {
		t.Fatalf("want pass, got %v", got["decision"])
	}
	tr2 := NewTracker(TrackerConfig{RequiredSignals: 2})
	tr2.resolved = []Resolved{{R: 3}, {R: -0.5}}
	if got := tr2.Readiness(time.Now()); got["decision"] != "fail" {
		t.Fatalf("second half negative must fail, got %v", got["decision"])
	}
}

func TestPublisherPostsExpectedPayloads(t *testing.T) {
	var mu sync.Mutex
	var got []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ingest" || r.Header.Get("Authorization") != "Bearer secret-value" {
			w.WriteHeader(401)
			return
		}
		b, _ := io.ReadAll(r.Body)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		mu.Lock()
		got = append(got, m)
		mu.Unlock()
		w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	pub := NewPublisher(New(srv.URL+"/", "secret-value"), TrackerConfig{HoldMinutes: 240, RequiredSignals: 10}, 300)
	pub.OnHistory("R_75", []Candle{{T: 0, O: 1, H: 2, L: 0.5, C: 1.5}})
	ok := pub.OnSignal(SignalInput{Symbol: "R_75", Direction: -1, CandleOpen: 300, Entry: 100, Stop: 101, Target1: 98, Target2: 97,
		Confidence: 0.72, Strength: 1.4, RiskLevel: "MEDIUM", Reasoning: "Advanced scalping: RSI overbought (>70); Upper band touch"})
	if !ok {
		t.Fatal("signal should publish")
	}
	if pub.OnSignal(SignalInput{Symbol: "R_75", Direction: -1, CandleOpen: 600, Entry: 100, Stop: 101, Target1: 98}) {
		t.Fatal("repeat signal in the same direction must not republish")
	}
	if pub.OnSignal(SignalInput{Symbol: "R_75", Direction: 1, CandleOpen: 600, Entry: 100, Stop: 101, Target1: 102}) {
		t.Fatal("stop on the wrong side must be rejected")
	}
	pub.OnCandle("R_75", Candle{T: 600, O: 99.5, H: 99.6, L: 97.9, C: 98})
	pub.Close()

	// CAPTURE_FILE lets the Trade repo's tests replay these exact payloads
	// against the Convex validators.
	if f := os.Getenv("CAPTURE_FILE"); f != "" {
		b, _ := json.MarshalIndent(got, "", "  ")
		_ = os.WriteFile(f, b, 0o644)
	}

	kinds := map[string]int{}
	var signal, outcome map[string]any
	for _, m := range got {
		kinds[m["kind"].(string)]++
		if m["kind"] == "signals" {
			signal = m["items"].([]any)[0].(map[string]any)
		}
		if m["kind"] == "outcomes" {
			outcome = m["items"].([]any)[0].(map[string]any)
		}
	}
	if kinds["candles"] != 2 || kinds["signals"] != 1 || kinds["outcomes"] != 1 || kinds["readiness"] < 2 {
		t.Fatalf("unexpected payload mix: %v", kinds)
	}
	if signal["side"] != "sell" || signal["confidence"] != 72.0 || signal["validFrom"] != 600.0 || signal["validUntil"] != 600.0+240*60 {
		t.Fatalf("signal payload wrong: %v", signal)
	}
	reasons := signal["analytics"].(map[string]any)["reasons"].([]any)
	if len(reasons) != 2 || reasons[0] != "RSI overbought (>70)" {
		t.Fatalf("reasons wrong: %v", reasons)
	}
	if outcome["status"] != "won" || outcome["externalId"] != "mt5:R_75:300" || !near(outcome["outcomeR"].(float64), 2) {
		t.Fatalf("outcome wrong: %v", outcome)
	}
}

func TestDisabledPublisherIsSafe(t *testing.T) {
	var p *Publisher = NewPublisher(New("", ""), TrackerConfig{}, 300)
	p.OnHistory("X", nil)
	p.OnCandle("X", Candle{})
	if p.OnSignal(SignalInput{Symbol: "X", Direction: 1}) {
		t.Fatal("nil publisher must not publish")
	}
	p.Close()
}

func TestIndicators(t *testing.T) {
	c := make([]float64, 30)
	for i := range c {
		c[i] = 100 + float64(i)
	}
	if RSI(c) != 100 {
		t.Fatalf("monotonic rise should give RSI 100, got %v", RSI(c))
	}
	h, l := make([]float64, 30), make([]float64, 30)
	for i := range c {
		h[i], l[i] = c[i]+1, c[i]-1
	}
	if a := ATRPct(h, l, c); a <= 0 || a > 3 {
		t.Fatalf("ATR%% out of range: %v", a)
	}
}
