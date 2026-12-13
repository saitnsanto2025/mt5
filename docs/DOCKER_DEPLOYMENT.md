# Docker Deployment Guide

**Trading Bot**: Okrin MT5
**Version**: 2.0 (Stability Enhanced)
**Last Updated**: October 3, 2025

---

## 🐳 Quick Start

### Option 1: Docker Compose (Recommended)

```bash
# Build and start
docker-compose up -d

# View logs
docker-compose logs -f

# Stop
docker-compose down

# Restart
docker-compose restart
```

### Option 2: Docker CLI

```bash
# Build image
docker build -t okrin-trading-bot:latest .

# Run container
docker run -d \
  --name okrin-bot \
  --restart unless-stopped \
  -v $(pwd)/config.yaml:/app/config.yaml:ro \
  -v $(pwd)/logs:/app/logs \
  okrin-trading-bot:latest

# View logs
docker logs -f okrin-bot

# Stop container
docker stop okrin-bot

# Remove container
docker rm okrin-bot
```

---

## 📋 Prerequisites

1. **Docker Installed**
   ```bash
   docker --version
   # Should show: Docker version 24.x or higher
   ```

2. **Docker Compose Installed**
   ```bash
   docker-compose --version
   # Should show: Docker Compose version 2.x or higher
   ```

3. **Configuration Ready**
   - `config.yaml` with correct settings
   - Deriv API token configured
   - Telegram bot token set
   - Trading symbols selected

---

## 🏗️ Build Process

### Build the Image

```bash
# Using Docker Compose
docker-compose build

# Using Docker CLI
docker build -t okrin-trading-bot:latest .

# Build with no cache (force rebuild)
docker build --no-cache -t okrin-trading-bot:latest .
```

### Verify Build

```bash
# Check image exists
docker images | grep okrin

# Expected output:
# okrin-trading-bot   latest   <image-id>   2 minutes ago   ~20MB

# Inspect image
docker inspect okrin-trading-bot:latest
```

---

## 🚀 Deployment

### Production Deployment

```bash
# 1. Ensure config is correct
cat config.yaml | grep -A5 "live_trading:"

# 2. Start with Docker Compose
docker-compose up -d

# 3. Verify container is running
docker-compose ps

# Expected output:
#     Name                   Command               State    Ports
# --------------------------------------------------------------------
# okrin-trading-bot   ./bot -live                  Up (healthy)

# 4. Check logs
docker-compose logs -f trading-bot
```

### Development/Testing

```bash
# Run in foreground (see logs immediately)
docker-compose up

# Run backtest instead of live trading
docker run --rm \
  -v $(pwd)/config.yaml:/app/config.yaml:ro \
  okrin-trading-bot:latest \
  ./bot -backtest -output results.json

# Run with custom command
docker run --rm \
  -v $(pwd)/config.yaml:/app/config.yaml:ro \
  okrin-trading-bot:latest \
  ./bot -help
```

---

## 📊 Monitoring

### View Logs

```bash
# All logs
docker-compose logs -f

# Last 100 lines
docker-compose logs --tail=100

# Logs from specific time
docker-compose logs --since 2024-10-03T10:00:00

# Filter logs for specific events
docker-compose logs -f | grep -E "💓|🚨|🔴|✅"

# Keepalive pings (every 30s)
docker-compose logs -f | grep "💓 Keepalive"

# Emergency alerts
docker-compose logs -f | grep -E "🚨|CRITICAL"

# Connection refreshes
docker-compose logs -f | grep -E "🔄|Refresh"

# Trade signals
docker-compose logs -f | grep -E "🟢|🔴.*SIGNAL"
```

### Container Stats

```bash
# Real-time resource usage
docker stats okrin-trading-bot

# Check health status
docker inspect okrin-trading-bot | grep -A5 Health

# Container details
docker-compose ps
docker inspect okrin-trading-bot
```

### Log Files (Persistent)

```bash
# View logs from mounted volume
tail -f logs/**/*.log

# Search all logs
grep -r "ERROR" logs/

# Check log size
du -sh logs/
```

---

## 🔧 Configuration

### Environment Variables

You can override config values using environment variables in `docker-compose.yml`:

```yaml
services:
  trading-bot:
    environment:
      # Override Deriv token
      - DERIV_TOKEN=your_token_here

      # Override Telegram settings
      - TELEGRAM_TOKEN=your_bot_token
      - TELEGRAM_CHAT_ID=your_chat_id

      # System settings
      - TZ=America/New_York
      - GOMAXPROCS=2
```

### Update Configuration

```bash
# Method 1: Edit config.yaml and restart
vim config.yaml
docker-compose restart

# Method 2: Use volume mount (hot reload)
# Edit config.yaml on host
# Container automatically uses new config on next read

# Method 3: Replace config in running container
docker cp config.yaml okrin-trading-bot:/app/config.yaml
docker-compose restart
```

### Volume Mounts

The docker-compose.yml mounts:

1. **config.yaml** (read-only)
   - Host: `./config.yaml`
   - Container: `/app/config.yaml:ro`
   - Purpose: Bot configuration

2. **logs/** (read-write)
   - Host: `./logs`
   - Container: `/app/logs`
   - Purpose: Persistent logs

3. **data/** (read-write)
   - Host: `./data`
   - Container: `/app/data`
   - Purpose: Any persistent data (if needed)

---

## 🛡️ Security

### Non-Root User

The container runs as user `trader` (UID 1000, GID 1000) for security:

```dockerfile
RUN addgroup -g 1000 trader && \
    adduser -D -u 1000 -G trader trader
USER trader
```

### Sensitive Data

**⚠️ IMPORTANT**: Never commit sensitive data to Git!

```bash
# Keep secrets in environment variables
export DERIV_TOKEN="your_token"
export TELEGRAM_TOKEN="your_bot_token"

# Or use .env file (add to .gitignore)
echo "DERIV_TOKEN=your_token" > .env
echo "TELEGRAM_TOKEN=your_bot_token" >> .env

# Reference in docker-compose.yml
services:
  trading-bot:
    env_file:
      - .env
```

### Resource Limits

Docker Compose sets resource limits:

```yaml
resources:
  limits:
    cpus: '2'        # Max 2 CPU cores
    memory: 512M     # Max 512MB RAM
  reservations:
    cpus: '0.5'      # Min 0.5 CPU cores
    memory: 128M     # Min 128MB RAM
```

---

## 🔄 Updates & Maintenance

### Update Bot Code

```bash
# 1. Pull latest code
git pull origin main

# 2. Rebuild image
docker-compose build

# 3. Restart with new image
docker-compose up -d

# 4. Verify update
docker-compose logs --tail=50
```

### Update Dependencies

```bash
# Rebuild with no cache
docker-compose build --no-cache

# Or using Docker CLI
docker build --no-cache -t okrin-trading-bot:latest .
```

### Clean Up Old Images

```bash
# Remove unused images
docker image prune -a

# Remove stopped containers
docker container prune

# Remove unused volumes
docker volume prune

# Full cleanup (be careful!)
docker system prune -a --volumes
```

---

## 🚨 Troubleshooting

### Container Won't Start

```bash
# Check container logs
docker-compose logs trading-bot

# Check for port conflicts
docker ps -a

# Verify config syntax
docker run --rm \
  -v $(pwd)/config.yaml:/app/config.yaml:ro \
  okrin-trading-bot:latest \
  cat /app/config.yaml

# Check file permissions
ls -la config.yaml logs/
```

### Container Keeps Restarting

```bash
# View exit code
docker inspect okrin-trading-bot | grep -A2 State

# Check restart count
docker-compose ps

# View last crash logs
docker-compose logs --tail=100 trading-bot

# Disable restart to debug
docker update --restart=no okrin-trading-bot
docker start okrin-trading-bot
docker logs -f okrin-trading-bot
```

### Out of Memory

```bash
# Check memory usage
docker stats okrin-trading-bot

# Increase memory limit in docker-compose.yml
memory: 1G  # Increase from 512M

# Apply changes
docker-compose up -d
```

### Network Issues

```bash
# Check network connectivity from container
docker exec okrin-trading-bot ping -c 3 api.deriv.com

# Check DNS resolution
docker exec okrin-trading-bot nslookup api.deriv.com

# Use host network mode (less secure)
docker run -d \
  --network host \
  --name okrin-bot \
  okrin-trading-bot:latest
```

### Permission Errors

```bash
# Fix log directory permissions
sudo chown -R 1000:1000 logs/

# Or allow any user
chmod -R 777 logs/

# Check container user
docker exec okrin-trading-bot id
# Should show: uid=1000(trader) gid=1000(trader)
```

---

## 📈 Production Deployment

### Using Docker Swarm

```bash
# Initialize swarm (if not already)
docker swarm init

# Deploy stack
docker stack deploy -c docker-compose.yml okrin

# List services
docker service ls

# View service logs
docker service logs -f okrin_trading-bot

# Scale service (if needed)
docker service scale okrin_trading-bot=2

# Remove stack
docker stack rm okrin
```

### Using Kubernetes

```yaml
# deployment.yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: okrin-trading-bot
spec:
  replicas: 1
  selector:
    matchLabels:
      app: trading-bot
  template:
    metadata:
      labels:
        app: trading-bot
    spec:
      containers:
      - name: bot
        image: okrin-trading-bot:latest
        resources:
          limits:
            memory: "512Mi"
            cpu: "2000m"
          requests:
            memory: "128Mi"
            cpu: "500m"
        volumeMounts:
        - name: config
          mountPath: /app/config.yaml
          subPath: config.yaml
          readOnly: true
        - name: logs
          mountPath: /app/logs
      volumes:
      - name: config
        configMap:
          name: bot-config
      - name: logs
        persistentVolumeClaim:
          claimName: bot-logs
```

### Using systemd (Alternative)

If you prefer systemd over Docker restart policies:

```bash
# Create systemd service file
sudo tee /etc/systemd/system/okrin-bot.service << EOF
[Unit]
Description=Okrin Trading Bot
After=docker.service
Requires=docker.service

[Service]
Type=oneshot
RemainAfterExit=yes
WorkingDirectory=/path/to/okrin-mt5
ExecStart=/usr/bin/docker-compose up -d
ExecStop=/usr/bin/docker-compose down
Restart=always
RestartSec=10

[Install]
WantedBy=multi-user.target
EOF

# Enable and start
sudo systemctl enable okrin-bot
sudo systemctl start okrin-bot

# Check status
sudo systemctl status okrin-bot

# View logs
sudo journalctl -u okrin-bot -f
```

---

## 📊 Performance Tuning

### Optimize Image Size

Current image size: ~20MB (optimized)

Already optimized with:
- Multi-stage build
- Alpine Linux base
- Static binary (no CGO)
- Stripped debug symbols

### Memory Optimization

```yaml
# docker-compose.yml
deploy:
  resources:
    limits:
      memory: 256M      # Reduce if bot uses < 200MB
    reservations:
      memory: 64M       # Reduce minimum
```

### CPU Optimization

```bash
# Set GOMAXPROCS to match CPU cores
environment:
  - GOMAXPROCS=1  # For single core VPS
  - GOMAXPROCS=4  # For 4-core server
```

---

## 🔍 Health Checks

### Built-in Health Check

The Dockerfile includes a health check:

```dockerfile
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD pgrep -x bot > /dev/null || exit 1
```

### Check Health Status

```bash
# Via Docker
docker inspect okrin-trading-bot | grep -A10 Health

# Via Docker Compose
docker-compose ps

# Expected: (healthy)
# If showing: (unhealthy), check logs
```

### Custom Health Check Script

Create a more detailed health check:

```bash
#!/bin/sh
# healthcheck.sh

# Check process is running
if ! pgrep -x bot > /dev/null; then
    echo "Bot process not running"
    exit 1
fi

# Check log for recent activity (last 2 minutes)
if [ -f /app/logs/bot.log ]; then
    recent=$(find /app/logs/bot.log -mmin -2)
    if [ -z "$recent" ]; then
        echo "No recent log activity"
        exit 1
    fi
fi

echo "Health check passed"
exit 0
```

---

## 🎯 Final Checks Before Production

```bash
# 1. Build image
docker-compose build

# 2. Verify image size
docker images okrin-trading-bot
# Should be ~20-30MB

# 3. Test run
docker-compose up

# 4. Check for errors in logs
# Look for any ERROR, FATAL, or startup issues

# 5. Verify connections
# Watch for:
# - ✅ Keepalive heartbeat started
# - ✅ Connection to Deriv successful
# - ✅ Telegram notifications working

# 6. Stop test
docker-compose down

# 7. Start production
docker-compose up -d

# 8. Monitor
docker-compose logs -f | grep -E "💓|🚨|🔴|✅"
```

---

## 📝 Deployment Checklist

- [ ] Dockerfile created and optimized
- [ ] docker-compose.yml configured
- [ ] .dockerignore prevents bloat
- [ ] config.yaml properly set up
- [ ] Secrets not committed to Git
- [ ] Image builds successfully
- [ ] Container starts without errors
- [ ] Health check passes
- [ ] Logs accessible and readable
- [ ] Resource limits appropriate
- [ ] Restart policy set
- [ ] Monitoring configured
- [ ] Backup strategy in place

---

## 🚀 Quick Deploy Commands

```bash
# Complete deployment in one go
docker-compose build && \
docker-compose up -d && \
docker-compose logs -f
```

---

**Status**: ✅ **DOCKER DEPLOYMENT READY**
**Image Size**: ~20MB (optimized)
**Last Updated**: October 3, 2025
