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

// Package mapquery aggregates RF observations into LOD-aware radar map paths,
// grid density cells, and receiver node views with degraded-mode resilience.
package mapquery

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/sh0jitmy/hf-pulse/internal/app/predict"
	"github.com/sh0jitmy/hf-pulse/internal/contract"
	"github.com/sh0jitmy/hf-pulse/internal/domain"
	"github.com/sh0jitmy/hf-pulse/internal/platform/telemetry"
)

const (
	defaultMaxElements = 500
	hardMaxElements    = 1000
	nodeOfflineAfter   = 5 * time.Minute
)

// PathsRequest holds query parameters for GET /v1/map/paths.
type PathsRequest struct {
	Band        string
	Mode        string
	Window      string // 5m, 15m, 60m, 24h
	Zoom        int
	BBox        domain.BBox
	MaxElements int
}

// PathEstimate embeds a model comparison for a specific path (UI-DRAWER).
type PathEstimate struct {
	SourceType   domain.SourceType `json:"source_type"`
	ModelVersion string            `json:"model_version"`
	SNR          float64           `json:"snr"`
	MUF          float64           `json:"muf"`
	Confidence   float64           `json:"confidence"`
	Open         bool              `json:"open"`
}

// MapPath is an aggregated LOD path returned by GET /v1/map/paths.
type MapPath struct {
	TXGrid4          string              `json:"tx_grid4"`
	RXGrid4          string              `json:"rx_grid4"`
	TXGrid           string              `json:"tx_grid,omitempty"`
	RXGrid           string              `json:"rx_grid,omitempty"`
	Band             string              `json:"band"`
	Modes            []string            `json:"modes"`
	Count            int                 `json:"count"`
	MinSNR           float64             `json:"min_snr"`
	MaxSNR           float64             `json:"max_snr"`
	LatestSNR        float64             `json:"latest_snr"`
	LastSeenAt       time.Time           `json:"last_seen_at"`
	SpotAgeSec       int64               `json:"spot_age_sec"`
	FreshnessAlpha   float64             `json:"freshness_alpha"`
	SourceTypes      []domain.SourceType `json:"source_types"`
	LocalPresence    bool                `json:"local_presence"`
	ArcPoints        [][]domain.Point    `json:"arc_points"`
	Score            float64             `json:"score"`
	Estimate         *PathEstimate       `json:"estimate,omitempty"`
	WebSDRRefURL     string              `json:"websdr_ref_url,omitempty"`
	SampleTXCallsign string              `json:"sample_tx_callsign,omitempty"`
	SampleRXCallsign string              `json:"sample_rx_callsign,omitempty"`
}

// DensityCell aggregates spot activity per Maidenhead Grid4 square.
type DensityCell struct {
	Grid4      string    `json:"grid4"`
	Lat        float64   `json:"lat"`
	Lon        float64   `json:"lon"`
	Count      int       `json:"count"`
	MaxSNR     float64   `json:"max_snr"`
	LastSeenAt time.Time `json:"last_seen_at"`
}

// PathsResponse is the payload for GET /v1/map/paths.
type PathsResponse struct {
	domain.ResponseMeta
	Window       string                   `json:"window"`
	Zoom         int                      `json:"zoom"`
	MaxElements  int                      `json:"max_elements"`
	TotalMatched int                      `json:"total_matched"`
	SpaceWeather domain.SpaceWeather      `json:"space_weather"`
	Paths        []MapPath                `json:"paths"`
	Density      []DensityCell            `json:"density"`
	FallbackEst  *domain.PredictionResult `json:"fallback_estimate,omitempty"`
}

// NodesRequest holds query parameters for GET /v1/map/nodes.
type NodesRequest struct {
	BBox       domain.BBox
	SourceType domain.SourceType
}

// NodesResponse is the payload for GET /v1/map/nodes.
type NodesResponse struct {
	domain.ResponseMeta
	Nodes []domain.Node `json:"nodes"`
}

// Service implements radar map LOD queries.
type Service struct {
	repo       contract.Repository
	predSvc    *predict.Service
	websdr     contract.WebSDRChecker
	metrics    *telemetry.Metrics
	staleAfter time.Duration
	nowFn      func() time.Time
}

// NewService constructs a mapquery.Service.
func NewService(
	repo contract.Repository,
	predSvc *predict.Service,
	websdr contract.WebSDRChecker,
	metrics *telemetry.Metrics,
	staleAfter time.Duration,
) *Service {
	if staleAfter <= 0 {
		staleAfter = 10 * time.Minute
	}
	return &Service{
		repo:       repo,
		predSvc:    predSvc,
		websdr:     websdr,
		metrics:    metrics,
		staleAfter: staleAfter,
		nowFn:      func() time.Time { return time.Now().UTC() },
	}
}

// QueryPaths aggregates observations into LOD-capped great-circle paths.
// Even when all upstream connectors are stopped or degraded, it returns HTTP-200-ready
// response data with degraded: true and a fallback model estimate (Acceptance Criterion 1).
func (s *Service) QueryPaths(ctx context.Context, req PathsRequest) (PathsResponse, error) {
	now := s.nowFn()
	winDur, err := domain.ParseWindow(req.Window)
	if err != nil {
		return PathsResponse{}, err
	}
	winLabel := req.Window
	if strings.TrimSpace(winLabel) == "" {
		winLabel = "15m"
	}

	maxElems := req.MaxElements
	if maxElems <= 0 {
		maxElems = lodLimitForZoom(req.Zoom)
	}
	if maxElems > hardMaxElements {
		maxElems = hardMaxElements
	}

	sw, meta := s.predSvc.LatestSpaceWeather(ctx)

	obs, err := s.repo.QueryObservations(ctx, contract.ObservationFilter{
		Since: now.Add(-winDur),
		Band:  req.Band,
		Mode:  req.Mode,
		Limit: 10000,
	})
	if err != nil {
		// Graceful degradation on read failure: still return model estimate.
		meta.Degraded = true
		obs = nil
	}

	type aggKey struct {
		tx4  string
		rx4  string
		band string
	}
	type aggBucket struct {
		tx4          string
		rx4          string
		txFull       string
		rxFull       string
		band         string
		count        int
		minSNR       float64
		maxSNR       float64
		latestSNR    float64
		lastSeen     time.Time
		sourceSet    map[domain.SourceType]struct{}
		modeSet      map[string]struct{}
		localOnly    bool
		sampleTXCall string
		sampleRXCall string
		sampleFreq   float64
	}

	buckets := make(map[aggKey]*aggBucket)
	densityMap := make(map[string]*DensityCell)

	for i := range obs {
		o := obs[i]
		tx4 := domain.Grid4(o.TXGrid)
		rx4 := domain.Grid4(o.RXGrid)
		if tx4 == "" && rx4 == "" {
			continue
		}
		if tx4 == "" {
			tx4 = rx4
		}
		if rx4 == "" {
			rx4 = tx4
		}

		// Accumulate grid density for Spots / Density layer.
		for _, g4 := range []string{tx4, rx4} {
			if lat, lon, gerr := domain.GridToLatLon(g4); gerr == nil && req.BBox.Contains(lat, lon) {
				cell, ok := densityMap[g4]
				if !ok {
					cell = &DensityCell{Grid4: g4, Lat: lat, Lon: lon, MaxSNR: o.SNR, LastSeenAt: o.ObservedAt}
					densityMap[g4] = cell
				}
				cell.Count++
				if o.SNR > cell.MaxSNR {
					cell.MaxSNR = o.SNR
				}
				if o.ObservedAt.After(cell.LastSeenAt) {
					cell.LastSeenAt = o.ObservedAt
				}
			}
		}

		txLat, txLon, err1 := domain.GridToLatLon(tx4)
		rxLat, rxLon, err2 := domain.GridToLatLon(rx4)
		if err1 != nil || err2 != nil {
			continue
		}
		if req.BBox.Valid && !req.BBox.Contains(txLat, txLon) && !req.BBox.Contains(rxLat, rxLon) {
			continue
		}

		k := aggKey{tx4: tx4, rx4: rx4, band: o.Band}
		b, ok := buckets[k]
		if !ok {
			b = &aggBucket{
				tx4:          tx4,
				rx4:          rx4,
				txFull:       o.TXGrid,
				rxFull:       o.RXGrid,
				band:         o.Band,
				minSNR:       o.SNR,
				maxSNR:       o.SNR,
				latestSNR:    o.SNR,
				lastSeen:     o.ObservedAt,
				sourceSet:    make(map[domain.SourceType]struct{}),
				modeSet:      make(map[string]struct{}),
				localOnly:    o.LocalPresence || o.SourceType == domain.SourceTypeLocalPresence,
				sampleTXCall: o.TXCallsign,
				sampleRXCall: o.RXCallsign,
				sampleFreq:   o.FreqKHz,
			}
			buckets[k] = b
		}
		b.count++
		if o.SNR < b.minSNR {
			b.minSNR = o.SNR
		}
		if o.SNR > b.maxSNR {
			b.maxSNR = o.SNR
		}
		if o.ObservedAt.After(b.lastSeen) {
			b.lastSeen = o.ObservedAt
			b.latestSNR = o.SNR
			if o.TXCallsign != "" {
				b.sampleTXCall = o.TXCallsign
			}
			if o.RXCallsign != "" {
				b.sampleRXCall = o.RXCallsign
			}
		}
		b.sourceSet[o.SourceType] = struct{}{}
		if o.Mode != "" {
			b.modeSet[o.Mode] = struct{}{}
		}
		if !o.LocalPresence && o.SourceType != domain.SourceTypeLocalPresence {
			b.localOnly = false
		}
	}

	arcSteps := arcStepsForZoom(req.Zoom)
	paths := make([]MapPath, 0, len(buckets))
	for _, b := range buckets {
		ageSec := int64(math.Max(0, now.Sub(b.lastSeen).Seconds()))
		freshness := math.Max(0.15, 1.0-float64(ageSec)/math.Max(1.0, winDur.Seconds()))
		snrFactor := math.Max(0.2, (b.maxSNR+30.0)/40.0)
		score := math.Round(float64(b.count)*freshness*snrFactor*100) / 100

		srcTypes := make([]domain.SourceType, 0, len(b.sourceSet))
		for st := range b.sourceSet {
			srcTypes = append(srcTypes, st)
		}
		sort.Slice(srcTypes, func(i, j int) bool { return srcTypes[i] < srcTypes[j] })

		modes := make([]string, 0, len(b.modeSet))
		for m := range b.modeSet {
			modes = append(modes, m)
		}
		sort.Strings(modes)

		txLat, txLon, _ := domain.GridToLatLon(b.tx4)
		rxLat, rxLon, _ := domain.GridToLatLon(b.rx4)
		arc := domain.GreatCircleSegments(txLat, txLon, rxLat, rxLon, arcSteps)

		mp := MapPath{
			TXGrid4:          b.tx4,
			RXGrid4:          b.rx4,
			Band:             b.band,
			Modes:            modes,
			Count:            b.count,
			MinSNR:           b.minSNR,
			MaxSNR:           b.maxSNR,
			LatestSNR:        b.latestSNR,
			LastSeenAt:       b.lastSeen,
			SpotAgeSec:       ageSec,
			FreshnessAlpha:   math.Round(freshness*100) / 100,
			SourceTypes:      srcTypes,
			LocalPresence:    b.localOnly,
			ArcPoints:        arc,
			Score:            score,
			SampleTXCallsign: b.sampleTXCall,
			SampleRXCallsign: b.sampleRXCall,
		}
		// High zoom (>=6) exposes 6-char grid detail while staying at Maidenhead grid center (UI-LOD-03).
		if req.Zoom >= 6 {
			mp.TXGrid = b.txFull
			mp.RXGrid = b.rxFull
		}
		if s.websdr != nil {
			freq := b.sampleFreq
			if freq <= 0 {
				freq = domain.BandCenterMHz(b.band) * 1000.0
			}
			mode := "usb"
			if len(modes) > 0 {
				mode = modes[0]
			}
			mp.WebSDRRefURL = s.websdr.ReferenceURL(freq, mode)
		}
		paths = append(paths, mp)
	}

	// Sort by priority score (frequency x freshness x SNR) descending and cap at maxElems (UI-LOD-02).
	sort.Slice(paths, func(i, j int) bool {
		if paths[i].Score != paths[j].Score {
			return paths[i].Score > paths[j].Score
		}
		return paths[i].LastSeenAt.After(paths[j].LastSeenAt)
	})
	totalMatched := len(paths)
	if len(paths) > maxElems {
		paths = paths[:maxElems]
	}

	// Attach model prediction comparisons to top paths (up to 64 for low latency).
	for i := 0; i < len(paths) && i < 64; i++ {
		if s.predSvc == nil {
			break
		}
		pres, perr := s.predSvc.Predict(ctx, domain.PredictionRequest{
			TXGrid: paths[i].TXGrid4,
			RXGrid: paths[i].RXGrid4,
			Time:   now,
		})
		if perr != nil {
			continue
		}
		for _, bp := range pres.Prediction.Bands {
			if bp.Band == paths[i].Band {
				paths[i].Estimate = &PathEstimate{
					SourceType:   domain.SourceTypeModel,
					ModelVersion: pres.Prediction.ModelVersion,
					SNR:          bp.SNR,
					MUF:          bp.MUF,
					Confidence:   bp.Confidence,
					Open:         bp.Open,
				}
				break
			}
		}
	}

	density := make([]DensityCell, 0, len(densityMap))
	for _, c := range densityMap {
		density = append(density, *c)
	}
	sort.Slice(density, func(i, j int) bool { return density[i].Count > density[j].Count })
	if len(density) > maxElems {
		density = density[:maxElems]
	}

	var fallbackEst *domain.PredictionResult
	if (len(paths) == 0 || meta.Degraded) && s.predSvc != nil {
		// Provide a recent model baseline even when external spot feeds are offline (Acceptance Criterion 1).
		if pres, perr := s.predSvc.Predict(ctx, domain.PredictionRequest{
			TXGrid: "PM95",
			RXGrid: "CM87",
			Time:   now,
		}); perr == nil {
			est := pres.Prediction
			fallbackEst = &est
		}
	}

	return PathsResponse{
		ResponseMeta: meta,
		Window:       winLabel,
		Zoom:         req.Zoom,
		MaxElements:  maxElems,
		TotalMatched: totalMatched,
		SpaceWeather: sw,
		Paths:        paths,
		Density:      density,
		FallbackEst:  fallbackEst,
	}, nil
}

// QueryNodes returns receiver nodes filtered by bbox and source_type with liveness status.
func (s *Service) QueryNodes(ctx context.Context, req NodesRequest) (NodesResponse, error) {
	now := s.nowFn()
	meta := predict.BuildResponseMeta(ctx, s.repo, s.staleAfter, now)

	nodes, err := s.repo.QueryNodes(ctx, contract.NodeFilter{
		BBox:       req.BBox,
		SourceType: req.SourceType,
	})
	if err != nil {
		meta.Degraded = true
		return NodesResponse{ResponseMeta: meta, Nodes: []domain.Node{}}, nil
	}

	offlineCount := 0
	for i := range nodes {
		if now.Sub(nodes[i].LastHeartbeatAt) > nodeOfflineAfter {
			nodes[i].Online = false
		}
		if !nodes[i].Online {
			offlineCount++
		}
	}
	if s.metrics != nil {
		s.metrics.OfflineNodes.Set(float64(offlineCount))
	}
	if nodes == nil {
		nodes = []domain.Node{}
	}
	return NodesResponse{
		ResponseMeta: meta,
		Nodes:        nodes,
	}, nil
}

func lodLimitForZoom(zoom int) int {
	switch {
	case zoom <= 2:
		return 150
	case zoom <= 5:
		return defaultMaxElements
	default:
		return 800
	}
}

func arcStepsForZoom(zoom int) int {
	switch {
	case zoom <= 2:
		return 16
	case zoom <= 5:
		return 24
	default:
		return 32
	}
}

// ParseBBox parses "minLon,minLat,maxLon,maxLat" into domain.BBox.
func ParseBBox(raw string) (domain.BBox, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return domain.BBox{}, nil
	}
	var minLon, minLat, maxLon, maxLat float64
	n, err := fmt.Sscanf(raw, "%f,%f,%f,%f", &minLon, &minLat, &maxLon, &maxLat)
	if err != nil || n != 4 {
		return domain.BBox{}, fmt.Errorf("invalid bbox %q (expected minLon,minLat,maxLon,maxLat)", raw)
	}
	if minLat < -90 || maxLat > 90 || minLat > maxLat {
		return domain.BBox{}, fmt.Errorf("invalid bbox latitude range in %q", raw)
	}
	return domain.BBox{
		MinLon: minLon,
		MinLat: minLat,
		MaxLon: maxLon,
		MaxLat: maxLat,
		Valid:  true,
	}, nil
}
