#!/bin/bash

# Okrin MT5 VPS Deployment Script
# This script helps deploy the trading bot to a VPS

set -e

# Configuration
DEFAULT_USER="okrin"
DEFAULT_APP_DIR="/opt/okrin-mt5"
DEFAULT_SERVICE_NAME="okrin-mt5"

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# Helper functions
log_info() {
    echo -e "${GREEN}[INFO]${NC} $1"
}

log_warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

# Check if running as root
check_root() {
    if [ "$EUID" -ne 0 ]; then
        log_error "This script must be run as root (use sudo)"
        exit 1
    fi
}

# Install Docker and Docker Compose
install_docker() {
    log_info "Installing Docker and Docker Compose..."
    
    # Update package index
    apt-get update
    
    # Install prerequisites
    apt-get install -y \
        ca-certificates \
        curl \
        gnupg \
        lsb-release
    
    # Add Docker's official GPG key
    mkdir -p /etc/apt/keyrings
    curl -fsSL https://download.docker.com/linux/ubuntu/gpg | gpg --dearmor -o /etc/apt/keyrings/docker.gpg
    
    # Add Docker repository
    echo \
        "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.gpg] https://download.docker.com/linux/ubuntu \
        $(lsb_release -cs) stable" | tee /etc/apt/sources.list.d/docker.list > /dev/null
    
    # Update package index again
    apt-get update
    
    # Install Docker Engine
    apt-get install -y docker-ce docker-ce-cli containerd.io docker-compose-plugin
    
    # Start and enable Docker
    systemctl start docker
    systemctl enable docker
    
    log_info "Docker installed successfully"
}

# Create application user
create_user() {
    local username=${1:-$DEFAULT_USER}
    
    if id "$username" &>/dev/null; then
        log_info "User $username already exists"
    else
        log_info "Creating user $username..."
        useradd -m -s /bin/bash "$username"
        usermod -aG docker "$username"
        log_info "User $username created and added to docker group"
    fi
}

# Setup application directory
setup_app_dir() {
    local app_dir=${1:-$DEFAULT_APP_DIR}
    local username=${2:-$DEFAULT_USER}
    
    log_info "Setting up application directory at $app_dir..."
    
    # Create directory structure
    mkdir -p "$app_dir"
    mkdir -p "$app_dir/logs"
    mkdir -p "$app_dir/results"
    mkdir -p "$app_dir/trades"
    
    # Set ownership
    chown -R "$username:$username" "$app_dir"
    
    log_info "Application directory setup complete"
}

# Create systemd service
create_systemd_service() {
    local service_name=${1:-$DEFAULT_SERVICE_NAME}
    local app_dir=${2:-$DEFAULT_APP_DIR}
    local username=${3:-$DEFAULT_USER}
    
    log_info "Creating systemd service $service_name..."
    
    cat > "/etc/systemd/system/$service_name.service" << EOF
[Unit]
Description=Okrin MT5 Trading Bot
After=docker.service
Requires=docker.service

[Service]
Type=oneshot
RemainAfterExit=yes
User=$username
Group=$username
WorkingDirectory=$app_dir
ExecStart=/usr/bin/docker compose --profile live up -d
ExecStop=/usr/bin/docker compose down
ExecReload=/usr/bin/docker compose restart
TimeoutStartSec=0
Restart=on-failure
RestartSec=10

[Install]
WantedBy=multi-user.target
EOF
    
    # Reload systemd and enable service
    systemctl daemon-reload
    systemctl enable "$service_name"
    
    log_info "Systemd service $service_name created and enabled"
}

# Create log rotation configuration
setup_log_rotation() {
    local app_dir=${1:-$DEFAULT_APP_DIR}
    
    log_info "Setting up log rotation..."
    
    cat > "/etc/logrotate.d/okrin-mt5" << EOF
$app_dir/logs/*.log {
    daily
    rotate 30
    compress
    delaycompress
    missingok
    notifempty
    copytruncate
    su $DEFAULT_USER $DEFAULT_USER
}

$app_dir/logs/*/*.json {
    daily
    rotate 30
    compress
    delaycompress
    missingok
    notifempty
    copytruncate
    su $DEFAULT_USER $DEFAULT_USER
}
EOF
    
    log_info "Log rotation configured"
}

# Create backup script
create_backup_script() {
    local app_dir=${1:-$DEFAULT_APP_DIR}
    
    log_info "Creating backup script..."
    
    cat > "$app_dir/backup.sh" << 'EOF'
#!/bin/bash

# Okrin MT5 Backup Script
BACKUP_DIR="/opt/okrin-mt5-backups"
APP_DIR="/opt/okrin-mt5"
DATE=$(date +%Y%m%d_%H%M%S)

# Create backup directory if it doesn't exist
mkdir -p "$BACKUP_DIR"

# Create backup
tar -czf "$BACKUP_DIR/okrin-mt5-backup-$DATE.tar.gz" \
    -C "$APP_DIR" \
    config.yaml \
    logs/ \
    results/ \
    trades/

# Keep only last 7 backups
cd "$BACKUP_DIR" || exit 1
ls -t okrin-mt5-backup-*.tar.gz | tail -n +8 | xargs -r rm

echo "Backup completed: okrin-mt5-backup-$DATE.tar.gz"
EOF
    
    chmod +x "$app_dir/backup.sh"
    chown "$DEFAULT_USER:$DEFAULT_USER" "$app_dir/backup.sh"
    
    # Add to crontab for daily backups
    (crontab -u "$DEFAULT_USER" -l 2>/dev/null; echo "0 2 * * * $app_dir/backup.sh") | crontab -u "$DEFAULT_USER" -
    
    log_info "Backup script created and scheduled"
}

# Main deployment function
deploy() {
    local app_dir=${1:-$DEFAULT_APP_DIR}
    local username=${2:-$DEFAULT_USER}
    local service_name=${3:-$DEFAULT_SERVICE_NAME}
    
    log_info "Starting Okrin MT5 deployment..."
    
    # Check if Docker is installed
    if ! command -v docker &> /dev/null; then
        install_docker
    else
        log_info "Docker is already installed"
    fi
    
    # Create user
    create_user "$username"
    
    # Setup application directory
    setup_app_dir "$app_dir" "$username"
    
    # Create systemd service
    create_systemd_service "$service_name" "$app_dir" "$username"
    
    # Setup log rotation
    setup_log_rotation "$app_dir"
    
    # Create backup script
    create_backup_script "$app_dir"
    
    log_info "Deployment completed successfully!"
    log_info ""
    log_info "Next steps:"
    log_info "1. Copy your project files to $app_dir"
    log_info "2. Configure your config.yaml file"
    log_info "3. Start the service with: systemctl start $service_name"
    log_info "4. Check status with: systemctl status $service_name"
    log_info "5. View logs with: journalctl -u $service_name -f"
}

# Parse command line arguments
while [[ $# -gt 0 ]]; do
    case $1 in
        --app-dir)
            APP_DIR="$2"
            shift 2
            ;;
        --user)
            USERNAME="$2"
            shift 2
            ;;
        --service-name)
            SERVICE_NAME="$2"
            shift 2
            ;;
        --help)
            echo "Usage: $0 [OPTIONS]"
            echo "Options:"
            echo "  --app-dir PATH       Application directory (default: $DEFAULT_APP_DIR)"
            echo "  --user USERNAME      Application user (default: $DEFAULT_USER)"
            echo "  --service-name NAME  Systemd service name (default: $DEFAULT_SERVICE_NAME)"
            echo "  --help               Show this help message"
            exit 0
            ;;
        *)
            log_error "Unknown option: $1"
            exit 1
            ;;
    esac
done

# Run deployment
check_root
deploy "${APP_DIR:-$DEFAULT_APP_DIR}" "${USERNAME:-$DEFAULT_USER}" "${SERVICE_NAME:-$DEFAULT_SERVICE_NAME}"