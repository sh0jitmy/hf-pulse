#!/bin/bash
# Copyright 2026 hf-pulse Contributors
# Licensed under the Apache License, Version 2.0 (the "License");

set -euo pipefail

TMPDIR_E2E=$(mktemp -d)
DB_FILE="$TMPDIR_E2E/frontend_e2e.db"
SSG_DIR="$TMPDIR_E2E/ssg"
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

mkdir -p test_reports docs/images

echo "1) Verifying SSG export (--ssg-export)..."
./bin/api --ssg-export "$SSG_DIR"
test -s "$SSG_DIR/index.html"
test -s "$SSG_DIR/static/js/htmx.min.js"
test -s "$SSG_DIR/static/js/radar_map.js"
test -s "$SSG_DIR/static/css/radar.css"

HF_PULSE_LISTEN_ADDR="127.0.0.1:${PORT}" \
HF_PULSE_PPROF_ADDR="" \
HF_PULSE_DB_PATH="$DB_FILE" \
  ./bin/api >/dev/null 2>&1 &
API_PID=$!

for i in $(seq 1 30); do
  if curl -sf "${API_URL}/v1/healthz" >/dev/null 2>&1; then
    break
  fi
  sleep 0.2
done

echo "2) Checking SSR Radar Dashboard at / ..."
HTML=$(curl -sf "${API_URL}/")
echo "$HTML" | grep -q 'id="radarCanvas"'
echo "$HTML" | grep -q '/static/js/htmx.min.js'
echo "$HTML" | grep -q '/static/js/radar_map.js'
echo "$HTML" | grep -q 'hx-get="/ui/components/space-weather"'
echo "$HTML" | grep -q 'id="degradedBanner"'
echo "$HTML" | grep -q 'id="detailDrawer"'
echo "$HTML" | grep -q 'data-window="15m"'

echo "3) Checking embedded Zero-npm static assets..."
curl -sf "${API_URL}/static/js/htmx.min.js" | grep -q 'htmx'
curl -sf "${API_URL}/static/css/radar.css" | grep -q '#radarCanvas'
curl -sf "${API_URL}/static/js/radar_map.js" | grep -q 'LANDMASSES'

echo "4) Checking HTMX component partials..."
curl -sf "${API_URL}/ui/components/space-weather" | grep -q 'hx-swap-oob="true"'
curl -sf "${API_URL}/ui/components/search?q=JA1ABC&window=15m" | grep -q 'Observed Facts'
curl -sf "${API_URL}/ui/components/predict?tx_grid=PM95&rx_grid=CM87&power_w=100&antenna=yagi" | grep -q 'HF Propagation Predictor'

echo "5) Checking /v1/openapi.yaml ..."
curl -sf "${API_URL}/v1/openapi.yaml" | grep -q 'openapi: 3.1.0'

cat > test_reports/frontend_e2e_report.html <<'EOF'
<!DOCTYPE html>
<html lang="en">
<head><meta charset="utf-8"><title>hf-pulse HTMX Frontend E2E Report</title></head>
<body>
<h1>hf-pulse Zero-npm HTMX Radar UI E2E Report</h1>
<ul>
  <li>SSG Export (<code>--ssg-export</code>): PASS</li>
  <li>SSR Radar Canvas &amp; World Landmasses (<code>#radarCanvas</code>): PASS</li>
  <li>Air-gapped Local HTMX (<code>/static/js/htmx.min.js</code>): PASS</li>
  <li>HTMX Space Weather Poll + Degraded OOB Swap (<code>/ui/components/space-weather</code>): PASS</li>
  <li>HTMX Active Search Partial (<code>/ui/components/search</code>): PASS</li>
  <li>HTMX Propagation Predictor Partial (<code>/ui/components/predict</code>): PASS</li>
  <li>OpenAPI 3.1 Spec (<code>/v1/openapi.yaml</code>): PASS</li>
</ul>
</body>
</html>
EOF

echo "✅ Standalone HTMX Radar Frontend E2E passed!"
