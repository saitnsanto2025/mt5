package live

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"okrin-mt5/internal/deriv"
	"okrin-mt5/internal/platform"
	"okrin-mt5/internal/risk"
	"okrin-mt5/internal/strategy"
	"okrin-mt5/internal/ta"
	"okrin-mt5/internal/telegram"
)

// TradingConfig holds configuration for live trading
type TradingConfig struct {
	Symbols             []string `json:"symbols"`               // ["cryBTCUSD", "cryETHUSD"]
	DefaultMultiplier   int      `json:"default_multiplier"`    // Default multiplier (1-2000)
	DefaultStakeAmount  float64  `json:"default_stake_amount"`  // Default stake per trade
	Currency            string   `json:"currency"`              // "USD"
	TakeProfitPercent   float64  `json:"take_profit_percent"`   // e.g., 50.0 for 50%
	StopLossPercent     float64  `json:"stop_loss_percent"`     // e.g., 80.0 for 80% loss
	CandleInterval      int      `json:"candle_interval"`       // Seconds between candle updates
	MaxConcurrentTrades int      `json:"max_concurrent_trades"` // Max open trades per symbol

	// Simplified TP/SL configuration
	BaseTakeProfitPercent float64 `json:"base_take_profit_percent"` // Base TP %
	BaseStopLossPercent   float64 `json:"base_stop_loss_percent"`   // Base SL %
	TPSLAdjustmentRange   float64 `json:"tp_sl_adjustment_range"`   // TP/SL adjustment range

	// Automatic trade closure settings
	AutoCloseEnabled      bool    `json:"auto_close_enabled"`       // Enable automatic trade closure
	MaxTradeHoldTime      int     `json:"max_trade_hold_time"`      // Max hold time in seconds
	CloseOnOppositeSignal bool    `json:"close_on_opposite_signal"` // Close on opposite signal
	CloseOnWeakSignal     bool    `json:"close_on_weak_signal"`     // Close when signal weakens
	WeakSignalThreshold   float64 `json:"weak_signal_threshold"`    // Threshold for weak signal (0.0-1.0)

}

// LiveTrader manages live trading operations
type LiveTrader struct {
	client      *deriv.DerivClient
	config      TradingConfig
	strategy    strategy.Strategy
	riskManager *risk.Manager
	telegramBot *telegram.Bot

	// Data management
	series      map[string]*ta.Series    // symbol -> series
	lastCandles map[string]*deriv.Candle // symbol -> last candle

	// Synchronization
	mutex  sync.RWMutex
	ctx    context.Context
	cancel context.CancelFunc

	// Callbacks for monitoring
	onError func(error)

	// Optional publisher for the Trade Desk web platform (nil = disabled).
	publisher *platform.Publisher
}

// SetPublisher connects the trader to the web platform.
func (lt *LiveTrader) SetPublisher(p *platform.Publisher) {
	lt.publisher = p
}

// NewLiveTrader creates a new live trader instance
func NewLiveTrader(client *deriv.DerivClient, config TradingConfig, strategy strategy.Strategy, riskManager *risk.Manager, telegramBot *telegram.Bot) *LiveTrader {
	ctx, cancel := context.WithCancel(context.Background())

	log.Printf("🚀 Creating new live trader with config: Symbols=%v, Multiplier=%dx, Stake=$%.2f, Interval=%ds",
		config.Symbols, config.DefaultMultiplier, config.DefaultStakeAmount, config.CandleInterval)

	return &LiveTrader{
		client:      client,
		config:      config,
		strategy:    strategy,
		riskManager: riskManager,
		telegramBot: telegramBot,
		series:      make(map[string]*ta.Series),
		lastCandles: make(map[string]*deriv.Candle),
		ctx:         ctx,
		cancel:      cancel,
	}
}

// SetCallbacks sets monitoring callbacks
func (lt *LiveTrader) SetCallbacks(onError func(error)) {
	lt.onError = onError
	log.Printf("📋 Trade monitoring callbacks configured")
}

// Start begins live trading operations
func (lt *LiveTrader) Start() error {
	log.Printf("🎯 Starting live trader for symbols: %v", lt.config.Symbols)

	// Initialize data series for each symbol
	for _, symbol := range lt.config.Symbols {
		log.Printf("📊 Initializing data series for %s...", symbol)
		candlePeriod := time.Duration(lt.config.CandleInterval) * time.Second
		lt.series[symbol] = ta.NewSeries(candlePeriod)

		// Initialize with recent historical data
		if err := lt.initializeHistoricalData(symbol); err != nil {
			return fmt.Errorf("failed to initialize historical data for %s: %w", symbol, err)
		}
	}

	// Start main trading loop
	go lt.tradingLoop()

	log.Printf("✅ Live trader started successfully - Now monitoring %d symbols", len(lt.config.Symbols))
	return nil
}

// Stop stops the live trader
func (lt *LiveTrader) Stop() {
	log.Printf("🛑 Stopping live trader...")
	lt.cancel()
	log.Printf("✅ Live trader stopped")
}

// initializeHistoricalData fetches recent candles to populate the series
func (lt *LiveTrader) initializeHistoricalData(symbol string) error {
	log.Printf("📈 Fetching historical data for %s...", symbol)

	// Get last 500 candles for technical analysis
	endTime := time.Now().Unix()
	startTime := endTime - int64(500*lt.config.CandleInterval)

	candles, err := lt.client.FetchCandles(symbol, lt.config.CandleInterval, startTime, endTime)
	if err != nil {
		return fmt.Errorf("failed to fetch historical candles: %w", err)
	}

	if len(candles) == 0 {
		return fmt.Errorf("no historical candles received for %s", symbol)
	}

	// Add candles to series
	series := lt.series[symbol]
	for _, candle := range candles {
		ts := time.Unix(candle.Epoch, 0).UTC()
		series.AddCandle(ts, candle.Open, candle.High, candle.Low, candle.Close, candle.Volume)
	}

	// Store the last candle
	lt.lastCandles[symbol] = &candles[len(candles)-1]

	if lt.publisher != nil {
		pc := make([]platform.Candle, 0, len(candles))
		for _, c := range candles {
			// Skip the candle that is still forming.
			if time.Unix(c.Epoch, 0).Add(time.Duration(lt.config.CandleInterval) * time.Second).After(time.Now()) {
				continue
			}
			pc = append(pc, platform.Candle{T: c.Epoch, O: c.Open, H: c.High, L: c.Low, C: c.Close, V: c.Volume})
		}
		lt.publisher.OnHistory(symbol, pc)
	}

	// Update strategy series reference if it supports SeriesUpdater interface
	if updater, ok := lt.strategy.(strategy.SeriesUpdater); ok {
		updater.UpdateSeries(series.S)
	}

	log.Printf("✅ Initialized %s with %d historical candles (%.5f -> %.5f)",
		symbol, len(candles), candles[0].Close, candles[len(candles)-1].Close)

	return nil
}

// tradingLoop main trading logic loop
func (lt *LiveTrader) tradingLoop() {
	log.Printf("🔄 Starting trading loop with %d second intervals", lt.config.CandleInterval)
	ticker := time.NewTicker(time.Duration(lt.config.CandleInterval) * time.Second)
	defer ticker.Stop()

	// Add a heartbeat ticker to show the system is alive
	heartbeatTicker := time.NewTicker(60 * time.Second) // Every minute
	defer heartbeatTicker.Stop()

	for {
		select {
		case <-lt.ctx.Done():
			log.Printf("🔴 Trading loop stopped")
			return
		case <-ticker.C:
			log.Printf("⏰ Processing new candles at %s", time.Now().Format("15:04:05"))
			lt.processNewCandles()
		case <-heartbeatTicker.C:
			log.Printf("💓 System heartbeat - Waiting for next candle cycle (next check: %s)",
				time.Now().Add(time.Duration(lt.config.CandleInterval)*time.Second).Format("15:04:05"))

			// Show current market prices
			for symbol := range lt.series {
				if candle := lt.lastCandles[symbol]; candle != nil {
					log.Printf("📈 %s: Current Price=%.5f (Last update: %s)",
						symbol, candle.Close, time.Unix(candle.Epoch, 0).Format("15:04:05"))
				}
			}
		}
	}
}

// candleUpdateResult holds the result of a candle update operation
type candleUpdateResult struct {
	symbol    string
	newCandle bool
	err       error
}

// processNewCandles fetches latest candles and processes trading signals
// Uses concurrent fetching to improve performance
func (lt *LiveTrader) processNewCandles() {
	log.Printf("🔍 Checking all symbols for new candle data...")

	// Create a channel to collect results
	resultChan := make(chan candleUpdateResult, len(lt.config.Symbols))

	// Launch concurrent fetch operations for all symbols
	for _, symbol := range lt.config.Symbols {
		go func(sym string) {
			log.Printf("📊 Checking %s for new candles...", sym)
			newCandle, err := lt.updateCandleData(sym)
			resultChan <- candleUpdateResult{
				symbol:    sym,
				newCandle: newCandle,
				err:       err,
			}
		}(symbol)
	}

	// Collect all results
	newCandleFound := false
	for i := 0; i < len(lt.config.Symbols); i++ {
		result := <-resultChan

		if result.err != nil {
			log.Printf("❌ Failed to update candle data for %s: %v", result.symbol, result.err)
			if lt.onError != nil {
				lt.onError(fmt.Errorf("failed to update candle data for %s: %w", result.symbol, result.err))
			}
			continue
		}

		// Only process signals if we actually got a new candle
		if result.newCandle {
			series := lt.series[result.symbol]
			if series != nil && len(series.S.Candles) > 0 {
				log.Printf("📈 %s: Total candles in series: %d", result.symbol, len(series.S.Candles))
			}
			newCandleFound = true

			// Process signals for the new candle
			if err := lt.processSignals(result.symbol); err != nil {
				log.Printf("❌ Failed to process signals for %s: %v", result.symbol, err)
				if lt.onError != nil {
					lt.onError(fmt.Errorf("failed to process signals for %s: %w", result.symbol, err))
				}
			}
		}
	}

	if !newCandleFound {
		log.Printf("⏸️  No new candles found across all symbols - waiting for next cycle")
	}
}

// updateCandleData fetches the latest candle data for a symbol
// Returns (newCandle bool, error) where newCandle indicates if a new candle was added
func (lt *LiveTrader) updateCandleData(symbol string) (bool, error) {
	// Get the latest candle
	endTime := time.Now().Unix()
	startTime := endTime - int64(lt.config.CandleInterval*2) // Get last 2 candles to ensure we have the latest

	candles, err := lt.client.FetchCandles(symbol, lt.config.CandleInterval, startTime, endTime)
	if err != nil {
		return false, err
	}

	if len(candles) == 0 {
		return false, fmt.Errorf("no candles received for %s", symbol)
	}

	// Find the latest complete candle
	var latestCandle *deriv.Candle
	for i := len(candles) - 1; i >= 0; i-- {
		// Only process complete candles (not the current forming candle)
		if time.Unix(candles[i].Epoch, 0).Add(time.Duration(lt.config.CandleInterval) * time.Second).Before(time.Now()) {
			latestCandle = &candles[i]
			break
		}
	}

	if latestCandle == nil {
		log.Printf("⏸️  No new complete candles for %s", symbol)
		return false, nil // No new complete candles
	}

	lt.mutex.Lock()
	defer lt.mutex.Unlock()

	// Check if this is a new candle
	lastCandle := lt.lastCandles[symbol]
	if lastCandle != nil && latestCandle.Epoch <= lastCandle.Epoch {
		log.Printf("⏸️  No new candle for %s (latest: %s)", symbol,
			time.Unix(latestCandle.Epoch, 0).Format("15:04:05"))
		return false, nil // Not a new candle
	}

	// Add new candle to series
	series := lt.series[symbol]
	ts := time.Unix(latestCandle.Epoch, 0).UTC()
	series.AddCandle(ts, latestCandle.Open, latestCandle.High, latestCandle.Low, latestCandle.Close, latestCandle.Volume)

	// Update last candle
	lt.lastCandles[symbol] = latestCandle

	if lt.publisher != nil {
		lt.publisher.OnCandle(symbol, platform.Candle{
			T: latestCandle.Epoch, O: latestCandle.Open, H: latestCandle.High,
			L: latestCandle.Low, C: latestCandle.Close, V: latestCandle.Volume,
		})
	}

	log.Printf("📊 NEW CANDLE %s: Time=%s, OHLC=[%.5f, %.5f, %.5f, %.5f], Vol=%.2f",
		symbol, ts.Format("15:04:05"), latestCandle.Open, latestCandle.High,
		latestCandle.Low, latestCandle.Close, latestCandle.Volume)

	return true, nil // New candle was added
}

// processSignals checks for trading signals and sends them to the telegram bot
func (lt *LiveTrader) processSignals(symbol string) error {
	lt.mutex.RLock()
	series := lt.series[symbol]
	lt.mutex.RUnlock()

	if series == nil || series.S.Candles == nil || len(series.S.Candles) < 50 {
		log.Printf("⏸️  Not enough data for %s analysis (have %d candles, need 50)",
			symbol, len(series.S.Candles))
		return nil // Not enough data for analysis
	}

	// Get the latest signal
	signalIndex := len(series.S.Candles) - 1

	var signal int
	// Use SignalWithSeries if strategy supports it, otherwise use regular Signal
	if multiSymbolStrategy, ok := lt.strategy.(strategy.MultiSymbolStrategy); ok {
		signal = multiSymbolStrategy.SignalWithSeries(series.S, signalIndex)
	} else {
		// For single-symbol strategies, update the series reference and use Signal
		if updater, ok := lt.strategy.(strategy.SeriesUpdater); ok {
			updater.UpdateSeries(series.S)
		}
		signal = lt.strategy.Signal(signalIndex)
	}

	if signal == 0 {
		log.Printf("⏸️  No trading signal for %s (HOLD)", symbol)
		return nil // No signal
	}

	// Get enhanced signal information
	signalStrength, confidence, riskLevel, signalCategory, entryPrice, strategyStopLoss, strategyTP1, strategyTP2, riskReward := lt.getSignalInformation(symbol, signalIndex)

	log.Printf("🎯 ENHANCED SIGNAL ANALYSIS %s: Index=%d, Price=%.5f, Signal=%d, Strength=%.3f, Confidence=%.3f, Risk=%s, R/R=%.2f",
		symbol, signalIndex, series.S.Candles[signalIndex].ClosePrice.Float(), signal, signalStrength, confidence, riskLevel, riskReward)

	// Determine contract type based on signal
	var contractType string
	switch signal {
	case 1:
		contractType = "MULTUP"
		log.Printf("🟢 BUY SIGNAL detected for %s at %.5f (Strength: %.3f, Confidence: %.3f, Risk: %s)",
			symbol, series.S.Candles[signalIndex].ClosePrice.Float(), signalStrength, confidence, riskLevel)
	case -1:
		contractType = "MULTDOWN"
		log.Printf("🔴 SELL SIGNAL detected for %s at %.5f (Strength: %.3f, Confidence: %.3f, Risk: %s)",
			symbol, series.S.Candles[signalIndex].ClosePrice.Float(), signalStrength, confidence, riskLevel)
	default:
		return nil // Invalid signal
	}

	if lt.publisher != nil {
		lt.publishSignal(symbol, signal, signalIndex, signalStrength, confidence, riskLevel, signalCategory,
			entryPrice, strategyStopLoss, strategyTP1, strategyTP2)
	}

	// Send the signal to the telegram bot
	return lt.sendTelegramSignal(symbol, contractType, signalStrength, confidence, riskLevel, signalCategory,
		entryPrice, strategyStopLoss, strategyTP1, strategyTP2, riskReward)
}

// publishSignal sends a signal, with indicator context, to the web platform.
func (lt *LiveTrader) publishSignal(symbol string, direction, index int, strength, confidence float64,
	riskLevel, category string, entry, stop, tp1, tp2 float64) {
	lt.mutex.RLock()
	series := lt.series[symbol]
	lt.mutex.RUnlock()
	candles := series.S.Candles
	start := len(candles) - 120
	if start < 0 {
		start = 0
	}
	var h, l, c []float64
	for _, cd := range candles[start : index+1] {
		h = append(h, cd.MaxPrice.Float())
		l = append(l, cd.MinPrice.Float())
		c = append(c, cd.ClosePrice.Float())
	}
	reasoning := ""
	if dp, ok := lt.strategy.(strategy.DetailedSignalWithSeriesProvider); ok {
		reasoning = dp.DetailedSignalWithSeries(series.S, index).Reasoning
	}
	if entry <= 0 {
		entry = candles[index].ClosePrice.Float()
	}
	published := lt.publisher.OnSignal(platform.SignalInput{
		Symbol:     symbol,
		Direction:  direction,
		CandleOpen: candles[index].Period.Start.Unix(),
		Entry:      entry,
		Stop:       stop,
		Target1:    tp1,
		Target2:    tp2,
		Confidence: confidence,
		Strength:   strength,
		RiskLevel:  riskLevel,
		Category:   category,
		Reasoning:  reasoning,
		RSI:        platform.RSI(c),
		ATRPct:     platform.ATRPct(h, l, c),
	})
	if published {
		log.Printf("🌐 Published %s signal for %s to the platform", map[int]string{1: "BUY", -1: "SELL"}[direction], symbol)
	}
}

// sendTelegramSignal formats and sends a trade signal to the Telegram bot
func (lt *LiveTrader) sendTelegramSignal(symbol, contractType string, signalStrength, confidence float64,
	riskLevel, signalCategory string, entryPrice, strategyStopLoss, strategyTP1, strategyTP2, riskReward float64) error {

	if !lt.telegramBot.IsEnabled() {
		return nil
	}

	var direction string
	if contractType == "MULTUP" {
		direction = "BUY"
	} else {
		direction = "SELL"
	}

	message := fmt.Sprintf(
		`*Trade Signal: %s %s*
		*Entry Price:* %.5f
		*Direction:* %s
		*Signal Type:* %s
		*Confidence:* %.2f
		*Signal Strength:* %.2f
		*Risk Level:* %s
		*Risk/Reward:* %.2f
		*Stop Loss:* %.3f
		*Take Profit 1:* %.3f
		*Take Profit 2:* %.3f
		`,
		symbol, direction,
		entryPrice,
		direction,
		signalCategory,
		confidence,
		signalStrength,
		riskLevel,
		riskReward,
		strategyStopLoss,
		strategyTP1,
		strategyTP2,
	)

	return lt.telegramBot.SendMessage(message)
}

// getSignalInformation extracts signal strength and related information from strategy
func (lt *LiveTrader) getSignalInformation(symbol string, signalIndex int) (float64, float64, string, string, float64, float64, float64, float64, float64) {
	series := lt.series[symbol]
	if series == nil {
		return 0.0, 0.0, "HIGH", "Neutral", 0.0, 0.0, 0.0, 0.0, 1.0
	}

	var (
		signalStrength float64 = 0.5
		confidence     float64 = 0.5
		riskLevel      string  = "MEDIUM"
		signalCategory string  = "Neutral"
		entryPrice     float64
		stopLoss       float64
		takeProfit1    float64
		takeProfit2    float64
		riskReward     float64 = 1.0
	)

	if detailedProvider, ok := lt.strategy.(strategy.DetailedSignalWithSeriesProvider); ok {
		detailed := detailedProvider.DetailedSignalWithSeries(series.S, signalIndex)
		signalStrength = detailed.SignalStrength
		confidence = detailed.Confidence
		if detailed.RiskLevel != "" {
			riskLevel = detailed.RiskLevel
		}
		if detailed.Category != "" {
			signalCategory = detailed.Category
		}
		entryPrice = detailed.EntryPrice
		stopLoss = detailed.StopLoss
		takeProfit1 = detailed.TakeProfit1
		takeProfit2 = detailed.TakeProfit2
		if detailed.RiskReward > 0 {
			riskReward = detailed.RiskReward
		}
	} else if detailedProvider, ok := lt.strategy.(strategy.DetailedSignalProvider); ok {
		detailed := detailedProvider.DetailedSignal(signalIndex)
		signalStrength = detailed.SignalStrength
		confidence = detailed.Confidence
		if detailed.RiskLevel != "" {
			riskLevel = detailed.RiskLevel
		}
		if detailed.Category != "" {
			signalCategory = detailed.Category
		}
		entryPrice = detailed.EntryPrice
		stopLoss = detailed.StopLoss
		takeProfit1 = detailed.TakeProfit1
		takeProfit2 = detailed.TakeProfit2
		if detailed.RiskReward > 0 {
			riskReward = detailed.RiskReward
		}
	} else {
		// Fallback to individual provider interfaces
		if strengthProvider, ok := lt.strategy.(strategy.SignalStrengthProvider); ok {
			signalStrength = strengthProvider.GetSignalStrength(signalIndex)
		}
		if confidenceProvider, ok := lt.strategy.(strategy.ConfidenceProvider); ok {
			confidence = confidenceProvider.GetConfidence(signalIndex)
		}
		if riskProvider, ok := lt.strategy.(strategy.RiskLevelProvider); ok {
			riskLevel = riskProvider.GetRiskLevel(signalIndex)
		}
		if targetsProvider, ok := lt.strategy.(strategy.EntryTargetsProvider); ok {
			entryPrice, stopLoss, takeProfit1, takeProfit2 = targetsProvider.GetEntryTargets(signalIndex)
		}
		if rrProvider, ok := lt.strategy.(strategy.RiskRewardProvider); ok {
			riskReward = rrProvider.GetRiskReward(signalIndex)
		}
	}

	// Fallback to current price if entry price not provided
	if entryPrice == 0.0 && lt.lastCandles[symbol] != nil {
		entryPrice = lt.lastCandles[symbol].Close
	}

	if riskReward == 0.0 {
		riskReward = 1.0
	}

	return signalStrength, confidence, riskLevel, signalCategory, entryPrice, stopLoss, takeProfit1, takeProfit2, riskReward
}
