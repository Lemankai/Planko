#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
COMPOSE_FILE="$SCRIPT_DIR/docker-compose.yml"
BACKUP_DIR="$HOME/backups/planko"
LOG_FILE="$BACKUP_DIR/backup.log"
CRON_MARKER="# planko-backup"
CRON_JOB="0 3 * * * PATH=/usr/local/bin:/usr/bin:/bin \"$SCRIPT_DIR/backup.sh\" --run >> \"$LOG_FILE\" 2>&1 $CRON_MARKER"

run_backup() {
    mkdir -p "$BACKUP_DIR"

    if [ -f "$SCRIPT_DIR/.env" ]; then
        set -a
        # shellcheck source=/dev/null
        source "$SCRIPT_DIR/.env"
        set +a
    fi

    FILENAME="backup_$(date +%Y%m%d_%H%M%S).sql.gz"

    docker compose -f "$COMPOSE_FILE" exec -T postgres \
        pg_dump -U "$DB_USER" "$DB_NAME" \
        | gzip > "$BACKUP_DIR/$FILENAME"

    # Retain last 7 days
    find "$BACKUP_DIR" -name "*.sql.gz" -mtime +7 -delete

    echo "[$(date '+%Y-%m-%d %H:%M:%S')] OK — $FILENAME"
}

install_cron() {
    mkdir -p "$BACKUP_DIR"
    echo "Backup directory: $BACKUP_DIR"

    if crontab -l 2>/dev/null | grep -qF "$CRON_MARKER"; then
        echo "Cron job already installed — nothing to do."
        return
    fi

    (crontab -l 2>/dev/null; echo "$CRON_JOB") | crontab -
    echo "Cron job installed (runs daily at 03:00)."
    echo "Logs: $LOG_FILE"
}

uninstall_cron() {
    if ! crontab -l 2>/dev/null | grep -qF "$CRON_MARKER"; then
        echo "No cron job found — nothing to do."
        return
    fi

    crontab -l | grep -vF "$CRON_MARKER" | crontab -
    echo "Cron job removed. Backups in $BACKUP_DIR are untouched."
}

case "${1:-}" in
    --install)   install_cron ;;
    --uninstall) uninstall_cron ;;
    --run)       run_backup ;;
    *)
        echo "Usage: $(basename "$0") --install | --uninstall"
        echo ""
        echo "  --install    Create backup directory and register daily cron job (03:00)"
        echo "  --uninstall  Remove cron job (backups are NOT deleted)"
        exit 1
        ;;
esac
