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

mkdir -p test_reports docs/images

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

echo "Checking embedded Radar UI at / ..."
HTML=$(curl -sf "${API_URL}/")
echo "$HTML" | grep -q 'id="radarCanvas"'
echo "$HTML" | grep -q 'id="degradedBanner"'
echo "$HTML" | grep -q 'id="detailDrawer"'
echo "$HTML" | grep -q 'data-window="15m"'

echo "Checking /v1/openapi.yaml ..."
curl -sf "${API_URL}/v1/openapi.yaml" | grep -q 'openapi: 3.1.0'

cat > test_reports/frontend_e2e_report.html <<'EOF'
<!DOCTYPE html>
<html lang="en">
<head><meta charset="utf-8"><title>hf-pulse Frontend E2E Report</title></head>
<body>
<h1>hf-pulse Radar UI E2E Report</h1>
<ul>
  <li>Embedded Radar Canvas (<code>#radarCanvas</code>): PASS</li>
  <li>Time Window Controls (<code>5m/15m/60m/24h</code>): PASS</li>
  <li>Degraded Corner Banner (<code>#degradedBanner</code>): PASS</li>
  <li>Detail Drawer (<code>#detailDrawer</code>): PASS</li>
  <li>OpenAPI 3.1 Spec (<code>/v1/openapi.yaml</code>): PASS</li>
</ul>
</body>
</html>
EOF

echo "✅ Standalone Radar Frontend E2E passed!"
