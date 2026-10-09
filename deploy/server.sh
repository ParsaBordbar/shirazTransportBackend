#!/usr/bin/env bash
#
# Run the API on this machine under nohup. No systemd, no sudo: the process,
# its pid file and its log all live in run/ at the repo root.
#
#   ./deploy/server.sh deploy    test, build, restart, health-check; rolls back on failure
#   ./deploy/server.sh start     start the last built binary
#   ./deploy/server.sh stop
#   ./deploy/server.sh restart
#   ./deploy/server.sh status
#   ./deploy/server.sh logs      follow the log
#
# `git pull` runs `deploy` through deploy/hooks/post-merge once the clone has
#   git config core.hooksPath deploy/hooks
#   git config deploy.target local
#
# Configuration is shiraz-transport-api/.env, read by the app itself from its
# working directory. Needs Go at the go.mod version or newer.

set -euo pipefail

# An official Go in /usr/local/go beats the distro package in /usr/bin, which
# lags (Ubuntu 24.04 ships 1.22).
PATH="/usr/local/go/bin:$PATH:/usr/local/bin:$HOME/go/bin"

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
APP="$ROOT/shiraz-transport-api"
RUN="$ROOT/run"
BIN="$RUN/shiraz-transport-api"
PIDFILE="$RUN/app.pid"
LOG="$RUN/app.log"
mkdir -p "$RUN"

# Not `$(sed … | tail)` on its own: with pipefail a missing .env would fail the
# assignment and set -e would end the script before it could say why.
port=""
if [[ -f "$APP/.env" ]]; then
  port="$(sed -n 's/^PORT=//p' "$APP/.env" | tail -1 | tr -d "\"' \r")"
fi
HEALTH_URL="${DEPLOY_HEALTH_URL:-http://127.0.0.1:${port:-8080}/api/v2/health}"

running() { [[ -f "$PIDFILE" ]] && kill -0 "$(cat "$PIDFILE")" 2>/dev/null; }
healthy() { curl -fsS --max-time 2 "$HEALTH_URL" >/dev/null 2>&1; }

need_env() {
  if [[ ! -f "$APP/.env" ]]; then
    echo "server: $APP/.env is missing; cp $APP/.env.example $APP/.env and set OSM_URL" >&2
    exit 1
  fi
}

# Something else answering on the port (an old systemd unit, a stray run)
# would pass the health check for us while our process dies on bind.
need_free_port() {
  if ! running && healthy; then
    echo "server: something else already answers $HEALTH_URL; stop it first (ss -ltnp | grep ${port:-8080})" >&2
    exit 1
  fi
}

start() {
  if running; then
    echo "already running (pid $(cat "$PIDFILE"))"
    return 0
  fi
  need_env
  if [[ ! -x "$BIN" ]]; then
    echo "server: nothing built yet; run ./deploy/server.sh deploy" >&2
    exit 1
  fi
  need_free_port

  # Keep one previous log; the request logger would otherwise grow it forever.
  if [[ -f "$LOG" ]] && (( $(wc -c <"$LOG") > 50 * 1024 * 1024 )); then
    mv -f "$LOG" "$LOG.1"
  fi

  # setsid puts the app in its own session, so neither closing the ssh session
  # nor a Ctrl-C during `git pull` reaches it. The app reads .env from its
  # working directory, hence the cd.
  local detach=()
  command -v setsid >/dev/null && detach=(setsid)
  (cd "$APP" && exec ${detach[@]+"${detach[@]}"} nohup "$BIN" >>"$LOG" 2>&1 </dev/null) &
  echo $! >"$PIDFILE"
  echo "started (pid $!, log $LOG)"
}

stop() {
  if ! running; then
    rm -f "$PIDFILE"
    echo "not running"
    return 0
  fi
  local pid; pid="$(cat "$PIDFILE")"
  kill -TERM "$pid"
  # main.go drains in-flight requests for up to 10s on SIGTERM.
  for _ in $(seq 1 15); do
    kill -0 "$pid" 2>/dev/null || break
    sleep 1
  done
  kill -0 "$pid" 2>/dev/null && kill -KILL "$pid"
  rm -f "$PIDFILE"
  echo "stopped (pid $pid)"
}

wait_healthy() {
  # The listener binds before the Nominatim cache warms, so /health answers
  # within a second or two; 15 tries is generous, not optimistic.
  for i in $(seq 1 15); do
    if ! running; then
      return 1
    fi
    if healthy; then
      echo "healthy after ${i}s"
      return 0
    fi
    sleep 1
  done
  return 1
}

deploy() {
  # Refuse before building or stopping anything, so a deploy that cannot start
  # the new process never takes down the old one.
  need_env
  need_free_port

  if ! command -v go >/dev/null; then
    echo "server: go not found; install it from https://go.dev/dl/ into /usr/local/go" >&2
    exit 1
  fi

  # Build only from what is on disk, so a server with no route to
  # proxy.golang.org fails fast instead of hanging at "go: downloading".
  # vendor/ holds every module; GOPROXY=off still lets an older go switch to a
  # newer toolchain already in the module cache, it only stops a fetch.
  export GOFLAGS=-mod=vendor GOPROXY=off

  local need goversion
  need="$(sed -n 's/^go //p' "$APP/go.mod")"
  if ! goversion="$(cd "$APP" && go env GOVERSION 2>&1)"; then
    echo "$goversion" >&2
    echo "server: go.mod needs Go $need; $(command -v go) is older and no newer toolchain is cached." >&2
    echo "server: install go$need or newer from https://go.dev/dl/ into /usr/local/go" >&2
    exit 1
  fi

  # store.Build validates the dataset invariants, so a bad station JSON stops
  # here and the running process is never touched.
  echo "==> go test ./...  ($goversion)"
  (cd "$APP" && go test ./...)

  local version
  version="$(git -C "$ROOT" describe --tags --always --dirty 2>/dev/null || echo unknown)"
  echo "==> building $version"
  (cd "$APP" && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$BIN.new" ./cmd/main.go)

  echo "==> restarting"
  [[ -f "$BIN" ]] && cp -f "$BIN" "$BIN.prev"
  stop
  mv -f "$BIN.new" "$BIN"
  start

  if wait_healthy; then
    echo "==> deployed $version"
    return 0
  fi

  echo "==> health check failed — last log lines:" >&2
  tail -n 20 "$LOG" >&2
  if [[ -f "$BIN.prev" ]]; then
    echo "==> rolling back to the previous binary" >&2
    stop >/dev/null
    mv -f "$BIN.prev" "$BIN"
    start
    wait_healthy || echo "==> the previous binary is not healthy either; see $LOG" >&2
  fi
  exit 1
}

case "${1:-}" in
  deploy)  deploy ;;
  start)   start; wait_healthy || { echo "not healthy; see $LOG" >&2; exit 1; } ;;
  stop)    stop ;;
  restart) stop; start; wait_healthy || { echo "not healthy; see $LOG" >&2; exit 1; } ;;
  status)
    if running; then
      echo "running (pid $(cat "$PIDFILE"))"
      healthy && echo "healthy: $HEALTH_URL" || echo "NOT answering $HEALTH_URL"
    else
      echo "not running"
      exit 1
    fi
    ;;
  logs)    tail -n 50 -F "$LOG" ;;
  *)
    sed -n '3,12p' "$0" | sed 's/^# \{0,1\}//'
    exit 64
    ;;
esac
