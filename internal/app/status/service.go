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

// Package status implements on-demand transmission/activity lookup with
// strict separation of factual observations from model estimates, short-term
// caching, and singleflight request coalescing (FR-STATUS-01..03).
package status

import (
	"context"
	"fmt"
	"strings"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/sh0jitmy/hf-pulse/internal/app/predict"
	"github.com/sh0jitmy/hf-pulse/internal/contract"
	"github.com/sh0jitmy/hf-pulse/internal/domain"
	"github.com/sh0jitmy/hf-pulse/internal/platform/cache"
	"github.com/sh0jitmy/hf-pulse/internal/platform/telemetry"
)

const (
	defaultStatusCacheTTL  = 15 * time.Second
	defaultStatusCacheSize = 1024
	defaultStaleAfter      = 10 * time.Minute
	defaultStatusQueryCap  = 200
	defaultFactsTTLSec     = 30
)

// Query specifies an on-demand transmission/activity lookup.
type Query struct {
	Callsign string
	FreqKHz  float64
	Band     string
	Window   string
	TXGrid   string
	RXGrid   string
}

// FactsBlock holds exclusively observed data (spot / sdr / websdr / local_presence).
type FactsBlock struct {
	Active        bool                 `json:"active"`
	TotalCount    int                  `json:"total_count"`
	ObservedAt    *time.Time           `json:"observed_at,omitempty"`
	TTLSec        int                  `json:"ttl_sec"`
	Spots         []domain.Observation `json:"spots"`
	SDR           []domain.Observation `json:"sdr"`
	LocalPresence []domain.Observation `json:"local_presence"`
	WebSDR        []domain.Observation `json:"websdr"`
}

// Response strictly separates facts from model estimates (FR-STATUS-02).
type Response struct {
	domain.ResponseMeta
	Window   string                   `json:"window"`
	Facts    FactsBlock               `json:"facts"`
	Estimate *domain.PredictionResult `json:"estimate,omitempty"`
}

// Service implements FR-STATUS-01..03.
type Service struct {
	repo       contract.Repository
	predSvc    *predict.Service
	metrics    *telemetry.Metrics
	cache      *cache.TTLCache[Response]
	cacheTTL   time.Duration
	staleAfter time.Duration
	sf         singleflight.Group
}

// NewService constructs a status.Service.
func NewService(repo contract.Repository, predSvc *predict.Service, metrics *telemetry.Metrics, staleAfter time.Duration) *Service {
	if staleAfter <= 0 {
		staleAfter = defaultStaleAfter
	}
	return &Service{
		repo:       repo,
		predSvc:    predSvc,
		metrics:    metrics,
		cache:      cache.NewTTLCache[Response](defaultStatusCacheSize),
		cacheTTL:   defaultStatusCacheTTL,
		staleAfter: staleAfter,
	}
}

// Lookup resolves transmission status with caching and in-flight coalescing.
func (s *Service) Lookup(ctx context.Context, q Query) (Response, error) {
	winDur, err := domain.ParseWindow(q.Window)
	if err != nil {
		return Response{}, err
	}
	winLabel := strings.TrimSpace(q.Window)
	if winLabel == "" {
		winLabel = "15m"
	}

	key := buildQueryKey(q, winLabel)
	now := time.Now().UTC()
	if cached, ok := s.cache.Get(key, now); ok {
		if s.metrics != nil {
			s.metrics.CacheHits.WithLabelValues("status").Inc()
		}
		return cached, nil
	}
	if s.metrics != nil {
		s.metrics.CacheMisses.WithLabelValues("status").Inc()
	}

	val, err, _ := s.sf.Do(key, func() (any, error) {
		resp := s.executeLookup(ctx, q, winDur, winLabel, now)
		s.cache.Set(key, resp, now.Add(s.cacheTTL))
		return resp, nil
	})
	if err != nil {
		return Response{}, err
	}
	return val.(Response), nil
}

func (s *Service) executeLookup(ctx context.Context, q Query, winDur time.Duration, winLabel string, now time.Time) Response {
	meta := predict.BuildResponseMeta(ctx, s.repo, s.staleAfter, now)
	obs, qerr := s.repo.QueryObservations(ctx, contract.ObservationFilter{
		Since:    now.Add(-winDur),
		Callsign: q.Callsign,
		Band:     q.Band,
		FreqKHz:  q.FreqKHz,
		Limit:    defaultStatusQueryCap,
	})
	if qerr != nil {
		meta.Degraded = true
		obs = nil
	}

	facts := classifyObservations(obs)
	est := s.optionalEstimate(ctx, q, obs, now)

	return Response{
		ResponseMeta: meta,
		Window:       winLabel,
		Facts:        facts,
		Estimate:     est,
	}
}

func (s *Service) optionalEstimate(ctx context.Context, q Query, obs []domain.Observation, now time.Time) *domain.PredictionResult {
	if s.predSvc == nil {
		return nil
	}
	txGrid, rxGrid := resolveGridPair(q.TXGrid, q.RXGrid, obs)
	if txGrid == "" || rxGrid == "" {
		return nil
	}
	pres, err := s.predSvc.Predict(ctx, domain.PredictionRequest{
		TXGrid: txGrid,
		RXGrid: rxGrid,
		Time:   now,
	})
	if err != nil {
		return nil
	}
	p := pres.Prediction
	return &p
}

func classifyObservations(obs []domain.Observation) FactsBlock {
	facts := FactsBlock{
		TTLSec:        defaultFactsTTLSec,
		Spots:         []domain.Observation{},
		SDR:           []domain.Observation{},
		LocalPresence: []domain.Observation{},
		WebSDR:        []domain.Observation{},
	}
	for i := range obs {
		o := obs[i]
		if !o.SourceType.IsFact() {
			continue
		}
		facts.TotalCount++
		if facts.ObservedAt == nil || o.ObservedAt.After(*facts.ObservedAt) {
			t := o.ObservedAt
			facts.ObservedAt = &t
		}
		switch o.SourceType {
		case domain.SourceTypeSpot:
			facts.Spots = append(facts.Spots, o)
		case domain.SourceTypeSDR:
			facts.SDR = append(facts.SDR, o)
		case domain.SourceTypeLocalPresence:
			facts.LocalPresence = append(facts.LocalPresence, o)
		case domain.SourceTypeWebSDR:
			facts.WebSDR = append(facts.WebSDR, o)
		}
	}
	facts.Active = len(facts.Spots) > 0 || len(facts.SDR) > 0 || len(facts.WebSDR) > 0
	return facts
}

func resolveGridPair(txGrid, rxGrid string, obs []domain.Observation) (string, string) {
	for i := range obs {
		if txGrid == "" && obs[i].TXGrid != "" {
			txGrid = obs[i].TXGrid
		}
		if rxGrid == "" && obs[i].RXGrid != "" {
			rxGrid = obs[i].RXGrid
		}
		if txGrid != "" && rxGrid != "" {
			break
		}
	}
	return txGrid, rxGrid
}

func buildQueryKey(q Query, winLabel string) string {
	return fmt.Sprintf("%s|%.1f|%s|%s|%s|%s",
		strings.ToUpper(strings.TrimSpace(q.Callsign)),
		q.FreqKHz,
		strings.ToLower(strings.TrimSpace(q.Band)),
		winLabel,
		strings.ToUpper(strings.TrimSpace(q.TXGrid)),
		strings.ToUpper(strings.TrimSpace(q.RXGrid)),
	)
}
