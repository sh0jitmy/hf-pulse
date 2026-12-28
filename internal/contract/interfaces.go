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

// Package contract defines the interfaces separating application use cases from
// external connectors, persistence, and propagation prediction models.
package contract

import (
	"context"
	"time"

	"github.com/sh0jitmy/hf-pulse/internal/domain"
)

// Connector fetches observations from an external network (RBN, PSKReporter, WSPR, etc.).
type Connector interface {
	ID() string
	SourceType() domain.SourceType
	Redistributable() bool
	PollInterval() time.Duration
	Fetch(ctx context.Context) ([]domain.Observation, error)
}

// SpaceWeatherConnector fetches solar/geomagnetic indices (e.g. NOAA SWPC).
type SpaceWeatherConnector interface {
	ID() string
	PollInterval() time.Duration
	FetchSpaceWeather(ctx context.Context) (domain.SpaceWeather, error)
}

// WebSDRChecker performs opt-in, single on-demand WebSDR checks (FR-CONN-03).
type WebSDRChecker interface {
	Enabled() bool
	Check(ctx context.Context, freqKHz float64, mode, grid string) (*domain.Observation, error)
	ReferenceURL(freqKHz float64, mode string) string
}

// Predictor estimates HF propagation between two points (FR-PRED-03).
// Implementations can plug in physical/statistical models or spot-calibrated bias correction.
type Predictor interface {
	ModelVersion() string
	Predict(ctx context.Context, req domain.PredictionRequest, sw domain.SpaceWeather) (domain.PredictionResult, error)
}

// ObservationFilter constrains observation queries.
type ObservationFilter struct {
	Since       time.Time
	Band        string
	Mode        string
	Callsign    string
	FreqKHz     float64
	FreqTolKHz  float64
	SourceTypes []domain.SourceType
	Limit       int
}

// NodeFilter constrains receiver node queries.
type NodeFilter struct {
	BBox       domain.BBox
	SourceType domain.SourceType
}

// SourceHealth tracks the freshness and operational state of an upstream source.
type SourceHealth struct {
	SourceID      string
	LastSuccessAt time.Time
	LastAttemptAt time.Time
	Healthy       bool
	LastError     string
}

// Repository persists and queries normalized observations, space weather, nodes, and source health.
type Repository interface {
	UpsertObservations(ctx context.Context, obs []domain.Observation) (inserted int, err error)
	QueryObservations(ctx context.Context, filter ObservationFilter) ([]domain.Observation, error)
	SaveSpaceWeather(ctx context.Context, sw domain.SpaceWeather) error
	SaveSpaceWeatherBatch(ctx context.Context, items []domain.SpaceWeather) (int, error)
	LatestSpaceWeather(ctx context.Context) (*domain.SpaceWeather, error)
	QuerySpaceWeatherHistory(ctx context.Context, since time.Time, limit int) ([]domain.SpaceWeather, error)
	UpsertNode(ctx context.Context, node domain.Node) error
	QueryNodes(ctx context.Context, filter NodeFilter) ([]domain.Node, error)
	RecordSourceHealth(ctx context.Context, sourceID string, observedAt time.Time, healthy bool, errMsg string) error
	GetSourceHealth(ctx context.Context) (map[string]SourceHealth, error)
	PruneExpired(ctx context.Context, now time.Time) (int64, error)
}

// OutboxItem is a queued payload in the on-prem SDR agent's local SQLite Outbox (FR-SDR-02).
type OutboxItem struct {
	ID          int64
	SourceID    string
	EventHash   string
	PayloadJSON []byte
	CreatedAt   time.Time
	Attempts    int
	LastError   string
}

// OutboxStore provides durable offline queuing for cmd/sdr-agent.
type OutboxStore interface {
	Enqueue(ctx context.Context, item OutboxItem) error
	PeekPending(ctx context.Context, limit int) ([]OutboxItem, error)
	MarkSent(ctx context.Context, ids []int64) error
	MarkFailed(ctx context.Context, id int64, errMsg string) error
}

// TileStore reads locally stored XYZ map tiles (MBTiles or directory) for on-prem serving.
type TileStore interface {
	Enabled() bool
	GetTile(ctx context.Context, z, x, y int) (data []byte, contentType string, found bool, err error)
}
