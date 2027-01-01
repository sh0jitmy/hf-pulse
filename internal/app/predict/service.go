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

// Package predict orchestrates cached HF propagation predictions and space weather fallback.
package predict

import (
	"context"
	"fmt"
	"io"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/sh0jitmy/hf-pulse/internal/contract"
	"github.com/sh0jitmy/hf-pulse/internal/domain"
	"github.com/sh0jitmy/hf-pulse/internal/platform/cache"
	"github.com/sh0jitmy/hf-pulse/internal/platform/telemetry"
)

const (
	defaultModelVersion      = "hf-pulse-ionos-v1"
	defaultPredictCacheTTL   = 60 * time.Second
	defaultPredictCacheSize  = 2048
	defaultStaleAfter        = 10 * time.Minute
	predictKeyTimeResolution = 10 * time.Minute
	missingSourceAgeSec      = -1
)

// HeuristicPredictor adapts domain.EvaluatePropagation to contract.Predictor (FR-PRED-01, FR-PRED-03).
type HeuristicPredictor struct {
	version string
}

// NewHeuristicPredictor returns a HeuristicPredictor.
func NewHeuristicPredictor() *HeuristicPredictor {
	return &HeuristicPredictor{version: defaultModelVersion}
}

func (p *HeuristicPredictor) ModelVersion() string { return p.version }

// Predict delegates propagation physics calculation to the domain layer.
func (p *HeuristicPredictor) Predict(_ context.Context, req domain.PredictionRequest, sw domain.SpaceWeather) (domain.PredictionResult, error) {
	return domain.EvaluatePropagation(req, sw, p.version, time.Now().UTC())
}

// PredictionResponse wraps PredictionResult with mandatory ResponseMeta.
type PredictionResponse struct {
	domain.ResponseMeta
	Prediction domain.PredictionResult `json:"prediction"`
}

// Service coordinates cached propagation predictions with space weather fallback.
type Service struct {
	repo       contract.Repository
	predictor  contract.Predictor
	metrics    *telemetry.Metrics
	cache      *cache.TTLCache[domain.PredictionResult]
	cacheTTL   time.Duration
	staleAfter time.Duration
	sf         singleflight.Group
}

// NewService constructs a predict.Service.
func NewService(repo contract.Repository, predictor contract.Predictor, metrics *telemetry.Metrics, staleAfter time.Duration) *Service {
	if predictor == nil {
		predictor = NewHeuristicPredictor()
	}
	if staleAfter <= 0 {
		staleAfter = defaultStaleAfter
	}
	return &Service{
		repo:       repo,
		predictor:  predictor,
		metrics:    metrics,
		cache:      cache.NewTTLCache[domain.PredictionResult](defaultPredictCacheSize),
		cacheTTL:   defaultPredictCacheTTL,
		staleAfter: staleAfter,
	}
}

// Predict evaluates or serves from cache a propagation prediction for req.
func (s *Service) Predict(ctx context.Context, req domain.PredictionRequest) (PredictionResponse, error) {
	now := time.Now().UTC()
	if req.Time.IsZero() {
		req.Time = now
	}
	sw, meta := s.currentSpaceWeatherAndMeta(ctx, now)
	key := buildCacheKey(req, sw)

	if res, ok := s.cache.Get(key, now); ok {
		if s.metrics != nil {
			s.metrics.CacheHits.WithLabelValues("predict").Inc()
		}
		return PredictionResponse{ResponseMeta: meta, Prediction: res}, nil
	}
	if s.metrics != nil {
		s.metrics.CacheMisses.WithLabelValues("predict").Inc()
	}

	val, err, _ := s.sf.Do(key, func() (any, error) {
		start := time.Now()
		res, perr := s.predictor.Predict(ctx, req, sw)
		if perr != nil {
			return nil, perr
		}
		if s.metrics != nil {
			s.metrics.PredictionDuration.WithLabelValues(s.predictor.ModelVersion()).Observe(time.Since(start).Seconds())
		}
		s.cache.Set(key, res, now.Add(s.cacheTTL))
		return res, nil
	})
	if err != nil {
		return PredictionResponse{}, err
	}
	return PredictionResponse{
		ResponseMeta: meta,
		Prediction:   val.(domain.PredictionResult),
	}, nil
}

// LatestSpaceWeather returns the latest space weather snapshot with staleness and ResponseMeta.
func (s *Service) LatestSpaceWeather(ctx context.Context) (domain.SpaceWeather, domain.ResponseMeta) {
	return s.currentSpaceWeatherAndMeta(ctx, time.Now().UTC())
}

// Predict24h computes a VOACAP-style 24-hour × HF-band propagation reliability matrix.
func (s *Service) Predict24h(ctx context.Context, req domain.PredictionRequest) (domain.PropagationMatrix24h, domain.ResponseMeta, error) {
	now := time.Now().UTC()
	if req.Time.IsZero() {
		req.Time = now
	}
	sw, meta := s.currentSpaceWeatherAndMeta(ctx, now)
	mat, err := domain.Evaluate24hMatrix(req, sw, s.predictor.ModelVersion(), now)
	if err != nil {
		return domain.PropagationMatrix24h{}, meta, err
	}
	return mat, meta, nil
}

// ConcentricZones computes omnidirectional HF ground-wave, skip-zone, and skywave radii around txGrid.
func (s *Service) ConcentricZones(ctx context.Context, txGrid, band string, powerW float64) (domain.ConcentricPropagationZones, domain.ResponseMeta, error) {
	now := time.Now().UTC()
	sw, meta := s.currentSpaceWeatherAndMeta(ctx, now)
	zones, err := domain.EvaluateConcentricZones(txGrid, band, powerW, sw, now)
	if err != nil {
		return domain.ConcentricPropagationZones{}, meta, err
	}
	return zones, meta, nil
}

// MobileCoverage evaluates omnidirectional HF coverage footprint and distance-range optimal
// bands from an arbitrary map point using the mobile station's frequency, power, antenna,
// antenna height, attenuation, and HF-IP channel bandwidth.
func (s *Service) MobileCoverage(ctx context.Context, req domain.MobileCoverageRequest) (domain.MobileCoverageResult, domain.ResponseMeta, error) {
	now := time.Now().UTC()
	sw, meta := s.currentSpaceWeatherAndMeta(ctx, now)
	res, err := domain.EvaluateMobileCoverage(req, sw, s.predictor.ModelVersion(), now)
	if err != nil {
		return domain.MobileCoverageResult{}, meta, err
	}
	return res, meta, nil
}

// StationPairAdvisor evaluates bidirectional propagation (From->To and To->From) and
// computes Power & Antenna What-If comparison tables for selecting optimal HF/HF-IP equipment.
func (s *Service) StationPairAdvisor(ctx context.Context, from, to domain.MobileStation) (domain.StationPairAdvisorResult, domain.ResponseMeta, error) {
	now := time.Now().UTC()
	sw, meta := s.currentSpaceWeatherAndMeta(ctx, now)
	res, err := domain.EvaluateStationPairAdvisor(from, to, sw, s.predictor.ModelVersion(), now)
	if err != nil {
		return domain.StationPairAdvisorResult{}, meta, err
	}
	return res, meta, nil
}

// EvaluateMultiStation evaluates 1:N (Multicast/Broadcast) or N:1 (Base RX Watch) link quality
// across a group of peer stations using the latest SpaceWeather.
func (s *Service) EvaluateMultiStation(ctx context.Context, mode string, anchor domain.MobileStation, peers []domain.MobileStation) (domain.MultiStationEvalResult, domain.ResponseMeta, error) {
	now := time.Now().UTC()
	sw, meta := s.currentSpaceWeatherAndMeta(ctx, now)
	res, err := domain.EvaluateMultiStationLinks(mode, anchor, peers, sw, s.predictor.ModelVersion(), now)
	if err != nil {
		return domain.MultiStationEvalResult{}, meta, err
	}
	return res, meta, nil
}

// StationReachability evaluates both Outbound (1->N footprint inclusion) and Inbound (N->1 local reception)
// for a single anchor station against peer stations.
func (s *Service) StationReachability(ctx context.Context, station domain.MobileStation, peers []domain.MobileStation) (domain.StationReachabilityResult, domain.ResponseMeta, error) {
	now := time.Now().UTC()
	sw, meta := s.currentSpaceWeatherAndMeta(ctx, now)
	res, err := domain.EvaluateStationReachability(station, peers, sw, s.predictor.ModelVersion(), now)
	if err != nil {
		return domain.StationReachabilityResult{}, meta, err
	}
	return res, meta, nil
}

// SolarHistoryAndForecast returns historical SSN/SFI observations (facts, merged with
// the bundled Solar Cycle 24-25 baseline when DB history is sparse) and time-series forecast (model).
func (s *Service) SolarHistoryAndForecast(ctx context.Context, historyDays, forecastDays int) (domain.SolarSeriesResult, domain.ResponseMeta, error) {
	return s.SolarHistoryAndForecastWithAlgo(ctx, historyDays, forecastDays, domain.SolarAlgoHoltBartels)
}

// SolarHistoryAndForecastWithAlgo returns historical SSN/SFI observations and a forecast generated
// by the requested algorithm (holt-bartels27, ridge-ml, knn-analog, solar-cycle-harmonic, ensemble-ml).
func (s *Service) SolarHistoryAndForecastWithAlgo(ctx context.Context, historyDays, forecastDays int, algo string) (domain.SolarSeriesResult, domain.ResponseMeta, error) {
	now := time.Now().UTC()
	var since time.Time
	if historyDays > 0 {
		since = now.AddDate(0, 0, -historyDays)
	}
	meta := BuildResponseMeta(ctx, s.repo, s.staleAfter, now)

	// Start with bundled Public Domain NOAA/SILSO Solar Cycle 24-25 baseline so multi-year
	// history is always available offline/on-prem, then overlay DB/CSV/live observations.
	baseline := domain.BaselineSolarHistory(since)
	byDate := make(map[string]domain.SpaceWeather, len(baseline))
	for _, b := range baseline {
		byDate[b.ObservedAt.UTC().Format("2006-01-02")] = b
	}

	if s.repo != nil {
		rows, err := s.repo.QuerySpaceWeatherHistory(ctx, since, 5000)
		if err != nil {
			meta.Degraded = true
		} else {
			for _, r := range rows {
				byDate[r.ObservedAt.UTC().Format("2006-01-02")] = r
			}
		}
	}

	merged := make([]domain.SpaceWeather, 0, len(byDate))
	for _, v := range byDate {
		merged = append(merged, v)
	}
	res := domain.ForecastSolarSeriesWithAlgo(merged, forecastDays, algo)
	return res, meta, nil
}

// ImportSpaceWeatherCSV parses and persists historical solar/geomagnetic CSV records.
func (s *Service) ImportSpaceWeatherCSV(ctx context.Context, r io.Reader, sourceID string) (int, error) {
	items, err := domain.ParseSpaceWeatherCSV(r, sourceID)
	if err != nil {
		return 0, err
	}
	if len(items) == 0 {
		return 0, nil
	}
	saved, err := s.repo.SaveSpaceWeatherBatch(ctx, items)
	if err != nil {
		return 0, err
	}
	latest := items[len(items)-1]
	_ = s.repo.RecordSourceHealth(ctx, latest.SourceID, latest.ObservedAt, true, "")
	return saved, nil
}

func (s *Service) currentSpaceWeatherAndMeta(ctx context.Context, now time.Time) (domain.SpaceWeather, domain.ResponseMeta) {
	sw := domain.DefaultSpaceWeather(now)
	if s.repo != nil {
		if latest, err := s.repo.LatestSpaceWeather(ctx); err == nil && latest != nil {
			sw = *latest
			if sw.IsExpired(now) {
				sw.Stale = true
			}
		}
	}

	meta := BuildResponseMeta(ctx, s.repo, s.staleAfter, now)
	if sw.Stale {
		meta.Degraded = true
	}
	return sw, meta
}

func buildCacheKey(req domain.PredictionRequest, sw domain.SpaceWeather) string {
	return fmt.Sprintf("%s|%s|%.2f|%.2f|%.2f|%.2f|%s|%.0f|%s|%.1f|%.1f|%.0f|%.1f|%.0f|%.1f|%v",
		req.TXGrid, req.RXGrid, req.TXLat, req.TXLon, req.RXLat, req.RXLon,
		req.Time.UTC().Truncate(predictKeyTimeResolution).Format(time.RFC3339),
		req.PowerW, req.Antenna, req.AntennaHeightM, req.AttenuationDB, req.BandwidthHz, req.TargetFreqKHz,
		sw.SFI, sw.KIndex, sw.Stale,
	)
}

// BuildResponseMeta computes degraded status and per-source age seconds from source_health.
func BuildResponseMeta(ctx context.Context, repo contract.Repository, staleAfter time.Duration, now time.Time) domain.ResponseMeta {
	meta := domain.ResponseMeta{
		Degraded:    false,
		GeneratedAt: now.UTC(),
		SourceAges:  make(map[string]int64),
	}
	if repo == nil {
		meta.Degraded = true
		return meta
	}
	healthMap, err := repo.GetSourceHealth(ctx)
	if err != nil || len(healthMap) == 0 {
		meta.Degraded = true
		return meta
	}

	anyHealthy := false
	for id, h := range healthMap {
		if h.LastSuccessAt.IsZero() {
			meta.SourceAges[id] = missingSourceAgeSec
			meta.Degraded = true
			continue
		}
		age := max(int64(0), int64(now.UTC().Sub(h.LastSuccessAt.UTC()).Seconds()))
		meta.SourceAges[id] = age
		if !h.Healthy || time.Duration(age)*time.Second > staleAfter {
			meta.Degraded = true
		} else {
			anyHealthy = true
		}
	}
	if !anyHealthy {
		meta.Degraded = true
	}
	return meta
}
