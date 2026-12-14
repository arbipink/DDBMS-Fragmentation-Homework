#!/usr/bin/env bash
set -euo pipefail

GO_PID=""
CLEANED_UP=0

cleanup() {
  if [[ "${CLEANED_UP}" -eq 1 ]]; then
    return
  fi
  CLEANED_UP=1

  echo ""
  echo "Stopping application and removing Podman containers + volumes..."

  if [[ -n "${GO_PID}" ]] && kill -0 "${GO_PID}" 2>/dev/null; then
    kill -TERM "${GO_PID}" 2>/dev/null || true
    wait "${GO_PID}" 2>/dev/null || true
  fi

  pkill -P $$ 2>/dev/null || true

  podman compose down -v
  echo "Cleaned up everything."
}

trap cleanup INT TERM

echo "Starting Podman containers..."
podman compose up -d

echo "Waiting 5 seconds for PostgreSQL to initialize..."
sleep 5

echo "Applying SQL scripts..."
podman exec -i ddbms-fragmentation-homework-coordinator-1 psql -U postgres -d ticketing < ./init/01-ticketing.sql
podman exec -i ddbms-fragmentation-homework-coordinator-1 psql -U postgres -d ticketing < ./init/02-seed.sql

echo "Tidying Go modules..."
go mod tidy

echo "Starting Go application (press Ctrl+C to stop and clean up)..."
go run . &
GO_PID=$!

wait "${GO_PID}" || true
cleanup
