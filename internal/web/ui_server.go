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
	"path/filepath"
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
	DevDir          string // Optional local path (e.g. "internal/web") for live template & static reload without rebuild
}

// UIServer serves the SSR Radar dashboard, embedded static assets, and HTMX HTML partials.
type UIServer struct {
	deps      Dependencies
	mux       *http.ServeMux
	funcMap   template.FuncMap
	pageTmpl  *template.Template
	partTmpls map[string]*template.Template
}

// PageData holds view model fields for the full SSR Radar page and SSG export.
type PageData struct {
	Lang                string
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
		"mul100":  func(v float64) float64 { return v * percentageScale },
		"mul1000": func(v float64) float64 { return v * 1000.0 },
		"div1000": func(v float64) float64 { return v / 1000.0 },
		"t":       Translate,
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
		"solar_history.html",
		"mobile_simulator.html",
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
		funcMap:   funcMap,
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
	if s.deps.DevDir != "" {
		staticDir := filepath.Join(s.deps.DevDir, "static")
		fsHandler := http.StripPrefix("/static/", http.FileServer(http.Dir(staticDir)))
		s.mux.Handle("GET /static/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			fsHandler.ServeHTTP(w, r)
		}))
	} else if subStatic, err := fs.Sub(assetsFS, "static"); err == nil {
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
	s.mux.HandleFunc("GET /ui/components/solar-history", s.handleSolarHistory)
	s.mux.HandleFunc("GET /ui/components/mobile-sim", s.handleMobileSimulator)
	s.mux.HandleFunc("POST /ui/actions/import-solar-csv", s.handleImportSolarCSV)
}

func (s *UIServer) handleIndex(w http.ResponseWriter, r *http.Request) {
	lang := DetectLang(r)
	if strings.TrimSpace(r.URL.Query().Get("lang")) != "" {
		http.SetCookie(w, &http.Cookie{ // #nosec G124 -- non-sensitive UI language preference cookie must also work on local HTTP
			Name:     langCookieName,
			Value:    lang,
			Path:     "/",
			MaxAge:   365 * 24 * 60 * 60,
			HttpOnly: true,
			Secure:   r.TLS != nil,
			SameSite: http.SameSiteLaxMode,
		})
	}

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
		Lang:                lang,
		Title:               Translate(lang, "page_title"),
		Version:             version.Version,
		StaticPrefix:        staticAssetPrefix,
		TileURL:             s.deps.TileURL,
		TileAttribution:     s.deps.TileAttribution,
		InitialSpaceWeather: sw,
		InitialDegraded:     degraded,
		InitialLastSpotAge:  ageLabel,
	}
	if s.deps.DevDir != "" {
		t, err := template.New("layout").Funcs(s.funcMap).ParseFiles(
			filepath.Join(s.deps.DevDir, "templates", "layout.html"),
			filepath.Join(s.deps.DevDir, "templates", "radar.html"),
		)
		if err != nil {
			http.Error(w, "dev template parse error: "+err.Error(), http.StatusInternalServerError)
			return
		}
		s.renderTemplate(w, t, "layout", data)
		return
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

	s.renderPartial(w, r, "space_weather.html", map[string]any{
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

	s.renderPartial(w, r, "search_results.html", map[string]any{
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
	s.renderPartial(w, r, "path_drawer.html", data)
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
	s.renderPartial(w, r, "node_drawer.html", data)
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
	s.renderPartial(w, r, "predict_panel.html", data)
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
	heightM := 0.0
	if raw := strings.TrimSpace(q.Get("antenna_height_m")); raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil && v > 0 {
			heightM = v
		}
	}
	attenDB := 0.0
	if raw := strings.TrimSpace(q.Get("attenuation_db")); raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil && v >= 0 {
			attenDB = v
		}
	}
	metric := strings.ToLower(strings.TrimSpace(q.Get("metric")))
	if metric == "" {
		metric = "rel"
	}
	mode := strings.ToUpper(strings.TrimSpace(q.Get("mode")))
	if mode == "" {
		mode = "SSB"
	}
	tz := strings.ToLower(strings.TrimSpace(q.Get("tz")))
	if tz != "jst" {
		tz = "utc"
	}
	txLabel := strings.TrimSpace(q.Get("tx_label"))
	rxLabel := strings.TrimSpace(q.Get("rx_label"))

	hours := make([]int, hoursPerDay)
	for i := 0; i < hoursPerDay; i++ {
		hours[i] = i
	}
	data := map[string]any{
		"Hours":          hours,
		"Metric":         metric,
		"Mode":           mode,
		"TZ":             tz,
		"TZSuffix":       "Z",
		"TXLabel":        txLabel,
		"RXLabel":        rxLabel,
		"PowerW":         powerW,
		"Antenna":        antenna,
		"AntennaHeightM": heightM,
		"AttenuationDB":  attenDB,
	}
	if tz == "jst" {
		data["TZSuffix"] = "J"
	}

	if s.deps.Predict == nil {
		data["ErrorMsg"] = "prediction service unavailable"
		s.renderPartial(w, r, "voacap_matrix.html", data)
		return
	}

	mat, _, err := s.deps.Predict.Predict24h(r.Context(), domain.PredictionRequest{
		TXGrid:         txGrid,
		RXGrid:         rxGrid,
		PowerW:         powerW,
		Antenna:        antenna,
		AntennaHeightM: heightM,
		AttenuationDB:  attenDB,
		BandwidthHz:    domain.BandwidthForMode(mode),
	})
	if err != nil {
		data["ErrorMsg"] = err.Error()
	} else {
		if tz == "jst" {
			const jstOffsetHours = 9
			mat.CurrentHour = (mat.CurrentHour + jstOffsetHours) % hoursPerDay
			mat.BestHour24h = (mat.BestHour24h + jstOffsetHours) % hoursPerDay
			for i := range mat.Rows {
				reordered := make([]domain.HourlyCell, hoursPerDay)
				for jstH := 0; jstH < hoursPerDay; jstH++ {
					utcH := (jstH - jstOffsetHours + hoursPerDay) % hoursPerDay
					cell := mat.Rows[i].Cells[utcH]
					cell.HourUTC = jstH
					reordered[jstH] = cell
				}
				mat.Rows[i].Cells = reordered
			}
		}
		data["Matrix"] = &mat
	}
	s.renderPartial(w, r, "voacap_matrix.html", data)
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

	s.renderPartial(w, r, "band_strip.html", map[string]any{
		"Window": win,
		"Bands":  rows,
		"Nodes":  nodes,
	})
}

func (s *UIServer) handleSolarHistory(w http.ResponseWriter, r *http.Request) {
	s.renderSolarHistoryView(w, r, "", "")
}

func (s *UIServer) handleImportSolarCSV(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		s.renderSolarHistoryView(w, r, "", "invalid form submission")
		return
	}
	rawCSV := strings.TrimSpace(r.FormValue("csv_data"))
	if rawCSV == "" {
		s.renderSolarHistoryView(w, r, "", "CSV data is empty")
		return
	}
	imported, err := s.deps.Predict.ImportSpaceWeatherCSV(r.Context(), strings.NewReader(rawCSV), "csv-import")
	if err != nil {
		s.renderSolarHistoryView(w, r, "", err.Error())
		return
	}
	s.renderSolarHistoryView(w, r, fmt.Sprintf("Imported %d solar history records and updated forecast.", imported), "")
}

func (s *UIServer) handleMobileSimulator(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	callsign := strings.ToUpper(strings.TrimSpace(q.Get("callsign")))
	if callsign == "" {
		callsign = "JA1MOB/M"
	}
	grid := strings.ToUpper(strings.TrimSpace(q.Get("grid")))
	if grid == "" {
		grid = strings.ToUpper(strings.TrimSpace(q.Get("tx_grid")))
	}
	lat := 35.65
	lon := 139.75
	hasLatLon := false
	if rawLat := strings.TrimSpace(q.Get("lat")); rawLat != "" {
		if v, err := strconv.ParseFloat(rawLat, 64); err == nil {
			lat = v
			hasLatLon = true
		}
	}
	if rawLon := strings.TrimSpace(q.Get("lon")); rawLon != "" {
		if v, err := strconv.ParseFloat(rawLon, 64); err == nil {
			lon = v
			hasLatLon = true
		}
	}
	if hasLatLon {
		grid = "" // Prefer exact clicked lat/lon over grid center.
	} else if grid == "" {
		grid = defaultPredictTX
	}

	freqKHz := 7074.0
	if raw := strings.TrimSpace(q.Get("freq_khz")); raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil && v > 0 {
			freqKHz = v
		}
	}
	powerW := 50.0
	if raw := strings.TrimSpace(q.Get("power_w")); raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil && v > 0 {
			powerW = v
		}
	}
	antenna := strings.TrimSpace(q.Get("antenna"))
	if antenna == "" {
		antenna = "whip"
	}
	heightM := 2.5
	if raw := strings.TrimSpace(q.Get("antenna_height_m")); raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil && v > 0 {
			heightM = v
		}
	}
	attenDB := 3.0
	if raw := strings.TrimSpace(q.Get("attenuation_db")); raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil && v >= 0 {
			attenDB = v
		}
	}
	mode := strings.ToUpper(strings.TrimSpace(q.Get("mode")))
	if mode == "" {
		mode = "HFIP12"
	}
	headingDeg := 0.0
	if raw := strings.TrimSpace(q.Get("heading_deg")); raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil {
			for v < 0 {
				v += 360
			}
			for v >= 360 {
				v -= 360
			}
			headingDeg = v
		}
	}
	speedKmh := 0.0
	if raw := strings.TrimSpace(q.Get("speed_kmh")); raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil && v >= 0 {
			speedKmh = v
		}
	}

	// Optional partner station (To / RX) for bidirectional link & equipment advisor.
	rxCallsign := strings.ToUpper(strings.TrimSpace(q.Get("rx_callsign")))
	rxLat, errRLat := strconv.ParseFloat(strings.TrimSpace(q.Get("rx_lat")), 64)
	rxLon, errRLon := strconv.ParseFloat(strings.TrimSpace(q.Get("rx_lon")), 64)
	hasRX := rxCallsign != "" && errRLat == nil && errRLon == nil
	rxPowerW := 100.0
	if raw := strings.TrimSpace(q.Get("rx_power_w")); raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil && v > 0 {
			rxPowerW = v
		}
	}
	rxAntenna := strings.TrimSpace(q.Get("rx_antenna"))
	if rxAntenna == "" {
		rxAntenna = "dipole"
	}
	rxHeightM := 10.0
	if raw := strings.TrimSpace(q.Get("rx_height_m")); raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil && v > 0 {
			rxHeightM = v
		}
	}
	rxAttenDB := 1.0
	if raw := strings.TrimSpace(q.Get("rx_atten_db")); raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil && v >= 0 {
			rxAttenDB = v
		}
	}

	data := map[string]any{
		"Callsign":       callsign,
		"Grid":           grid,
		"Lat":            lat,
		"Lon":            lon,
		"FreqKHz":        freqKHz,
		"PowerW":         powerW,
		"Antenna":        antenna,
		"AntennaHeightM": heightM,
		"AttenuationDB":  attenDB,
		"Mode":           mode,
		"HeadingDeg":     headingDeg,
		"SpeedKmh":       speedKmh,
		"HasRX":          hasRX,
		"RXCallsign":     rxCallsign,
		"RXLat":          rxLat,
		"RXLon":          rxLon,
		"RXPowerW":       rxPowerW,
		"RXAntenna":      rxAntenna,
		"RXHeightM":      rxHeightM,
		"RXAttenDB":      rxAttenDB,
	}

	if s.deps.Predict == nil {
		data["ErrorMsg"] = "prediction service unavailable"
		s.renderPartial(w, r, "mobile_simulator.html", data)
		return
	}

	cov, _, err := s.deps.Predict.MobileCoverage(r.Context(), domain.MobileCoverageRequest{
		Grid:           grid,
		Lat:            lat,
		Lon:            lon,
		FreqKHz:        freqKHz,
		PowerW:         powerW,
		Antenna:        antenna,
		AntennaHeightM: heightM,
		AttenuationDB:  attenDB,
		BandwidthHz:    domain.BandwidthForMode(mode),
	})
	if err != nil {
		data["ErrorMsg"] = err.Error()
	} else {
		data["Coverage"] = &cov
		if hasRX {
			fromSt := domain.MobileStation{
				Callsign:       callsign,
				Grid:           cov.Grid,
				Lat:            cov.Lat,
				Lon:            cov.Lon,
				FreqKHz:        freqKHz,
				PowerW:         powerW,
				Antenna:        antenna,
				AntennaHeightM: heightM,
				AttenuationDB:  attenDB,
				Mode:           mode,
				BandwidthHz:    domain.BandwidthForMode(mode),
			}
			toSt := domain.MobileStation{
				Callsign:       rxCallsign,
				Lat:            rxLat,
				Lon:            rxLon,
				FreqKHz:        freqKHz,
				PowerW:         rxPowerW,
				Antenna:        rxAntenna,
				AntennaHeightM: rxHeightM,
				AttenuationDB:  rxAttenDB,
				Mode:           mode,
				BandwidthHz:    domain.BandwidthForMode(mode),
			}
			if adv, _, aerr := s.deps.Predict.StationPairAdvisor(r.Context(), fromSt, toSt); aerr == nil {
				data["Advisor"] = &adv
			}
			if rxCov, _, rerr := s.deps.Predict.MobileCoverage(r.Context(), domain.MobileCoverageRequest{
				Lat:            rxLat,
				Lon:            rxLon,
				FreqKHz:        freqKHz,
				PowerW:         rxPowerW,
				Antenna:        rxAntenna,
				AntennaHeightM: rxHeightM,
				AttenuationDB:  rxAttenDB,
				BandwidthHz:    domain.BandwidthForMode(mode),
			}); rerr == nil {
				data["RXCoverage"] = &rxCov
			}
		}
	}
	s.renderPartial(w, r, "mobile_simulator.html", data)
}

func (s *UIServer) renderSolarHistoryView(w http.ResponseWriter, r *http.Request, importMsg, errMsg string) {
	days := 4015 // Default 11-year Solar Cycle view
	if raw := strings.TrimSpace(r.URL.Query().Get("days")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v >= 0 {
			days = v
		}
	}
	forecastDays := 90
	if raw := strings.TrimSpace(r.URL.Query().Get("forecast_days")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 {
			forecastDays = v
		}
	}
	algo := domain.NormalizeSolarAlgo(r.URL.Query().Get("algo"))

	var series domain.SolarSeriesResult
	if s.deps.Predict != nil {
		if res, _, err := s.deps.Predict.SolarHistoryAndForecastWithAlgo(r.Context(), days, forecastDays, algo); err == nil {
			series = res
		}
	}

	histPoly, fcPoly, bandPoly, maxSSN := buildSolarSVGPolylines(series.History, series.Forecast)
	var latestSSN, latestSFI, minSSN, peakSSN, avgSSN float64
	var startDate, endDate, fcEndDate string
	if len(series.History) > 0 {
		minSSN = series.History[0].SSN
		peakSSN = series.History[0].SSN
		sumSSN := 0.0
		for _, h := range series.History {
			if h.SSN < minSSN {
				minSSN = h.SSN
			}
			if h.SSN > peakSSN {
				peakSSN = h.SSN
			}
			sumSSN += h.SSN
		}
		avgSSN = sumSSN / float64(len(series.History))
		startDate = series.History[0].ObservedAt.UTC().Format("2006-01")
		endDate = series.History[len(series.History)-1].ObservedAt.UTC().Format("2006-01")
	}
	if len(series.Forecast) > 0 {
		last := series.Forecast[len(series.Forecast)-1]
		latestSSN = last.SSN
		latestSFI = last.SFI
		fcEndDate = last.Date.UTC().Format("2006-01")
	}

	sampleCSV := "date,sfi,ssn,k_index\n2026-12-01,148,96,2\n2026-12-08,155,105,2\n2026-12-15,164,115,3\n2026-12-22,158,108,2\n2026-12-28,170,122,2"
	s.renderPartial(w, r, "solar_history.html", map[string]any{
		"Days":              days,
		"Algo":              series.Algorithm,
		"AvailableAlgos":    series.AvailableAlgos,
		"BacktestMAE":       series.BacktestMAE,
		"BacktestRMSE":      series.BacktestRMSE,
		"ModelVersion":      series.ModelVersion,
		"HistoryCount":      len(series.History),
		"ForecastCount":     len(series.Forecast),
		"HistoryPolyline":   histPoly,
		"ForecastPolyline":  fcPoly,
		"BandPolygon":       bandPoly,
		"MaxSSN":            maxSSN,
		"MidSSN":            maxSSN / 2.0,
		"MinSSN":            minSSN,
		"AvgSSN":            avgSSN,
		"PeakSSN":           peakSSN,
		"StartDate":         startDate,
		"EndDate":           endDate,
		"ForecastEndDate":   fcEndDate,
		"LatestForecastSSN": latestSSN,
		"LatestForecastSFI": latestSFI,
		"SampleCSV":         sampleCSV,
		"ImportMsg":         importMsg,
		"ErrorMsg":          errMsg,
	})
}

func buildSolarSVGPolylines(history []domain.SpaceWeather, forecast []domain.SolarForecastPoint) (histPoly, fcPoly, bandPoly string, maxSSN float64) {
	const (
		chartLeft   = 44.0
		chartRight  = 620.0
		chartTop    = 18.0
		chartBottom = 138.0
		minScaleSSN = 100.0
	)
	totalPts := len(history) + len(forecast)
	if totalPts == 0 {
		return "", "", "", minScaleSSN
	}

	maxSSN = minScaleSSN
	for _, h := range history {
		if h.SSN > maxSSN {
			maxSSN = h.SSN
		}
	}
	for _, f := range forecast {
		if f.SSNUpper > maxSSN {
			maxSSN = f.SSNUpper
		}
	}

	xFor := func(i int) float64 {
		if totalPts <= 1 {
			return chartLeft
		}
		return chartLeft + (chartRight-chartLeft)*float64(i)/float64(totalPts-1)
	}
	yFor := func(ssn float64) float64 {
		if ssn < 0 {
			ssn = 0
		}
		return chartBottom - (chartBottom-chartTop)*(ssn/maxSSN)
	}

	var hPts []string
	for i, h := range history {
		hPts = append(hPts, fmt.Sprintf("%.1f,%.1f", xFor(i), yFor(h.SSN)))
	}
	var fPts, upperPts, lowerPts []string
	if len(history) > 0 && len(forecast) > 0 {
		lastH := history[len(history)-1]
		fPts = append(fPts, fmt.Sprintf("%.1f,%.1f", xFor(len(history)-1), yFor(lastH.SSN)))
	}
	for j, f := range forecast {
		x := xFor(len(history) + j)
		fPts = append(fPts, fmt.Sprintf("%.1f,%.1f", x, yFor(f.SSN)))
		upperPts = append(upperPts, fmt.Sprintf("%.1f,%.1f", x, yFor(f.SSNUpper)))
		lowerPts = append([]string{fmt.Sprintf("%.1f,%.1f", x, yFor(f.SSNLower))}, lowerPts...)
	}

	band := append(upperPts, lowerPts...)
	return strings.Join(hPts, " "), strings.Join(fPts, " "), strings.Join(band, " "), maxSSN
}

func (s *UIServer) renderPartial(w http.ResponseWriter, r *http.Request, name string, data map[string]any) {
	if data != nil {
		if _, exists := data["Lang"]; !exists {
			data["Lang"] = DetectLang(r)
		}
	}
	if s.deps.DevDir != "" {
		t, err := template.New(name).Funcs(s.funcMap).ParseFiles(
			filepath.Join(s.deps.DevDir, "templates", "components", name),
		)
		if err != nil {
			http.Error(w, "dev partial parse error: "+err.Error(), http.StatusInternalServerError)
			return
		}
		s.renderTemplate(w, t, name, data)
		return
	}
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
