#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")" && pwd)"
cd "$ROOT_DIR"

PID_FILE="$ROOT_DIR/main.pid"
LOG_FILE="$ROOT_DIR/main.log"

# 先走 stop：停 main.pid，并 kill -9 占用 config.yaml http 端口的进程
"$ROOT_DIR/stop.sh"

nohup go run main.go >>"$LOG_FILE" 2>&1 &
NEW_PID=$!
echo "$NEW_PID" >"$PID_FILE"
echo "started pid=$NEW_PID, log=$LOG_FILE"
