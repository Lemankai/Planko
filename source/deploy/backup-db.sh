#!/usr/bin/env bash
# backup-db.sh — backup bazy PostgreSQL z rotacją.
#
# Uruchamiasz jako użytkownik aplikacji (np. 'planko'). Czyta dane dostępowe
# z /opt/<app>/config/.env. Wykrywa <app> z lokalizacji skryptu.
#
# Harmonogram (cron użytkownika planko — `crontab -e`):
#   0 3 * * * /opt/planko/repo/deploy/backup-db.sh >> /opt/planko/logs/backup.log 2>&1
#
# Retencja: 7 backupów dziennych, 4 tygodniowe (z niedzieli).

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
APP_HOME="$(dirname "$(dirname "$SCRIPT_DIR")")"   # /opt/<app> (deploy/ jest w repo/)
APP="$(basename "$APP_HOME")"
CONFIG="$APP_HOME/config/.env"
BACKUP_DIR="$APP_HOME/backups/db"

# shellcheck disable=SC1090
set -a; source "$CONFIG"; set +a

TIMESTAMP="$(date +%Y%m%d-%H%M%S)"
DAY_OF_WEEK="$(date +%u)"   # 1=pon ... 7=niedz
mkdir -p "$BACKUP_DIR/daily" "$BACKUP_DIR/weekly"
BACKUP_FILE="$BACKUP_DIR/daily/$APP-$TIMESTAMP.sql.gz"

echo "[$(date +%H:%M:%S)] Backup: $BACKUP_FILE"
PGPASSWORD="$DB_PASSWORD" pg_dump \
    -h "${DB_HOST:-127.0.0.1}" -p "${DB_PORT:-5432}" \
    -U "$DB_USER" "$DB_NAME" | gzip > "$BACKUP_FILE"
echo "[$(date +%H:%M:%S)] Gotowe: $(du -sh "$BACKUP_FILE" | cut -f1)"

# Kopia tygodniowa w niedzielę.
if [[ "$DAY_OF_WEEK" == "7" ]]; then
    WEEKLY_FILE="$BACKUP_DIR/weekly/$APP-week-$(date +%Y%W).sql.gz"
    cp "$BACKUP_FILE" "$WEEKLY_FILE"
    echo "[$(date +%H:%M:%S)] Kopia tygodniowa: $WEEKLY_FILE"
fi

# Rotacja: 7 dziennych, 4 tygodniowe.
ls -t "$BACKUP_DIR/daily/"*.sql.gz  2>/dev/null | tail -n +8 | xargs -r rm -f
ls -t "$BACKUP_DIR/weekly/"*.sql.gz 2>/dev/null | tail -n +5 | xargs -r rm -f
echo "[$(date +%H:%M:%S)] Rotacja zakończona"
