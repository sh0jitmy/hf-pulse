// Copyright 2026 hf-pulse Contributors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//
// Author: sh0jitmy

// Package sqlite provides PureGo (CGO-free) SQLite persistence with WAL mode,
// idempotent observation ingestion, and a durable Outbox queue for sdr-agent.
package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	_ "modernc.org/sqlite" // PureGo SQLite driver
)

const schemaDDL = `
CREATE TABLE IF NOT EXISTS observations (
	source_id          TEXT    NOT NULL,
	event_hash         TEXT    NOT NULL,
	location_zone      TEXT    NOT NULL,
	source_type        TEXT    NOT NULL,
	observed_at        INTEGER NOT NULL,
	ingested_at        INTEGER NOT NULL,
	ttl_sec            INTEGER NOT NULL,
	confidence         REAL    NOT NULL,
	tx_callsign        TEXT    NOT NULL DEFAULT '',
	rx_callsign        TEXT    NOT NULL DEFAULT '',
	tx_grid            TEXT    NOT NULL DEFAULT '',
	rx_grid            TEXT    NOT NULL DEFAULT '',
	freq_khz           REAL    NOT NULL DEFAULT 0,
	band               TEXT    NOT NULL DEFAULT '',
	mode               TEXT    NOT NULL DEFAULT '',
	snr                REAL    NOT NULL DEFAULT 0,
	power_w            REAL    NOT NULL DEFAULT 0,
	local_presence     INTEGER NOT NULL DEFAULT 0,
	clock_skew_suspect INTEGER NOT NULL DEFAULT 0,
	redistributable    INTEGER NOT NULL DEFAULT 1,
	PRIMARY KEY (source_id, event_hash)
);

CREATE INDEX IF NOT EXISTS idx_obs_observed_at ON observations (observed_at DESC);
CREATE INDEX IF NOT EXISTS idx_obs_band_mode   ON observations (band, mode, observed_at DESC);
CREATE INDEX IF NOT EXISTS idx_obs_tx_call     ON observations (tx_callsign, observed_at DESC);
CREATE INDEX IF NOT EXISTS idx_obs_rx_call     ON observations (rx_callsign, observed_at DESC);

CREATE TABLE IF NOT EXISTS space_weather (
	source_id   TEXT    NOT NULL,
	observed_at INTEGER NOT NULL,
	sfi         REAL    NOT NULL,
	ssn         REAL    NOT NULL,
	k_index     REAL    NOT NULL,
	a_index     REAL    NOT NULL,
	storm_alert TEXT    NOT NULL DEFAULT 'none',
	ttl_sec     INTEGER NOT NULL DEFAULT 1800,
	stale       INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (source_id, observed_at)
);

CREATE INDEX IF NOT EXISTS idx_sw_observed_at ON space_weather (observed_at DESC);

CREATE TABLE IF NOT EXISTS nodes (
	node_id            TEXT    PRIMARY KEY,
	source_type        TEXT    NOT NULL,
	grid               TEXT    NOT NULL,
	lat                REAL    NOT NULL,
	lon                REAL    NOT NULL,
	online             INTEGER NOT NULL DEFAULT 1,
	last_heartbeat_at  INTEGER NOT NULL,
	noise_floor_dbm    REAL    NOT NULL DEFAULT 0,
	occupancy_pct      REAL    NOT NULL DEFAULT 0,
	clock_skew_suspect INTEGER NOT NULL DEFAULT 0,
	websdr_url         TEXT    NOT NULL DEFAULT '',
	metadata_json      TEXT    NOT NULL DEFAULT '{}'
);

CREATE TABLE IF NOT EXISTS source_health (
	source_id       TEXT    PRIMARY KEY,
	last_success_at INTEGER NOT NULL DEFAULT 0,
	last_attempt_at INTEGER NOT NULL DEFAULT 0,
	healthy         INTEGER NOT NULL DEFAULT 0,
	last_error      TEXT    NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS outbox (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	source_id    TEXT    NOT NULL,
	event_hash   TEXT    NOT NULL,
	payload_json BLOB    NOT NULL,
	created_at   INTEGER NOT NULL,
	sent_at      INTEGER,
	attempts     INTEGER NOT NULL DEFAULT 0,
	last_error   TEXT    NOT NULL DEFAULT '',
	UNIQUE (source_id, event_hash)
);

CREATE INDEX IF NOT EXISTS idx_outbox_pending ON outbox (sent_at, id);
`

// Open opens a PureGo SQLite database, configures WAL mode and busy_timeout,
// and applies idempotent schema migrations.
func Open(ctx context.Context, dsn string) (*sql.DB, error) {
	if strings.TrimSpace(dsn) == "" {
		dsn = "file:hf_pulse.db?_pragma=busy_timeout(5000)"
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %q: %w", dsn, err)
	}

	// Single writer pool avoids SQLITE_BUSY under concurrent writes and preserves in-memory DBs.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	pragmas := []string{
		"PRAGMA journal_mode=WAL;",
		"PRAGMA synchronous=NORMAL;",
		"PRAGMA busy_timeout=5000;",
		"PRAGMA foreign_keys=ON;",
	}
	for _, p := range pragmas {
		if _, err := db.ExecContext(ctx, p); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("exec pragma %q: %w", p, err)
		}
	}

	if _, err := db.ExecContext(ctx, schemaDDL); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate sqlite schema: %w", err)
	}
	return db, nil
}
