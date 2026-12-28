#!/bin/bash
# Copyright 2026 hf-pulse Contributors
# Licensed under the Apache License, Version 2.0 (the "License");

set -euo pipefail

TMPDIR_E2E=$(mktemp -d)
DB_FILE="$TMPDIR_E2E/frontend_e2e.db"
PORT=18082
API_URL="http://127.0.0.1:${PORT}"

cleanup() {
  if [ -n "${API_PID:-}" ]; then
    kill "$API_PID" 2>/dev/null || true
    wait "$API_PID" 2>/dev/null || true
  fi
  rm -rf "$TMPDIR_E2E"
}
trap cleanup EXIT

mkdir -p test_reports/demo docs/images

echo "1) Exporting standalone SSG Radar UI to test_reports/demo/ ..."
./bin/api --ssg-export test_reports/demo
test -s test_reports/demo/index.html
test -s test_reports/demo/static/js/htmx.min.js
test -s test_reports/demo/static/js/radar_map.js
test -s test_reports/demo/static/css/radar.css

echo "2) Starting hf-pulse API + HTMX Radar UI server..."
HF_PULSE_LISTEN_ADDR="127.0.0.1:${PORT}" \
HF_PULSE_PPROF_ADDR="" \
HF_PULSE_DB_PATH="$DB_FILE" \
HF_PULSE_INGEST_TOKENS="e2e-sdr-token:ingest:sdr" \
  ./bin/api >/dev/null 2>&1 &
API_PID=$!

for i in $(seq 1 30); do
  if curl -sf "${API_URL}/v1/healthz" >/dev/null 2>&1; then
    break
  fi
  sleep 0.2
done

echo "3) Running HTMX Frontend UI E2E + Headless Chrome screenshot suite..."
WEB_URL="$API_URL" INGEST_TOKEN="e2e-sdr-token" python3 scripts/test_frontend_ui.py

echo "4) Generating sanitized Go E2E test report (test_reports/e2e_tests.html)..."
go test -v -json -count=1 ./... > test_reports/e2e_raw.json
python3 scripts/generate_e2e_report.py \
  test_reports/e2e_raw.json \
  test_reports/e2e_tests.html \
  test_reports/history.json

echo "✅ Standalone HTMX Radar Frontend E2E & GitHub Pages bundle generated in test_reports/!"
