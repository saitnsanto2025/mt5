# Okrin MT5 - Cryptocurrency Trading Bot

An advanced cryptocurrency trading bot built in Go that trades on the Deriv platform. The bot features an intelligent Advanced Scalping Strategy with dynamic position sizing, comprehensive risk management, and optional AI signal vetting.

## 🚀 Key Features

### Core Trading Engine
- **Advanced Scalping Strategy**: Multi-indicator confluence system combining RSI, Bollinger Bands, Volume, Support/Resistance, and Momentum analysis
- **Dynamic Position Sizing**: Automatically adjusts stake amounts and multipliers based on signal strength and confidence
- **Risk Management**: Comprehensive risk control with drawdown limits, position sizing, and consecutive loss protection
- **Real-time Trading**: WebSocket-based live trading with the Deriv API
- **Backtesting Engine**: Historical testing with multiple timeframes and detailed performance metrics

### Signal Intelligence
- **Multi-Factor Analysis**: 5-component signal scoring system with confidence levels
- **Risk Assessment**: Automatic risk categorization (LOW/MEDIUM/HIGH) for each signal
- **Dynamic Targets**: Strategy-calculated entry, stop-loss, and take-profit levels
- **AI Signal Vetting**: Optional OpenAI integration for additional signal validation

### Advanced Features
- **Connection Health Monitoring**: Circuit breaker pattern with automatic reconnection
- **Metrics Collection**: Comprehensive performance and connection metrics
- **Trade Management**: Automatic trade closure based on time, signal strength, and opposite signals
- **Docker Support**: Full containerization for easy deployment and scaling

## 📊 Trading Strategy

### Advanced Scalping Strategy Components

1. **RSI Analysis (25% weight)**
   - Oversold/overbought conditions with adaptive thresholds
   - Momentum change detection
   - Divergence analysis

2. **Bollinger Bands (25% weight)**
   - Band squeeze and expansion detection
   - Price position relative to bands
   - Breakout confirmation

3. **Volume Analysis (20% weight)**
   - Volume spikes and anomalies
   - Price-volume relationship
   - Whale activity detection

4. **Support/Resistance (15% weight)**
   - Dynamic level calculation
   - Proximity-based signals
   - Breakout/bounce identification

5. **Momentum Analysis (15% weight)**
   - Price momentum shifts
   - Trend strength measurement
   - Velocity calculations

### Signal Scoring System
- **Confidence Scoring**: 0.0 to 1.0 based on indicator confluence
- **Signal Strength**: Weighted combination of all indicators
- **Risk Assessment**: Automatic categorization based on market conditions
- **Entry Targets**: Dynamic calculation of optimal entry, stop-loss, and take-profit levels

## ⚙️ Configuration

### Basic Configuration (`config.yaml`)

```yaml
# Trading timeframes and strategy parameters
timeframes:
  - name: "15min"
    granularity: 900
    strategies:
      - type: "advanced_scalping"
        rsi_period: 21
        bb_period: 30
        bb_std_dev: 2.2
        volume_sma_period: 25
        support_resistance_period: 100

# Deriv API credentials
deriv:
  token: "your_deriv_api_token"
  app_id: your_app_id

# Live trading settings
live_trading:
  symbols: ["cryBTCUSD", "cryETHUSD"]
  currency: "USD"
  candle_interval: 900  # 15 minutes
  max_concurrent_trades: 2
  strategy_name: "advanced_scalping"
  
  # TP/SL settings
  base_take_profit_percent: 50.0
  base_stop_loss_percent: 80.0
  tp_sl_adjustment_range: 0.3
  
  # Auto-close settings
  auto_close_enabled: true
  max_trade_hold_time: 86400  # 24 hours
  close_on_opposite_signal: true
  close_on_weak_signal: true
  weak_signal_threshold: 0.3

# Risk management for live trading
live_risk:
  max_open: 3
  max_dd_pct: 0.015  # 1.5%
  max_risk_per_trade: 0.008  # 0.8%
  max_consec_losses: 3
  
  # Dynamic position sizing
  base_stake_percent: 0.02  # 2% of balance
  min_stake_amount: 5.0
  max_stake_amount: 50.0
  base_multiplier: 30
  min_multiplier: 20
  max_multiplier: 50
  
  # Risk adjustments
  high_risk_reduction: 0.5
  medium_risk_reduction: 0.8
  low_risk_boost: 1.3

# Backtesting settings
backtest:
  start: "2024-09-01T00:00:00Z"
  end: "2024-10-30T00:00:00Z"
  symbol: "cryETHUSD"

backtest_risk:
  initial_equity: 10000
  base_stake_amount: 10.0
  base_multiplier: 30
```

### Optional AI Integration

```yaml
# Add to config.yaml for AI signal vetting
ai:
  enabled: true
  api_key: "your_openai_api_key"
  model: "gpt-4o-mini"
  max_tokens: 1000
  timeout: 30s
```

## 🚦 Getting Started

### Prerequisites
- Go 1.24.3 or higher
- Deriv API account and token
- Docker (for containerized deployment)

### Installation

1. **Clone the repository**
   ```bash
   git clone https://github.com/yourusername/okrin-mt5.git
   cd okrin-mt5
   ```

2. **Configure the bot**
   ```bash
   cp config.yaml.example config.yaml
   # Edit config.yaml with your Deriv credentials and preferences
   ```

3. **Build the application**
   ```bash
   go build -o bin/bot cmd/bot/main.go
   ```

### Running the Bot

#### Backtesting
```bash
# Test all timeframes
./bin/bot -backtest

# Test specific timeframe
./bin/bot -backtest -timeframe 15min

# Save results to file
./bin/bot -backtest -timeframe 15min -output results.json
```

#### Live Trading
```bash
# Start live trading
./bin/bot -live
```

#### Using Docker
```bash
# Build and run backtest
docker-compose up --build

# Run live trading
docker-compose --profile live up -d

# View logs
docker-compose logs -f
```

## 🌐 Trade Desk platform

In live mode the bot also publishes to the Trade Desk web platform (the `Trade`
repo): each new signal (at most one live signal per symbol), every closed
5-minute candle, the result of each signal (stop, first target or the
`platform.hold_minutes` limit, net of `platform.cost_pct`), and validation
progress. Deriv counts as validated after `platform.required_signals` resolved
signals with a positive average result overall and in both halves.

Set `PLATFORM_INGEST_SECRET` to the Convex deployment's `INGEST_SECRET`
(`PLATFORM_URL` overrides `platform.url`). Without the secret nothing is
published. Progress is kept in `platform.state_file` so restarts don't reset it.

## 🧪 Signal Simulation (`-sim`)

`-sim` replays the bot's Telegram signals as a follower would trade them, and
is the test to trust before risking money. Unlike the older `-backtest` mode
(long-only, no costs, no stop/target, at most 5,000 candles), it:

- trades **both BUY and SELL** signals
- enters at the **next candle's open**, never the signal candle's close
- exits at the signal's **stop loss or Take Profit 1** (`-tp2` for TP2); if a
  candle touches both, the stop is assumed hit first
- closes after `live_trading.max_trade_hold_time`
- charges a **round-trip cost** (`-cost`, fraction of notional) and prints a
  cost-sensitivity table plus the break-even cost
- reports results in **R** (multiples of the risk to the stop), long vs short,
  first half vs second half, and a verdict

Candles come from `data/<SYMBOL>_<granularity>.csv`
(`time,open,high,low,close[,volume]`; time as Unix seconds/ms or ISO).
With `-fetch`, missing files are downloaded from Deriv in pages (no 5,000-candle
cap) and cached. No API token is needed for fetching.

```bash
# Fetch Jan–Nov 2024 for the live symbols on 5min and simulate at 0.1% cost
go run ./cmd/bot -sim -fetch -timeframe 5min \
  -start 2024-01-01T00:00:00Z -end 2024-11-01T00:00:00Z -output sim.json

# Re-run offline on the cached data with a different cost and symbols
go run ./cmd/bot -sim -symbols cryBTCUSD,R_75 -cost 0.0005
```

## 📊 Performance Monitoring

### Live Trading Output
```
🟢 DYNAMIC TRADE OPENED: MULTUP cryBTCUSD @ 43250.50
   💰 Amount: $25.50 | Multiplier: 35x | Strength: 0.785 | Confidence: 0.820 | Risk: LOW
   📊 Risk/Reward: 2.35 | Expected Hold: 1800s

🟢 TRADE CLOSED: MULTUP cryBTCUSD | Profit: 12.75 (50.0%) | Duration: 25m | Reason: take_profit
   📈 Entry: 43250.50 -> Exit: 43890.25 | Signal Strength: 0.785 | Risk Level: LOW
```

### Metrics and Diagnostics
- Real-time connection health monitoring
- Performance metrics collection
- Trade history and analytics
- Risk management statistics

## 🏗️ Architecture

### Core Components

```
okrin-mt5/
├── cmd/bot/                 # Main application entry point
├── internal/
│   ├── strategy/           # Trading strategies
│   │   ├── interface.go    # Strategy interfaces
│   │   └── advanced_scalping.go  # Main strategy implementation
│   ├── deriv/              # Deriv API client
│   ├── live/               # Live trading engine
│   ├── backtest/           # Backtesting engine
│   ├── risk/               # Risk management
│   ├── ai/                 # AI signal vetting
│   └── ta/                 # Technical analysis utilities
├── config.yaml             # Configuration file
└── docker-compose.yml      # Docker deployment
```

### Key Interfaces

- **Strategy**: Core trading strategy interface
- **SignalStrengthProvider**: Signal strength calculation
- **RiskLevelProvider**: Risk assessment
- **EntryTargetsProvider**: Dynamic target calculation
- **DynamicTradingStrategy**: Combined enhanced interfaces

## 🛡️ Risk Management

### Multi-Layer Protection
- **Position Sizing**: Dynamic sizing based on signal quality and account balance
- **Drawdown Limits**: Automatic shutdown on excessive losses
- **Consecutive Loss Limits**: Protection against losing streaks
- **Time-based Limits**: Maximum trade hold times
- **Signal Degradation**: Automatic exit when signals weaken

### Risk Categories
- **LOW**: Strong confluence, good risk/reward, stable conditions
- **MEDIUM**: Moderate confluence, acceptable risk/reward
- **HIGH**: Weak confluence, poor risk/reward, high volatility

## 🔧 Development

### Building from Source
```bash
# Install dependencies
go mod download

# Run tests
go test ./...

# Build for production
CGO_ENABLED=0 GOOS=linux go build -o bin/bot cmd/bot/main.go
```

### Contributing
1. Fork the repository
2. Create a feature branch
3. Make your changes
4. Add tests for new functionality
5. Submit a pull request

## 📈 Deployment

### VPS Deployment
```bash
# Use the provided deployment script
./deploy.sh

# Or manually with Docker
docker-compose --profile live up -d
```

### Monitoring
- Connection health diagnostics
- Performance metrics
- Trade history tracking
- Automated alerting capabilities

## ⚠️ Important Notes

- **Start with backtesting**: Always test strategies before live trading
- **Use demo accounts**: Test with demo funds before real money
- **Monitor performance**: Regular review of trading results
- **Risk management**: Never risk more than you can afford to lose
- **Market conditions**: Performance varies with market volatility

## 🔧 Troubleshooting

### Common Issues
1. **Connection Issues**: Check Deriv API credentials and network connectivity
2. **No Signals**: Verify strategy configuration and market conditions
3. **Build Errors**: Ensure Go 1.24.3+ and all dependencies installed
4. **Permission Errors**: Check file permissions for logs and trades directories

### Debug Mode
```bash
# Enable verbose logging
DEBUG=true ./bin/bot -live

# Get connection diagnostics
curl http://localhost:8080/diagnostics  # If health endpoint enabled
```

## 📄 License

This project is licensed under the MIT License - see the LICENSE file for details.

## 📞 Support

For questions and support:
- Open an issue on GitHub
- Check the documentation in the `docs/` directory
- Review the configuration examples
