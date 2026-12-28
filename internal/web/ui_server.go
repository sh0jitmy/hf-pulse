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

// Package web implements the Zero-npm Go + HTMX standalone Radar365-style
// frontend dashboard and static site generator (SSG) using //go:embed.
package web

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sh0jitmy/hf-pulse/internal/app/mapquery"
	"github.com/sh0jitmy/hf-pulse/internal/app/predict"
	"github.com/sh0jitmy/hf-pulse/internal/app/status"
	"github.com/sh0jitmy/hf-pulse/internal/domain"
	"github.com/sh0jitmy/hf-pulse/internal/version"
)

const (
	defaultWindow       = "15m"
	defaultZoom         = 3
	defaultPredictTX    = "PM95"
	defaultPredictRX    = "CM87"
	defaultPowerW       = 100.0
	defaultAntenna      = "yagi"
	percentageScale     = 100.0
	staticAssetPrefix   = "/static"
	ssgStaticPrefix     = "./static"
	defaultPageTitle    = "HF Propagation & Live Band Radar"
	unknownSpotAgeLabel = "n/a"
	hoursPerDay         = 24
	maxBandBarCount     = 20
)

//go:embed static/css/* static/data/* static/js/* static/vendor/leaflet/* templates/* templates/components/*
var assetsFS embed.FS

// Dependencies provides application services needed to render HTMX views.
type Dependencies struct {
	MapQuery        *mapquery.Service
	Predict         *predict.Service
	Status          *status.Service
	TileURL         string
	TileAttribution string
}

// UIServer serves the SSR Radar dashboard, embedded static assets, and HTMX HTML partials.
type UIServer struct {
	deps      Dependencies
	mux       *http.ServeMux
	pageTmpl  *template.Template
	partTmpls map[string]*template.Template
}

// PageData holds view model fields for the full SSR Radar page and SSG export.
type PageData struct {
	Title               string
	Version             string
	StaticPrefix        string
	TileURL             string
	TileAttribution     string
	InitialSpaceWeather domain.SpaceWeather
	InitialDegraded     bool
	InitialLastSpotAge  string
}

// NewUIServer compiles embedded templates and constructs a UIServer.
func NewUIServer(deps Dependencies) (*UIServer, error) {
	funcMap := template.FuncMap{
		"mul100": func(v float64) float64 { return v * percentageScale },
	}

	pageTmpl, err := template.New("layout").Funcs(funcMap).ParseFS(
		assetsFS,
		"templates/layout.html",
		"templates/radar.html",
	)
	if err != nil {
		return nil, fmt.Errorf("parse page templates: %w", err)
	}

	partNames := []string{
		"space_weather.html",
		"search_results.html",
		"path_drawer.html",
		"node_drawer.html",
		"predict_panel.html",
		"voacap_matrix.html",
		"band_strip.html",
	}
	partTmpls := make(map[string]*template.Template, len(partNames))
	for _, name := range partNames {
		t, perr := template.New(name).Funcs(funcMap).ParseFS(assetsFS, "templates/components/"+name)
		if perr != nil {
			return nil, fmt.Errorf("parse component template %s: %w", name, perr)
		}
		partTmpls[name] = t
	}

	s := &UIServer{
		deps:      deps,
		mux:       http.NewServeMux(),
		pageTmpl:  pageTmpl,
		partTmpls: partTmpls,
	}
	s.registerRoutes()
	return s, nil
}

// Handler returns the http.Handler for the HTMX web frontend.
func (s *UIServer) Handler() http.Handler {
	return s.mux
}

func (s *UIServer) registerRoutes() {
	subStatic, err := fs.Sub(assetsFS, "static")
	if err == nil {
		s.mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(subStatic))))
	}

	s.mux.HandleFunc("GET /{$}", s.handleIndex)
	s.mux.HandleFunc("GET /ui/components/space-weather", s.handleSpaceWeather)
	s.mux.HandleFunc("GET /ui/components/search", s.handleSearch)
	s.mux.HandleFunc("GET /ui/components/path-drawer", s.handlePathDrawer)
	s.mux.HandleFunc("GET /ui/components/node-drawer", s.handleNodeDrawer)
	s.mux.HandleFunc("GET /ui/components/predict", s.handlePredict)
	s.mux.HandleFunc("GET /ui/components/voacap-matrix", s.handleVOACAPMatrix)
	s.mux.HandleFunc("GET /ui/components/band-strip", s.handleBandStrip)
}

func (s *UIServer) handleIndex(w http.ResponseWriter, r *http.Request) {
	sw := domain.DefaultSpaceWeather(time.Now().UTC())
	degraded := true
	ageLabel := unknownSpotAgeLabel

	if s.deps.Predict != nil {
		latest, meta := s.deps.Predict.LatestSpaceWeather(r.Context())
		sw = latest
		degraded = meta.Degraded
		ageLabel = minSourceAgeLabel(meta.SourceAges)
	}

	data := PageData{
		Title:               defaultPageTitle,
		Version:             version.Version,
		StaticPrefix:        staticAssetPrefix,
		TileURL:             s.deps.TileURL,
		TileAttribution:     s.deps.TileAttribution,
		InitialSpaceWeather: sw,
		InitialDegraded:     degraded,
		InitialLastSpotAge:  ageLabel,
	}
	s.renderTemplate(w, s.pageTmpl, "layout", data)
}

func (s *UIServer) handleSpaceWeather(w http.ResponseWriter, r *http.Request) {
	sw := domain.DefaultSpaceWeather(time.Now().UTC())
	degraded := true
	ageLabel := unknownSpotAgeLabel
	pathCount := 0

	if s.deps.Predict != nil {
		latest, meta := s.deps.Predict.LatestSpaceWeather(r.Context())
		sw = latest
		degraded = meta.Degraded
		ageLabel = minSourceAgeLabel(meta.SourceAges)
	}
	if s.deps.MapQuery != nil {
		if resp, err := s.deps.MapQuery.QueryPaths(r.Context(), mapquery.PathsRequest{
			Window: defaultWindow,
			Zoom:   defaultZoom,
		}); err == nil {
			pathCount = len(resp.Paths)
		}
	}

	s.renderPartial(w, "space_weather.html", map[string]any{
		"SpaceWeather":     sw,
		"Degraded":         degraded,
		"LastSpotAgeLabel": ageLabel,
		"PathCount":        pathCount,
	})
}

func (s *UIServer) handleSearch(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	raw := strings.TrimSpace(q.Get("q"))
	band := strings.TrimSpace(q.Get("band"))
	win := strings.TrimSpace(q.Get("window"))
	if win == "" {
		win = defaultWindow
	}

	query := status.Query{
		Band:   band,
		Window: win,
	}
	if raw != "" {
		if freq, err := strconv.ParseFloat(raw, 64); err == nil && freq > 0 {
			query.FreqKHz = freq
		} else if _, err := domain.NormalizeGrid(raw); err == nil {
			query.TXGrid = raw
		} else {
			query.Callsign = raw
		}
	}

	resp, err := s.deps.Status.Lookup(r.Context(), query)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	queryText := raw
	if queryText == "" {
		if band != "" {
			queryText = "Band " + band
		} else {
			queryText = "All Active Traffic"
		}
	}

	s.renderPartial(w, "search_results.html", map[string]any{
		"QueryText": queryText,
		"Window":    win,
		"Status":    resp,
	})
}

func (s *UIServer) handlePathDrawer(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	txGrid := strings.ToUpper(strings.TrimSpace(q.Get("tx_grid")))
	rxGrid := strings.ToUpper(strings.TrimSpace(q.Get("rx_grid")))
	band := strings.ToLower(strings.TrimSpace(q.Get("band")))
	win := strings.TrimSpace(q.Get("window"))
	if win == "" {
		win = defaultWindow
	}

	resp, err := s.deps.MapQuery.QueryPaths(r.Context(), mapquery.PathsRequest{
		Band:   band,
		Window: win,
		Zoom:   defaultZoom,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	var matched *mapquery.MapPath
	for i := range resp.Paths {
		p := &resp.Paths[i]
		if p.TXGrid4 == txGrid && p.RXGrid4 == rxGrid && (band == "" || p.Band == band) {
			matched = p
			break
		}
	}

	data := map[string]any{
		"Found":  matched != nil,
		"TXGrid": txGrid,
		"RXGrid": rxGrid,
		"Band":   band,
		"Window": win,
	}
	if matched != nil {
		data["Path"] = matched
		data["ModesText"] = strings.Join(matched.Modes, ", ")
		data["ObservedAtText"] = matched.LastSeenAt.UTC().Format(time.RFC3339)
		if matched.Estimate != nil {
			data["ConfidencePct"] = matched.Estimate.Confidence * percentageScale
		}
	}
	s.renderPartial(w, "path_drawer.html", data)
}

func (s *UIServer) handleNodeDrawer(w http.ResponseWriter, r *http.Request) {
	nodeID := strings.TrimSpace(r.URL.Query().Get("node_id"))
	resp, err := s.deps.MapQuery.QueryNodes(r.Context(), mapquery.NodesRequest{})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	var matched *domain.Node
	for i := range resp.Nodes {
		if resp.Nodes[i].NodeID == nodeID {
			matched = &resp.Nodes[i]
			break
		}
	}

	data := map[string]any{
		"Found":  matched != nil,
		"NodeID": nodeID,
	}
	if matched != nil {
		data["Node"] = matched
		data["HeartbeatText"] = matched.LastHeartbeatAt.UTC().Format(time.RFC3339)
	}
	s.renderPartial(w, "node_drawer.html", data)
}

func (s *UIServer) handlePredict(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	txGrid := strings.TrimSpace(q.Get("tx_grid"))
	if txGrid == "" {
		txGrid = defaultPredictTX
	}
	rxGrid := strings.TrimSpace(q.Get("rx_grid"))
	if rxGrid == "" {
		rxGrid = defaultPredictRX
	}
	powerW := defaultPowerW
	if raw := strings.TrimSpace(q.Get("power_w")); raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil && v > 0 {
			powerW = v
		}
	}
	antenna := strings.TrimSpace(q.Get("antenna"))
	if antenna == "" {
		antenna = defaultAntenna
	}

	data := map[string]any{
		"TXGrid":  txGrid,
		"RXGrid":  rxGrid,
		"PowerW":  powerW,
		"Antenna": antenna,
	}

	resp, err := s.deps.Predict.Predict(r.Context(), domain.PredictionRequest{
		TXGrid:  txGrid,
		RXGrid:  rxGrid,
		PowerW:  powerW,
		Antenna: antenna,
	})
	if err != nil {
		data["ErrorMsg"] = err.Error()
	} else {
		data["Result"] = &resp.Prediction
	}
	s.renderPartial(w, "predict_panel.html", data)
}

func (s *UIServer) handleVOACAPMatrix(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	txGrid := strings.TrimSpace(q.Get("tx_grid"))
	if txGrid == "" {
		txGrid = defaultPredictTX
	}
	rxGrid := strings.TrimSpace(q.Get("rx_grid"))
	if rxGrid == "" {
		rxGrid = defaultPredictRX
	}
	powerW := defaultPowerW
	if raw := strings.TrimSpace(q.Get("power_w")); raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil && v > 0 {
			powerW = v
		}
	}
	antenna := strings.TrimSpace(q.Get("antenna"))
	if antenna == "" {
		antenna = defaultAntenna
	}

	hours := make([]int, hoursPerDay)
	for i := 0; i < hoursPerDay; i++ {
		hours[i] = i
	}
	data := map[string]any{
		"Hours": hours,
	}

	if s.deps.Predict == nil {
		data["ErrorMsg"] = "prediction service unavailable"
		s.renderPartial(w, "voacap_matrix.html", data)
		return
	}

	mat, _, err := s.deps.Predict.Predict24h(r.Context(), domain.PredictionRequest{
		TXGrid:  txGrid,
		RXGrid:  rxGrid,
		PowerW:  powerW,
		Antenna: antenna,
	})
	if err != nil {
		data["ErrorMsg"] = err.Error()
	} else {
		data["Matrix"] = &mat
	}
	s.renderPartial(w, "voacap_matrix.html", data)
}

type bandActivityRow struct {
	Band      string
	CenterMHz float64
	SpotCount int
	MaxSNR    float64
	BarPct    int
}

func (s *UIServer) handleBandStrip(w http.ResponseWriter, r *http.Request) {
	win := strings.TrimSpace(r.URL.Query().Get("window"))
	if win == "" {
		win = defaultWindow
	}

	specs := domain.AllHFBands()
	stats := make(map[string]*bandActivityRow, len(specs))
	rows := make([]*bandActivityRow, 0, len(specs))
	for _, b := range specs {
		row := &bandActivityRow{Band: b.Name, CenterMHz: b.CenterMHz}
		stats[b.Name] = row
		rows = append(rows, row)
	}

	var nodes []domain.Node
	if s.deps.MapQuery != nil {
		if resp, err := s.deps.MapQuery.QueryPaths(r.Context(), mapquery.PathsRequest{
			Window: win,
			Zoom:   defaultZoom,
		}); err == nil {
			for i := range resp.Paths {
				p := resp.Paths[i]
				row, ok := stats[p.Band]
				if !ok {
					continue
				}
				if row.SpotCount == 0 || p.MaxSNR > row.MaxSNR {
					row.MaxSNR = p.MaxSNR
				}
				row.SpotCount += p.Count
			}
		}
		if nresp, err := s.deps.MapQuery.QueryNodes(r.Context(), mapquery.NodesRequest{}); err == nil {
			nodes = nresp.Nodes
		}
	}

	for _, row := range rows {
		if row.SpotCount > 0 {
			row.BarPct = min(int(percentageScale), max(12, row.SpotCount*int(percentageScale)/maxBandBarCount))
		}
	}

	s.renderPartial(w, "band_strip.html", map[string]any{
		"Window": win,
		"Bands":  rows,
		"Nodes":  nodes,
	})
}

func (s *UIServer) renderPartial(w http.ResponseWriter, name string, data any) {
	tmpl, ok := s.partTmpls[name]
	if !ok {
		http.Error(w, "template not found", http.StatusInternalServerError)
		return
	}
	s.renderTemplate(w, tmpl, name, data)
}

func (s *UIServer) renderTemplate(w http.ResponseWriter, tmpl *template.Template, name string, data any) {
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, name, data); err != nil {
		http.Error(w, "template render error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

func minSourceAgeLabel(ages map[string]int64) string {
	var minAge int64 = -1
	for _, age := range ages {
		if age < 0 {
			continue
		}
		if minAge < 0 || age < minAge {
			minAge = age
		}
	}
	if minAge < 0 {
		return unknownSpotAgeLabel
	}
	return fmt.Sprintf("%ds", minAge)
}
