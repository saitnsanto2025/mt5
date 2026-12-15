// Package platform publishes the bot's signals, candles, trade outcomes and
// validation progress to the Trade Desk web platform (a Convex HTTP endpoint).
//
// Publishing never blocks trading: payloads go through a buffered queue and a
// background worker, and failures are logged and dropped after retries.
package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

// Market is the platform's identifier for this bot's market.
const Market = "deriv"

// Client posts JSON payloads to <url>/ingest with a bearer secret.
type Client struct {
	url    string
	secret string
	http   *http.Client
	queue  chan map[string]any
	done   chan struct{}
}

// New returns nil when url or secret is empty, which disables publishing.
func New(url, secret string) *Client {
	url = strings.TrimRight(strings.TrimSpace(url), "/")
	if url == "" || strings.TrimSpace(secret) == "" {
		return nil
	}
	c := &Client{
		url:    url,
		secret: secret,
		http:   &http.Client{Timeout: 20 * time.Second},
		queue:  make(chan map[string]any, 512),
		done:   make(chan struct{}),
	}
	go c.worker()
	return c
}

// Enabled reports whether publishing is configured.
func (c *Client) Enabled() bool { return c != nil }

// Enqueue schedules a payload for delivery without blocking.
func (c *Client) Enqueue(payload map[string]any) {
	if c == nil {
		return
	}
	select {
	case c.queue <- payload:
	default:
		log.Printf("⚠️  platform: queue full, dropping %v payload", payload["kind"])
	}
}

// Close drains the queue (up to the timeout) and stops the worker.
func (c *Client) Close(timeout time.Duration) {
	if c == nil {
		return
	}
	close(c.queue)
	select {
	case <-c.done:
	case <-time.After(timeout):
	}
}

func (c *Client) worker() {
	defer close(c.done)
	for p := range c.queue {
		var err error
		for attempt := 1; attempt <= 3; attempt++ {
			if err = c.Post(context.Background(), p); err == nil {
				break
			}
			time.Sleep(time.Duration(attempt*attempt) * time.Second)
		}
		if err != nil {
			log.Printf("⚠️  platform: giving up on %v payload: %v", p["kind"], err)
		}
	}
}

// Post sends one payload synchronously.
func (c *Client) Post(ctx context.Context, payload map[string]any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url+"/ingest", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.secret)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	return nil
}

// Candle is one OHLC bar; T is the bar's open time in Unix seconds.
type Candle struct {
	T int64   `json:"t"`
	O float64 `json:"o"`
	H float64 `json:"h"`
	L float64 `json:"l"`
	C float64 `json:"c"`
	V float64 `json:"v,omitempty"`
}

// Instrument returns the platform's instrument descriptor for a Deriv symbol.
func Instrument(symbol string) map[string]any {
	return map[string]any{"market": Market, "symbol": symbol, "name": DisplayName(symbol), "currency": "USD"}
}

// DisplayName turns Deriv symbol codes into readable names.
func DisplayName(symbol string) string {
	known := map[string]string{
		"cryBTCUSD": "Bitcoin / USD",
		"cryETHUSD": "Ethereum / USD",
		"R_10":      "Volatility 10 Index",
		"R_25":      "Volatility 25 Index",
		"R_50":      "Volatility 50 Index",
		"R_75":      "Volatility 75 Index",
		"R_100":     "Volatility 100 Index",
		"BOOM500":   "Boom 500 Index",
		"BOOM1000":  "Boom 1000 Index",
		"CRASH500":  "Crash 500 Index",
		"CRASH1000": "Crash 1000 Index",
		"frxXAUUSD": "Gold / USD",
		"frxXAGUSD": "Silver / USD",
	}
	if n, ok := known[symbol]; ok {
		return n
	}
	return symbol
}

// PublishCandles queues 5-minute candles in batches the platform accepts.
func (c *Client) PublishCandles(symbol string, candles []Candle) {
	if c == nil || len(candles) == 0 {
		return
	}
	const batch = 500
	for i := 0; i < len(candles); i += batch {
		j := i + batch
		if j > len(candles) {
			j = len(candles)
		}
		c.Enqueue(map[string]any{
			"kind":       "candles",
			"instrument": Instrument(symbol),
			"interval":   "5m",
			"candles":    candles[i:j],
		})
	}
}
