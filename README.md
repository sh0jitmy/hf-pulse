# hf-pulse

HF propagation prediction, external spot aggregation, and Radar-style live band map — designed for **Phase 1 spot-first operations** with **Append-ready on-prem SDR (`sdr-agent`)** support.

- **Module:** `github.com/sh0jitmy/hf-pulse`
- **Core stance:** Separate **facts** (`spot`, `sdr`, `websdr`, `local_presence`) from **estimates** (`model`), expose `observed_at` / `ttl_sec` / `degraded` / `source_ages`, and keep `cmd/api` responsive even when upstream feeds or SDR nodes go offline.
- **Binaries:**
  - `cmd/api` — HTTP REST/SSE API + Map LOD aggregation + embedded zero-npm Radar UI
  - `cmd/ingestor` — External spot & space-weather connectors (NOAA SWPC, RBN, PSKReporter, WSPR) + normalization + SQLite write
  - `cmd/sdr-agent` — Optional Append-ready on-prem SDR agent (SQLite Outbox + mTLS/Bearer Push)

---

## Architecture & Package Boundaries

```text
hf-pulse/
├── api/
│   └── openapi.yaml         # OpenAPI 3.1 仕様（Spectral 検証対象・埋め込み配信）
├── cmd/
│   ├── api/                 # HTTP API (REST/SSE) + Map LOD + Embedded Radar UI + Degraded responses
│   ├── ingestor/            # External source worker (NOAA SWPC, RBN, PSKReporter, WSPR) + SQLite write
│   └── sdr-agent/           # [Append] On-prem SDR/rig agent (SQLite Outbox + mTLS/Bearer Push)
├── internal/
│   ├── domain/              # Core types, Maidenhead Grid4/6, Great-Circle antimeridian splitting (zero I/O)
│   ├── contract/            # Connector, SpaceWeatherConnector, WebSDRChecker, Repository, OutboxStore, Predictor
│   ├── connector/           # noaaswpc, rbn, pskreporter, wspr, websdr (opt-in, default disabled)
│   ├── app/                 # ingest, mapquery, status, predict use cases
│   ├── storage/sqlite/      # PureGo SQLite (WAL + idempotent upserts + Outbox)
│   ├── api/                 # REST/SSE handlers
│   ├── web/                 # Zero-npm Go + HTMX standalone Radar UI (//go:embed, html/template, SSG)
│   └── platform/            # config, cache, ratelimit, telemetry (slog/Prometheus/OTel), auth (mTLS/Bearer RBAC)
└── deploy/                  # systemd units, Grafana/VictoriaMetrics, Dewy templates
```

Dependency direction enforced by `golangci-lint` (`depguard`):
`cmd -> (api, app, connector, storage, platform) -> contract -> domain`

---

## Quick Start

```bash
# Build all three PureGo (CGO_ENABLED=0) binaries
make build

# Run API + Embedded Radar UI (http://localhost:8080)
./bin/api

# Run External Ingestor (optional, shares SQLite WAL DB)
./bin/ingestor

# Run On-Prem SDR Agent (Append, pushes to /v1/ingest/sdr with Outbox buffering)
./bin/sdr-agent
```

---

## Key API Endpoints

- `GET /` — Embedded Radar365-style interactive HF propagation map UI
- `GET /v1/map/paths?band=&mode=&window=15m&zoom=3&bbox=` — LOD-aggregated great-circle paths (`arc_points` pre-split across ±180°), grid density, `degraded`, `generated_at`, `source_ages`, and fallback model estimate
- `GET /v1/map/nodes?bbox=&source_type=` — Receiver/SDR nodes with liveness, noise floor, occupancy, and `clock_skew_suspect`
- `GET /v1/predict?tx_grid=PM95&rx_grid=CM87&power_w=100&antenna=yagi` — Band-by-band SNR, MUF/LUF, confidence, multipath delay (`source_type="model"`)
- `GET /v1/status?callsign=JA1ABC&window=15m` — Separated **facts** (`spots`, `sdr`, `local_presence`, `websdr`) and **estimate** (`model`) with short-term caching and singleflight coalescing
- `GET /v1/space-weather` — Latest SFI / SSN / Kp / A-index / storm alert with `stale` flag
- `POST /v1/ingest/sdr` — mTLS or Bearer-token authenticated ingest endpoint with `(source_id, event_hash)` idempotency
- `POST /v1/websdr/check` — Opt-in single on-demand WebSDR check (disabled by default; enable with `HF_PULSE_WEBSDR_ENABLED=true`)
- `GET /v1/events` — Server-Sent Events live stream
- `GET /v1/openapi.yaml` — OpenAPI 3.1 specification
- `GET /v1/healthz` & `GET /metrics` — Health check and Prometheus metrics

---

## Testing & Verification

```bash
make test          # go test -race with >= 80% business logic coverage check
make lint          # golangci-lint (depguard, gosec, govet, paralleltest, staticcheck, etc.)
make license-check # Apache-2.0 & Author header verification
make self-eval     # Update REQUIREMENTS.md compliance checklist
```
