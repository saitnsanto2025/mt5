# Multi-stage build for optimal image size
# Stage 1: Build the Go binary
FROM golang:1.23-alpine AS builder

# Install build dependencies
RUN apk add --no-cache git ca-certificates tzdata

# Set working directory
WORKDIR /build

# Copy go mod files first for better layer caching
COPY go.mod go.sum ./

# Set GOTOOLCHAIN to auto to allow Go to download the required version
ENV GOTOOLCHAIN=auto
RUN go mod download

# Copy source code
COPY . .

# Build the binary with optimizations
# - CGO_ENABLED=0: Static binary (no C dependencies)
# - GOOS=linux: Target Linux
# - -ldflags="-w -s": Strip debug info for smaller binary
# - -trimpath: Remove file system paths for reproducible builds
RUN CGO_ENABLED=0 GOOS=linux go build \
    -ldflags="-w -s" \
    -trimpath \
    -o bot \
    ./cmd/bot

# Stage 2: Create minimal runtime image
FROM alpine:3.19

# Install runtime dependencies
# - ca-certificates: For HTTPS/WSS connections
# - tzdata: For correct timezone handling
RUN apk add --no-cache ca-certificates tzdata

# Create non-root user for security
RUN addgroup -g 1000 trader && \
    adduser -D -u 1000 -G trader trader

# Set working directory
WORKDIR /app

# Copy binary from builder
COPY --from=builder /build/bot .

# Copy configuration file
COPY config.yaml .

# Create directories for logs and data
RUN mkdir -p /app/logs /app/data && \
    chown -R trader:trader /app

# Switch to non-root user
USER trader

# Health check - verify process is running
# Checks every 30s, starts after 10s, timeout 5s, retries 3 times before unhealthy
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD pgrep -x bot > /dev/null || exit 1

# Expose ports (if needed for monitoring/API - currently not used)
# EXPOSE 8080

# Set environment variables
ENV TZ=UTC \
    GOMAXPROCS=2

# Default command - run in live trading mode
CMD ["./bot", "-live"]
