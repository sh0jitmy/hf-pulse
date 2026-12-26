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

// Package ingest normalizes and persists observations from external connectors
// and on-prem SDR agents with idempotency and clock-skew detection.
package ingest

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/sh0jitmy/hf-pulse/internal/contract"
	"github.com/sh0jitmy/hf-pulse/internal/domain"
	"github.com/sh0jitmy/hf-pulse/internal/platform/telemetry"
)

// SDRPushPayload is accepted by POST /v1/ingest/sdr from cmd/sdr-agent (FR-SDR-01..03).
type SDRPushPayload struct {
	Node         *domain.Node         `json:"node,omitempty"`
	Observations []domain.Observation `json:"observations,omitempty"`
}

// SDRPushResult summarizes accepted vs deduplicated observations.
type SDRPushResult struct {
	Accepted     int  `json:"accepted"`
	Deduplicated int  `json:"deduplicated"`
	ClockSkew    bool `json:"clock_skew_suspect"`
}

// Service manages ingestion from external connectors, space weather feeds, and SDR agents.
type Service struct {
	repo       contract.Repository
	connectors []contract.Connector
	swConn     contract.SpaceWeatherConnector
	logger     *slog.Logger
	metrics    *telemetry.Metrics
	nowFn      func() time.Time
}

// NewService creates an ingest.Service.
func NewService(
	repo contract.Repository,
	connectors []contract.Connector,
	swConn contract.SpaceWeatherConnector,
	logger *slog.Logger,
	metrics *telemetry.Metrics,
) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		repo:       repo,
		connectors: connectors,
		swConn:     swConn,
		logger:     logger,
		metrics:    metrics,
		nowFn:      func() time.Time { return time.Now().UTC() },
	}
}

// PollOnce runs one fetch cycle across all configured connectors and space weather source.
func (s *Service) PollOnce(ctx context.Context) {
	now := s.nowFn()

	if s.swConn != nil {
		sw, err := s.swConn.FetchSpaceWeather(ctx)
		if err != nil {
			s.logger.WarnContext(ctx, "space weather fetch failed", "source", s.swConn.ID(), "err", err)
			if s.metrics != nil {
				s.metrics.UpstreamErrors.WithLabelValues(s.swConn.ID()).Inc()
			}
			_ = s.repo.RecordSourceHealth(ctx, s.swConn.ID(), time.Time{}, false, err.Error())
		} else {
			if serr := s.repo.SaveSpaceWeather(ctx, sw); serr != nil {
				s.logger.ErrorContext(ctx, "save space weather failed", "err", serr)
			} else {
				_ = s.repo.RecordSourceHealth(ctx, s.swConn.ID(), sw.ObservedAt, true, "")
			}
		}
	}

	for _, c := range s.connectors {
		obs, err := c.Fetch(ctx)
		if err != nil {
			s.logger.WarnContext(ctx, "connector fetch failed", "source", c.ID(), "err", err)
			if s.metrics != nil {
				s.metrics.UpstreamErrors.WithLabelValues(c.ID()).Inc()
			}
			_ = s.repo.RecordSourceHealth(ctx, c.ID(), time.Time{}, false, err.Error())
			continue
		}
		valid := make([]domain.Observation, 0, len(obs))
		latestObs := now
		for i := range obs {
			o := obs[i]
			if o.SourceID == "" {
				o.SourceID = c.ID()
			}
			if o.SourceType == "" {
				o.SourceType = c.SourceType()
			}
			if nerr := o.Normalize(now); nerr != nil {
				continue
			}
			if o.ObservedAt.After(latestObs) || len(valid) == 0 {
				latestObs = o.ObservedAt
			}
			valid = append(valid, o)
		}

		inserted, uerr := s.repo.UpsertObservations(ctx, valid)
		if uerr != nil {
			s.logger.ErrorContext(ctx, "upsert observations failed", "source", c.ID(), "err", uerr)
			_ = s.repo.RecordSourceHealth(ctx, c.ID(), time.Time{}, false, uerr.Error())
			continue
		}
		if s.metrics != nil && inserted > 0 {
			s.metrics.IngestedObservations.WithLabelValues(c.ID(), string(c.SourceType())).Add(float64(inserted))
		}
		_ = s.repo.RecordSourceHealth(ctx, c.ID(), latestObs, true, "")
	}
}

// IngestSDRBatch validates, normalizes, and persists an SDR agent push payload (FR-SDR-01..03).
func (s *Service) IngestSDRBatch(ctx context.Context, payload SDRPushPayload) (SDRPushResult, error) {
	if payload.Node == nil && len(payload.Observations) == 0 {
		return SDRPushResult{}, errors.New("empty sdr push payload")
	}
	now := s.nowFn()
	var res SDRPushResult

	if payload.Node != nil {
		n := *payload.Node
		if n.NodeID == "" {
			return SDRPushResult{}, errors.New("node.node_id is required")
		}
		if n.SourceType == "" {
			n.SourceType = domain.SourceTypeSDR
		}
		if n.LastHeartbeatAt.IsZero() {
			n.LastHeartbeatAt = now
		} else {
			n.LastHeartbeatAt = n.LastHeartbeatAt.UTC()
		}
		// Detect NTP clock skew (>2m future or >5m drift on live heartbeat).
		if n.LastHeartbeatAt.Sub(now) > 2*time.Minute || now.Sub(n.LastHeartbeatAt) > 15*time.Minute {
			n.ClockSkewSuspect = true
			res.ClockSkew = true
		}
		// Enforce grid-center coordinates for privacy (UI-LOD-03).
		if n.Grid != "" {
			if lat, lon, err := domain.GridToLatLon(n.Grid); err == nil {
				n.Lat = lat
				n.Lon = lon
				if norm, nerr := domain.NormalizeGrid(n.Grid); nerr == nil {
					n.Grid = norm
				}
			}
		}
		if err := s.repo.UpsertNode(ctx, n); err != nil {
			return SDRPushResult{}, fmt.Errorf("upsert sdr node: %w", err)
		}
		_ = s.repo.RecordSourceHealth(ctx, n.NodeID, n.LastHeartbeatAt, true, "")
	}

	normalized := make([]domain.Observation, 0, len(payload.Observations))
	for i := range payload.Observations {
		o := payload.Observations[i]
		if o.SourceID == "" && payload.Node != nil {
			o.SourceID = payload.Node.NodeID
		}
		if o.LocalPresence {
			// FR-SDR-03: Uncorroborated local detections are tracked separately as Local Presence.
			o.SourceType = domain.SourceTypeLocalPresence
		} else if o.SourceType == "" {
			o.SourceType = domain.SourceTypeSDR
		}
		if err := o.Normalize(now); err != nil {
			return SDRPushResult{}, fmt.Errorf("invalid observation[%d]: %w", i, err)
		}
		if o.ClockSkewSuspect {
			res.ClockSkew = true
		}
		normalized = append(normalized, o)
	}

	if len(normalized) > 0 {
		inserted, err := s.repo.UpsertObservations(ctx, normalized)
		if err != nil {
			return SDRPushResult{}, fmt.Errorf("upsert sdr observations: %w", err)
		}
		res.Accepted = inserted
		res.Deduplicated = len(normalized) - inserted
		if s.metrics != nil && inserted > 0 {
			for _, o := range normalized {
				s.metrics.IngestedObservations.WithLabelValues(o.SourceID, string(o.SourceType)).Inc()
			}
		}
		_ = s.repo.RecordSourceHealth(ctx, normalized[0].SourceID, now, true, "")
	}
	return res, nil
}
