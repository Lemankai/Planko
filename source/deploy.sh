#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$SCRIPT_DIR"

# --- Pre-flight checks ---

if [ ! -f .env ]; then
    echo "ERROR: .env file not found in $SCRIPT_DIR" >&2
    exit 1
fi

set -a
# shellcheck source=.env
source .env
set +a

if [ -z "${DOMAIN:-}" ]; then
    echo "ERROR: DOMAIN variable is not set in .env" >&2
    exit 1
fi

if ! command -v docker &>/dev/null; then
    echo "ERROR: docker command not found" >&2
    exit 1
fi

if ! docker compose version &>/dev/null; then
    echo "ERROR: docker compose plugin not available" >&2
    exit 1
fi

# --- Deploy ---

echo "Planko deploy starting — domain: $DOMAIN"

git pull --ff-only

docker compose -f docker-compose.prod.yml up -d --build --remove-orphans

# --- Health check ---

MAX_ATTEMPTS=20
ATTEMPT=0

until docker compose -f docker-compose.prod.yml exec -T backend wget -q -O /dev/null http://localhost:8080/api/v1/health; do
    ATTEMPT=$((ATTEMPT + 1))
    if [ "$ATTEMPT" -ge "$MAX_ATTEMPTS" ]; then
        echo "Health check failed after 60s" >&2
        exit 1
    fi
    echo "Health check attempt $ATTEMPT/$MAX_ATTEMPTS — retrying in 3s..."
    sleep 3
done

echo "Deploy complete. Planko running at https://$DOMAIN"
