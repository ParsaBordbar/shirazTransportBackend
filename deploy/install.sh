#!/usr/bin/env bash
#
# Swap a freshly built binary into place, restart the unit and roll back if
# /health does not answer. Runs on the server: deploy.sh pipes it over ssh,
# deploy-local.sh runs it directly. Not meant to be called by hand.
#
#   NEW_BIN  the binary to install       (default /tmp/shiraz-transport-api.new)
#   BIN      where the unit runs it from (default /usr/local/bin/shiraz-transport-api)
#   SERVICE  the systemd unit            (default shiraz-transport)
#   HEALTH_URL                           (default http://127.0.0.1:8080/api/v2/health)

set -euo pipefail

NEW_BIN="${NEW_BIN:-/tmp/shiraz-transport-api.new}"
BIN="${BIN:-/usr/local/bin/shiraz-transport-api}"
SERVICE="${SERVICE:-shiraz-transport}"
HEALTH_URL="${HEALTH_URL:-http://127.0.0.1:8080/api/v2/health}"

# Keep the running binary so a failed health check can roll straight back.
if [[ -f "$BIN" ]]; then
  sudo cp -f "$BIN" "$BIN.prev"
fi

sudo install -m 0755 -o root -g root "$NEW_BIN" "$BIN"
rm -f "$NEW_BIN"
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
if [[ -f "$BIN.prev" ]]; then
  sudo install -m 0755 -o root -g root "$BIN.prev" "$BIN"
  sudo systemctl restart "$SERVICE"
  echo "    rolled back to previous binary" >&2
fi
sudo journalctl -u "$SERVICE" -n 30 --no-pager >&2
exit 1
