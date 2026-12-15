package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"okrin-mt5/internal/backtest"
	"okrin-mt5/internal/deriv"
	"okrin-mt5/internal/live"
	"okrin-mt5/internal/platform"
	"okrin-mt5/internal/risk"
	"okrin-mt5/internal/strategy"
	"okrin-mt5/internal/ta"
	"okrin-mt5/internal/telegram"

	"github.com/spf13/viper"
)

// MarketConfig holds market-related configuration
// (add fields as needed)
type MarketConfig struct {
	Symbol      string `mapstructure:"symbol"`
	Granularity int    `mapstructure:"granularity"`
}

// StrategyConfig holds strategy-related configuration
type StrategyConfig struct {
	Type         string  `mapstructure:"type"`
	Lookback     int     `mapstructure:"lookback"`
	FibLevel     float64 `mapstructure:"fib_level"`
	ATRPeriod    int     `mapstructure:"atr_period"`
	ATRThreshold float64 `mapstructure:"atr_threshold"`

	MSBLookback  int     `mapstructure:"msb_lookback"`
	FVGLookback  int     `mapstructure:"fvg_lookback"`
	FVGThreshold float64 `mapstructure:"fvg_threshold"`

	ShortPeriod int `mapstructure:"short_period"`
	LongPeriod  int `mapstructure:"long_period"`

	// Advanced Scalping Strategy parameters
	RSIPeriod               int     `mapstructure:"rsi_period"`
	BBPeriod                int     `mapstructure:"bb_period"`
	BBStdDev                float64 `mapstructure:"bb_std_dev"`
	VolumeSMAPeriod         int     `mapstructure:"volume_sma_period"`
	SupportResistancePeriod int     `mapstructure:"support_resistance_period"`

	// Momentum Scalping Strategy parameters
	FastEMAPeriod    int `mapstructure:"fast_ema_period"`
	SlowEMAPeriod    int `mapstructure:"slow_ema_period"`
	MACDFastPeriod   int `mapstructure:"macd_fast_period"`
	MACDSlowPeriod   int `mapstructure:"macd_slow_period"`
	MACDSignalPeriod int `mapstructure:"macd_signal_period"`
	WilliamsPeriod   int `mapstructure:"williams_period"`
	MaxConsecutive   int `mapstructure:"max_consecutive"`
}

// TimeframeConfig holds configuration for a specific timeframe
type TimeframeConfig struct {
	Name        string           `mapstructure:"name"`
	Granularity int              `mapstructure:"granularity"`
	Strategies  []StrategyConfig `mapstructure:"strategies"`
}

// DerivConfig holds Deriv API configuration
type DerivConfig struct {
	Token string `mapstructure:"token"`
	AppID int    `mapstructure:"app_id"`
	WSURL string `mapstructure:"ws_url"`
}

// newDerivClient builds the client with the configured WebSocket address
// (DERIV_WS_URL overrides deriv.ws_url; default is Deriv's public gateway).
func newDerivClient(cfg AppConfig) *deriv.DerivClient {
	c := deriv.NewClient(cfg.Deriv.Token, cfg.Deriv.AppID)
	c.SetURL(firstNonEmpty(os.Getenv("DERIV_WS_URL"), firstNonEmpty(cfg.Deriv.WSURL, deriv.PublicWSURL)))
	return c
}

// BacktestConfig holds backtesting configuration
type BacktestConfig struct {
	Start   string   `mapstructure:"start"`
	End     string   `mapstructure:"end"`
	Symbols []string `mapstructure:"symbols"`
}

// LiveTradingConfig holds live trading configuration
type LiveTradingConfig struct {
	Enabled               bool     `mapstructure:"enabled"`
	Symbols               []string `mapstructure:"symbols"`
	DefaultMultiplier     int      `mapstructure:"default_multiplier"`
	DefaultStakeAmount    float64  `mapstructure:"default_stake_amount"`
	Currency              string   `mapstructure:"currency"`
	CandleInterval        int      `mapstructure:"candle_interval"`
	MaxConcurrentTrades   int      `mapstructure:"max_concurrent_trades"`
	StrategyName          string   `mapstructure:"strategy_name"`
	BaseTakeProfitPercent float64  `mapstructure:"base_take_profit_percent"`
	BaseStopLossPercent   float64  `mapstructure:"base_stop_loss_percent"`
	TPSLAdjustmentRange   float64  `mapstructure:"tp_sl_adjustment_range"`
	AutoCloseEnabled      bool     `mapstructure:"auto_close_enabled"`
	MaxTradeHoldTime      int      `mapstructure:"max_trade_hold_time"`
	CloseOnOppositeSignal bool     `mapstructure:"close_on_opposite_signal"`
	CloseOnWeakSignal     bool     `mapstructure:"close_on_weak_signal"`
	WeakSignalThreshold   float64  `mapstructure:"weak_signal_threshold"`
}

// BacktestRiskConfig holds risk management configuration for backtesting
type BacktestRiskConfig struct {
	// Core risk limits
	InitialEquity   float64 `mapstructure:"initial_equity"`
	MaxOpen         int     `mapstructure:"max_open"`
	MaxDDPct        float64 `mapstructure:"max_dd_pct"`
	MaxRiskPerTrade float64 `mapstructure:"max_risk_per_trade"`
	MaxConsecLoses  int     `mapstructure:"max_consec_losses"`

	// Backtesting-specific parameters
	CommissionRate  float64 `mapstructure:"commission_rate"`
	SlippagePct     float64 `mapstructure:"slippage_pct"`
	UseStaticSizing bool    `mapstructure:"use_static_sizing"`

	// Static position sizing for backtesting
	BaseStakeAmount float64 `mapstructure:"base_stake_amount"`
	BaseMultiplier  int     `mapstructure:"base_multiplier"`
	MinMultiplier   int     `mapstructure:"min_multiplier"`
	MaxMultiplier   int     `mapstructure:"max_multiplier"`
}

// LiveRiskConfig holds risk management configuration for live trading
type LiveRiskConfig struct {
	// Core risk limits
	UseDynamicBalance bool    `mapstructure:"use_dynamic_balance"`
	MaxOpen           int     `mapstructure:"max_open"`
	MaxDDPct          float64 `mapstructure:"max_dd_pct"`
	MaxRiskPerTrade   float64 `mapstructure:"max_risk_per_trade"`
	MaxConsecLoses    int     `mapstructure:"max_consec_losses"`

	// Live trading safeguards
	BalanceRefreshInterval int     `mapstructure:"balance_refresh_interval"`
	EmergencyStopEnabled   bool    `mapstructure:"emergency_stop_enabled"`
	MaxDailyLossPct        float64 `mapstructure:"max_daily_loss_pct"`

	// Dynamic position sizing (percentage-based only)
	BaseStakePercent float64 `mapstructure:"base_stake_percent"`
	MinStakeAmount   float64 `mapstructure:"min_stake_amount"`
	MaxStakeAmount   float64 `mapstructure:"max_stake_amount"`
	BaseMultiplier   int     `mapstructure:"base_multiplier"`
	MinMultiplier    int     `mapstructure:"min_multiplier"`
	MaxMultiplier    int     `mapstructure:"max_multiplier"`

	// Signal-based adjustments
	ConfidenceScaling float64 `mapstructure:"confidence_scaling"`
	RiskScaling       float64 `mapstructure:"risk_scaling"`

	// Risk level adjustments
	HighRiskReduction   float64 `mapstructure:"high_risk_reduction"`
	MediumRiskReduction float64 `mapstructure:"medium_risk_reduction"`
	LowRiskBoost        float64 `mapstructure:"low_risk_boost"`
}

// AppConfig is the root config struct
// Add more fields as needed
// PlatformConfig connects the bot to the Trade Desk web platform.
type PlatformConfig struct {
	Enabled         bool    `mapstructure:"enabled"`
	URL             string  `mapstructure:"url"`
	HoldMinutes     int     `mapstructure:"hold_minutes"`
	CostPct         float64 `mapstructure:"cost_pct"`
	RequiredSignals int     `mapstructure:"required_signals"`
	StateFile       string  `mapstructure:"state_file"`
}

type AppConfig struct {
	Platform         PlatformConfig     `mapstructure:"platform"`
	Timeframes       []TimeframeConfig  `mapstructure:"timeframes"`
	Market           MarketConfig       `mapstructure:"market"`
	Deriv            DerivConfig        `mapstructure:"deriv"`
	Backtest         BacktestConfig     `mapstructure:"backtest"`
	LiveTrading      LiveTradingConfig  `mapstructure:"live_trading"`
	BacktestRisk     BacktestRiskConfig `mapstructure:"backtest_risk"`
	LiveRisk         LiveRiskConfig     `mapstructure:"live_risk"`
	DefaultTimeframe string             `mapstructure:"default_timeframe"`
	Telegram         TelegramConfig     `mapstructure:"telegram"`
}

// TelegramConfig holds Telegram bot configuration
type TelegramConfig struct {
	Token  string `mapstructure:"token"`
	ChatID int64  `mapstructure:"chat_id"`
}

// BacktestResult represents the aggregated results by symbol, timeframe and strategy
type BacktestResult struct {
	Symbol      string                             `json:"symbol"`
	Timeframe   string                             `json:"timeframe"`
	Granularity int                                `json:"granularity"`
	Results     map[string]backtest.BacktestResult `json:"results"`
}

func main() {
	// Parse command-line flags
	backtestMode := flag.Bool("backtest", false, "Run in backtesting mode")
	liveMode := flag.Bool("live", false, "Run in live trading mode")
	timeframeFilter := flag.String("timeframe", "", "Timeframe filter for backtesting (1min, 5min, 15min)")
	outputFile := flag.String("output", "", "Output file for backtest results")

	simMode := flag.Bool("sim", false, "Replay Telegram signals as real trades (long+short, stop/target, costs)")
	var sf SimFlags
	flag.StringVar(&sf.DataDir, "data", "data", "sim: folder of <SYMBOL>_<granularity>.csv candle files")
	flag.BoolVar(&sf.Fetch, "fetch", false, "sim: download missing candle files from Deriv and cache them")
	flag.StringVar(&sf.Symbols, "symbols", "", "sim: comma-separated symbols (default: live_trading.symbols)")
	flag.StringVar(&sf.Start, "start", "", "sim: start time RFC3339 (default: backtest.start)")
	flag.StringVar(&sf.End, "end", "", "sim: end time RFC3339 (default: backtest.end)")
	flag.Float64Var(&sf.Cost, "cost", 0.001, "sim: round-trip cost as a fraction of notional (0.001 = 0.1%)")
	flag.StringVar(&sf.CostSweep, "cost-sweep", "", "sim: comma-separated costs to compare (default 0,0.0002,0.0005,0.001,0.002)")
	flag.Float64Var(&sf.Risk, "risk", 0.01, "sim: fraction of equity risked per trade")
	flag.BoolVar(&sf.UseTP2, "tp2", false, "sim: target Take Profit 2 instead of Take Profit 1")
	flag.BoolVar(&sf.Opposite, "close-opposite", false, "sim: close a trade on an opposite signal")
	flag.Parse()

	// Validate flags
	modes := 0
	for _, m := range []bool{*backtestMode, *liveMode, *simMode} {
		if m {
			modes++
		}
	}
	if modes > 1 {
		fmt.Fprintf(os.Stderr, "Error: choose only one of -backtest, -live or -sim\n")
		os.Exit(1)
	}

	// Default to live trading if no flags specified (Docker deployment)
	if modes == 0 {
		*liveMode = true
	}

	viper.SetConfigName("config")
	viper.SetConfigType("yaml")
	viper.AddConfigPath(".")
	viper.AddConfigPath("../..") // for running from subdirs

	if err := viper.ReadInConfig(); err != nil {
		fmt.Fprintf(os.Stderr, "Error reading config file: %v\n", err)
		os.Exit(1)
	}

	var cfg AppConfig
	if err := viper.Unmarshal(&cfg); err != nil {
		fmt.Fprintf(os.Stderr, "Error unmarshaling config: %v\n", err)
		os.Exit(1)
	}

	// Secrets come from the environment so they never live in config.yaml.
	if v := os.Getenv("DERIV_TOKEN"); v != "" {
		cfg.Deriv.Token = v
	}
	if v := os.Getenv("TELEGRAM_TOKEN"); v != "" {
		cfg.Telegram.Token = v
	}

	if *simMode {
		sf.Timeframe = *timeframeFilter
		sf.Output = *outputFile
		runSim(cfg, sf)
		return
	}

	// The bot only reads public prices and never places trades, so no token is
	// needed. The public gateway rejects login messages, so don't send one.
	wsURL := firstNonEmpty(os.Getenv("DERIV_WS_URL"), firstNonEmpty(cfg.Deriv.WSURL, deriv.PublicWSURL))
	if cfg.Deriv.Token != "" && strings.Contains(wsURL, "/ws/public") {
		fmt.Println("ℹ️  DERIV_TOKEN is ignored: prices come from Deriv's public gateway, which needs no login.")
		cfg.Deriv.Token = ""
	}

	fmt.Printf("Loaded config with %d timeframes\n", len(cfg.Timeframes))
	fmt.Printf("💰 Live Risk config: Dynamic Sizing Only, BaseStakePercent=%.3f%%, MinStake=$%.2f, MaxStake=$%.2f\n",
		cfg.LiveRisk.BaseStakePercent*100, cfg.LiveRisk.MinStakeAmount, cfg.LiveRisk.MaxStakeAmount)
	fmt.Printf("🧪 Backtest Risk config: UseStaticSizing=%t, InitialEquity=$%.2f, BaseStakeAmount=$%.2f\n",
		cfg.BacktestRisk.UseStaticSizing, cfg.BacktestRisk.InitialEquity, cfg.BacktestRisk.BaseStakeAmount)

	// 1. Connect to Deriv API
	client := newDerivClient(cfg)
	if err := client.Connect(); err != nil {
		fmt.Fprintf(os.Stderr, "Error connecting to Deriv: %v\n", err)
		os.Exit(1)
	}
	defer client.Close()

	// Initialize Telegram bot
	telegramBot, err := telegram.NewBot(cfg.Telegram.Token, cfg.Telegram.ChatID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error creating Telegram bot: %v\n", err)
		os.Exit(1)
	}

	// Determine execution mode
	if *backtestMode {
		// Run backtesting mode
		runBacktest(client, cfg, *timeframeFilter, *outputFile)
	} else {
		// Run live trading mode
		cfg.LiveTrading.Enabled = true
		fmt.Println("🚀 Starting live trading mode")
		runLiveTrading(client, cfg, telegramBot)
	}
}

// runBacktest executes the backtesting functionality
func runBacktest(client *deriv.DerivClient, cfg AppConfig, timeframeFilter, outputFile string) {
	fmt.Println("\n=== BACKTESTING MODE ===")

	// Parse backtest start/end times
	startTime, err := time.Parse(time.RFC3339, cfg.Backtest.Start)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Invalid backtest start time: %v\n", err)
		os.Exit(1)
	}
	endTime, err := time.Parse(time.RFC3339, cfg.Backtest.End)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Invalid backtest end time: %v\n", err)
		os.Exit(1)
	}

	// Create slice to store all results
	var allResults []BacktestResult

	// Filter timeframes based on command line arg if provided
	var timeframesToTest []TimeframeConfig
	if timeframeFilter != "" {
		for _, tf := range cfg.Timeframes {
			if tf.Name == timeframeFilter {
				timeframesToTest = append(timeframesToTest, tf)
				break
			}
		}
		if len(timeframesToTest) == 0 {
			fmt.Fprintf(os.Stderr, "Timeframe '%s' not found in config\n", timeframeFilter)
			os.Exit(1)
		}
	} else {
		timeframesToTest = cfg.Timeframes
	}

	// Iterate through each symbol
	for _, symbol := range cfg.Backtest.Symbols {
		fmt.Printf("\n=== Testing Symbol: %s ===\n", symbol)

		// Iterate through each timeframe
		for _, timeframe := range timeframesToTest {
			fmt.Printf("\n=== Testing Timeframe: %s (%d seconds) ===\n", timeframe.Name, timeframe.Granularity)

			// Fetch candles for this timeframe
			fmt.Printf("Fetching candles for %s from %s to %s (granularity: %d seconds)\n",
				symbol, startTime.Format(time.RFC3339), endTime.Format(time.RFC3339), timeframe.Granularity)

			candles, err := client.FetchCandles(symbol, timeframe.Granularity, startTime.Unix(), endTime.Unix())
			if err != nil {
				fmt.Fprintf(os.Stderr, "Error fetching candles: %v\n", err)
				continue // Skip this timeframe but continue with others
			}

			if len(candles) == 0 {
				fmt.Printf("No candles returned for timeframe %s\n", timeframe.Name)
				continue
			}

			fmt.Printf("Fetched %d candles\n", len(candles))
			fmt.Printf("First candle: %s, Last candle: %s\n",
				time.Unix(candles[0].Epoch, 0).UTC().Format(time.RFC3339),
				time.Unix(candles[len(candles)-1].Epoch, 0).UTC().Format(time.RFC3339))

			// Convert to techan.TimeSeries
			candlePeriod := time.Duration(timeframe.Granularity) * time.Second
			series := ta.NewSeries(candlePeriod)
			for _, c := range candles {
				ts := time.Unix(c.Epoch, 0).UTC()
				series.AddCandle(ts, c.Open, c.High, c.Low, c.Close, c.Volume)
			}

			// Instantiate risk manager with backtesting parameters
			baseRisk := risk.Manager{
				// Core risk limits
				MaxOpen:         cfg.BacktestRisk.MaxOpen,
				MaxDDPct:        cfg.BacktestRisk.MaxDDPct,
				MaxRiskPerTrade: cfg.BacktestRisk.MaxRiskPerTrade,
				InitialEquity:   cfg.BacktestRisk.InitialEquity,
				CurrentEquity:   cfg.BacktestRisk.InitialEquity,
				HighWaterMark:   cfg.BacktestRisk.InitialEquity,
				MaxConsecLoses:  cfg.BacktestRisk.MaxConsecLoses,

				// Simplified sizing parameters for backtesting
				BaseStakeAmount:   cfg.BacktestRisk.BaseStakeAmount,
				BaseStakePercent:  0.0,   // Not used in backtesting
				UsePercentStake:   false, // Use static sizing for backtesting
				MinStakeAmount:    cfg.BacktestRisk.BaseStakeAmount,
				MaxStakeAmount:    cfg.BacktestRisk.BaseStakeAmount,
				BaseMultiplier:    cfg.BacktestRisk.BaseMultiplier,
				MinMultiplier:     cfg.BacktestRisk.MinMultiplier,
				MaxMultiplier:     cfg.BacktestRisk.MaxMultiplier,
				ConfidenceScaling: 1.0, // No scaling in backtesting
				RiskScaling:       1.0, // No scaling in backtesting

				// No dynamic risk adjustments in backtesting
				HighRiskReduction:   1.0, // No reduction
				MediumRiskReduction: 1.0, // No reduction
				LowRiskBoost:        1.0, // No boost
			}

			// Store results for this symbol + timeframe combination
			timeframeResult := BacktestResult{
				Symbol:      symbol,
				Timeframe:   timeframe.Name,
				Granularity: timeframe.Granularity,
				Results:     make(map[string]backtest.BacktestResult),
			}

			// Filter out unprofitable strategies based on timeframe
			var filteredStrategies []StrategyConfig
			for _, sc := range timeframe.Strategies {
				// Remove rsi_divergence for all timeframes (no trades)
				if sc.Type == "rsi_divergence" {
					continue
				}

				// For 5min timeframe, remove macross and multi_signal (unprofitable)
				if timeframe.Name == "5min" && (sc.Type == "macross" || sc.Type == "multi_signal") {
					continue
				}

				filteredStrategies = append(filteredStrategies, sc)
			}

			// Test each profitable strategy in this timeframe
			for _, sc := range filteredStrategies {
				// Instantiate the appropriate strategy
				var strat strategy.Strategy
				name := sc.Type

				switch sc.Type {
				case "advanced_scalping":
					// Use configured parameters or defaults
					rsiPeriod := 14
					bbPeriod := 20
					bbStdDev := 2.0
					volumeSMAPeriod := 20
					supportResistancePeriod := 50

					if sc.RSIPeriod > 0 {
						rsiPeriod = sc.RSIPeriod
					}
					if sc.BBPeriod > 0 {
						bbPeriod = sc.BBPeriod
					}
					if sc.BBStdDev > 0 {
						bbStdDev = sc.BBStdDev
					}
					if sc.VolumeSMAPeriod > 0 {
						volumeSMAPeriod = sc.VolumeSMAPeriod
					}
					if sc.SupportResistancePeriod > 0 {
						supportResistancePeriod = sc.SupportResistancePeriod
					}

					strat, err = strategy.NewAdvancedScalpingStrategyWithConfig(
						series.S,
						rsiPeriod,
						bbPeriod,
						bbStdDev,
						volumeSMAPeriod,
						supportResistancePeriod,
					)
					if err != nil {
						fmt.Fprintf(os.Stderr, "Error initializing Advanced Scalping strategy for %s on %s: %v\n", name, timeframe.Name, err)
						continue
					}
					fmt.Printf("Advanced Scalping configured for %s: RSI=%d, BB=%d/%.1f, Vol=%d, SR=%d\n",
						timeframe.Name, rsiPeriod, bbPeriod, bbStdDev, volumeSMAPeriod, supportResistancePeriod)
				default:
					fmt.Fprintf(os.Stderr, "Unknown strategy type: %s\n", sc.Type)
					continue
				}

				// Duplicate risk manager for each strategy
				rm := baseRisk

				// Run backtest
				bt := backtest.Backtester{
					Strategy:    strat,
					Series:      series.S,
					RiskManager: &rm,
				}

				res := bt.Run()

				// Store results for this strategy
				timeframeResult.Results[name] = res

				// Print results
				fmt.Printf("\n=== Symbol: %s | Strategy: %s ===\n", symbol, name)
				fmt.Printf("Total Trades: %d\n", res.TotalTrades)
				fmt.Printf("Winning Trades: %d\n", res.WinningTrades)
				fmt.Printf("Losing Trades: %d\n", res.LosingTrades)
				fmt.Printf("Win Rate: %.2f%%\n", res.WinRate*100)
				fmt.Printf("Total Profit: %.2f\n", res.TotalProfit)
				fmt.Printf("Final Balance: %.2f\n", res.FinalBalance)
				fmt.Printf("Max Drawdown: %.2f\n", res.MaxDrawdown)
				fmt.Printf("Best Trade: %.2f\n", res.BestTrade)
				fmt.Printf("Worst Trade: %.2f\n", res.WorstTrade)

				// Create logs directory if it doesn't exist
				logDir := filepath.Join("logs", symbol, timeframe.Name)
				if err := os.MkdirAll(logDir, 0755); err != nil {
					fmt.Printf("Error creating log directory: %v\n", err)
					continue
				}

				// Export trade history to symbol + timeframe-specific JSON
				logPath := filepath.Join(logDir, fmt.Sprintf("%s_trades.json", name))
				if err := res.ExportTradeHistory(logPath); err != nil {
					fmt.Printf("Error exporting trade history: %v\n", err)
				}
			}

			// Add this symbol + timeframe's results to the full set
			allResults = append(allResults, timeframeResult)
		}
	}

	// Export all results to a combined JSON file
	if len(allResults) > 0 {
		jsonData, err := json.MarshalIndent(allResults, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error marshaling results to JSON: %v\n", err)
		} else {
			if err := os.WriteFile(outputFile, jsonData, 0644); err != nil {
				fmt.Fprintf(os.Stderr, "Error writing results to file: %v\n", err)
			} else {
				fmt.Printf("\nAll results written to %s\n", outputFile)
			}
		}
	}
}

// runLiveTrading executes the live trading functionality
func runLiveTrading(client *deriv.DerivClient, cfg AppConfig, telegramBot *telegram.Bot) {
	fmt.Println("\n=== LIVE TRADING MODE ===")

	// Find the strategy configuration for live trading
	var strategyConfig StrategyConfig
	var found bool

	// Look for the specified strategy in the default timeframe
	for _, timeframe := range cfg.Timeframes {
		if timeframe.Name == cfg.DefaultTimeframe {
			for _, strat := range timeframe.Strategies {
				if strat.Type == cfg.LiveTrading.StrategyName {
					strategyConfig = strat
					found = true
					break
				}
			}
			break
		}
	}

	if !found {
		fmt.Fprintf(os.Stderr, "Strategy '%s' not found in timeframe '%s'\n",
			cfg.LiveTrading.StrategyName, cfg.DefaultTimeframe)
		os.Exit(1)
	}

	// Initialize strategy based on configuration
	// Create a dummy series for strategy initialization (will be populated in live trader)
	candlePeriod := time.Duration(cfg.LiveTrading.CandleInterval) * time.Second
	tempSeries := ta.NewSeries(candlePeriod)

	var strat strategy.Strategy
	var err error

	switch strategyConfig.Type {
	case "advanced_scalping":
		// Use configured parameters or defaults
		rsiPeriod := 14
		bbPeriod := 20
		bbStdDev := 2.0
		volumeSMAPeriod := 20
		supportResistancePeriod := 50

		if strategyConfig.RSIPeriod > 0 {
			rsiPeriod = strategyConfig.RSIPeriod
		}
		if strategyConfig.BBPeriod > 0 {
			bbPeriod = strategyConfig.BBPeriod
		}
		if strategyConfig.BBStdDev > 0 {
			bbStdDev = strategyConfig.BBStdDev
		}
		if strategyConfig.VolumeSMAPeriod > 0 {
			volumeSMAPeriod = strategyConfig.VolumeSMAPeriod
		}
		if strategyConfig.SupportResistancePeriod > 0 {
			supportResistancePeriod = strategyConfig.SupportResistancePeriod
		}

		strat, err = strategy.NewAdvancedScalpingStrategyWithConfig(
			tempSeries.S,
			rsiPeriod,
			bbPeriod,
			bbStdDev,
			volumeSMAPeriod,
			supportResistancePeriod,
		)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error initializing Advanced Scalping strategy: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("🎯 Advanced Scalping strategy initialized for live trading: RSI=%d, BB=%d/%.1f, Vol=%d, SR=%d\n",
			rsiPeriod, bbPeriod, bbStdDev, volumeSMAPeriod, supportResistancePeriod)
	default:
		fmt.Fprintf(os.Stderr, "Unknown strategy type for live trading: %s\n", strategyConfig.Type)
		os.Exit(1)
	}

	// Create enhanced risk manager for live trading
	riskManager := &risk.Manager{
		// Core risk limits
		MaxOpen:         cfg.LiveRisk.MaxOpen,
		MaxDDPct:        cfg.LiveRisk.MaxDDPct,
		MaxRiskPerTrade: cfg.LiveRisk.MaxRiskPerTrade,
		InitialEquity:   10000.0, // Will be updated with real balance
		CurrentEquity:   10000.0, // Will be updated with real balance
		HighWaterMark:   10000.0, // Will be updated with real balance
		MaxConsecLoses:  cfg.LiveRisk.MaxConsecLoses,

		// Dynamic sizing parameters (percentage-based only)
		BaseStakeAmount:   0.0, // Not used - dynamic only
		BaseStakePercent:  cfg.LiveRisk.BaseStakePercent,
		UsePercentStake:   true, // Always use percentage-based for live trading
		MinStakeAmount:    cfg.LiveRisk.MinStakeAmount,
		MaxStakeAmount:    cfg.LiveRisk.MaxStakeAmount,
		BaseMultiplier:    cfg.LiveRisk.BaseMultiplier,
		MinMultiplier:     cfg.LiveRisk.MinMultiplier,
		MaxMultiplier:     cfg.LiveRisk.MaxMultiplier,
		ConfidenceScaling: cfg.LiveRisk.ConfidenceScaling,
		RiskScaling:       cfg.LiveRisk.RiskScaling,

		// Dynamic risk adjustments
		HighRiskReduction:   cfg.LiveRisk.HighRiskReduction,
		MediumRiskReduction: cfg.LiveRisk.MediumRiskReduction,
		LowRiskBoost:        cfg.LiveRisk.LowRiskBoost,
	}

	// Create trading configuration
	tradingConfig := live.TradingConfig{
		Symbols:               cfg.LiveTrading.Symbols,
		DefaultMultiplier:     cfg.LiveTrading.DefaultMultiplier,
		DefaultStakeAmount:    cfg.LiveTrading.DefaultStakeAmount,
		Currency:              cfg.LiveTrading.Currency,
		CandleInterval:        cfg.LiveTrading.CandleInterval,
		MaxConcurrentTrades:   cfg.LiveTrading.MaxConcurrentTrades,
		BaseTakeProfitPercent: cfg.LiveTrading.BaseTakeProfitPercent,
		BaseStopLossPercent:   cfg.LiveTrading.BaseStopLossPercent,
		TPSLAdjustmentRange:   cfg.LiveTrading.TPSLAdjustmentRange,
		AutoCloseEnabled:      cfg.LiveTrading.AutoCloseEnabled,
		MaxTradeHoldTime:      cfg.LiveTrading.MaxTradeHoldTime,
		CloseOnOppositeSignal: cfg.LiveTrading.CloseOnOppositeSignal,
		CloseOnWeakSignal:     cfg.LiveTrading.CloseOnWeakSignal,
		WeakSignalThreshold:   cfg.LiveTrading.WeakSignalThreshold,
	}

	// Create live trader
	liveTrader := live.NewLiveTrader(client, tradingConfig, strat, riskManager, telegramBot)

	// Publish to the Trade Desk platform when configured. The URL can come
	// from config or PLATFORM_URL; the secret only from PLATFORM_INGEST_SECRET.
	var publisher *platform.Publisher
	if cfg.Platform.Enabled {
		url := firstNonEmpty(os.Getenv("PLATFORM_URL"), cfg.Platform.URL)
		secret := os.Getenv("PLATFORM_INGEST_SECRET")
		if pc := platform.New(url, secret); pc != nil {
			publisher = platform.NewPublisher(pc, platform.TrackerConfig{
				HoldMinutes:     cfg.Platform.HoldMinutes,
				CostPct:         cfg.Platform.CostPct,
				RequiredSignals: cfg.Platform.RequiredSignals,
				StateFile:       cfg.Platform.StateFile,
			}, cfg.LiveTrading.CandleInterval)
			liveTrader.SetPublisher(publisher)
			fmt.Printf("🌐 Publishing signals to %s\n", url)
		} else {
			fmt.Println("⚠️  platform.enabled is true but PLATFORM_URL/PLATFORM_INGEST_SECRET is missing; not publishing")
		}
	}

	// Set up monitoring callbacks
	liveTrader.SetCallbacks(
		func(err error) {
			fmt.Printf("❌ ERROR: %v\n", err)
		},
	)

	// Start live trading
	if err := liveTrader.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to start live trader: %v\n", err)
		os.Exit(1)
	}

	if telegramBot.IsEnabled() {
		if err := telegramBot.SendMessage("🚀 Trading bot started!"); err != nil {
			fmt.Fprintf(os.Stderr, "Error sending welcome message: %v\n", err)
		}
	}

	fmt.Printf("📈 Live trading started with strategy: %s\n", cfg.LiveTrading.StrategyName)
	fmt.Printf("📊 Monitoring symbols: %v\n", cfg.LiveTrading.Symbols)
	fmt.Printf("⏱️  Candle interval: %d seconds\n", cfg.LiveTrading.CandleInterval)

	// Set up graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan
	fmt.Println("\n🛑 Shutdown signal received...")
	liveTrader.Stop()
	publisher.Close()
}
