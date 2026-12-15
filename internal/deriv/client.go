// internal/deriv/client.go
// Package deriv provides a client for fetching market history from Deriv's WebSocket API.
package deriv

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

// Candle represents one OHLC bar returned by ticks_history with style:"candles".
type Candle struct {
	Epoch  int64   `json:"epoch"`
	Open   float64 `json:"open"`
	High   float64 `json:"high"`
	Low    float64 `json:"low"`
	Close  float64 `json:"close"`
	Volume float64 `json:"volume"`
}

// UnmarshalJSON accepts prices and times as JSON numbers or as numeric
// strings, since Deriv's gateways have used both.
func (c *Candle) UnmarshalJSON(b []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	num := func(key string) (float64, error) {
		v, ok := raw[key]
		if !ok || string(v) == "null" {
			return 0, nil
		}
		var f float64
		if err := json.Unmarshal(v, &f); err == nil {
			return f, nil
		}
		var s string
		if err := json.Unmarshal(v, &s); err != nil {
			return 0, fmt.Errorf("candle %s: %w", key, err)
		}
		return strconv.ParseFloat(s, 64)
	}
	var err error
	var epoch float64
	if epoch, err = num("epoch"); err != nil {
		return err
	}
	c.Epoch = int64(epoch)
	if c.Open, err = num("open"); err != nil {
		return err
	}
	if c.High, err = num("high"); err != nil {
		return err
	}
	if c.Low, err = num("low"); err != nil {
		return err
	}
	if c.Close, err = num("close"); err != nil {
		return err
	}
	c.Volume, err = num("volume")
	return err
}

// historyResponse models the JSON response from ticks_history (style:candles).
type historyResponse struct {
	ReqID   int      `json:"req_id"`
	MsgType string   `json:"msg_type"`
	Candles []Candle `json:"candles"`
	PipSize float64  `json:"pip_size"` // the new gateway sends e.g. 3.0
	Error   *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// MultiplierContract represents a multiplier contract configuration
type MultiplierContract struct {
	ContractType string         `json:"contract_type"`          // MULTUP or MULTDOWN
	Currency     string         `json:"currency"`               // USD
	Symbol       string         `json:"symbol"`                 // cryBTCUSD, cryETHUSD
	Amount       float64        `json:"amount"`                 // Stake amount
	Multiplier   int            `json:"multiplier"`             // 1-2000
	Basis        string         `json:"basis"`                  // "stake"
	LimitOrder   map[string]any `json:"limit_order,omitempty"`  // take_profit, stop_loss
	Cancellation string         `json:"cancellation,omitempty"` // 5m, 10m, 15m, 30m, 60m
}

// ProposalResponse represents the response from proposal API
type ProposalResponse struct {
	ReqID   int    `json:"req_id"`
	MsgType string `json:"msg_type"`
	Error   *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
	Proposal struct {
		ID           string  `json:"id"`
		AskPrice     float64 `json:"ask_price"`
		DisplayValue string  `json:"display_value"`
		Payout       float64 `json:"payout"`
		Spot         float64 `json:"spot"`
	} `json:"proposal"`
}

// BuyResponse represents the response from buy API
type BuyResponse struct {
	ReqID   int    `json:"req_id"`
	MsgType string `json:"msg_type"`
	Error   *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
	Buy struct {
		ContractID   int64   `json:"contract_id"`
		StartTime    int64   `json:"start_time"`
		PurchaseTime int64   `json:"purchase_time"`
		Payout       float64 `json:"payout"`
		BuyPrice     float64 `json:"buy_price"`
	} `json:"buy"`
}

// ContractStatusResponse represents the response from proposal_open_contract API
type ContractStatusResponse struct {
	ReqID   int    `json:"req_id"`
	MsgType string `json:"msg_type"`
	Error   *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
	ProposalOpenContract struct {
		ContractID       int64   `json:"contract_id"`
		IsExpired        int     `json:"is_expired"`
		IsSellable       int     `json:"is_sellable"`
		IsValid          int     `json:"is_valid"`
		Profit           float64 `json:"profit"`
		ProfitPercentage float64 `json:"profit_percentage"`
		Status           string  `json:"status"`
		CurrentSpot      float64 `json:"current_spot"`
		BuyPrice         float64 `json:"buy_price"`
	} `json:"proposal_open_contract"`
}

// SellResponse represents the response from sell API
type SellResponse struct {
	ReqID   int    `json:"req_id"`
	MsgType string `json:"msg_type"`
	Error   *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
	Sell struct {
		SoldFor       float64 `json:"sold_for"`
		ContractID    int64   `json:"contract_id"`
		TransactionID int64   `json:"transaction_id"`
	} `json:"sell"`
}

// ActiveSymbolsResponse represents the response from active_symbols API
type ActiveSymbolsResponse struct {
	ReqID   int    `json:"req_id"`
	MsgType string `json:"msg_type"`
	Error   *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
	ActiveSymbols []struct {
		Symbol            string `json:"symbol"`
		DisplayName       string `json:"display_name"`
		Market            string `json:"market"`
		MarketDisplayName string `json:"market_display_name"`
	} `json:"active_symbols"`
}

// BalanceResponse represents the response from balance API
type BalanceResponse struct {
	ReqID   int    `json:"req_id"`
	MsgType string `json:"msg_type"`
	Error   *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
	Balance struct {
		Balance  float64 `json:"balance"`
		Currency string  `json:"currency"`
		ID       string  `json:"id"`
		Type     string  `json:"type"`
	} `json:"balance"`
}

// PortfolioResponse represents the response from portfolio API
type PortfolioResponse struct {
	ReqID   int    `json:"req_id"`
	MsgType string `json:"msg_type"`
	Error   *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
	Portfolio struct {
		Contracts []struct {
			AppID         int     `json:"app_id"`
			BuyPrice      float64 `json:"buy_price"`
			ContractID    int64   `json:"contract_id"`
			ContractType  string  `json:"contract_type"`
			Currency      string  `json:"currency"`
			DateStart     int64   `json:"date_start"`
			ExpiryTime    int64   `json:"expiry_time"`
			LonghandName  string  `json:"longhand_name"`
			Payout        float64 `json:"payout"`
			PurchaseTime  int64   `json:"purchase_time"`
			ShorthandName string  `json:"shorthand_name"`
			Symbol        string  `json:"underlying"`
			TransactionID int64   `json:"transaction_id"`
			Multiplier    int     `json:"multiplier,omitempty"`
			IsSellable    int     `json:"is_sellable,omitempty"`
		} `json:"contracts"`
	} `json:"portfolio"`
}

// DerivError represents a structured error with context
type DerivError struct {
	Type       string         `json:"type"`
	Code       string         `json:"code,omitempty"`
	Message    string         `json:"message"`
	Context    map[string]any `json:"context,omitempty"`
	Underlying error          `json:"-"`
	Timestamp  time.Time      `json:"timestamp"`
	Retryable  bool           `json:"retryable"`
}

func (e *DerivError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("[%s:%s] %s", e.Type, e.Code, e.Message)
	}
	return fmt.Sprintf("[%s] %s", e.Type, e.Message)
}

func (e *DerivError) Unwrap() error {
	return e.Underlying
}

// NewDerivError creates a new structured error
func NewDerivError(errType, message string) *DerivError {
	return &DerivError{
		Type:      errType,
		Message:   message,
		Timestamp: time.Now(),
		Context:   make(map[string]any),
	}
}

// WithCode adds an error code
func (e *DerivError) WithCode(code string) *DerivError {
	e.Code = code
	return e
}

// WithContext adds context information
func (e *DerivError) WithContext(key string, value any) *DerivError {
	if e.Context == nil {
		e.Context = make(map[string]any)
	}
	e.Context[key] = value
	return e
}

// WithUnderlying adds the underlying error
func (e *DerivError) WithUnderlying(err error) *DerivError {
	e.Underlying = err
	return e
}

// SetRetryable marks the error as retryable or not
func (e *DerivError) SetRetryable(retryable bool) *DerivError {
	e.Retryable = retryable
	return e
}

// Error type constants
const (
	ErrorTypeConnection     = "connection"
	ErrorTypeAuthorization  = "authorization"
	ErrorTypeRequest        = "request"
	ErrorTypeResponse       = "response"
	ErrorTypeAPI            = "api"
	ErrorTypeTimeout        = "timeout"
	ErrorTypeNetwork        = "network"
	ErrorTypeCircuitBreaker = "circuit_breaker"
)

// ConnectionMetrics tracks connection health and performance
type ConnectionMetrics struct {
	TotalConnections    int64
	SuccessfulConnects  int64
	FailedConnects      int64
	Reconnections       int64
	TotalRequests       int64
	SuccessfulRequests  int64
	FailedRequests      int64
	AverageResponseTime time.Duration
	LastError           string
	LastErrorTime       time.Time
	ConnectionUptime    time.Duration
	ConnectionDowntime  time.Duration
}

// GetMetrics returns connection performance metrics
func (m *ConnectionMetrics) GetMetrics() map[string]any {
	return map[string]any{
		"total_connections":     atomic.LoadInt64(&m.TotalConnections),
		"successful_connects":   atomic.LoadInt64(&m.SuccessfulConnects),
		"failed_connects":       atomic.LoadInt64(&m.FailedConnects),
		"reconnections":         atomic.LoadInt64(&m.Reconnections),
		"total_requests":        atomic.LoadInt64(&m.TotalRequests),
		"successful_requests":   atomic.LoadInt64(&m.SuccessfulRequests),
		"failed_requests":       atomic.LoadInt64(&m.FailedRequests),
		"average_response_time": m.AverageResponseTime,
		"last_error":            m.LastError,
		"last_error_time":       m.LastErrorTime,
		"connection_uptime":     m.ConnectionUptime,
		"connection_downtime":   m.ConnectionDowntime,
	}
}

// CircuitBreaker implements circuit breaker pattern for connection failures
type CircuitBreaker struct {
	maxFailures  int64
	resetTimeout time.Duration
	failureCount int64
	lastFailure  time.Time
	state        int32 // 0=closed, 1=open, 2=half-open
	mutex        sync.RWMutex
}

func NewCircuitBreaker(maxFailures int64, resetTimeout time.Duration) *CircuitBreaker {
	return &CircuitBreaker{
		maxFailures:  maxFailures,
		resetTimeout: resetTimeout,
	}
}

func (cb *CircuitBreaker) Call(fn func() error) error {
	if !cb.allowRequest() {
		return NewDerivError(ErrorTypeCircuitBreaker, "circuit breaker is open").
			WithContext("failure_count", atomic.LoadInt64(&cb.failureCount)).
			WithContext("last_failure", cb.lastFailure).
			SetRetryable(false)
	}

	err := fn()
	if err != nil {
		cb.onFailure()
		return err
	}

	cb.onSuccess()
	return nil
}

func (cb *CircuitBreaker) allowRequest() bool {
	cb.mutex.RLock()
	defer cb.mutex.RUnlock()

	state := atomic.LoadInt32(&cb.state)

	switch state {
	case 0: // closed
		return true
	case 1: // open
		return time.Since(cb.lastFailure) >= cb.resetTimeout
	case 2: // half-open
		return true
	default:
		return false
	}
}

func (cb *CircuitBreaker) onSuccess() {
	cb.mutex.Lock()
	defer cb.mutex.Unlock()

	atomic.StoreInt64(&cb.failureCount, 0)
	atomic.StoreInt32(&cb.state, 0) // closed
}

func (cb *CircuitBreaker) onFailure() {
	cb.mutex.Lock()
	defer cb.mutex.Unlock()

	failures := atomic.AddInt64(&cb.failureCount, 1)
	cb.lastFailure = time.Now()

	if failures >= cb.maxFailures {
		atomic.StoreInt32(&cb.state, 1) // open
	}
}

// ContractsForResponse represents the response from contracts_for API
type ContractsForResponse struct {
	ReqID   int    `json:"req_id"`
	MsgType string `json:"msg_type"`
	Error   *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
	ContractsFor struct {
		Available []struct {
			ContractType            string  `json:"contract_type"`
			ContractCategoryDisplay string  `json:"contract_category_display"`
			ContractDisplay         string  `json:"contract_display"`
			MaxStake                float64 `json:"max_stake"`
			MinStake                float64 `json:"min_stake"`
		} `json:"available"`
	} `json:"contracts_for"`
}

// DerivClient wraps a WebSocket connection to Deriv's market data API.
type DerivClient struct {
	url           string
	token         string
	conn          *websocket.Conn
	reqID         int
	mutex         sync.RWMutex
	isConnected   bool
	isAuthorized  bool
	lastReconnect time.Time
	retryCount    int
	maxRetries    int
	baseDelay     time.Duration
	maxDelay      time.Duration

	// Health monitoring
	healthCheckInterval time.Duration
	lastActivity        time.Time
	connectionAge       time.Time
	maxConnectionAge    time.Duration

	// Context for graceful shutdown
	ctx    context.Context
	cancel context.CancelFunc

	// Enhanced connectivity features
	metrics        *ConnectionMetrics
	circuitBreaker *CircuitBreaker

	// Serialises candle requests on the shared connection
	fetchMu sync.Mutex

	// Response time tracking
	responseTimes []time.Duration
	responseIndex int
}

// PublicWSURL is Deriv's current public market-data gateway (no app_id or
// token needed). The legacy wss://ws.derivws.com/websockets/v3 endpoint no
// longer accepts connections.
const PublicWSURL = "wss://api.derivws.com/trading/v1/options/ws/public"

// SetURL changes the WebSocket address used by the next Connect.
func (c *DerivClient) SetURL(url string) {
	if url != "" {
		c.url = url
	}
}

// NewClient constructs a new DerivClient.
//   - token is your Deriv session token.
//   - appID is your registered app_id.
func NewClient(token string, appID int) *DerivClient {
	url := fmt.Sprintf("wss://ws.derivws.com/websockets/v3?app_id=%d", appID)
	ctx, cancel := context.WithCancel(context.Background())

	client := &DerivClient{
		url:                 url,
		token:               token,
		maxRetries:          5,
		baseDelay:           time.Second * 2,
		maxDelay:            time.Minute * 2,
		healthCheckInterval: time.Minute * 5,
		maxConnectionAge:    time.Hour * 2, // Refresh connection every 2 hours
		ctx:                 ctx,
		cancel:              cancel,
		metrics:             &ConnectionMetrics{},
		circuitBreaker:      NewCircuitBreaker(3, time.Minute*5), // 3 failures, 5min reset
		responseTimes:       make([]time.Duration, 10),           // Track last 10 response times
	}

	// Start health monitoring
	go client.healthMonitor()
	go client.metricsCollector()

	return client
}

// healthMonitor periodically checks connection health
func (c *DerivClient) healthMonitor() {
	ticker := time.NewTicker(c.healthCheckInterval)
	defer ticker.Stop()

	for {
		select {
		case <-c.ctx.Done():
			return
		case <-ticker.C:
			c.performHealthCheck()
		}
	}
}

// performHealthCheck checks if connection needs refreshing
func (c *DerivClient) performHealthCheck() {
	c.mutex.RLock()
	needsRefresh := c.isConnected && c.isAuthorized &&
		(time.Since(c.connectionAge) > c.maxConnectionAge ||
			time.Since(c.lastActivity) > time.Minute*10)
	c.mutex.RUnlock()

	if needsRefresh {
		log.Printf("Connection health check: refreshing stale connection")
		c.refreshConnection()
	}
}

// refreshConnection gracefully refreshes the connection
func (c *DerivClient) refreshConnection() {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	if c.conn != nil {
		c.conn.Close()
		c.conn = nil
		c.isConnected = false
		c.isAuthorized = false
	}

	log.Printf("Refreshing connection due to age or inactivity")
}

// metricsCollector periodically updates connection metrics
func (c *DerivClient) metricsCollector() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()

	connectionStart := time.Now()
	var lastDowntime time.Time

	for {
		select {
		case <-c.ctx.Done():
			return
		case <-ticker.C:
			c.mutex.RLock()
			isConnected := c.isConnected && c.isAuthorized
			c.mutex.RUnlock()

			if isConnected {
				if !lastDowntime.IsZero() {
					// Connection restored
					downtime := time.Since(lastDowntime)
					c.metrics.ConnectionDowntime += downtime
					lastDowntime = time.Time{}
				}
				c.metrics.ConnectionUptime = time.Since(connectionStart)
			} else {
				if lastDowntime.IsZero() {
					lastDowntime = time.Now()
				}
			}

			// Calculate average response time
			if len(c.responseTimes) > 0 {
				var total time.Duration
				count := 0
				for _, rt := range c.responseTimes {
					if rt > 0 {
						total += rt
						count++
					}
				}
				if count > 0 {
					c.metrics.AverageResponseTime = total / time.Duration(count)
				}
			}
		}
	}
}

// recordResponseTime records response time for metrics
func (c *DerivClient) recordResponseTime(duration time.Duration) {
	c.responseTimes[c.responseIndex] = duration
	c.responseIndex = (c.responseIndex + 1) % len(c.responseTimes)
}

// recordError records error details for diagnostics
func (c *DerivClient) recordError(err error) {
	if err != nil {
		c.metrics.LastError = err.Error()
		c.metrics.LastErrorTime = time.Now()
		atomic.AddInt64(&c.metrics.FailedRequests, 1)
	}
}

// GetConnectionMetrics returns current connection performance metrics
func (c *DerivClient) GetConnectionMetrics() map[string]any {
	return c.metrics.GetMetrics()
}

// updateActivity updates the last activity timestamp
func (c *DerivClient) updateActivity() {
	c.mutex.Lock()
	c.lastActivity = time.Now()
	c.mutex.Unlock()
}

// Connect opens the WebSocket and authorizes the session with retry logic.
func (c *DerivClient) Connect() error {
	atomic.AddInt64(&c.metrics.TotalConnections, 1)

	return c.circuitBreaker.Call(func() error {
		return c.connectWithRetry()
	})
}

// connectWithRetry attempts to connect with exponential backoff.
func (c *DerivClient) connectWithRetry() error {
	var lastErr error

	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if attempt > 0 {
			delay := c.calculateDelay(attempt)
			log.Printf("Reconnecting to Deriv API (attempt %d/%d) in %v...", attempt, c.maxRetries, delay)
			time.Sleep(delay)
		}

		err := c.doConnect()
		if err == nil {
			c.mutex.Lock()
			c.retryCount = 0
			c.lastReconnect = time.Now()
			c.mutex.Unlock()
			atomic.AddInt64(&c.metrics.SuccessfulConnects, 1)
			if attempt > 0 {
				atomic.AddInt64(&c.metrics.Reconnections, 1)
			}
			log.Printf("Successfully connected to Deriv API")
			return nil
		}

		lastErr = err
		atomic.AddInt64(&c.metrics.FailedConnects, 1)
		c.recordError(err)
		log.Printf("Connection attempt %d failed: %v", attempt+1, err)
	}

	return NewDerivError(ErrorTypeConnection, "failed to connect after maximum retry attempts").
		WithContext("max_retries", c.maxRetries+1).
		WithContext("attempts", c.maxRetries+1).
		WithUnderlying(lastErr).
		SetRetryable(false)
}

// doConnect performs the actual connection and authorization.
func (c *DerivClient) doConnect() error {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	// Close existing connection if any
	if c.conn != nil {
		c.conn.Close()
		c.conn = nil
		c.isConnected = false
		c.isAuthorized = false
	}

	// Set connection timeout
	dialer := websocket.DefaultDialer
	dialer.HandshakeTimeout = 30 * time.Second

	conn, resp, err := dialer.Dial(c.url, http.Header{})
	if err != nil {
		// Say why: DNS, TLS, timeout, or an HTTP refusal (e.g. a bad app_id).
		reason := err.Error()
		if resp != nil {
			reason = fmt.Sprintf("%s (HTTP %d %s)", reason, resp.StatusCode, http.StatusText(resp.StatusCode))
		}
		return NewDerivError(ErrorTypeNetwork, "WebSocket dial failed: "+reason).
			WithContext("url", c.url).
			WithContext("timeout", dialer.HandshakeTimeout).
			WithUnderlying(err).
			SetRetryable(true)
	}

	c.conn = conn
	c.isConnected = true
	c.connectionAge = time.Now()
	c.lastActivity = time.Now()

	// Set read/write timeouts
	c.conn.SetReadDeadline(time.Now().Add(30 * time.Second))
	c.conn.SetWriteDeadline(time.Now().Add(30 * time.Second))

	return c.authorize()
}

// calculateDelay calculates exponential backoff delay.
func (c *DerivClient) calculateDelay(attempt int) time.Duration {
	delay := c.baseDelay * time.Duration(1<<uint(attempt-1))
	return min(delay, c.maxDelay)
}

// authorize sends the authorize request with your session token.
func (c *DerivClient) authorize() error {
	// Public endpoints such as ticks_history work without a token, so an
	// unauthenticated connection is allowed for data-only use (e.g. -sim).
	if c.token == "" {
		// Nothing to log in to; mark the connection ready so health checks
		// don't force a reconnect before every request. (doConnect already
		// holds c.mutex here.)
		c.isAuthorized = true
		return nil
	}
	c.reqID++
	req := map[string]any{
		"authorize": c.token,
		"req_id":    c.reqID,
	}

	// Set write timeout
	c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if err := c.conn.WriteJSON(req); err != nil {
		return NewDerivError(ErrorTypeAuthorization, "failed to send authorization request").
			WithContext("req_id", c.reqID).
			WithUnderlying(err).
			SetRetryable(true)
	}

	// Wait for authorization response
	timeout := time.After(10 * time.Second)
	for {
		select {
		case <-timeout:
			return NewDerivError(ErrorTypeTimeout, "authorization request timeout").
				WithContext("timeout", "10s").
				WithContext("req_id", c.reqID).
				SetRetryable(true)
		default:
			c.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
			_, msg, err := c.conn.ReadMessage()
			if err != nil {
				return NewDerivError(ErrorTypeAuthorization, "failed to read authorization response").
					WithContext("req_id", c.reqID).
					WithUnderlying(err).
					SetRetryable(true)
			}

			var resp map[string]any
			if err := json.Unmarshal(msg, &resp); err != nil {
				return NewDerivError(ErrorTypeResponse, "failed to parse authorization response").
					WithContext("req_id", c.reqID).
					WithUnderlying(err).
					SetRetryable(true)
			}

			if respType, _ := resp["msg_type"].(string); respType == "authorize" {
				if errorObj, hasErr := resp["error"]; hasErr {
					return NewDerivError(ErrorTypeAuthorization, "authorization rejected by server").
						WithContext("req_id", c.reqID).
						WithContext("server_error", errorObj).
						SetRetryable(false)
				}
				c.isAuthorized = true
				return nil
			}
		}
	}
}

// ensureConnection ensures we have a valid connection, reconnecting if needed.
func (c *DerivClient) ensureConnection() error {
	c.mutex.RLock()
	connected := c.isConnected && c.isAuthorized && c.conn != nil
	c.mutex.RUnlock()

	if connected {
		// Test connection with a ping
		c.mutex.Lock()
		c.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		err := c.conn.WriteMessage(websocket.PingMessage, []byte{})
		c.mutex.Unlock()

		if err == nil {
			return nil // Connection is healthy
		}

		log.Printf("Connection health check failed: %v", err)
	}

	log.Printf("Connection lost, attempting to reconnect...")
	return c.connectWithRetry()
}

// FetchCandles retrieves historical OHLC candles for symbol between start/end (epoch secs).
// granularity is in seconds (only applicable when style:"candles").
func (c *DerivClient) FetchCandles(symbol string, granularity int, start, end int64) ([]Candle, error) {
	// Ensure we have a valid connection
	if err := c.ensureConnection(); err != nil {
		return nil, fmt.Errorf("connection failed: %w", err)
	}

	return c.fetchCandlesWithRetry(symbol, granularity, start, end, 3)
}

// maxCandlesPerRequest keeps each ticks_history request under Deriv's
// 5,000-candle cap. A single wide request silently returns only the most
// recent 5,000 candles, which is why the old backtests covered 3–26 days
// instead of the configured two months.
const maxCandlesPerRequest = 4000

// FetchCandlesRange fetches every candle in [start, end] by splitting the range
// into requests that each stay under Deriv's per-request candle limit.
func (c *DerivClient) FetchCandlesRange(symbol string, granularity int, start, end int64) ([]Candle, error) {
	if granularity <= 0 {
		return nil, fmt.Errorf("granularity must be positive")
	}
	chunk := int64(maxCandlesPerRequest * granularity)
	seen := make(map[int64]bool)
	var all []Candle
	for from := start; from < end; from += chunk {
		to := from + chunk - 1
		if to > end {
			to = end
		}
		candles, err := c.FetchCandles(symbol, granularity, from, to)
		if err != nil {
			return nil, fmt.Errorf("fetch %s %d-%d: %w", symbol, from, to, err)
		}
		for _, cd := range candles {
			if !seen[cd.Epoch] {
				seen[cd.Epoch] = true
				all = append(all, cd)
			}
		}
		time.Sleep(250 * time.Millisecond) // stay well inside API rate limits
	}
	sort.Slice(all, func(i, j int) bool { return all[i].Epoch < all[j].Epoch })
	return all, nil
}

// fetchCandlesWithRetry attempts to fetch candles with retry logic.
func (c *DerivClient) fetchCandlesWithRetry(symbol string, granularity int, start, end int64, maxRetries int) ([]Candle, error) {
	var lastErr error

	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			delay := time.Duration(attempt) * time.Second
			log.Printf("Retrying candle fetch (attempt %d/%d) in %v...", attempt, maxRetries, delay)
			time.Sleep(delay)

			// Ensure connection is still valid before retry
			if err := c.ensureConnection(); err != nil {
				lastErr = err
				continue
			}
		}

		candles, err := c.doFetchCandles(symbol, granularity, start, end)
		if err == nil {
			return candles, nil
		}

		lastErr = err
		log.Printf("Fetch attempt %d failed: %v", attempt+1, err)

		// Check if it's a network error that we should retry
		if !c.isRetryableError(err) {
			break
		}
	}

	return nil, fmt.Errorf("failed to fetch candles after %d attempts: %w", maxRetries+1, lastErr)
}

// isRetryableError determines if an error is worth retrying.
func (c *DerivClient) isRetryableError(err error) bool {
	if err == nil {
		return false
	}

	// Check if it's a structured DerivError
	var derivErr *DerivError
	if errors.As(err, &derivErr) {
		return derivErr.Retryable
	}

	// Fallback to string-based error analysis for non-structured errors
	errStr := err.Error()
	retryableErrors := []string{
		"websocket: close 1006",
		"unexpected EOF",
		"connection reset",
		"connection aborted",
		"timeout",
		"dial error",
		"write error",
		"read error",
	}

	for _, retryable := range retryableErrors {
		if contains(errStr, retryable) {
			return true
		}
	}

	return false
}

// contains checks if a string contains a substring.
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || (len(s) > len(substr) &&
		(s[:len(substr)] == substr || s[len(s)-len(substr):] == substr ||
			findInString(s, substr))))
}

// findInString checks if substr exists in s.
func findInString(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

// doFetchCandles performs the actual candle fetching.
func (c *DerivClient) doFetchCandles(symbol string, granularity int, start, end int64) ([]Candle, error) {
	// One request at a time on the shared connection: concurrent callers
	// would otherwise read (and drop) each other's responses.
	c.fetchMu.Lock()
	defer c.fetchMu.Unlock()

	c.updateActivity() // Track activity
	requestStart := time.Now()
	atomic.AddInt64(&c.metrics.TotalRequests, 1)

	c.mutex.Lock()
	c.reqID++
	reqID := c.reqID
	c.mutex.Unlock()

	req := map[string]any{
		"ticks_history": symbol,
		"start":         start,
		"end":           end,
		"granularity":   granularity,
		"style":         "candles",
		"req_id":        reqID,
	}

	// Log the request with human-readable timestamps
	startTime := time.Unix(start, 0).UTC()
	endTime := time.Unix(end, 0).UTC()
	fmt.Printf("Fetching candles for %s from %s to %s (granularity: %d seconds)\n",
		symbol, startTime.Format(time.RFC3339), endTime.Format(time.RFC3339), granularity)
	fmt.Printf("Request details: %+v\n", req)

	c.mutex.Lock()
	c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	err := c.conn.WriteJSON(req)
	c.mutex.Unlock()

	if err != nil {
		c.mutex.Lock()
		c.isConnected = false
		c.mutex.Unlock()
		writeErr := NewDerivError(ErrorTypeRequest, "failed to send candle request").
			WithContext("symbol", symbol).
			WithContext("granularity", granularity).
			WithContext("start", start).
			WithContext("end", end).
			WithContext("req_id", reqID).
			WithUnderlying(err).
			SetRetryable(true)
		c.recordError(writeErr)
		return nil, writeErr
	}

	// Wait for response with timeout
	timeout := time.After(30 * time.Second)
	for {
		select {
		case <-timeout:
			timeoutErr := NewDerivError(ErrorTypeTimeout, "timeout waiting for candle response").
				WithContext("timeout", "30s").
				WithContext("symbol", symbol).
				WithContext("req_id", reqID).
				SetRetryable(true)
			c.recordError(timeoutErr)
			return nil, timeoutErr
		default:
			c.mutex.Lock()
			c.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
			_, msg, err := c.conn.ReadMessage()
			c.mutex.Unlock()

			if err != nil {
				c.mutex.Lock()
				c.isConnected = false
				c.mutex.Unlock()
				c.recordError(err)
				return nil, fmt.Errorf("history read error: %w", err)
			}

			c.updateActivity() // Track successful read activity

			var resp historyResponse
			if err := json.Unmarshal(msg, &resp); err != nil {
				unmarshalErr := fmt.Errorf("history unmarshal error: %w", err)
				c.recordError(unmarshalErr)
				return nil, unmarshalErr
			}

			if resp.ReqID == reqID {
				responseTime := time.Since(requestStart)
				c.recordResponseTime(responseTime)

				if resp.Error != nil {
					apiErr := fmt.Errorf("API error [%s]: %s", resp.Error.Code, resp.Error.Message)
					c.recordError(apiErr)
					return nil, apiErr
				}

				atomic.AddInt64(&c.metrics.SuccessfulRequests, 1)

				if len(resp.Candles) == 0 {
					fmt.Printf("No candles returned. Full response: %+v\n", resp)
				} else {
					fmt.Printf("Successfully fetched %d candles (response time: %v)\n", len(resp.Candles), responseTime)
					// Log first and last candle timestamps
					if len(resp.Candles) > 0 {
						firstCandle := resp.Candles[0]
						lastCandle := resp.Candles[len(resp.Candles)-1]
						fmt.Printf("First candle: %s, Last candle: %s\n",
							time.Unix(firstCandle.Epoch, 0).UTC().Format(time.RFC3339),
							time.Unix(lastCandle.Epoch, 0).UTC().Format(time.RFC3339))
					}
				}
				return resp.Candles, nil
			}
		}
	}
}

// GetProposal gets a price quote for a multiplier contract
func (c *DerivClient) GetProposal(contract MultiplierContract) (*ProposalResponse, error) {
	if err := c.ensureConnection(); err != nil {
		return nil, fmt.Errorf("connection failed: %w", err)
	}

	c.mutex.Lock()
	c.reqID++
	reqID := c.reqID
	c.mutex.Unlock()

	req := map[string]any{
		"proposal":      1,
		"contract_type": contract.ContractType,
		"currency":      contract.Currency,
		"symbol":        contract.Symbol,
		"amount":        contract.Amount,
		"multiplier":    contract.Multiplier,
		"basis":         contract.Basis,
		"req_id":        reqID,
	}

	// Add optional limit orders
	if len(contract.LimitOrder) > 0 {
		req["limit_order"] = contract.LimitOrder
	}

	// Add optional cancellation
	if contract.Cancellation != "" {
		req["cancellation"] = contract.Cancellation
	}

	c.mutex.Lock()
	c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	err := c.conn.WriteJSON(req)
	c.mutex.Unlock()

	if err != nil {
		return nil, fmt.Errorf("proposal write error: %w", err)
	}

	return c.waitForProposalResponse(reqID)
}

// BuyContract purchases a contract using the proposal ID
func (c *DerivClient) BuyContract(proposalID string, price float64) (*BuyResponse, error) {
	if err := c.ensureConnection(); err != nil {
		return nil, fmt.Errorf("connection failed: %w", err)
	}

	c.mutex.Lock()
	c.reqID++
	reqID := c.reqID
	c.mutex.Unlock()

	req := map[string]any{
		"buy":    proposalID,
		"price":  price,
		"req_id": reqID,
	}

	c.mutex.Lock()
	c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	err := c.conn.WriteJSON(req)
	c.mutex.Unlock()

	if err != nil {
		return nil, fmt.Errorf("buy write error: %w", err)
	}

	return c.waitForBuyResponse(reqID)
}

// GetContractStatus gets the current status of a contract
func (c *DerivClient) GetContractStatus(contractID int64) (*ContractStatusResponse, error) {
	if err := c.ensureConnection(); err != nil {
		return nil, fmt.Errorf("connection failed: %w", err)
	}

	c.mutex.Lock()
	c.reqID++
	reqID := c.reqID
	c.mutex.Unlock()

	req := map[string]any{
		"proposal_open_contract": 1,
		"contract_id":            contractID,
		"req_id":                 reqID,
	}

	c.mutex.Lock()
	c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	err := c.conn.WriteJSON(req)
	c.mutex.Unlock()

	if err != nil {
		return nil, fmt.Errorf("contract_status write error: %w", err)
	}

	return c.waitForContractStatusResponse(reqID)
}

// GetAccountBalance gets the current account balance
func (c *DerivClient) GetAccountBalance() (*BalanceResponse, error) {
	if err := c.ensureConnection(); err != nil {
		return nil, fmt.Errorf("connection failed: %w", err)
	}

	c.mutex.Lock()
	c.reqID++
	reqID := c.reqID
	c.mutex.Unlock()

	req := map[string]any{
		"balance": 1,
		"req_id":  reqID,
	}

	c.mutex.Lock()
	c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	err := c.conn.WriteJSON(req)
	c.mutex.Unlock()

	if err != nil {
		return nil, fmt.Errorf("balance write error: %w", err)
	}

	return c.waitForBalanceResponse(reqID)
}

// GetPortfolio gets all active contracts from the account portfolio
func (c *DerivClient) GetPortfolio() (*PortfolioResponse, error) {
	if err := c.ensureConnection(); err != nil {
		return nil, fmt.Errorf("connection failed: %w", err)
	}

	c.mutex.Lock()
	c.reqID++
	reqID := c.reqID
	c.mutex.Unlock()

	req := map[string]any{
		"portfolio": 1,
		"req_id":    reqID,
	}

	c.mutex.Lock()
	c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	err := c.conn.WriteJSON(req)
	c.mutex.Unlock()

	if err != nil {
		return nil, fmt.Errorf("portfolio write error: %w", err)
	}

	return c.waitForPortfolioResponse(reqID)
}

// GetBalance for BalanceProvider interface - returns just the balance amount
func (c *DerivClient) GetBalance() (float64, error) {
	resp, err := c.GetAccountBalance()
	if err != nil {
		return 0, err
	}
	return resp.Balance.Balance, nil
}

// SellContract sells an open contract early
func (c *DerivClient) SellContract(contractID int64, price float64) (*SellResponse, error) {
	if err := c.ensureConnection(); err != nil {
		return nil, fmt.Errorf("connection failed: %w", err)
	}

	c.mutex.Lock()
	c.reqID++
	reqID := c.reqID
	c.mutex.Unlock()

	req := map[string]any{
		"sell":   contractID,
		"price":  price,
		"req_id": reqID,
	}

	c.mutex.Lock()
	c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	err := c.conn.WriteJSON(req)
	c.mutex.Unlock()

	if err != nil {
		return nil, fmt.Errorf("sell write error: %w", err)
	}

	return c.waitForSellResponse(reqID)
}

// Helper methods to wait for specific responses
func (c *DerivClient) waitForProposalResponse(reqID int) (*ProposalResponse, error) {
	timeout := time.After(30 * time.Second)
	for {
		select {
		case <-timeout:
			return nil, fmt.Errorf("timeout waiting for proposal response")
		default:
			c.mutex.Lock()
			c.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
			_, msg, err := c.conn.ReadMessage()
			c.mutex.Unlock()

			if err != nil {
				return nil, fmt.Errorf("proposal read error: %w", err)
			}

			var resp ProposalResponse
			if err := json.Unmarshal(msg, &resp); err != nil {
				continue // Skip malformed messages
			}

			if resp.ReqID == reqID {
				if resp.Error != nil {
					return nil, fmt.Errorf("API error [%s]: %s", resp.Error.Code, resp.Error.Message)
				}
				return &resp, nil
			}
		}
	}
}

func (c *DerivClient) waitForBuyResponse(reqID int) (*BuyResponse, error) {
	timeout := time.After(30 * time.Second)
	for {
		select {
		case <-timeout:
			return nil, fmt.Errorf("timeout waiting for buy response")
		default:
			c.mutex.Lock()
			c.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
			_, msg, err := c.conn.ReadMessage()
			c.mutex.Unlock()

			if err != nil {
				return nil, fmt.Errorf("buy read error: %w", err)
			}

			var resp BuyResponse
			if err := json.Unmarshal(msg, &resp); err != nil {
				continue // Skip malformed messages
			}

			if resp.ReqID == reqID {
				if resp.Error != nil {
					return nil, fmt.Errorf("API error [%s]: %s", resp.Error.Code, resp.Error.Message)
				}
				return &resp, nil
			}
		}
	}
}

func (c *DerivClient) waitForContractStatusResponse(reqID int) (*ContractStatusResponse, error) {
	timeout := time.After(30 * time.Second)
	for {
		select {
		case <-timeout:
			return nil, fmt.Errorf("timeout waiting for contract status response")
		default:
			c.mutex.Lock()
			c.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
			_, msg, err := c.conn.ReadMessage()
			c.mutex.Unlock()

			if err != nil {
				return nil, fmt.Errorf("contract status read error: %w", err)
			}

			var resp ContractStatusResponse
			if err := json.Unmarshal(msg, &resp); err != nil {
				continue // Skip malformed messages
			}

			if resp.ReqID == reqID {
				if resp.Error != nil {
					return nil, fmt.Errorf("API error [%s]: %s", resp.Error.Code, resp.Error.Message)
				}
				return &resp, nil
			}
		}
	}
}

func (c *DerivClient) waitForSellResponse(reqID int) (*SellResponse, error) {
	timeout := time.After(30 * time.Second)
	for {
		select {
		case <-timeout:
			return nil, fmt.Errorf("timeout waiting for sell response")
		default:
			c.mutex.Lock()
			c.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
			_, msg, err := c.conn.ReadMessage()
			c.mutex.Unlock()

			if err != nil {
				return nil, fmt.Errorf("sell read error: %w", err)
			}

			var resp SellResponse
			if err := json.Unmarshal(msg, &resp); err != nil {
				continue // Skip malformed messages
			}

			if resp.ReqID == reqID {
				if resp.Error != nil {
					return nil, fmt.Errorf("API error [%s]: %s", resp.Error.Code, resp.Error.Message)
				}
				return &resp, nil
			}
		}
	}
}

func (c *DerivClient) waitForBalanceResponse(reqID int) (*BalanceResponse, error) {
	timeout := time.After(30 * time.Second)
	for {
		select {
		case <-timeout:
			return nil, fmt.Errorf("timeout waiting for balance response")
		default:
			c.mutex.Lock()
			c.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
			_, msg, err := c.conn.ReadMessage()
			c.mutex.Unlock()

			if err != nil {
				return nil, fmt.Errorf("balance read error: %w", err)
			}

			var resp BalanceResponse
			if err := json.Unmarshal(msg, &resp); err != nil {
				continue // Skip malformed messages
			}

			if resp.ReqID == reqID {
				if resp.Error != nil {
					return nil, fmt.Errorf("API error [%s]: %s", resp.Error.Code, resp.Error.Message)
				}
				return &resp, nil
			}
		}
	}
}

func (c *DerivClient) waitForPortfolioResponse(reqID int) (*PortfolioResponse, error) {
	timeout := time.After(30 * time.Second)
	for {
		select {
		case <-timeout:
			return nil, fmt.Errorf("timeout waiting for portfolio response")
		default:
			c.mutex.Lock()
			c.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
			_, msg, err := c.conn.ReadMessage()
			c.mutex.Unlock()

			if err != nil {
				return nil, fmt.Errorf("portfolio read error: %w", err)
			}

			var resp PortfolioResponse
			if err := json.Unmarshal(msg, &resp); err != nil {
				continue // Skip malformed messages
			}

			if resp.ReqID == reqID {
				if resp.Error != nil {
					return nil, fmt.Errorf("API error [%s]: %s", resp.Error.Code, resp.Error.Message)
				}
				return &resp, nil
			}
		}
	}
}

// Close cleanly shuts down the WebSocket connection.
func (c *DerivClient) Close() error {
	// Cancel health monitoring
	if c.cancel != nil {
		c.cancel()
	}

	c.mutex.Lock()
	defer c.mutex.Unlock()

	c.isConnected = false
	c.isAuthorized = false

	if c.conn != nil {
		err := c.conn.Close()
		c.conn = nil
		return err
	}
	return nil
}
