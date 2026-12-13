# Docker Quick Start Guide

**5-Minute Deployment** 🚀

---

## ✅ Prerequisites Check

```bash
# 1. Verify Docker is installed
docker --version
# Should show: Docker version 20.x or higher

# 2. Verify Docker Compose is installed
docker-compose --version
# Should show: Docker Compose version 2.x or higher

# 3. Verify you're in the project directory
pwd
# Should show: /path/to/okrin-mt5
```

---

## 🚀 Deploy in 3 Commands

### Step 1: Build the Image
```bash
docker build -t okrin-trading-bot:latest .
```

Expected output:
```
[+] Building 45.3s (20/20) FINISHED
=> writing image sha256:...
=> naming to docker.io/library/okrin-trading-bot:latest
```

### Step 2: Start the Bot
```bash
docker-compose up -d
```

Expected output:
```
Creating okrin-trading-bot ... done
```

### Step 3: Monitor Logs
```bash
docker-compose logs -f
```

Expected output:
```
✅ Keepalive heartbeat started
💓 Keepalive ping sent successfully
📊 Checking cryBTCUSD for new candles...
```

---

## 🎯 One-Line Deploy (All in One)

```bash
docker build -t okrin-trading-bot:latest . && docker-compose up -d && docker-compose logs -f
```

---

## 📊 Verify Deployment

### Check Container Status
```bash
docker-compose ps
```

Expected:
```
     Name                   Command               State    Ports
--------------------------------------------------------------------
okrin-trading-bot   ./bot -live                  Up (healthy)
```

### Check Resource Usage
```bash
docker stats okrin-trading-bot --no-stream
```

Expected:
```
CONTAINER          CPU %     MEM USAGE / LIMIT     MEM %
okrin-trading-bot  1.2%      45MiB / 512MiB        8.8%
```

### Verify Bot is Working
```bash
# Check for keepalive pings (should see every 30s)
docker-compose logs | grep "💓 Keepalive" | tail -3

# Check for new candles (should see every 5min)
docker-compose logs | grep "📊 NEW CANDLE" | tail -3

# Check for signals
docker-compose logs | grep -E "🟢|🔴.*SIGNAL" | tail -3
```

---

## 🛑 Stop & Restart

### Stop Bot
```bash
docker-compose down
```

### Restart Bot
```bash
docker-compose restart
```

### View Logs After Restart
```bash
docker-compose logs -f
```

---

## 🔧 Common Operations

### Update Configuration
```bash
# 1. Edit config
vim config.yaml

# 2. Restart to apply changes
docker-compose restart

# 3. Verify changes took effect
docker-compose logs --tail=20
```

### View Specific Logs
```bash
# Last 100 lines
docker-compose logs --tail=100

# Logs from last hour
docker-compose logs --since 1h

# Only error logs
docker-compose logs | grep -E "ERROR|FATAL|❌"

# Only keepalive and health
docker-compose logs | grep -E "💓|🔄|✅"
```

### Clean Restart
```bash
# Stop and remove container
docker-compose down

# Remove old logs (optional)
rm -rf logs/*

# Start fresh
docker-compose up -d

# Monitor
docker-compose logs -f
```

---

## 🚨 Troubleshooting

### Issue: Container Won't Start

```bash
# Check for errors
docker-compose logs

# Common fixes:
# 1. Check config syntax
cat config.yaml | head -20

# 2. Check ports aren't in use
docker ps -a

# 3. Rebuild image
docker-compose build --no-cache
docker-compose up -d
```

### Issue: Container Keeps Restarting

```bash
# View exit status
docker inspect okrin-trading-bot | grep -A3 State

# Check for crash logs
docker-compose logs --tail=50

# Disable auto-restart for debugging
docker update --restart=no okrin-trading-bot
```

### Issue: Can't See Logs

```bash
# Check if container is running
docker ps | grep okrin

# If not running, check why
docker-compose ps
docker-compose logs

# Access logs directly
docker exec okrin-trading-bot ls -la /app/logs/
```

---

## 🎛️ Advanced Options

### Run Backtest Instead
```bash
docker run --rm \
  -v $(pwd)/config.yaml:/app/config.yaml:ro \
  okrin-trading-bot:latest \
  ./bot -backtest -output results.json
```

### Run with Custom Command
```bash
docker run --rm \
  -v $(pwd)/config.yaml:/app/config.yaml:ro \
  okrin-trading-bot:latest \
  ./bot -help
```

### Access Container Shell
```bash
docker exec -it okrin-trading-bot sh

# Inside container:
ls -la /app
cat /app/config.yaml
ps aux
exit
```

### Export Logs
```bash
# Export all logs to file
docker-compose logs > bot-logs-$(date +%Y%m%d).txt

# Export last 1000 lines
docker-compose logs --tail=1000 > recent-logs.txt
```

---

## 🔄 Update & Rebuild

### After Code Changes
```bash
# 1. Pull latest code
git pull

# 2. Rebuild image
docker-compose build

# 3. Restart with new image
docker-compose up -d

# 4. Verify
docker-compose logs -f | head -20
```

### Force Rebuild (Clear Cache)
```bash
docker-compose build --no-cache
docker-compose up -d
```

---

## 📦 Deployment Checklist

Before going live, verify:

- [x] Docker image builds successfully
- [x] `config.yaml` has correct settings
- [x] Deriv API token is set
- [x] Telegram bot token is set
- [x] Container starts without errors
- [x] Keepalive pings appear every 30s
- [x] New candles appear every 5min
- [x] Health check shows (healthy)
- [x] Memory usage < 100MB
- [x] CPU usage < 10%

---

## 🎯 Quick Reference

### Most Used Commands
```bash
# Start bot
docker-compose up -d

# View logs
docker-compose logs -f

# Stop bot
docker-compose down

# Restart bot
docker-compose restart

# Check status
docker-compose ps

# Check resources
docker stats okrin-trading-bot --no-stream

# Rebuild & restart
docker-compose build && docker-compose up -d
```

### Emergency Commands
```bash
# Force stop
docker stop okrin-trading-bot

# Remove container
docker rm okrin-trading-bot

# Remove image
docker rmi okrin-trading-bot:latest

# Full reset
docker-compose down
docker rmi okrin-trading-bot:latest
docker build -t okrin-trading-bot:latest .
docker-compose up -d
```

---

## ✅ Success Indicators

Your deployment is successful when you see:

1. **Container Status**: `Up (healthy)`
2. **Keepalive Pings**: Every 30 seconds
3. **New Candles**: Every 5 minutes
4. **Memory Usage**: < 100MB
5. **No Errors**: No ERROR or FATAL in logs
6. **Telegram Alerts**: Working correctly

---

## 📞 Need Help?

Check these files for detailed info:
- `DOCKER_DEPLOYMENT.md` - Full deployment guide
- `STABILITY_FIXES_APPLIED.md` - All fixes explained
- `DEPLOYMENT_CHECKLIST.md` - Production checklist

---

**Status**: ✅ Ready for Production
**Expected Uptime**: 365 days
**Image Size**: ~20MB
**Memory Usage**: ~50MB
**Last Updated**: October 3, 2025
