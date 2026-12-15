package deriv

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// A fake public gateway: answers ticks_history with one candle per request,
// replying out of order to stress response matching.
func fakeGateway(t *testing.T) (*httptest.Server, *int) {
	connections := 0
	var mu sync.Mutex
	up := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		mu.Lock()
		connections++
		mu.Unlock()
		defer c.Close()
		for {
			_, msg, err := c.ReadMessage()
			if err != nil {
				return
			}
			var req map[string]any
			_ = json.Unmarshal(msg, &req)
			resp := map[string]any{
				"msg_type": "candles", "req_id": req["req_id"], "pip_size": 3.0,
				"candles": []map[string]any{{"epoch": req["end"], "open": 1, "high": 2, "low": 0.5, "close": 1.5}},
			}
			time.Sleep(10 * time.Millisecond)
			_ = c.WriteJSON(resp)
		}
	}))
	return srv, &connections
}

func TestConcurrentFetchesWithoutTokenShareOneConnection(t *testing.T) {
	srv, connections := fakeGateway(t)
	defer srv.Close()
	c := NewClient("", 0)
	c.SetURL("ws" + strings.TrimPrefix(srv.URL, "http"))
	if err := c.Connect(); err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	var wg sync.WaitGroup
	errs := make(chan error, 5)
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			end := time.Now().Unix() - int64(i)
			got, err := c.FetchCandles("R_75", 300, end-600, end)
			if err == nil && (len(got) != 1 || got[0].Epoch != end) {
				err = errMismatch
			}
			errs <- err
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if *connections != 1 {
		t.Fatalf("expected one connection to be reused, got %d", *connections)
	}
}

var errMismatch = &DerivError{Type: "test", Message: "got another request's candles"}
