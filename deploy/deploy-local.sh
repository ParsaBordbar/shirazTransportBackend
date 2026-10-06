#!/usr/bin/env bash
#
# Build and install on this machine — for a server that deploys by pulling.
#
#   ./deploy/deploy-local.sh
#
# post-merge runs it after every `git pull` that touches the API when the
# clone is set up with `git config deploy.target local`. Needs Go (the version
# go.mod names, or newer) on the server, and sudo for the install and restart.

set -euo pipefail

PATH="$PATH:/usr/local/go/bin:/usr/local/bin:$HOME/go/bin"

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

# Environment first, then this clone's git config, then the defaults that match
# deploy/shiraz-transport.service. A server whose unit predates the rename sets
#   git config deploy.service shiraz-metro-api
#   git config deploy.bin /usr/local/bin/shiraz-metro-api
setting() { git -C "$REPO_ROOT" config --get "deploy.$1" || echo "$2"; }
SERVICE="${DEPLOY_SERVICE:-$(setting service shiraz-transport)}"
BIN="${DEPLOY_BIN:-$(setting bin /usr/local/bin/shiraz-transport-api)}"
HEALTH_URL="${DEPLOY_HEALTH_URL:-$(setting healthurl http://127.0.0.1:8080/api/v2/health)}"

STAGE="$(mktemp -d)"
trap 'rm -rf "$STAGE"' EXIT

if ! command -v go >/dev/null; then
  echo "deploy-local: go not found; install it from https://go.dev/dl/ into /usr/local/go" >&2
  exit 1
fi

# Build only from what is on disk. vendor/ holds every module and the toolchain
# is the installed one, so a server with no route to proxy.golang.org fails
# fast with a reason instead of hanging at "go: downloading".
export GOFLAGS=-mod=vendor GOTOOLCHAIN=local GOPROXY=off

# --- Gate on the test suite ------------------------------------------------
# store.Build validates the dataset invariants, so a bad station JSON stops
# here and the running binary is never touched.
echo "==> go test ./...  ($(go env GOVERSION))"
(cd "$REPO_ROOT/shiraz-transport-api" && go test ./...)

# --- Build -----------------------------------------------------------------
VERSION="$(git -C "$REPO_ROOT" describe --tags --always --dirty 2>/dev/null || echo unknown)"
echo "==> building $VERSION"
(cd "$REPO_ROOT/shiraz-transport-api" && \
  CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$STAGE/shiraz-transport-api" ./cmd/main.go)

# --- Install ---------------------------------------------------------------
echo "==> installing and restarting $SERVICE"
NEW_BIN="$STAGE/shiraz-transport-api" BIN="$BIN" SERVICE="$SERVICE" HEALTH_URL="$HEALTH_URL" \
  bash "$REPO_ROOT/deploy/install.sh"

echo "==> deployed $VERSION"
