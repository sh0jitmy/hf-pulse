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

// Package predict implements HF propagation estimation, caching, and space weather fallback.
package predict

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/sh0jitmy/hf-pulse/internal/contract"
	"github.com/sh0jitmy/hf-pulse/internal/domain"
	"github.com/sh0jitmy/hf-pulse/internal/platform/telemetry"
)

const defaultModelVersion = "hf-pulse-ionos-v1"

// HeuristicPredictor is the Phase 1 physical/statistical HF propagation model
// implementing contract.Predictor (FR-PRED-01, FR-PRED-03).
type HeuristicPredictor struct {
	version string
}

// NewHeuristicPredictor returns a HeuristicPredictor.
func NewHeuristicPredictor() *HeuristicPredictor {
	return &HeuristicPredictor{version: defaultModelVersion}
}

func (p *HeuristicPredictor) ModelVersion() string { return p.version }

// Predict estimates band-by-band SNR, confidence, MUF, LUF, and multipath delay.
func (p *HeuristicPredictor) Predict(_ context.Context, req domain.PredictionRequest, sw domain.SpaceWeather) (domain.PredictionResult, error) {
	txLat, txLon, txGrid, err := resolvePoint(req.TXGrid, req.TXLat, req.TXLon)
	if err != nil {
		return domain.PredictionResult{}, fmt.Errorf("invalid tx location: %w", err)
	}
	rxLat, rxLon, rxGrid, err := resolvePoint(req.RXGrid, req.RXLat, req.RXLon)
	if err != nil {
		return domain.PredictionResult{}, fmt.Errorf("invalid rx location: %w", err)
	}

	ts := req.Time
	if ts.IsZero() {
		ts = time.Now().UTC()
	} else {
		ts = ts.UTC()
	}

	powerW := req.PowerW
	if powerW <= 0 {
		powerW = 100.0
	}
	antGainDB := antennaGainDB(req.Antenna)

	distKM := domain.DistanceKM(txLat, txLon, rxLat, rxLon)
	bearing := domain.BearingDeg(txLat, txLon, rxLat, rxLon)

	// Midpoint solar zenith approximation to model day/night F2 layer ionization.
	midLat := (txLat + rxLat) / 2.0
	midLon := midpointLon(txLon, rxLon)
	solarElev := approxSolarElevationDeg(midLat, midLon, ts)
	dayFactor := math.Max(0.25, math.Min(1.0, (solarElev+15.0)/75.0))

	sfi := sw.SFI
	if sfi <= 0 {
		sfi = 120.0
	}
	kp := math.Max(0, math.Min(9, sw.KIndex))

	// Base MUF scales with SFI, solar elevation, and path distance (oblique incidence secant factor).
	secantFactor := 1.0 + math.Min(2.2, distKM/2200.0)
	foF2 := (3.2 + 0.032*sfi) * (0.55 + 0.45*dayFactor)
	muf := foF2 * secantFactor * math.Max(0.45, 1.0-0.06*kp)
	muf = math.Round(math.Max(4.0, math.Min(38.0, muf))*10) / 10

	// LUF rises with D-layer absorption during daytime, high distance, and geomagnetic storms.
	luf := (2.2 + 3.2*dayFactor + 0.00045*distKM + 0.45*kp)
	if luf >= muf-1.5 {
		luf = math.Max(2.5, muf-1.5)
	}
	luf = math.Round(luf*10) / 10

	hops := math.Max(1.0, math.Ceil(distKM/3200.0))
	powerGainDB := 10.0 * math.Log10(powerW/100.0)

	allBands := domain.AllHFBands()
	bands := make([]domain.BandPrediction, 0, len(allBands))
	for _, b := range allBands {
		f := b.CenterMHz
		var snr float64
		var conf float64
		open := f >= luf && f <= muf

		// Optimal working frequency (FOT) is ~0.85 * MUF.
		fot := 0.85 * muf
		switch {
		case f > muf:
			// Above MUF: steep ionospheric penetration drop-off.
			snr = -22.0 - (f-muf)*3.2 + powerGainDB + antGainDB - 1.5*kp
			conf = math.Max(0.05, 0.35-(f-muf)*0.05)
		case f < luf:
			// Below LUF: D-layer absorption penalty.
			snr = -18.0 - (luf-f)*2.8 + powerGainDB + antGainDB - 1.8*kp
			conf = math.Max(0.10, 0.45-(luf-f)*0.06)
		default:
			// Inside propagation window: peak SNR near FOT.
			distPenalty := 0.0011 * distKM
			devPenalty := math.Abs(f-fot) * 0.75
			snr = 6.0 - distPenalty - devPenalty + powerGainDB + antGainDB - 1.6*kp
			conf = math.Max(0.35, math.Min(0.95, 0.90-0.04*kp-math.Abs(f-fot)/math.Max(10.0, muf)*0.35))
		}
		if sw.Stale {
			conf = math.Max(0.1, conf*0.85)
		}

		// Multipath delay increases with number of hops and lower frequencies.
		multipathMS := math.Round((0.6+0.45*hops+0.00012*distKM*(14.0/math.Max(3.5, f)))*100) / 100

		bands = append(bands, domain.BandPrediction{
			Band:             b.Name,
			FreqMHz:          f,
			SNR:              math.Round(snr*10) / 10,
			Confidence:       math.Round(conf*100) / 100,
			MUF:              muf,
			LUF:              luf,
			MultipathDelayMS: multipathMS,
			Open:             open && snr >= -20.0,
		})
	}

	return domain.PredictionResult{
		SourceType:   domain.SourceTypeModel,
		ModelVersion: p.version,
		TXGrid:       txGrid,
		RXGrid:       rxGrid,
		DistanceKM:   math.Round(distKM*10) / 10,
		BearingDeg:   math.Round(bearing*10) / 10,
		MUF:          muf,
		LUF:          luf,
		Bands:        bands,
		SpaceWeather: sw,
		GeneratedAt:  time.Now().UTC(),
	}, nil
}

func resolvePoint(grid string, lat, lon float64) (float64, float64, string, error) {
	if strings.TrimSpace(grid) != "" {
		glat, glon, err := domain.GridToLatLon(grid)
		if err != nil {
			return 0, 0, "", err
		}
		norm, _ := domain.NormalizeGrid(grid)
		return glat, glon, norm, nil
	}
	if lat < -90 || lat > 90 || lon < -180 || lon > 180 {
		return 0, 0, "", errors.New("lat/lon out of range")
	}
	return lat, lon, domain.LatLonToGrid(lat, lon, 6), nil
}

func antennaGainDB(ant string) float64 {
	switch strings.ToLower(strings.TrimSpace(ant)) {
	case "yagi", "beam":
		return 6.0
	case "vertical":
		return -1.0
	case "efhw":
		return 0.5
	default: // dipole
		return 2.0
	}
}

func midpointLon(lon1, lon2 float64) float64 {
	diff := lon2 - lon1
	if math.Abs(diff) <= 180 {
		return (lon1 + lon2) / 2.0
	}
	mid := (lon1 + lon2 + 360.0) / 2.0
	if mid > 180 {
		mid -= 360
	}
	return mid
}

func approxSolarElevationDeg(lat, lon float64, t time.Time) float64 {
	dayOfYear := float64(t.YearDay())
	decl := 23.44 * math.Sin(2*math.Pi*(dayOfYear-81)/365.0)
	utcHours := float64(t.Hour()) + float64(t.Minute())/60.0
	solarTime := utcHours + lon/15.0
	hourAngle := (solarTime - 12.0) * 15.0

	latR := lat * math.Pi / 180.0
	declR := decl * math.Pi / 180.0
	haR := hourAngle * math.Pi / 180.0

	sinElev := math.Sin(latR)*math.Sin(declR) + math.Cos(latR)*math.Cos(declR)*math.Cos(haR)
	sinElev = math.Max(-1, math.Min(1, sinElev))
	return math.Asin(sinElev) * 180.0 / math.Pi
}

type cacheEntry struct {
	result    domain.PredictionResult
	expiresAt time.Time
}

// Service coordinates cached propagation predictions with space weather fallback.
type Service struct {
	repo       contract.Repository
	predictor  contract.Predictor
	metrics    *telemetry.Metrics
	cacheTTL   time.Duration
	staleAfter time.Duration

	mu    sync.RWMutex
	cache map[string]cacheEntry
	sf    singleflight.Group
}

// NewService constructs a predict.Service.
func NewService(repo contract.Repository, predictor contract.Predictor, metrics *telemetry.Metrics, staleAfter time.Duration) *Service {
	if predictor == nil {
		predictor = NewHeuristicPredictor()
	}
	if staleAfter <= 0 {
		staleAfter = 10 * time.Minute
	}
	return &Service{
		repo:       repo,
		predictor:  predictor,
		metrics:    metrics,
		cacheTTL:   60 * time.Second,
		staleAfter: staleAfter,
		cache:      make(map[string]cacheEntry),
	}
}

// PredictionResponse wraps PredictionResult with mandatory ResponseMeta.
type PredictionResponse struct {
	domain.ResponseMeta
	Prediction domain.PredictionResult `json:"prediction"`
}

// Predict evaluates or serves from cache a propagation prediction for req.
func (s *Service) Predict(ctx context.Context, req domain.PredictionRequest) (PredictionResponse, error) {
	now := time.Now().UTC()
	if req.Time.IsZero() {
		req.Time = now
	}
	sw, meta := s.currentSpaceWeatherAndMeta(ctx, now)

	key := fmt.Sprintf("%s|%s|%.2f|%.2f|%.2f|%.2f|%s|%.0f|%s|%.0f|%.1f|%v",
		req.TXGrid, req.RXGrid, req.TXLat, req.TXLon, req.RXLat, req.RXLon,
		req.Time.UTC().Truncate(10*time.Minute).Format(time.RFC3339),
		req.PowerW, req.Antenna, sw.SFI, sw.KIndex, sw.Stale,
	)

	if res, ok := s.getCache(key, now); ok {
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
		s.setCache(key, res, now.Add(s.cacheTTL))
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

func (s *Service) currentSpaceWeatherAndMeta(ctx context.Context, now time.Time) (domain.SpaceWeather, domain.ResponseMeta) {
	var sw domain.SpaceWeather
	if s.repo != nil {
		latest, err := s.repo.LatestSpaceWeather(ctx)
		if err == nil && latest != nil {
			sw = *latest
			if sw.IsExpired(now) {
				sw.Stale = true
			}
		} else {
			sw = domain.DefaultSpaceWeather(now)
		}
	} else {
		sw = domain.DefaultSpaceWeather(now)
	}

	meta := BuildResponseMeta(ctx, s.repo, s.staleAfter, now)
	if sw.Stale {
		meta.Degraded = true
	}
	return sw, meta
}

func (s *Service) getCache(key string, now time.Time) (domain.PredictionResult, bool) {
	s.mu.RLock()
	entry, ok := s.cache[key]
	s.mu.RUnlock()
	if !ok || now.After(entry.expiresAt) {
		return domain.PredictionResult{}, false
	}
	return entry.result, true
}

func (s *Service) setCache(key string, res domain.PredictionResult, exp time.Time) {
	s.mu.Lock()
	if len(s.cache) > 2048 {
		s.cache = make(map[string]cacheEntry)
	}
	s.cache[key] = cacheEntry{result: res, expiresAt: exp}
	s.mu.Unlock()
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
			meta.SourceAges[id] = -1
			meta.Degraded = true
			continue
		}
		age := int64(now.UTC().Sub(h.LastSuccessAt.UTC()).Seconds())
		if age < 0 {
			age = 0
		}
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
