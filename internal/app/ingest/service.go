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

// Package ingest orchestrates ingestion transactions from external connectors
// and on-prem SDR agents into the persistence repository.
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
		s.pollSpaceWeather(ctx)
	}
	for _, c := range s.connectors {
		s.pollConnector(ctx, c, now)
	}
}

func (s *Service) pollSpaceWeather(ctx context.Context) {
	sw, err := s.swConn.FetchSpaceWeather(ctx)
	if err != nil {
		s.logger.WarnContext(ctx, "space weather fetch failed", "source", s.swConn.ID(), "err", err)
		s.recordUpstreamError(s.swConn.ID())
		_ = s.repo.RecordSourceHealth(ctx, s.swConn.ID(), time.Time{}, false, err.Error())
		return
	}
	if serr := s.repo.SaveSpaceWeather(ctx, sw); serr != nil {
		s.logger.ErrorContext(ctx, "save space weather failed", "err", serr)
		return
	}
	_ = s.repo.RecordSourceHealth(ctx, s.swConn.ID(), sw.ObservedAt, true, "")
}

func (s *Service) pollConnector(ctx context.Context, c contract.Connector, now time.Time) {
	obs, err := c.Fetch(ctx)
	if err != nil {
		s.logger.WarnContext(ctx, "connector fetch failed", "source", c.ID(), "err", err)
		s.recordUpstreamError(c.ID())
		_ = s.repo.RecordSourceHealth(ctx, c.ID(), time.Time{}, false, err.Error())
		return
	}

	valid, latestObs := domain.NormalizeBatch(obs, c.ID(), c.SourceType(), now)
	inserted, uerr := s.repo.UpsertObservations(ctx, valid)
	if uerr != nil {
		s.logger.ErrorContext(ctx, "upsert observations failed", "source", c.ID(), "err", uerr)
		_ = s.repo.RecordSourceHealth(ctx, c.ID(), time.Time{}, false, uerr.Error())
		return
	}
	if s.metrics != nil && inserted > 0 {
		s.metrics.IngestedObservations.WithLabelValues(c.ID(), string(c.SourceType())).Add(float64(inserted))
	}
	_ = s.repo.RecordSourceHealth(ctx, c.ID(), latestObs, true, "")
}

// IngestSDRBatch persists a validated SDR agent push payload (FR-SDR-01..03).
func (s *Service) IngestSDRBatch(ctx context.Context, payload SDRPushPayload) (SDRPushResult, error) {
	if payload.Node == nil && len(payload.Observations) == 0 {
		return SDRPushResult{}, errors.New("empty sdr push payload")
	}

	now := s.nowFn()
	var res SDRPushResult
	var defaultNodeID string

	if payload.Node != nil {
		nodeSkew, err := s.ingestSDRNode(ctx, *payload.Node, now)
		if err != nil {
			return SDRPushResult{}, err
		}
		res.ClockSkew = res.ClockSkew || nodeSkew
		defaultNodeID = payload.Node.NodeID
	}

	if len(payload.Observations) > 0 {
		obsRes, err := s.ingestSDRObservations(ctx, payload.Observations, defaultNodeID, now)
		if err != nil {
			return SDRPushResult{}, err
		}
		res.Accepted = obsRes.Accepted
		res.Deduplicated = obsRes.Deduplicated
		res.ClockSkew = res.ClockSkew || obsRes.ClockSkew
	}
	return res, nil
}

func (s *Service) ingestSDRNode(ctx context.Context, node domain.Node, now time.Time) (bool, error) {
	if err := node.Normalize(now); err != nil {
		return false, err
	}
	if err := s.repo.UpsertNode(ctx, node); err != nil {
		return false, fmt.Errorf("upsert sdr node: %w", err)
	}
	_ = s.repo.RecordSourceHealth(ctx, node.NodeID, node.LastHeartbeatAt, true, "")
	return node.ClockSkewSuspect, nil
}

func (s *Service) ingestSDRObservations(ctx context.Context, raw []domain.Observation, defaultSourceID string, now time.Time) (SDRPushResult, error) {
	normalized := make([]domain.Observation, 0, len(raw))
	clockSkew := false
	for i := range raw {
		o := raw[i]
		if o.SourceID == "" {
			o.SourceID = defaultSourceID
		}
		if o.LocalPresence {
			o.SourceType = domain.SourceTypeLocalPresence
		} else if o.SourceType == "" {
			o.SourceType = domain.SourceTypeSDR
		}
		if err := o.Normalize(now); err != nil {
			return SDRPushResult{}, fmt.Errorf("invalid observation[%d]: %w", i, err)
		}
		if o.ClockSkewSuspect {
			clockSkew = true
		}
		normalized = append(normalized, o)
	}

	inserted, err := s.repo.UpsertObservations(ctx, normalized)
	if err != nil {
		return SDRPushResult{}, fmt.Errorf("upsert sdr observations: %w", err)
	}
	if s.metrics != nil && inserted > 0 {
		for _, o := range normalized {
			s.metrics.IngestedObservations.WithLabelValues(o.SourceID, string(o.SourceType)).Inc()
		}
	}
	_ = s.repo.RecordSourceHealth(ctx, normalized[0].SourceID, now, true, "")

	return SDRPushResult{
		Accepted:     inserted,
		Deduplicated: len(normalized) - inserted,
		ClockSkew:    clockSkew,
	}, nil
}

func (s *Service) recordUpstreamError(sourceID string) {
	if s.metrics != nil {
		s.metrics.UpstreamErrors.WithLabelValues(sourceID).Inc()
	}
}
