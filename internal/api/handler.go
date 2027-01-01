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

// Package api exposes the REST/SSE HTTP endpoints and embedded Radar365-style
// map dashboard for hf-pulse. It depends only on internal/app, internal/contract,
// internal/domain, and internal/platform.
package api

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"

	apispec "github.com/sh0jitmy/hf-pulse/api"
	"github.com/sh0jitmy/hf-pulse/internal/app/ingest"
	"github.com/sh0jitmy/hf-pulse/internal/app/mapquery"
	"github.com/sh0jitmy/hf-pulse/internal/app/predict"
	"github.com/sh0jitmy/hf-pulse/internal/app/status"
	"github.com/sh0jitmy/hf-pulse/internal/contract"
	"github.com/sh0jitmy/hf-pulse/internal/domain"
	"github.com/sh0jitmy/hf-pulse/internal/platform/auth"
	"github.com/sh0jitmy/hf-pulse/internal/platform/ratelimit"
	"github.com/sh0jitmy/hf-pulse/internal/platform/telemetry"
	"github.com/sh0jitmy/hf-pulse/internal/version"
)

// Dependencies groups application services required by the HTTP server.
type Dependencies struct {
	MapQuery  *mapquery.Service
	Predict   *predict.Service
	Status    *status.Service
	Ingest    *ingest.Service
	WebSDR    contract.WebSDRChecker
	Tiles     contract.TileStore
	Auth      *auth.Authenticator
	Limiter   *ratelimit.KeyedLimiter
	Metrics   *telemetry.Metrics
	Logger    *slog.Logger
	SSE       *SSEHub
	UIHandler http.Handler
}

// Server wraps the HTTP handler mux and dependencies.
type Server struct {
	deps             Dependencies
	mux              *http.ServeMux
	stationsMu       sync.RWMutex
	importedStations []domain.ReferenceStation
	mobilesMu        sync.RWMutex
	mobiles          map[string]domain.MobileStation
}

// NewServer constructs an HTTP API + Radar UI server.
func NewServer(deps Dependencies) *Server {
	if deps.Logger == nil {
		deps.Logger = slog.Default()
	}
	if deps.SSE == nil {
		deps.SSE = NewSSEHub()
	}
	if deps.Limiter == nil {
		deps.Limiter = ratelimit.NewKeyedLimiter(30, 60)
	}
	if deps.Auth == nil {
		deps.Auth = auth.NewAuthenticator(nil)
	}

	s := &Server{
		deps:    deps,
		mux:     http.NewServeMux(),
		mobiles: defaultMobileStations(),
	}
	s.registerRoutes()
	return s
}

func defaultMobileStations() map[string]domain.MobileStation {
	now := time.Now().UTC()
	return map[string]domain.MobileStation{
		"sta-jp-hq": {
			ID:             "sta-jp-hq",
			Callsign:       "JA1HQ",
			Name:           "Tokyo Fixed Station (東京固定局)",
			VehicleType:    "fixed",
			Grid:           "PM95",
			Lat:            35.68,
			Lon:            139.77,
			TargetGrid:     "CM87",
			FreqKHz:        14100,
			PowerW:         100,
			Antenna:        "yagi",
			AntennaHeightM: 15.0,
			AttenuationDB:  1.0,
			Mode:           "HFIP24",
			BandwidthHz:    domain.BandwidthForMode("HFIP24"),
			HeadingDeg:     0,
			SpeedKmh:       0,
			Locked:         true,
			UpdatedAt:      now,
		},
		"mob-jp-01": {
			ID:             "mob-jp-01",
			Callsign:       "JA1MOB/M",
			Name:           "Kanto Mobile Unit (車載移動局)",
			VehicleType:    "vehicle",
			Grid:           "PM95",
			Lat:            35.45,
			Lon:            139.35,
			TargetGrid:     "PM74",
			FreqKHz:        7074,
			PowerW:         50,
			Antenna:        "whip",
			AntennaHeightM: 2.5,
			AttenuationDB:  3.0,
			Mode:           "HFIP12",
			BandwidthHz:    domain.BandwidthForMode("HFIP12"),
			HeadingDeg:     245,
			SpeedKmh:       60,
			UpdatedAt:      now,
		},
		"mob-jp-02": {
			ID:             "mob-jp-02",
			Callsign:       "JA6MAR/MM",
			Name:           "Kyushu Maritime Mobile (海上移動局)",
			VehicleType:    "maritime",
			Grid:           "PM52",
			Lat:            32.75,
			Lon:            129.87,
			TargetGrid:     "PM95",
			FreqKHz:        14100,
			PowerW:         100,
			Antenna:        "vertical",
			AntennaHeightM: 6.0,
			AttenuationDB:  1.5,
			Mode:           "HFIP24",
			BandwidthHz:    domain.BandwidthForMode("HFIP24"),
			HeadingDeg:     90,
			SpeedKmh:       22,
			UpdatedAt:      now,
		},
	}
}

// Handler returns the root http.Handler with rate limiting and security headers.
func (s *Server) Handler() http.Handler {
	return s.withMiddleware(s.mux)
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("GET /v1/healthz", s.handleHealthz)
	s.mux.HandleFunc("GET /v1/openapi.yaml", s.handleOpenAPI)
	s.mux.HandleFunc("GET /v1/map/paths", s.handleMapPaths)
	s.mux.HandleFunc("GET /v1/map/nodes", s.handleMapNodes)
	s.mux.HandleFunc("GET /v1/stations", s.handleStations)
	s.mux.HandleFunc("POST /v1/stations/import", s.handleStationsImport)
	s.mux.HandleFunc("GET /v1/mobiles", s.handleListMobiles)
	s.mux.HandleFunc("POST /v1/mobiles", s.handleUpsertMobile)
	s.mux.HandleFunc("DELETE /v1/mobiles/{id}", s.handleDeleteMobile)
	s.mux.HandleFunc("GET /v1/predict", s.handlePredict)
	s.mux.HandleFunc("GET /v1/predict/zones", s.handlePredictZones)
	s.mux.HandleFunc("GET /v1/predict/coverage", s.handlePredictCoverage)
	s.mux.HandleFunc("POST /v1/predict/advisor", s.handlePredictAdvisor)
	s.mux.HandleFunc("POST /v1/predict/multicast", s.handlePredictMulticast)
	s.mux.HandleFunc("POST /v1/predict/station-reach", s.handlePredictStationReach)
	s.mux.HandleFunc("GET /v1/status", s.handleStatus)
	s.mux.HandleFunc("GET /v1/space-weather", s.handleSpaceWeather)
	s.mux.HandleFunc("GET /v1/space-weather/history", s.handleSpaceWeatherHistory)
	s.mux.HandleFunc("POST /v1/space-weather/import", s.handleSpaceWeatherImport)
	s.mux.HandleFunc("POST /v1/ingest/sdr", s.handleIngestSDR)
	s.mux.HandleFunc("POST /v1/websdr/check", s.handleWebSDRCheck)
	s.mux.HandleFunc("GET /v1/events", s.handleSSE)
	s.mux.HandleFunc("GET /tiles/{z}/{x}/{y}", s.handleLocalTile)

	if s.deps.Metrics != nil && s.deps.Metrics.Registry != nil {
		s.mux.Handle("GET /metrics", promhttp.HandlerFor(s.deps.Metrics.Registry, promhttp.HandlerOpts{}))
	}

	if s.deps.UIHandler != nil {
		s.mux.Handle("/", s.deps.UIHandler)
	}
}

func (s *Server) withMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")

		if strings.HasPrefix(r.URL.Path, "/v1/") && r.URL.Path != "/v1/healthz" && r.URL.Path != "/v1/events" {
			host, _, err := net.SplitHostPort(r.RemoteAddr)
			if err != nil {
				host = r.RemoteAddr
			}
			if !s.deps.Limiter.Allow(host) {
				writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "rate limit exceeded"})
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"service": "hf-pulse",
		"version": version.Version,
		"time":    time.Now().UTC(),
	})
}

func (s *Server) handleOpenAPI(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(apispec.OpenAPISpec)
}

func (s *Server) handleMapPaths(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	bbox, err := mapquery.ParseBBox(q.Get("bbox"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	zoom := parseIntDefault(q.Get("zoom"), 3)
	maxElems := parseIntDefault(q.Get("max_elements"), 0)

	resp, err := s.deps.MapQuery.QueryPaths(r.Context(), mapquery.PathsRequest{
		Band:        q.Get("band"),
		Mode:        q.Get("mode"),
		Window:      q.Get("window"),
		Zoom:        zoom,
		BBox:        bbox,
		MaxElements: maxElems,
	})
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleMapNodes(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	bbox, err := mapquery.ParseBBox(q.Get("bbox"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	st := domain.SourceType(strings.TrimSpace(q.Get("source_type")))
	if st != "" && !st.Valid() {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid source_type"})
		return
	}
	resp, err := s.deps.MapQuery.QueryNodes(r.Context(), mapquery.NodesRequest{
		BBox:       bbox,
		SourceType: st,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleStations(w http.ResponseWriter, r *http.Request) {
	cat := strings.TrimSpace(r.URL.Query().Get("category"))
	country := strings.TrimSpace(r.URL.Query().Get("country"))
	onAirOnly := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("on_air_only")), "true")
	now := time.Now().UTC()

	builtin := domain.ReferenceHFStations()
	s.stationsMu.RLock()
	imported := make([]domain.ReferenceStation, len(s.importedStations))
	copy(imported, s.importedStations)
	s.stationsMu.RUnlock()

	merged := make([]domain.ReferenceStation, 0, len(builtin)+len(imported))
	seen := make(map[string]int, len(builtin)+len(imported))
	for _, st := range builtin {
		key := strings.ToUpper(st.Callsign) + "|" + strings.ToUpper(st.Grid)
		seen[key] = len(merged)
		merged = append(merged, st)
	}
	for _, st := range imported {
		key := strings.ToUpper(st.Callsign) + "|" + strings.ToUpper(st.Grid)
		if idx, ok := seen[key]; ok {
			merged[idx] = st
		} else {
			seen[key] = len(merged)
			merged = append(merged, st)
		}
	}

	out := make([]domain.ReferenceStation, 0, len(merged))
	for _, st := range merged {
		if cat != "" && string(st.Category) != cat {
			continue
		}
		if country != "" && !strings.Contains(strings.ToLower(st.Country), strings.ToLower(country)) {
			continue
		}
		st.OnAir = domain.IsScheduleOnAir(st.ScheduleUTC, now)
		if onAirOnly && !st.OnAir {
			continue
		}
		if s.deps.WebSDR != nil && len(st.FreqsKHz) > 0 {
			st.WebSDRURL = s.deps.WebSDR.ReferenceURL(st.FreqsKHz[0], st.Mode)
		}
		out = append(out, st)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"generated_at": now,
		"count":        len(out),
		"stations":     out,
	})
}

func (s *Server) handleStationsImport(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20) // 4 MiB schedule CSV cap
	jpParam := strings.TrimSpace(r.URL.Query().Get("japan_only"))
	japanOnly := jpParam == "" || strings.EqualFold(jpParam, "true") || jpParam == "1"

	parsed, err := domain.ParseBroadcastScheduleCSV(r.Body, domain.BroadcastImportOptions{
		JapanOnly: japanOnly,
	})
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	s.stationsMu.Lock()
	s.importedStations = parsed
	s.stationsMu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{
		"imported":   len(parsed),
		"japan_only": japanOnly,
		"stations":   parsed,
	})
}

func (s *Server) handlePredict(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	bwHz := parseFloatDefault(q.Get("bandwidth_hz"), 0)
	if bwHz <= 0 && q.Get("mode") != "" {
		bwHz = domain.BandwidthForMode(q.Get("mode"))
	}
	req := domain.PredictionRequest{
		TXGrid:         q.Get("tx_grid"),
		RXGrid:         q.Get("rx_grid"),
		TXLat:          parseFloatDefault(q.Get("tx_lat"), 0),
		TXLon:          parseFloatDefault(q.Get("tx_lon"), 0),
		RXLat:          parseFloatDefault(q.Get("rx_lat"), 0),
		RXLon:          parseFloatDefault(q.Get("rx_lon"), 0),
		PowerW:         parseFloatDefault(q.Get("power_w"), 100),
		Antenna:        q.Get("antenna"),
		AntennaHeightM: parseFloatDefault(q.Get("antenna_height_m"), 0),
		AttenuationDB:  parseFloatDefault(q.Get("attenuation_db"), 0),
		BandwidthHz:    bwHz,
		TargetFreqKHz:  parseFloatDefault(q.Get("freq_khz"), 0),
	}
	if ts := strings.TrimSpace(q.Get("time")); ts != "" {
		parsed, err := time.Parse(time.RFC3339, ts)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid time format (use RFC3339)"})
			return
		}
		req.Time = parsed
	}
	resp, err := s.deps.Predict.Predict(r.Context(), req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handlePredictZones(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	txGrid := strings.TrimSpace(q.Get("tx_grid"))
	if txGrid == "" {
		txGrid = "PM95"
	}
	band := strings.TrimSpace(q.Get("band"))
	if band == "" {
		band = "20m"
	}
	powerW := parseFloatDefault(q.Get("power_w"), 100)

	zones, meta, err := s.deps.Predict.ConcentricZones(r.Context(), txGrid, band, powerW)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"degraded":     meta.Degraded,
		"generated_at": meta.GeneratedAt,
		"source_ages":  meta.SourceAges,
		"zones":        zones,
	})
}

func (s *Server) handlePredictCoverage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	bwHz := parseFloatDefault(q.Get("bandwidth_hz"), 0)
	if bwHz <= 0 && q.Get("mode") != "" {
		bwHz = domain.BandwidthForMode(q.Get("mode"))
	}
	req := domain.MobileCoverageRequest{
		Grid:           strings.TrimSpace(q.Get("grid")),
		Lat:            parseFloatDefault(q.Get("lat"), 0),
		Lon:            parseFloatDefault(q.Get("lon"), 0),
		FreqKHz:        parseFloatDefault(q.Get("freq_khz"), 7074),
		PowerW:         parseFloatDefault(q.Get("power_w"), 50),
		Antenna:        strings.TrimSpace(q.Get("antenna")),
		AntennaHeightM: parseFloatDefault(q.Get("antenna_height_m"), 2.5),
		AttenuationDB:  parseFloatDefault(q.Get("attenuation_db"), 0),
		BandwidthHz:    bwHz,
	}
	if req.Grid == "" && req.Lat == 0 && req.Lon == 0 {
		req.Grid = "PM95"
	}
	cov, meta, err := s.deps.Predict.MobileCoverage(r.Context(), req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"degraded":     meta.Degraded,
		"generated_at": meta.GeneratedAt,
		"source_ages":  meta.SourceAges,
		"coverage":     cov,
	})
}

func (s *Server) handlePredictAdvisor(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req struct {
		From domain.MobileStation `json:"from"`
		To   domain.MobileStation `json:"to"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid advisor payload"})
		return
	}
	res, meta, err := s.deps.Predict.StationPairAdvisor(r.Context(), req.From, req.To)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"degraded":     meta.Degraded,
		"generated_at": meta.GeneratedAt,
		"source_ages":  meta.SourceAges,
		"advisor":      res,
	})
}

func (s *Server) handlePredictMulticast(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req struct {
		Mode   string                 `json:"mode"`
		Anchor domain.MobileStation   `json:"anchor"`
		Peers  []domain.MobileStation `json:"peers"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid multicast payload"})
		return
	}
	peers := req.Peers
	if len(peers) == 0 {
		anchorCallUp := strings.ToUpper(strings.TrimSpace(req.Anchor.Callsign))
		s.mobilesMu.RLock()
		for _, m := range s.mobiles {
			if anchorCallUp != "" && strings.ToUpper(strings.TrimSpace(m.Callsign)) == anchorCallUp {
				continue
			}
			peers = append(peers, m)
		}
		s.mobilesMu.RUnlock()
		sort.Slice(peers, func(i, j int) bool {
			return peers[i].Callsign < peers[j].Callsign
		})
	}
	res, meta, err := s.deps.Predict.EvaluateMultiStation(r.Context(), req.Mode, req.Anchor, peers)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"degraded":     meta.Degraded,
		"generated_at": meta.GeneratedAt,
		"source_ages":  meta.SourceAges,
		"multicast":    res,
	})
}

func (s *Server) handlePredictStationReach(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req struct {
		Station domain.MobileStation   `json:"station"`
		Peers   []domain.MobileStation `json:"peers"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid station-reach payload"})
		return
	}
	peers := req.Peers
	if len(peers) == 0 {
		anchorCallUp := strings.ToUpper(strings.TrimSpace(req.Station.Callsign))
		s.mobilesMu.RLock()
		for _, m := range s.mobiles {
			if anchorCallUp != "" && strings.ToUpper(strings.TrimSpace(m.Callsign)) == anchorCallUp {
				continue
			}
			peers = append(peers, m)
		}
		s.mobilesMu.RUnlock()
		sort.Slice(peers, func(i, j int) bool {
			return peers[i].Callsign < peers[j].Callsign
		})
	}
	res, meta, err := s.deps.Predict.StationReachability(r.Context(), req.Station, peers)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"degraded":     meta.Degraded,
		"generated_at": meta.GeneratedAt,
		"source_ages":  meta.SourceAges,
		"reachability": res,
	})
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	resp, err := s.deps.Status.Lookup(r.Context(), status.Query{
		Callsign: q.Get("callsign"),
		FreqKHz:  parseFloatDefault(q.Get("freq_khz"), 0),
		Band:     q.Get("band"),
		Window:   q.Get("window"),
		TXGrid:   q.Get("tx_grid"),
		RXGrid:   q.Get("rx_grid"),
	})
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleSpaceWeather(w http.ResponseWriter, r *http.Request) {
	sw, meta := s.deps.Predict.LatestSpaceWeather(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"degraded":      meta.Degraded,
		"generated_at":  meta.GeneratedAt,
		"source_ages":   meta.SourceAges,
		"space_weather": sw,
	})
}

func (s *Server) handleSpaceWeatherHistory(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	days := parseIntDefault(q.Get("days"), 90)
	forecastDays := parseIntDefault(q.Get("forecast_days"), 30)
	algo := strings.TrimSpace(q.Get("algo"))

	series, meta, err := s.deps.Predict.SolarHistoryAndForecastWithAlgo(r.Context(), days, forecastDays, algo)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"degraded":        meta.Degraded,
		"generated_at":    meta.GeneratedAt,
		"source_ages":     meta.SourceAges,
		"algorithm":       series.Algorithm,
		"model_version":   series.ModelVersion,
		"backtest_mae":    series.BacktestMAE,
		"backtest_rmse":   series.BacktestRMSE,
		"available_algos": series.AvailableAlgos,
		"history":         series.History,
		"forecast":        series.Forecast,
	})
}

func (s *Server) handleListMobiles(w http.ResponseWriter, _ *http.Request) {
	s.mobilesMu.RLock()
	out := make([]domain.MobileStation, 0, len(s.mobiles))
	for _, m := range s.mobiles {
		out = append(out, m)
	}
	s.mobilesMu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	writeJSON(w, http.StatusOK, map[string]any{
		"generated_at": time.Now().UTC(),
		"count":        len(out),
		"mobiles":      out,
	})
}

func (s *Server) handleUpsertMobile(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var m domain.MobileStation
	if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid mobile station json"})
		return
	}
	m.Callsign = strings.ToUpper(strings.TrimSpace(m.Callsign))
	if m.Callsign == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "callsign is required"})
		return
	}
	if strings.TrimSpace(m.ID) == "" {
		s.mobilesMu.RLock()
		for id, existing := range s.mobiles {
			if strings.EqualFold(existing.Callsign, m.Callsign) {
				m.ID = id
				break
			}
		}
		s.mobilesMu.RUnlock()
		if m.ID == "" {
			m.ID = "mob-" + strings.ToLower(strings.ReplaceAll(m.Callsign, "/", "-"))
		}
	}
	if m.Grid != "" {
		if lat, lon, err := domain.GridToLatLon(m.Grid); err == nil {
			m.Lat = lat
			m.Lon = lon
			if norm, nerr := domain.NormalizeGrid(m.Grid); nerr == nil {
				m.Grid = norm
			}
		}
	} else if m.Lat != 0 || m.Lon != 0 {
		m.Grid = domain.LatLonToGrid(m.Lat, m.Lon, domain.Grid6Length)
	} else {
		m.Grid = "PM95"
		m.Lat, m.Lon = 35.65, 139.75
	}
	if m.TargetGrid == "" {
		m.TargetGrid = "PM95"
	}
	if m.PowerW <= 0 {
		m.PowerW = 50
	}
	if m.Antenna == "" {
		m.Antenna = "whip"
	}
	if m.AntennaHeightM <= 0 {
		m.AntennaHeightM = 2.5
	}
	if m.Mode == "" {
		m.Mode = "HFIP12"
	}
	if m.BandwidthHz <= 0 {
		m.BandwidthHz = domain.BandwidthForMode(m.Mode)
	}
	if m.SpeedKmh < 0 {
		m.SpeedKmh = 0
	}
	for m.HeadingDeg < 0 {
		m.HeadingDeg += 360
	}
	for m.HeadingDeg >= 360 {
		m.HeadingDeg -= 360
	}
	if m.VehicleType == "" {
		if m.SpeedKmh == 0 {
			m.VehicleType = "fixed"
		} else {
			m.VehicleType = "vehicle"
		}
	}
	m.UpdatedAt = time.Now().UTC()

	s.mobilesMu.Lock()
	s.mobiles[m.ID] = m
	s.mobilesMu.Unlock()

	writeJSON(w, http.StatusOK, m)
}

func (s *Server) handleDeleteMobile(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	s.mobilesMu.Lock()
	_, existed := s.mobiles[id]
	delete(s.mobiles, id)
	s.mobilesMu.Unlock()
	if !existed {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "mobile station not found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
}

func (s *Server) handleSpaceWeatherImport(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20) // 4 MiB CSV cap
	saved, err := s.deps.Predict.ImportSpaceWeatherCSV(r.Context(), r.Body, "csv-import")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"imported": saved,
	})
}

func (s *Server) handleLocalTile(w http.ResponseWriter, r *http.Request) {
	if s.deps.Tiles == nil || !s.deps.Tiles.Enabled() {
		http.NotFound(w, r)
		return
	}
	z, errZ := strconv.Atoi(r.PathValue("z"))
	x, errX := strconv.Atoi(r.PathValue("x"))
	yRaw := strings.TrimSuffix(r.PathValue("y"), ".png")
	yRaw = strings.TrimSuffix(yRaw, ".jpg")
	yRaw = strings.TrimSuffix(yRaw, ".webp")
	y, errY := strconv.Atoi(yRaw)
	if errZ != nil || errX != nil || errY != nil {
		http.NotFound(w, r)
		return
	}
	data, ct, found, err := s.deps.Tiles.GetTile(r.Context(), z, x, y)
	if err != nil || !found {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleIngestSDR(w http.ResponseWriter, r *http.Request) {
	principal, err := s.deps.Auth.Authenticate(r, "ingest:sdr")
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": err.Error()})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20) // 1 MiB limit
	var payload ingest.SDRPushPayload
	if derr := json.NewDecoder(r.Body).Decode(&payload); derr != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json payload"})
		return
	}

	res, err := s.deps.Ingest.IngestSDRBatch(r.Context(), payload)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.deps.Logger.InfoContext(r.Context(), "sdr batch ingested",
		"principal", principal,
		"accepted", res.Accepted,
		"deduplicated", res.Deduplicated,
		"clock_skew", res.ClockSkew,
	)
	s.deps.SSE.Broadcast("sdr_ingest", res)
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleWebSDRCheck(w http.ResponseWriter, r *http.Request) {
	if s.deps.WebSDR == nil || !s.deps.WebSDR.Enabled() {
		writeJSON(w, http.StatusForbidden, map[string]string{
			"error": "websdr opt-in is disabled (set HF_PULSE_WEBSDR_ENABLED=true to enable on-demand checks)",
		})
		return
	}
	var req struct {
		FreqKHz float64 `json:"freq_khz"`
		Mode    string  `json:"mode"`
		Grid    string  `json:"grid"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	obs, err := s.deps.WebSDR.Check(r.Context(), req.FreqKHz, req.Mode, req.Grid)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"observation": obs,
		"ref_url":     s.deps.WebSDR.ReferenceURL(req.FreqKHz, req.Mode),
	})
}

func (s *Server) handleSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "streaming unsupported"})
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ch, unsub := s.deps.SSE.Subscribe()
	defer unsub()

	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()

	_, _ = fmt.Fprintf(w, "event: ready\ndata: {\"status\":\"connected\"}\n\n")
	flusher.Flush()

	for {
		select {
		case <-r.Context().Done():
			return
		case msg, open := <-ch:
			if !open {
				return
			}
			_, _ = fmt.Fprintf(w, "event: update\ndata: %s\n\n", msg)
			flusher.Flush()
		case <-ticker.C:
			_, _ = fmt.Fprintf(w, "event: heartbeat\ndata: {\"time\":%q}\n\n", time.Now().UTC().Format(time.RFC3339))
			flusher.Flush()
		}
	}
}

func writeJSON(w http.ResponseWriter, statusCode int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(v)
}

func parseIntDefault(raw string, def int) int {
	if strings.TrimSpace(raw) == "" {
		return def
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return def
	}
	return v
}

func parseFloatDefault(raw string, def float64) float64 {
	if strings.TrimSpace(raw) == "" {
		return def
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return def
	}
	return v
}
