#!/usr/bin/env bash
#
# Build a static Linux binary and swap it into a VPS running the
# shiraz-transport systemd unit.
#
#   ./deploy/deploy.sh user@host
#   DEPLOY_ARCH=arm64 ./deploy/deploy.sh user@host
#
# The JSON datasets are compiled in with go:embed, so the binary is the whole
# deploy — there is nothing else to copy and a data change means a rebuild.

set -euo pipefail

TARGET="${1:-${DEPLOY_TARGET:-}}"
if [[ -z "$TARGET" ]]; then
  echo "usage: $0 user@host   (or set DEPLOY_TARGET)" >&2
  exit 64
fi

ARCH="${DEPLOY_ARCH:-amd64}"        # arm64 for Ampere/Graviton/Pi
SERVICE="${DEPLOY_SERVICE:-shiraz-transport}"
REMOTE_BIN="${DEPLOY_BIN:-/usr/local/bin/shiraz-transport-api}"
HEALTH_URL="${DEPLOY_HEALTH_URL:-http://127.0.0.1:8080/api/v2/health}"

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
STAGE="$(mktemp -d)"
trap 'rm -rf "$STAGE"' EXIT

# --- Gate on the test suite ------------------------------------------------
# store.Build validates the dataset invariants, so a hand-edited station JSON
# fails here rather than on the server at startup, where it aborts the process.
echo "==> go test ./..."
(cd "$REPO_ROOT/shiraz-transport-api" && go test ./...)

# --- Build -----------------------------------------------------------------
# CGO off => a truly static binary, so the server needs no matching libc.
# -trimpath strips local paths out of the panic traces.
VERSION="$(git -C "$REPO_ROOT" describe --tags --always --dirty 2>/dev/null || echo unknown)"
echo "==> building linux/$ARCH ($VERSION)"
(cd "$REPO_ROOT/shiraz-transport-api" && \
  CGO_ENABLED=0 GOOS=linux GOARCH="$ARCH" \
  go build -trimpath -ldflags="-s -w" -o "$STAGE/shiraz-transport-api" ./cmd/main.go)

ls -lh "$STAGE/shiraz-transport-api" | awk '{print "    " $5, $9}'

# --- Ship ------------------------------------------------------------------
# Upload beside the live binary first. The swap is then a rename on the same
# filesystem, which is atomic — no window where the path is half-written.
echo "==> uploading to $TARGET"
scp -q "$STAGE/shiraz-transport-api" "$TARGET:/tmp/shiraz-transport-api.new"

echo "==> installing and restarting $SERVICE"
ssh "$TARGET" REMOTE_BIN="$REMOTE_BIN" SERVICE="$SERVICE" HEALTH_URL="$HEALTH_URL" 'bash -euo pipefail -s' <<'REMOTE'
  # Keep the running binary so a failed health check can roll straight back.
  if [[ -f "$REMOTE_BIN" ]]; then
    sudo cp -f "$REMOTE_BIN" "$REMOTE_BIN.prev"
  fi

  sudo install -m 0755 -o root -g root /tmp/shiraz-transport-api.new "$REMOTE_BIN"
  rm -f /tmp/shiraz-transport-api.new
  sudo systemctl restart "$SERVICE"

  # The listener binds before the Nominatim cache warms, so /health answers
  # within a second or two; 15 tries is generous, not optimistic.
  for i in $(seq 1 15); do
    if curl -fsS --max-time 2 "$HEALTH_URL" >/dev/null 2>&1; then
      echo "    healthy after ${i}s"
      exit 0
    fi
    sleep 1
  done

  echo "    health check failed — rolling back" >&2
  if [[ -f "$REMOTE_BIN.prev" ]]; then
    sudo install -m 0755 -o root -g root "$REMOTE_BIN.prev" "$REMOTE_BIN"
    sudo systemctl restart "$SERVICE"
    echo "    rolled back to previous binary" >&2
  fi
  sudo journalctl -u "$SERVICE" -n 30 --no-pager >&2
  exit 1
REMOTE

echo "==> deployed $VERSION to $TARGET"
