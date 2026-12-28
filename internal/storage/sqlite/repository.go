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

package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/sh0jitmy/hf-pulse/internal/contract"
	"github.com/sh0jitmy/hf-pulse/internal/domain"
)

// Repository implements contract.Repository backed by PureGo SQLite.
type Repository struct {
	db *sql.DB
}

// NewRepository constructs a SQLite Repository.
func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// UpsertObservations inserts observations idempotently by (source_id, event_hash).
// Duplicate observations are ignored and never double-counted.
func (r *Repository) UpsertObservations(ctx context.Context, obs []domain.Observation) (int, error) {
	if len(obs) == 0 {
		return 0, nil
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.PrepareContext(ctx, `
INSERT INTO observations (
	source_id, event_hash, location_zone, source_type,
	observed_at, ingested_at, ttl_sec, confidence,
	tx_callsign, rx_callsign, tx_grid, rx_grid,
	freq_khz, band, mode, snr, power_w,
	local_presence, clock_skew_suspect, redistributable
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(source_id, event_hash) DO NOTHING
`)
	if err != nil {
		return 0, fmt.Errorf("prepare upsert observations: %w", err)
	}
	defer func() { _ = stmt.Close() }()

	inserted := 0
	for i := range obs {
		o := obs[i]
		res, err := stmt.ExecContext(ctx,
			o.SourceID, o.EventHash, o.LocationZone, string(o.SourceType),
			o.ObservedAt.UTC().Unix(), o.IngestedAt.UTC().Unix(), o.TTLSec, o.Confidence,
			o.TXCallsign, o.RXCallsign, o.TXGrid, o.RXGrid,
			o.FreqKHz, o.Band, o.Mode, o.SNR, o.PowerW,
			boolToInt(o.LocalPresence), boolToInt(o.ClockSkewSuspect), boolToInt(o.Redistributable),
		)
		if err != nil {
			return inserted, fmt.Errorf("insert observation %s/%s: %w", o.SourceID, o.EventHash, err)
		}
		if n, err := res.RowsAffected(); err == nil && n > 0 {
			inserted += int(n)
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit observations: %w", err)
	}
	return inserted, nil
}

// QueryObservations returns observations ordered by observed_at DESC.
func (r *Repository) QueryObservations(ctx context.Context, filter contract.ObservationFilter) ([]domain.Observation, error) {
	var conds []string
	var args []any

	if !filter.Since.IsZero() {
		conds = append(conds, "observed_at >= ?")
		args = append(args, filter.Since.UTC().Unix())
	}
	if filter.Band != "" {
		conds = append(conds, "band = ?")
		args = append(args, strings.ToLower(strings.TrimSpace(filter.Band)))
	}
	if filter.Mode != "" {
		conds = append(conds, "mode = ?")
		args = append(args, strings.ToUpper(strings.TrimSpace(filter.Mode)))
	}
	if filter.Callsign != "" {
		cs := strings.ToUpper(strings.TrimSpace(filter.Callsign))
		conds = append(conds, "(tx_callsign = ? OR rx_callsign = ?)")
		args = append(args, cs, cs)
	}
	if filter.FreqKHz > 0 {
		tol := filter.FreqTolKHz
		if tol <= 0 {
			tol = 5.0
		}
		conds = append(conds, "freq_khz BETWEEN ? AND ?")
		args = append(args, filter.FreqKHz-tol, filter.FreqKHz+tol)
	}
	if len(filter.SourceTypes) > 0 {
		placeholders := make([]string, len(filter.SourceTypes))
		for i, st := range filter.SourceTypes {
			placeholders[i] = "?"
			args = append(args, string(st))
		}
		conds = append(conds, "source_type IN ("+strings.Join(placeholders, ",")+")")
	}

	query := `
SELECT source_id, event_hash, location_zone, source_type,
       observed_at, ingested_at, ttl_sec, confidence,
       tx_callsign, rx_callsign, tx_grid, rx_grid,
       freq_khz, band, mode, snr, power_w,
       local_presence, clock_skew_suspect, redistributable
FROM observations`
	if len(conds) > 0 {
		query += " WHERE " + strings.Join(conds, " AND ") // #nosec G202 -- conditions contain only static column filters and '?' placeholders
	}
	query += " ORDER BY observed_at DESC"
	limit := filter.Limit
	if limit <= 0 {
		limit = 5000
	}
	query += " LIMIT ?"
	args = append(args, limit)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query observations: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []domain.Observation
	for rows.Next() {
		var o domain.Observation
		var st string
		var obsUnix, ingUnix int64
		var localInt, skewInt, redistInt int
		if err := rows.Scan(
			&o.SourceID, &o.EventHash, &o.LocationZone, &st,
			&obsUnix, &ingUnix, &o.TTLSec, &o.Confidence,
			&o.TXCallsign, &o.RXCallsign, &o.TXGrid, &o.RXGrid,
			&o.FreqKHz, &o.Band, &o.Mode, &o.SNR, &o.PowerW,
			&localInt, &skewInt, &redistInt,
		); err != nil {
			return nil, fmt.Errorf("scan observation: %w", err)
		}
		o.SourceType = domain.SourceType(st)
		o.ObservedAt = time.Unix(obsUnix, 0).UTC()
		o.IngestedAt = time.Unix(ingUnix, 0).UTC()
		o.LocalPresence = localInt != 0
		o.ClockSkewSuspect = skewInt != 0
		o.Redistributable = redistInt != 0
		out = append(out, o)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate observations: %w", err)
	}
	return out, nil
}

// SaveSpaceWeather persists a space weather observation keyed by (source_id, observed_at).
func (r *Repository) SaveSpaceWeather(ctx context.Context, sw domain.SpaceWeather) error {
	_, err := r.db.ExecContext(ctx, `
INSERT INTO space_weather (
	source_id, observed_at, sfi, ssn, k_index, a_index, storm_alert, ttl_sec, stale
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(source_id, observed_at) DO UPDATE SET
	sfi = excluded.sfi,
	ssn = excluded.ssn,
	k_index = excluded.k_index,
	a_index = excluded.a_index,
	storm_alert = excluded.storm_alert,
	ttl_sec = excluded.ttl_sec,
	stale = excluded.stale
`,
		sw.SourceID, sw.ObservedAt.UTC().Unix(),
		sw.SFI, sw.SSN, sw.KIndex, sw.AIndex, sw.StormAlert, sw.TTLSec, boolToInt(sw.Stale),
	)
	if err != nil {
		return fmt.Errorf("save space weather: %w", err)
	}
	return nil
}

// SaveSpaceWeatherBatch persists multiple space weather snapshots inside a single transaction.
func (r *Repository) SaveSpaceWeatherBatch(ctx context.Context, items []domain.SpaceWeather) (int, error) {
	if len(items) == 0 {
		return 0, nil
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin sw batch tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.PrepareContext(ctx, `
INSERT INTO space_weather (
	source_id, observed_at, sfi, ssn, k_index, a_index, storm_alert, ttl_sec, stale
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(source_id, observed_at) DO UPDATE SET
	sfi = excluded.sfi,
	ssn = excluded.ssn,
	k_index = excluded.k_index,
	a_index = excluded.a_index,
	storm_alert = excluded.storm_alert,
	ttl_sec = excluded.ttl_sec,
	stale = excluded.stale
`)
	if err != nil {
		return 0, fmt.Errorf("prepare sw batch: %w", err)
	}
	defer func() { _ = stmt.Close() }()

	saved := 0
	for i := range items {
		sw := items[i]
		if _, err := stmt.ExecContext(ctx,
			sw.SourceID, sw.ObservedAt.UTC().Unix(),
			sw.SFI, sw.SSN, sw.KIndex, sw.AIndex, sw.StormAlert, sw.TTLSec, boolToInt(sw.Stale),
		); err != nil {
			return saved, fmt.Errorf("upsert sw[%d]: %w", i, err)
		}
		saved++
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit sw batch: %w", err)
	}
	return saved, nil
}

// QuerySpaceWeatherHistory returns space weather snapshots ordered chronologically (observed_at ASC).
func (r *Repository) QuerySpaceWeatherHistory(ctx context.Context, since time.Time, limit int) ([]domain.SpaceWeather, error) {
	if limit <= 0 {
		limit = 365
	}
	rows, err := r.db.QueryContext(ctx, `
SELECT source_id, observed_at, sfi, ssn, k_index, a_index, storm_alert, ttl_sec, stale
FROM space_weather
WHERE observed_at >= ?
ORDER BY observed_at ASC
LIMIT ?
`, since.UTC().Unix(), limit)
	if err != nil {
		return nil, fmt.Errorf("query space weather history: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []domain.SpaceWeather
	for rows.Next() {
		var sw domain.SpaceWeather
		var obsUnix int64
		var staleInt int
		if err := rows.Scan(
			&sw.SourceID, &obsUnix, &sw.SFI, &sw.SSN, &sw.KIndex, &sw.AIndex,
			&sw.StormAlert, &sw.TTLSec, &staleInt,
		); err != nil {
			return nil, fmt.Errorf("scan space weather history: %w", err)
		}
		sw.ObservedAt = time.Unix(obsUnix, 0).UTC()
		sw.Stale = staleInt != 0
		out = append(out, sw)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate space weather history: %w", err)
	}
	return out, nil
}

// LatestSpaceWeather returns the newest space weather snapshot ordered by observed_at DESC.
func (r *Repository) LatestSpaceWeather(ctx context.Context) (*domain.SpaceWeather, error) {
	row := r.db.QueryRowContext(ctx, `
SELECT source_id, observed_at, sfi, ssn, k_index, a_index, storm_alert, ttl_sec, stale
FROM space_weather
ORDER BY observed_at DESC
LIMIT 1
`)
	var sw domain.SpaceWeather
	var obsUnix int64
	var staleInt int
	if err := row.Scan(
		&sw.SourceID, &obsUnix, &sw.SFI, &sw.SSN, &sw.KIndex, &sw.AIndex,
		&sw.StormAlert, &sw.TTLSec, &staleInt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("latest space weather: %w", err)
	}
	sw.ObservedAt = time.Unix(obsUnix, 0).UTC()
	sw.Stale = staleInt != 0
	return &sw, nil
}

// UpsertNode inserts or updates a node only if excluded.last_heartbeat_at >= existing last_heartbeat_at,
// preventing older out-of-order events from overwriting newer node state.
func (r *Repository) UpsertNode(ctx context.Context, node domain.Node) error {
	metaBytes := []byte("{}")
	if len(node.Metadata) > 0 {
		b, err := json.Marshal(node.Metadata)
		if err != nil {
			return fmt.Errorf("marshal node metadata: %w", err)
		}
		metaBytes = b
	}
	_, err := r.db.ExecContext(ctx, `
INSERT INTO nodes (
	node_id, source_type, grid, lat, lon, online,
	last_heartbeat_at, noise_floor_dbm, occupancy_pct,
	clock_skew_suspect, websdr_url, metadata_json
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(node_id) DO UPDATE SET
	source_type        = excluded.source_type,
	grid               = excluded.grid,
	lat                = excluded.lat,
	lon                = excluded.lon,
	online             = excluded.online,
	last_heartbeat_at  = excluded.last_heartbeat_at,
	noise_floor_dbm    = excluded.noise_floor_dbm,
	occupancy_pct      = excluded.occupancy_pct,
	clock_skew_suspect = excluded.clock_skew_suspect,
	websdr_url         = excluded.websdr_url,
	metadata_json      = excluded.metadata_json
WHERE excluded.last_heartbeat_at >= nodes.last_heartbeat_at
`,
		node.NodeID, string(node.SourceType), node.Grid, node.Lat, node.Lon,
		boolToInt(node.Online), node.LastHeartbeatAt.UTC().Unix(),
		node.NoiseFloorDBm, node.OccupancyPct, boolToInt(node.ClockSkewSuspect),
		node.WebSDRURL, string(metaBytes),
	)
	if err != nil {
		return fmt.Errorf("upsert node %s: %w", node.NodeID, err)
	}
	return nil
}

// QueryNodes returns receiver nodes filtered by source_type and bounding box.
func (r *Repository) QueryNodes(ctx context.Context, filter contract.NodeFilter) ([]domain.Node, error) {
	query := `
SELECT node_id, source_type, grid, lat, lon, online,
       last_heartbeat_at, noise_floor_dbm, occupancy_pct,
       clock_skew_suspect, websdr_url, metadata_json
FROM nodes`
	var args []any
	if filter.SourceType != "" {
		query += " WHERE source_type = ?"
		args = append(args, string(filter.SourceType))
	}
	query += " ORDER BY last_heartbeat_at DESC"

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query nodes: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []domain.Node
	for rows.Next() {
		var n domain.Node
		var st string
		var onlineInt, skewInt int
		var hbUnix int64
		var metaStr string
		if err := rows.Scan(
			&n.NodeID, &st, &n.Grid, &n.Lat, &n.Lon, &onlineInt,
			&hbUnix, &n.NoiseFloorDBm, &n.OccupancyPct,
			&skewInt, &n.WebSDRURL, &metaStr,
		); err != nil {
			return nil, fmt.Errorf("scan node: %w", err)
		}
		n.SourceType = domain.SourceType(st)
		n.Online = onlineInt != 0
		n.LastHeartbeatAt = time.Unix(hbUnix, 0).UTC()
		n.ClockSkewSuspect = skewInt != 0
		if metaStr != "" && metaStr != "{}" {
			_ = json.Unmarshal([]byte(metaStr), &n.Metadata)
		}
		if filter.BBox.Contains(n.Lat, n.Lon) {
			out = append(out, n)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate nodes: %w", err)
	}
	return out, nil
}

// RecordSourceHealth records the latest health status and observed_at timestamp for a source.
func (r *Repository) RecordSourceHealth(ctx context.Context, sourceID string, observedAt time.Time, healthy bool, errMsg string) error {
	nowUnix := time.Now().UTC().Unix()
	obsUnix := int64(0)
	if !observedAt.IsZero() {
		obsUnix = observedAt.UTC().Unix()
	}
	_, err := r.db.ExecContext(ctx, `
INSERT INTO source_health (source_id, last_success_at, last_attempt_at, healthy, last_error)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(source_id) DO UPDATE SET
	last_success_at = CASE
		WHEN excluded.healthy = 1 AND excluded.last_success_at > source_health.last_success_at
		THEN excluded.last_success_at
		ELSE source_health.last_success_at
	END,
	last_attempt_at = excluded.last_attempt_at,
	healthy         = excluded.healthy,
	last_error      = excluded.last_error
`, sourceID, obsUnix, nowUnix, boolToInt(healthy), errMsg)
	if err != nil {
		return fmt.Errorf("record source health %s: %w", sourceID, err)
	}
	return nil
}

// GetSourceHealth returns health records for all registered sources.
func (r *Repository) GetSourceHealth(ctx context.Context) (map[string]contract.SourceHealth, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT source_id, last_success_at, last_attempt_at, healthy, last_error
FROM source_health
`)
	if err != nil {
		return nil, fmt.Errorf("query source health: %w", err)
	}
	defer func() { _ = rows.Close() }()

	res := make(map[string]contract.SourceHealth)
	for rows.Next() {
		var h contract.SourceHealth
		var succUnix, attUnix int64
		var healthyInt int
		if err := rows.Scan(&h.SourceID, &succUnix, &attUnix, &healthyInt, &h.LastError); err != nil {
			return nil, fmt.Errorf("scan source health: %w", err)
		}
		if succUnix > 0 {
			h.LastSuccessAt = time.Unix(succUnix, 0).UTC()
		}
		if attUnix > 0 {
			h.LastAttemptAt = time.Unix(attUnix, 0).UTC()
		}
		h.Healthy = healthyInt != 0
		res[h.SourceID] = h
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate source health: %w", err)
	}
	return res, nil
}

// PruneExpired removes observations whose observed_at + max(ttl_sec, 86400) < now.
func (r *Repository) PruneExpired(ctx context.Context, now time.Time) (int64, error) {
	cutoff := now.UTC().Unix()
	res, err := r.db.ExecContext(ctx, `
DELETE FROM observations
WHERE (observed_at + CASE WHEN ttl_sec > 86400 THEN ttl_sec ELSE 86400 END) < ?
`, cutoff)
	if err != nil {
		return 0, fmt.Errorf("prune expired observations: %w", err)
	}
	return res.RowsAffected()
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
