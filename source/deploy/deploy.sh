#!/usr/bin/env bash
# deploy.sh — zero-downtime blue-green deploy dla Planko (natywnie, bez Dockera).
#
# Uruchamiasz jako użytkownik aplikacji (np. 'planko'), z katalogu repo:
#   ./deploy/deploy.sh                  # wdroż gałąź master
#   ./deploy/deploy.sh feature/xyz      # wdroż konkretną gałąź
#   ./deploy/deploy.sh --skip-tests     # pomiń testy (tylko awaryjnie!)
#   ./deploy/deploy.sh --rollback       # przywróć poprzednią wersję
#
# Jak działa blue-green:
#   - dwa sloty backendu (blue/green) na dwóch portach; aktywny jest tylko jeden
#   - deploy buduje i startuje NIEAKTYWNY slot obok działającego
#   - backend migruje bazę przy starcie (golang-migrate, idempotentnie)
#   - po pozytywnym healthchecku przełączamy Caddy na nowy slot i gasimy stary
#   - frontend to pliki statyczne serwowane przez Caddy; przełączamy symlink 'current'

set -euo pipefail

# ─── Wykrywanie ścieżek z lokalizacji skryptu (layout: /opt/<app>/repo/deploy) ──
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"     # repo = katalog nad deploy/
APP_HOME="$(dirname "$REPO_DIR")"            # /opt/<app>
APP="$(basename "$APP_HOME")"                # <app>, np. planko

BIN_DIR="$APP_HOME/bin"
FRONTEND_DIR="$APP_HOME/frontend"
CONFIG_DIR="$APP_HOME/config"
CONFIG="$CONFIG_DIR/.env"
LOG_DIR="$APP_HOME/logs"
CADDY_SNIPPET="$APP_HOME/caddy/$APP.caddy"

BLUE_PORT="$(grep -oP 'PORT=\K[0-9]+' "$CONFIG_DIR/.env.blue")"
GREEN_PORT="$(grep -oP 'PORT=\K[0-9]+' "$CONFIG_DIR/.env.green")"

SKIP_TESTS=false
ROLLBACK=false
BRANCH="master"

export CGO_ENABLED=0
export PATH="$PATH:/usr/local/go/bin"

# ─── Argumenty ────────────────────────────────────────────────────────────────
for arg in "$@"; do
    case "$arg" in
        --skip-tests) SKIP_TESTS=true ;;
        --rollback)   ROLLBACK=true ;;
        --*)          echo "Nieznana flaga: $arg"; exit 1 ;;
        *)            BRANCH="$arg" ;;
    esac
done

# ─── Logowanie ───────────────────────────────────────────────────────────────
mkdir -p "$LOG_DIR"
LOG_FILE="$LOG_DIR/deploy-$(date +%Y%m%d-%H%M%S).log"
exec > >(tee -a "$LOG_FILE") 2>&1
log() { echo "[$(date +%H:%M:%S)] $*"; }
die() { log "BŁĄD: $*"; exit 1; }

# ─── Wczytaj konfigurację (potrzebny token przed git fetch) ───────────────────
# set -a sprawia, że zmienne trafiają do środowiska procesów potomnych.
# shellcheck disable=SC1090
set -a; source "$CONFIG"; set +a

# ─── Który slot jest teraz aktywny? (po stanie usług, nie po pliku Caddy) ──────
detect_active() {
    if systemctl is-active --quiet "$APP-blue"; then
        echo "blue $BLUE_PORT"
    elif systemctl is-active --quiet "$APP-green"; then
        echo "green $GREEN_PORT"
    else
        echo "none 0"
    fi
}

healthcheck() {   # $1=port  — czeka aż backend odpowie 200 na /api/v1/health
    local port="$1" i
    for i in $(seq 1 30); do
        if curl -sf "http://localhost:$port/api/v1/health" >/dev/null 2>&1; then
            log "Instancja zdrowa na :$port (po ${i}s)"
            return 0
        fi
        sleep 1
    done
    return 1
}

switch_caddy() {  # $1=port docelowy — przełącz upstream w snippetcie i przeładuj Caddy
    local port="$1"
    sed -i -E "s#(reverse_proxy localhost:)[0-9]+#\1$port#" "$CADDY_SNIPPET"
    sudo systemctl reload caddy
    log "Caddy kieruje teraz na :$port"
}

# ─── ROLLBACK ─────────────────────────────────────────────────────────────────
if [[ "$ROLLBACK" == true ]]; then
    log "=== ROLLBACK ==="
    read -r ACTIVE_SLOT ACTIVE_PORT <<<"$(detect_active)"
    [[ "$ACTIVE_SLOT" == "none" ]] && die "Nic nie jest aktywne — nie ma czego cofać"

    if [[ "$ACTIVE_SLOT" == "blue" ]]; then
        PREV_SLOT="green"; PREV_PORT="$GREEN_PORT"
    else
        PREV_SLOT="blue";  PREV_PORT="$BLUE_PORT"
    fi
    [[ -x "$BIN_DIR/$APP-$PREV_SLOT" ]] || die "Brak binarki poprzedniego slotu ($APP-$PREV_SLOT) — nie ma do czego wrócić"

    log "Wracam z $ACTIVE_SLOT (:$ACTIVE_PORT) do $PREV_SLOT (:$PREV_PORT)"
    sudo systemctl reset-failed "$APP-$PREV_SLOT" 2>/dev/null || true
    sudo systemctl restart "$APP-$PREV_SLOT"
    healthcheck "$PREV_PORT" || die "Poprzednia wersja nie wstała — rollback przerwany"

    switch_caddy "$PREV_PORT"
    sudo systemctl stop "$APP-$ACTIVE_SLOT"
    sudo systemctl enable  "$APP-$PREV_SLOT"   2>/dev/null || true
    sudo systemctl disable "$APP-$ACTIVE_SLOT" 2>/dev/null || true

    # Przywróć poprzedni build frontendu (drugi od końca).
    PREV_BUILD="$(ls -t "$FRONTEND_DIR/builds/" 2>/dev/null | sed -n '2p' || true)"
    if [[ -n "$PREV_BUILD" ]]; then
        ln -sfn "$FRONTEND_DIR/builds/$PREV_BUILD" "$FRONTEND_DIR/current"
        log "Frontend przywrócony do $PREV_BUILD"
    fi
    log "Rollback zakończony."
    exit 0
fi

# ─── DEPLOY ───────────────────────────────────────────────────────────────────
log "=== DEPLOY: branch=$BRANCH skip-tests=$SKIP_TESTS app=$APP ==="

read -r ACTIVE_SLOT ACTIVE_PORT <<<"$(detect_active)"
if [[ "$ACTIVE_SLOT" == "blue" ]]; then
    TARGET_SLOT="green"; TARGET_PORT="$GREEN_PORT"
else
    # gdy aktywny jest green LUB nic nie działa (pierwszy deploy) → celuj w blue
    TARGET_SLOT="blue";  TARGET_PORT="$BLUE_PORT"
fi
TARGET_BIN="$BIN_DIR/$APP-$TARGET_SLOT"
log "Aktywny: $ACTIVE_SLOT (:$ACTIVE_PORT) → wdrażam slot $TARGET_SLOT (:$TARGET_PORT)"

# ─── Faza 1: pobranie kodu ────────────────────────────────────────────────────
log "--- Faza 1: pobieram kod"
[[ -d "$REPO_DIR/.git" ]] || die "$REPO_DIR nie jest repozytorium git (sklonuj je najpierw — zob. DEPLOY.md)"
[[ -n "${GITLAB_TOKEN:-}" ]] || die "GITLAB_TOKEN nie ustawiony w $CONFIG"
cd "$REPO_DIR"

# Wstrzyknij token do URL-a origin (działa niezależnie od HOME i credential store).
# Najpierw zdejmij ewentualne stare dane logowania z URL-a, potem wstaw aktualne.
BASE="$(git remote get-url origin | sed -E 's#^https://([^@/]+@)?##')"
git remote set-url origin "https://${GITLAB_TOKEN_USER:-oauth2}:${GITLAB_TOKEN}@${BASE}"

git fetch origin --prune
git checkout "$BRANCH"
git reset --hard "origin/$BRANCH"
COMMIT="$(git rev-parse --short HEAD)"
log "Wersja: $COMMIT (gałąź $BRANCH)"

# ─── Faza 2: build backendu ──────────────────────────────────────────────────
log "--- Faza 2: buduję backend"
cd "$REPO_DIR/backend"
go build -o "$TARGET_BIN" ./cmd/server
log "Binarka backendu: $TARGET_BIN"

# ─── Faza 3: build frontendu ─────────────────────────────────────────────────
log "--- Faza 3: buduję frontend"
cd "$REPO_DIR/frontend"
npm ci --no-audit --no-fund
npx ng build --configuration=production
# Angular wypluwa pliki do dist/<projekt>/browser — znajdź to katalogiem 'browser'.
BUILD_SRC="$(find dist -maxdepth 2 -type d -name browser | head -1)"
[[ -n "$BUILD_SRC" ]] || die "Nie znaleziono katalogu builda (dist/*/browser)"
BUILD_DIR="$FRONTEND_DIR/builds/$(date +%Y%m%d-%H%M%S)-$COMMIT"
mkdir -p "$BUILD_DIR"
cp -r "$BUILD_SRC"/* "$BUILD_DIR/"
chmod -R a+rX "$BUILD_DIR"     # Caddy (user 'caddy') musi móc czytać statyki
log "Build frontendu: $BUILD_DIR"

# ─── Faza 4: testy ────────────────────────────────────────────────────────────
if [[ "$SKIP_TESTS" == false ]]; then
    log "--- Faza 4: testy backendu"
    cd "$REPO_DIR/backend"
    go test ./... -count=1 -timeout 180s || die "Testy nie przeszły — przerywam deploy"
    log "Testy OK"
else
    log "--- Faza 4: testy POMINIĘTE (--skip-tests)"
fi

# ─── Faza 5: start nowego slotu (tu backend zmigruje bazę) ────────────────────
log "--- Faza 5: startuję slot $TARGET_SLOT na :$TARGET_PORT"
sudo systemctl reset-failed "$APP-$TARGET_SLOT" 2>/dev/null || true
sudo systemctl restart "$APP-$TARGET_SLOT"

if ! healthcheck "$TARGET_PORT"; then
    log "=== Log usługi $APP-$TARGET_SLOT (ostatnie 50 linii) ==="
    journalctl -u "$APP-$TARGET_SLOT" -n 50 --no-pager || true
    sudo systemctl stop "$APP-$TARGET_SLOT"
    die "Nowy slot nie przeszedł healthchecku — stary slot dalej obsługuje ruch"
fi

# ─── Faza 6: przełączenie Caddy na nowy slot ──────────────────────────────────
log "--- Faza 6: przełączam Caddy"
switch_caddy "$TARGET_PORT"

# ─── Faza 7: wygaszenie starego slotu ─────────────────────────────────────────
if [[ "$ACTIVE_SLOT" != "none" ]]; then
    log "--- Faza 7: zatrzymuję stary slot ($ACTIVE_SLOT)"
    sudo systemctl stop "$APP-$ACTIVE_SLOT"
    sudo systemctl disable "$APP-$ACTIVE_SLOT" 2>/dev/null || true
fi
# Aktywny slot startuje przy reboocie; nieaktywny nie.
sudo systemctl enable "$APP-$TARGET_SLOT" 2>/dev/null || true

# ─── Faza 8: przełączenie frontendu + sprzątanie ──────────────────────────────
log "--- Faza 8: przełączam symlink frontendu"
ln -sfn "$BUILD_DIR" "$FRONTEND_DIR/current"
# Zostaw 3 ostatnie buildy frontendu.
ls -t "$FRONTEND_DIR/builds/" | tail -n +4 | while read -r old; do
    rm -rf "$FRONTEND_DIR/builds/${old:?}"
done

# ─── Faza 9: weryfikacja publiczna (best-effort) ──────────────────────────────
DOMAIN="$(awk 'NR==1{print $1}' "$CADDY_SNIPPET")"
if [[ "$DOMAIN" != *twojadomena.pl* ]]; then
    log "--- Faza 9: sprawdzam https://$DOMAIN/api/v1/health"
    sleep 2
    curl -sf "https://$DOMAIN/api/v1/health" >/dev/null 2>&1 \
        && log "Publiczny healthcheck OK" \
        || log "UWAGA: publiczny healthcheck nie odpowiedział (sprawdź DNS/certyfikat)"
fi

log "=== DEPLOY ZAKOŃCZONY: $COMMIT → slot $TARGET_SLOT (:$TARGET_PORT) ==="
log "Log: $LOG_FILE"
