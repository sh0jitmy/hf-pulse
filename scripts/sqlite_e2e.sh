#!/bin/bash
# Copyright 2026 hf-pulse Contributors
# Licensed under the Apache License, Version 2.0 (the "License");

set -euo pipefail

TMPDIR_E2E=$(mktemp -d)
DB_FILE="$TMPDIR_E2E/e2e.db"
PORT=18081
API_URL="http://127.0.0.1:${PORT}"

cleanup() {
  if [ -n "${API_PID:-}" ]; then
    kill "$API_PID" 2>/dev/null || true
    wait "$API_PID" 2>/dev/null || true
  fi
  rm -rf "$TMPDIR_E2E"
}
trap cleanup EXIT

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

echo "1) Checking /v1/healthz..."
curl -sf "${API_URL}/v1/healthz" | grep -q '"status":"ok"'

echo "2) Checking degraded mode on /v1/map/paths (AC-1)..."
curl -sf "${API_URL}/v1/map/paths?window=15m&zoom=3" | grep -q '"degraded":true'

echo "3) Checking authenticated SDR ingest & deduplication (AC-3 & AC-4)..."
NOW_RFC=$(date -u +"%Y-%m-%dT%H:%M:%SZ")
PAYLOAD="{\"node\":{\"node_id\":\"e2e-sdr-1\",\"grid\":\"PM95\",\"online\":true,\"last_heartbeat_at\":\"${NOW_RFC}\",\"noise_floor_dbm\":-118,\"occupancy_pct\":12.5},\"observations\":[{\"source_id\":\"e2e-sdr-1\",\"source_type\":\"sdr\",\"observed_at\":\"${NOW_RFC}\",\"tx_callsign\":\"JA1ABC\",\"rx_callsign\":\"E2ESDR\",\"tx_grid\":\"PM95\",\"rx_grid\":\"CM87\",\"freq_khz\":14074,\"mode\":\"FT8\",\"snr\":-4}]}"

curl -sf -X POST "${API_URL}/v1/ingest/sdr" \
  -H "Authorization: Bearer e2e-sdr-token" \
  -H "Content-Type: application/json" \
  -d "$PAYLOAD" | grep -q '"accepted":1'

curl -sf -X POST "${API_URL}/v1/ingest/sdr" \
  -H "Authorization: Bearer e2e-sdr-token" \
  -H "Content-Type: application/json" \
  -d "$PAYLOAD" | grep -q '"deduplicated":1'

echo "4) Checking SDR path & node visibility on /v1/map/paths & /v1/map/nodes..."
curl -sf "${API_URL}/v1/map/paths?band=20m&window=15m&zoom=4" | grep -q '"PM95"'
curl -sf "${API_URL}/v1/map/nodes?source_type=sdr" | grep -q '"e2e-sdr-1"'

echo "5) Checking /v1/predict and /v1/status..."
curl -sf "${API_URL}/v1/predict?tx_grid=PM95&rx_grid=CM87&power_w=100&antenna=yagi" | grep -q '"source_type":"model"'
curl -sf "${API_URL}/v1/status?callsign=JA1ABC&window=15m" | grep -q '"active":true'

echo "✅ Standalone SQLite E2E passed!"
