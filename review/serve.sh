#!/usr/bin/env bash
# Cleor Review Center — local development server
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

PORT="${PORT:-8080}"
BIN="$ROOT/bin/cleor-review"
PROJECTS_DIR="$ROOT/projects"

SERVER_PID=""
SHUTTING_DOWN=0

port_in_use() {
  if command -v ss >/dev/null 2>&1; then
    ss -tlnH 2>/dev/null | awk '{print $4}' | grep -qE ":${PORT}$"
    return $?
  fi
  if command -v lsof >/dev/null 2>&1; then
    lsof -iTCP:"$PORT" -sTCP:LISTEN -t >/dev/null 2>&1
    return $?
  fi
  return 1
}

cleanup() {
  if [[ "$SHUTTING_DOWN" -eq 1 ]]; then
    return
  fi
  SHUTTING_DOWN=1

  echo ""
  if [[ -n "$SERVER_PID" ]] && kill -0 "$SERVER_PID" 2>/dev/null; then
    echo "Stopping Cleor Review Center (PID $SERVER_PID)..."
    kill -TERM "$SERVER_PID" 2>/dev/null || true
    for _ in $(seq 1 50); do
      if ! kill -0 "$SERVER_PID" 2>/dev/null; then
        break
      fi
      sleep 0.1
    done
    if kill -0 "$SERVER_PID" 2>/dev/null; then
      kill -KILL "$SERVER_PID" 2>/dev/null || true
    fi
    wait "$SERVER_PID" 2>/dev/null || true
  fi

  if port_in_use; then
    echo "Warning: port $PORT may still be in use. Try: pkill -f cleor-review"
  else
    echo "Port $PORT released."
  fi
  echo "Cleor Review Center stopped."
}

trap cleanup INT TERM EXIT

if [[ ! -x "$BIN" ]]; then
  echo "Building cleor-review..."
  if ! make build >/dev/null 2>&1; then
    echo "Build failed. Run: make build"
    exit 1
  fi
fi

if port_in_use; then
  echo ""
  echo "Error: port $PORT is already in use."
  echo ""
  echo "  Stop the existing server:  pkill -f cleor-review"
  echo "  Or use another port:       PORT=8081 ./review/serve.sh"
  echo ""
  trap - EXIT
  exit 1
fi

echo ""
echo "┌──────────────────────────────────────────────────────────┐"
echo "│  Cleor Review Center                                     │"
echo "├──────────────────────────────────────────────────────────┤"
echo "│  Local URL:   http://localhost:${PORT}/review/"
echo "│  Projects:    ${PROJECTS_DIR}"
echo "│  Stop server: Ctrl+C                                     │"
echo "└──────────────────────────────────────────────────────────┘"
echo ""

"$BIN" -port "$PORT" -quiet &
SERVER_PID=$!

if ! kill -0 "$SERVER_PID" 2>/dev/null; then
  echo "Failed to start cleor-review."
  trap - EXIT
  exit 1
fi

echo "Server running (PID $SERVER_PID)."
echo ""

wait "$SERVER_PID" 2>/dev/null || true
EXIT_CODE=$?

if [[ "$SHUTTING_DOWN" -eq 0 ]]; then
  echo ""
  echo "Server exited with code $EXIT_CODE."
fi

trap - EXIT
exit "$EXIT_CODE"
