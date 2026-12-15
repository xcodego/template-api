#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")" && pwd)"
cd "$ROOT_DIR"

PID_FILE="$ROOT_DIR/main.pid"
CONFIG_FILE="$ROOT_DIR/config/config.yaml"

kill_pid() {
  local pid="$1"
  if [[ -z "$pid" ]] || ! kill -0 "$pid" 2>/dev/null; then
    return 0
  fi
  echo "stopping pid=$pid"
  kill "$pid" 2>/dev/null || true
  for _ in $(seq 1 20); do
    if ! kill -0 "$pid" 2>/dev/null; then
      echo "stopped pid=$pid"
      return 0
    fi
    sleep 0.2
  done
  echo "force killing pid=$pid"
  kill -9 "$pid" 2>/dev/null || true
}

# 先按 main.pid 停进程
if [[ -f "$PID_FILE" ]]; then
  OLD_PID="$(tr -d '[:space:]' < "$PID_FILE")"
  if [[ -n "$OLD_PID" ]]; then
    kill_pid "$OLD_PID"
  fi
  rm -f "$PID_FILE"
else
  echo "no pid file: $PID_FILE"
fi

# 再按 config.yaml 的 http 端口清理占用进程
if [[ ! -f "$CONFIG_FILE" ]]; then
  echo "config not found: $CONFIG_FILE"
  exit 0
fi

PORT="$(awk -F: '/^[[:space:]]*http:[[:space:]]*/ { gsub(/[[:space:]]/, "", $2); print $2; exit }' "$CONFIG_FILE")"
if [[ -z "$PORT" ]]; then
  echo "http port not found in $CONFIG_FILE"
  exit 0
fi

echo "checking port $PORT"

PIDS=""
if command -v lsof >/dev/null 2>&1; then
  PIDS="$(lsof -tiTCP:"$PORT" -sTCP:LISTEN 2>/dev/null || true)"
elif command -v ss >/dev/null 2>&1; then
  PIDS="$(ss -lptn "sport = :$PORT" 2>/dev/null | sed -n 's/.*pid=\([0-9]\+\).*/\1/p' | sort -u || true)"
elif command -v fuser >/dev/null 2>&1; then
  PIDS="$(fuser -n tcp "$PORT" 2>/dev/null | tr -s ' ' '\n' | grep -E '^[0-9]+$' || true)"
fi

if [[ -z "${PIDS//[[:space:]]/}" ]]; then
  echo "no process listening on port $PORT"
  exit 0
fi

for pid in $PIDS; do
  echo "kill -9 port=$PORT pid=$pid"
  kill -9 "$pid" 2>/dev/null || true
done
echo "port $PORT cleared"
