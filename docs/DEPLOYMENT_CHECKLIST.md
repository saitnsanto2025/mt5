# Deployment Checklist - Year-Long Stability

**Bot Version**: Stability-Enhanced v2.0
**Last Build**: October 3, 2025
**Target Uptime**: 365 days continuous

---

## ✅ Pre-Deployment Checklist

### 1. Configuration Verified
- [x] `config.yaml` updated with top 5 symbols
- [x] Timeframe set to 5min (optimal)
- [x] Risk parameters aligned with backtest
- [x] Telegram bot token configured
- [x] Deriv API token set (real account)

### 2. Stability Fixes Applied
- [x] WebSocket deadline management fixed
- [x] Keepalive heartbeat (30s) implemented
- [x] Connection refresh (2hrs) working
- [x] Emergency detection & recovery added
- [x] Stale candle detection (3x interval) active
- [x] Telegram emergency alerts enabled
- [x] Series growth limited (1000 candles)

### 3. Build Verification
- [x] `go build -o bin/bot ./cmd/bot` successful
- [x] Binary size: ~10MB (normal)
- [x] No compilation errors
- [x] All dependencies resolved

---

## 🚀 Deployment Steps

### Step 1: Environment Setup
```bash
# Navigate to project
cd /Users/ianmasae/Projects/okrin-mt5

# Verify configuration
cat config.yaml | grep -A5 "live_trading:"
cat config.yaml | grep -A2 "telegram:"

# Check binary
ls -lh bin/bot
```

### Step 2: Start Bot (Screen/tmux recommended)
```bash
# Option A: Using screen (recommended for SSH)
screen -S trading-bot
./bin/bot -live
# Press Ctrl+A then D to detach

# Option B: Using tmux
tmux new -s trading-bot
./bin/bot -live
# Press Ctrl+B then D to detach

# Option C: Using nohup (background)
nohup ./bin/bot -live > bot.log 2>&1 &
```

### Step 3: Verify Bot is Running
```bash
# Check process
ps aux | grep bot

# Check logs (if using nohup)
tail -f bot.log

# Reattach to screen
screen -r trading-bot

# Reattach to tmux
tmux attach -t trading-bot
```

---

## 📊 Monitoring

### Real-Time Monitoring
```bash
# Watch keepalive heartbeats (should see every 30s)
tail -f bot.log | grep "💓 Keepalive"

# Watch for emergencies
tail -f bot.log | grep -E "🚨|🔴|CRITICAL|EMERGENCY"

# Watch connection refreshes (every 2 hours)
tail -f bot.log | grep -E "🔄|Refresh"

# Watch new candles
tail -f bot.log | grep "📊 NEW CANDLE"

# Watch signals
tail -f bot.log | grep -E "🟢|🔴.*SIGNAL"
```

### Telegram Monitoring
- Check for startup message
- Watch for trade signals
- Monitor for emergency alerts
- Verify recovery messages

### What to Expect

**Normal Logs:**
```
💓 Keepalive ping sent successfully
📊 NEW CANDLE cryBTCUSD: Time=14:35:00, OHLC=[...]
🟢 BUY SIGNAL detected for cryBTCUSD at 65432.12
🔄 Refreshing connection due to age or inactivity
✅ Connection refreshed successfully
```

**Emergency Logs:**
```
🚨 CRITICAL: All 5 symbols failed to update!
🔄 Forcing client reconnection...
✅ Reconnection successful - retrying...
✅ Recovery Status: Recovered 5/5 symbols
```

**Critical Logs (requires action):**
```
🔴 FATAL: Reconnection failed
🔴 Bot is now stopped
```

---

## ⚠️ Troubleshooting

### Issue 1: Bot Stops Unexpectedly

**Symptom**: Process not running, no logs
**Possible Causes**:
- Manual termination
- System crash
- Out of memory

**Actions**:
1. Check system logs: `journalctl -u trading-bot` (if systemd)
2. Check for core dumps: `ls -lh core*`
3. Review last log entries: `tail -100 bot.log`
4. Restart: `./bin/bot -live`

### Issue 2: Repeated Emergency Alerts

**Symptom**: Constant Telegram alerts about failures
**Possible Causes**:
- Deriv API issues
- Network problems
- API token expired
- Rate limiting

**Actions**:
1. Check Deriv API status: https://api.deriv.com/status
2. Verify network: `ping api.deriv.com`
3. Check API token: Review deriv.token in config.yaml
4. Check rate limits: Review API usage
5. Restart if persistent: Stop → Wait 5min → Start

### Issue 3: Memory Growth

**Symptom**: Memory usage increasing over time
**Possible Causes**:
- Series not trimming
- Memory leak in strategy
- Too many goroutines

**Actions**:
1. Check memory: `ps aux | grep bot | awk '{print $6}'`
2. Verify trimming logs: `grep "Trimmed.*candles" bot.log`
3. Check goroutines: Add profiling endpoint
4. Restart if > 500MB: Stop → Start

### Issue 4: No Signals Generated

**Symptom**: Bot running but no trade signals
**Possible Causes**:
- Stale candles
- Connection dead
- Strategy parameters wrong

**Actions**:
1. Check for "stale candle" errors
2. Verify new candles arriving: `grep "NEW CANDLE" bot.log`
3. Check connection: `grep "Keepalive" bot.log`
4. Verify strategy: Review config.yaml strategy parameters

---

## 🛑 Emergency Procedures

### Force Stop
```bash
# Find process
ps aux | grep bot

# Kill gracefully
kill <PID>

# Force kill if needed
kill -9 <PID>

# If using screen/tmux
screen -r trading-bot  # then Ctrl+C
tmux attach -t trading-bot  # then Ctrl+C
```

### Emergency Reconnect
```bash
# Stop bot
kill <PID>

# Wait for cleanup
sleep 5

# Restart
./bin/bot -live
```

### Reset State
```bash
# Stop bot
kill <PID>

# Clear old logs (optional)
mv bot.log bot.log.old

# Restart fresh
./bin/bot -live
```

---

## 📈 Performance Targets

### Expected Metrics (First 24 Hours)

**System**:
- Uptime: 100%
- Reconnections: 12 (every 2 hours)
- Keepalive pings: 2,880 (every 30s)
- Memory usage: < 50MB

**Trading** (5-symbol portfolio):
- Candles received: ~1,440 per symbol (288/day × 5)
- Signals generated: 5-15
- Win rate: 65-70%
- Max drawdown: < 5%

### Expected Metrics (First Week)

**System**:
- Uptime: 100%
- Reconnections: 84 (12/day × 7)
- Emergency recoveries: 0-2 (acceptable)
- Memory usage: < 50MB (stable)

**Trading**:
- Total trades: 35-105
- Win rate: 65-70%
- Weekly profit: +2-5%
- Max drawdown: < 3%

### Expected Metrics (First Month)

**System**:
- Uptime: > 99.9%
- Reconnections: ~360 (12/day × 30)
- Emergency recoveries: < 10
- Memory usage: < 50MB (stable)

**Trading**:
- Total trades: 150-450
- Win rate: 65-70%
- Monthly profit: +10-15%
- Max drawdown: < 5%

---

## 🔄 Maintenance Schedule

### Daily (First Week)
- [ ] Check Telegram for alerts
- [ ] Verify bot process running
- [ ] Review win rate (target: 65%+)
- [ ] Check memory usage (< 100MB)

### Weekly (First Month)
- [ ] Review all logs for patterns
- [ ] Check total profit (target: +2-5%/week)
- [ ] Verify connection stability
- [ ] Update if needed

### Monthly (Ongoing)
- [ ] Full performance review
- [ ] Compare live vs backtest results
- [ ] Adjust parameters if needed
- [ ] Update configuration
- [ ] Rebuild bot if code changes

---

## 📞 Support & Resources

### Documentation Files
- `STABILITY_FIXES_APPLIED.md` - All fixes applied
- `STALENESS_DIAGNOSTIC_REPORT.md` - Original issue analysis
- `LIVE_TRADING_REVIEW.md` - Implementation review
- `TRADING_CONFIGURATION.md` - Trading guide
- `COMPREHENSIVE_BACKTEST_ANALYSIS.md` - Backtest results

### Log Files
- `bot.log` - Main application log
- `logs/<symbol>/<timeframe>/` - Trade logs per symbol

### Configuration
- `config.yaml` - Main configuration
- `.env` - Environment variables (if used)

### Quick Commands
```bash
# View all documentation
ls -lh *.md

# Check configuration
cat config.yaml | head -50

# Monitor bot
tail -f bot.log | grep -E "💓|🚨|🔴|✅"

# Check process
ps aux | grep bot | grep -v grep
```

---

## ✅ Success Indicators

### Bot is Healthy When:
- ✅ Keepalive pings every 30s
- ✅ Connection refreshes every 2 hours
- ✅ New candles arrive every 5 minutes
- ✅ Signals generated regularly
- ✅ No emergency alerts
- ✅ Memory usage stable < 100MB
- ✅ Process running continuously

### Bot Needs Attention When:
- ⚠️ Repeated emergency alerts (> 5/hour)
- ⚠️ No new candles for > 15 minutes
- ⚠️ Memory usage > 200MB
- ⚠️ Win rate drops < 55%
- ⚠️ Reconnection failures
- ⚠️ Stale candle errors

### Bot is Critical When:
- 🔴 Process not running
- 🔴 All symbols failing
- 🔴 Reconnection impossible
- 🔴 Memory > 500MB
- 🔴 Continuous errors

---

## 🎯 Final Pre-Launch Check

```bash
# 1. Verify binary
ls -lh bin/bot && echo "✅ Binary exists"

# 2. Check configuration
grep "symbols:" config.yaml && echo "✅ Symbols configured"
grep "token:" config.yaml && echo "✅ Tokens configured"

# 3. Test build (no errors)
go build -o bin/bot ./cmd/bot && echo "✅ Build successful"

# 4. Verify Telegram
grep "chat_id:" config.yaml && echo "✅ Telegram configured"

# 5. Check Deriv token
grep "deriv:" -A2 config.yaml && echo "✅ Deriv configured"
```

**If all show ✅, you're ready to deploy!**

---

**Launch Command**:
```bash
screen -S trading-bot
./bin/bot -live
# Press Ctrl+A then D to detach
# Bot is now running in background
```

**Monitor Command**:
```bash
screen -r trading-bot
# View real-time logs
# Press Ctrl+A then D to detach again
```

---

**Status**: ✅ **READY FOR DEPLOYMENT**
**Expected Uptime**: 365 days
**Last Updated**: October 3, 2025
