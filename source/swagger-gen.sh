#!/usr/bin/env bash
set -e

cd "$(dirname "$0")/backend"

export PATH="$(go env GOPATH)/bin:$PATH"

if ! command -v swag &>/dev/null; then
  echo "Installing swag..."
  go install github.com/swaggo/swag/cmd/swag@latest
fi

swag init \
  --parseDependency \
  --parseInternal \
  -d ./cmd/server,./internal/handler,./internal/domain/models,./internal/service \
  -g main.go \
  -o ./docs \
  --outputTypes go,json,yaml

echo "Done: backend/docs/swagger.json"
