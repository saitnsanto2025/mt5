# Makefile for okrin-mt5 backtesting and live trading

BINARY=bin/bot
MAIN=cmd/bot/main.go
CONFIG?=config.yaml

# Docker defaults
DOCKER_COMPOSE?=docker-compose
IMAGE_NAME?=okrin-trading-bot
CONTAINER_NAME?=okrin-trading-bot
DOCKER_TAG?=latest
DOCKER_PROFILE?=live

.PHONY: all build backtest clean help live test-connection setup-live status \
	docker-build docker-up docker-up-live docker-down docker-logs docker-restart \
	docker-shell docker-ps

all: build

build:
	@echo "Building bot binary..."
	GOOS=darwin GOARCH=amd64 go build -o $(BINARY) $(MAIN)

# Backtesting commands
backtest: build
	@echo "🔍 Running backtest for all configured timeframes..."
	@echo "📊 Timeframes: 1min, 5min, 15min"
	@echo "📈 Results will be saved to results_[timeframe].json files"
	CONFIG=$(CONFIG) ./$(BINARY) -backtest -timeframe 1min -output results_1min.json
	CONFIG=$(CONFIG) ./$(BINARY) -backtest -timeframe 5min -output results_5min.json
	CONFIG=$(CONFIG) ./$(BINARY) -backtest -timeframe 15min -output results_15min.json
	@echo "✅ All timeframe backtests completed"

# Live trading commands
live: build
	@echo "🚀 Starting live trading mode..."
	@echo "💰 Real trades will be placed using your demo/live account"
	@echo "📊 Monitoring configured symbols with selected strategy..."
	@echo "⚠️  Press Ctrl+C to stop gracefully."
	CONFIG=$(CONFIG) ./$(BINARY) -live

test-connection: build
	@echo "🔗 Testing connection to Deriv API..."
	@echo "Running quick backtest to verify API connectivity..."
	CONFIG=$(CONFIG) ./$(BINARY) -backtest -timeframe 15min -output test_connection.json
	@if [ -f test_connection.json ]; then \
		echo "✅ Connection successful!"; \
		rm -f test_connection.json; \
	else \
		echo "❌ Connection failed. Check your config.yaml credentials."; \
	fi

# Utility commands
clean:
	@echo "Cleaning up..."
	rm -f $(BINARY)
	rm -f results*.json
	rm -f live_trades_*.json
	rm -f test_connection.json
	rm -rf logs/*

setup-live:
	@echo "🔧 Setting up live trading configuration..."
	@echo "Current live trading settings:"
	@grep -A 15 "live_trading:" $(CONFIG) || echo "No live_trading section found in $(CONFIG)"
	@echo ""
	@echo "📋 To enable live trading:"
	@echo "1. Set enabled: true in the live_trading section"
	@echo "2. Choose your strategy_name (fibonacci, price_action, smc, macross)"
	@echo "3. Configure your symbols, stake amounts, and risk parameters"
	@echo "4. Use your Deriv demo account for testing"
	@echo ""
	@echo "📖 See README_LIVE_TRADING.md for detailed instructions"

status:
	@echo "📊 Current Bot Status:"
	@ps aux | grep "./$(BINARY)" | grep -v grep || echo "No bot processes running"
	@echo ""
	@if [ -f "live_trades_"*.json ]; then \
		echo "📁 Recent trade history files:"; \
		ls -la live_trades_*.json 2>/dev/null || echo "No trade history files found"; \
	fi
	@echo ""
	@if [ -f "results.json" ]; then \
		echo "📈 Latest backtest results available: results.json"; \
	fi

help:
	@echo "🚀 Okrin MT5 Trading Bot Commands:"
	@echo ""
	@echo "📊 BACKTESTING:"
	@echo "  make build          - Build the bot binary"
	@echo "  make backtest       - Run backtest for all configured timeframes (1min, 5min, 15min)"
	@echo ""
	@echo "📈 LIVE TRADING:"
	@echo "  make live           - Start live trading (uses your configured account)"
	@echo "  make live-demo      - Show live trading demo and instructions"
	@echo "  make test-connection - Test API connection"
	@echo ""
	@echo "🐳 DOCKER:"
	@echo "  make docker-build   - Build the Docker image $(IMAGE_NAME):$(DOCKER_TAG)"
	@echo "  make docker-up      - Start bot using docker-compose"
	@echo "  make docker-up-live - Start live profile via docker-compose"
	@echo "  make docker-logs    - Tail docker-compose logs"
	@echo "  make docker-down    - Stop and remove docker-compose stack"
	@echo "  make docker-restart - Restart the docker-compose stack"
	@echo "  make docker-ps      - Show docker-compose service status"
	@echo "🔧 UTILITIES:"
	@echo "  make setup-live     - Show live trading configuration help"
	@echo "  make status         - Show current bot status and files"
	@echo "  make clean          - Remove built binaries and results"
	@echo "  make help           - Show this help message"
	@echo ""
	@echo "⚠️  SAFETY REMINDERS:"
	@echo "  • Always test on demo account before using live account"
	@echo "  • Ensure your strategy works well in backtesting first"
	@echo "  • Start with small stake amounts in live trading"
	@echo "  • Use demo account credentials for safe testing"
	@echo ""
	@echo "📖 For detailed instructions, see README_LIVE_TRADING.md"

docker-build:
	@echo "🐳 Building Docker image $(IMAGE_NAME):$(DOCKER_TAG)..."
	docker build -t $(IMAGE_NAME):$(DOCKER_TAG) .

docker-up:
	@echo "🚀 Starting docker-compose stack..."
	$(DOCKER_COMPOSE) up -d

docker-up-live:
	@echo "🚀 Starting docker-compose live profile ($(DOCKER_PROFILE))..."
	$(DOCKER_COMPOSE) --profile $(DOCKER_PROFILE) up -d

docker-down:
	@echo "🛑 Stopping docker-compose stack..."
	$(DOCKER_COMPOSE) down

docker-logs:
	@echo "📜 Streaming docker-compose logs (Ctrl+C to stop)..."
	$(DOCKER_COMPOSE) logs -f

docker-restart:
	@echo "🔄 Restarting docker-compose stack..."
	$(DOCKER_COMPOSE) restart

docker-ps:
	@echo "📊 Docker service status:"
	$(DOCKER_COMPOSE) ps

docker-shell:
	@echo "🐚 Opening shell inside running container $(CONTAINER_NAME)..."
	docker exec -it $(CONTAINER_NAME) sh
