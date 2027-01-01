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

package web_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sh0jitmy/hf-pulse/internal/app/mapquery"
	"github.com/sh0jitmy/hf-pulse/internal/app/predict"
	"github.com/sh0jitmy/hf-pulse/internal/app/status"
	"github.com/sh0jitmy/hf-pulse/internal/connector/websdr"
	"github.com/sh0jitmy/hf-pulse/internal/domain"
	"github.com/sh0jitmy/hf-pulse/internal/platform/telemetry"
	"github.com/sh0jitmy/hf-pulse/internal/storage/sqlite"
	"github.com/sh0jitmy/hf-pulse/internal/web"
)

func newTestUIServer(t *testing.T) (*web.UIServer, *httptest.Server) {
	t.Helper()
	ctx := context.Background()

	db, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "web.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	repo := sqlite.NewRepository(db)

	now := time.Now().UTC().Truncate(time.Second)
	require.NoError(t, repo.SaveSpaceWeather(ctx, domain.SpaceWeather{
		SourceID:   "noaa-swpc",
		SFI:        168,
		SSN:        118,
		KIndex:     2.0,
		AIndex:     8,
		StormAlert: "none",
		ObservedAt: now,
		TTLSec:     1800,
	}))
	require.NoError(t, repo.RecordSourceHealth(ctx, "noaa-swpc", now, true, ""))
	require.NoError(t, repo.RecordSourceHealth(ctx, "rbn", now, true, ""))

	spot := domain.Observation{
		SourceID:   "rbn",
		SourceType: domain.SourceTypeSpot,
		ObservedAt: now.Add(-15 * time.Second),
		TXCallsign: "JA1ABC",
		RXCallsign: "K6XYZ",
		TXGrid:     "PM95",
		RXGrid:     "CM87",
		FreqKHz:    14074.0,
		Mode:       "FT8",
		SNR:        -3,
	}
	require.NoError(t, spot.Normalize(now))
	_, err = repo.UpsertObservations(ctx, []domain.Observation{spot})
	require.NoError(t, err)

	require.NoError(t, repo.UpsertNode(ctx, domain.Node{
		NodeID:          "sdr-tokyo-01",
		SourceType:      domain.SourceTypeSDR,
		Grid:            "PM95",
		Lat:             35.5,
		Lon:             139.0,
		Online:          true,
		LastHeartbeatAt: now,
		NoiseFloorDBm:   -118.0,
		OccupancyPct:    14.5,
	}))

	metrics := telemetry.NewMetrics()
	predSvc := predict.NewService(repo, predict.NewHeuristicPredictor(), metrics, 10*time.Minute)
	mapSvc := mapquery.NewService(repo, predSvc, websdr.New(false, "", nil), metrics, 10*time.Minute)
	statusSvc := status.NewService(repo, predSvc, metrics, 10*time.Minute)

	uiSrv, err := web.NewUIServer(web.Dependencies{
		MapQuery: mapSvc,
		Predict:  predSvc,
		Status:   statusSvc,
	})
	require.NoError(t, err)

	ts := httptest.NewServer(uiSrv.Handler())
	t.Cleanup(ts.Close)
	return uiSrv, ts
}

func TestHTMXRadarPagesAndPartials(t *testing.T) {
	t.Parallel()
	_, ts := newTestUIServer(t)
	client := ts.Client()

	cases := []struct {
		name     string
		path     string
		contains []string
	}{
		{
			name:     "SSR Radar Dashboard",
			path:     "/",
			contains: []string{`id="radarMap"`, `/static/vendor/leaflet/leaflet.min.js`, `/static/js/htmx.min.js`, `/static/js/radar_map.js`, `hx-get="/ui/components/mobile-sim?`, `hx-get="/ui/components/voacap-matrix?`},
		},
		{
			name:     "Embedded local htmx.min.js",
			path:     "/static/js/htmx.min.js",
			contains: []string{"htmx"},
		},
		{
			name:     "Embedded local leaflet.min.js",
			path:     "/static/vendor/leaflet/leaflet.min.js",
			contains: []string{"Leaflet"},
		},
		{
			name:     "Embedded radar.css",
			path:     "/static/css/radar.css",
			contains: []string{"#radarMap", ".voacap-matrix"},
		},
		{
			name:     "HTMX Space Weather Partial",
			path:     "/ui/components/space-weather",
			contains: []string{"SFI 168", "Kp 2.0", `hx-swap-oob="true"`},
		},
		{
			name:     "HTMX Search Results Partial",
			path:     "/ui/components/search?q=JA1ABC&window=15m",
			contains: []string{"Observed Facts", "ACTIVE", "JA1ABC", "Model Estimate"},
		},
		{
			name:     "HTMX Path Drawer Partial",
			path:     "/ui/components/path-drawer?tx_grid=PM95&rx_grid=CM87&band=20m&window=15m",
			contains: []string{"Observed HF Propagation Link", "PM95", "CM87", "Model Estimate Comparison"},
		},
		{
			name:     "HTMX Node Drawer Partial",
			path:     "/ui/components/node-drawer?node_id=sdr-tokyo-01",
			contains: []string{"Receiver Node Telemetry", "sdr-tokyo-01", "ONLINE", "-118.0 dBm"},
		},
		{
			name:     "HTMX Predict Panel Partial",
			path:     "/ui/components/predict?tx_grid=PM95&rx_grid=CM87&power_w=100&antenna=yagi",
			contains: []string{"HF Propagation Predictor", "20m", "hf-pulse-ionos-v1"},
		},
		{
			name:     "HTMX VOACAP 24h Matrix Partial (Field Strength / CW)",
			path:     "/ui/components/voacap-matrix?tx_grid=PM95&rx_grid=CM87&power_w=100&antenna=yagi&metric=field&mode=CW",
			contains: []string{"voacap-matrix", "PM95", "CM87", "23Z", "20m", "E (dBµV/m)"},
		},
		{
			name:     "HTMX VOACAP 24h Matrix Partial (JST Timezone)",
			path:     "/ui/components/voacap-matrix?tx_grid=PM95&rx_grid=CM87&power_w=50&antenna=whip&antenna_height_m=2.5&attenuation_db=3&tz=jst&mode=HFIP12",
			contains: []string{"voacap-matrix", "00J", "23J", "JST (00J–23J)"},
		},
		{
			name:     "HTMX WebSDR Band Strip Partial",
			path:     "/ui/components/band-strip?window=15m",
			contains: []string{"Live HF Band Activity", "20m", "sdr-tokyo-01", "ONLINE"},
		},
		{
			name:     "HTMX Solar History & SSN Forecast Partial (11y Cycle)",
			path:     "/ui/components/solar-history?days=4015&forecast_days=90",
			contains: []string{"Sunspot Number (SSN)", "holt-bartels27-v1", "Import CSV", "11y Cycle", "Min", "Avg", "Peak"},
		},
		{
			name:     "Japanese SSR Dashboard (?lang=ja)",
			path:     "/?lang=ja",
			contains: []string{`<html lang="ja">`, "HF 短波伝播予測", "表示レイヤー", "HF 放送局・ビーコン", "覆域包含 &amp; マルチ局 (1:N / N:1)", "24時間 伝播チャート", "太陽黒点(SSN)履歴"},
		},
		{
			name:     "Japanese Solar History Partial (?lang=ja)",
			path:     "/ui/components/solar-history?lang=ja&days=4015&forecast_days=90",
			contains: []string{"太陽黒点数 (SSN)", "11年周期", "CSV 取込"},
		},
		{
			name:     "Japanese Band Strip Partial (?lang=ja)",
			path:     "/ui/components/band-strip?lang=ja&window=15m",
			contains: []string{"ライブ HF バンド活動", "日本 HF 短波放送スケジュール", "EiBi / CSV 取込"},
		},
		{
			name:     "Mobile Coverage Footprint Simulator Partial (HF-IP 24kHz)",
			path:     "/ui/components/mobile-sim?callsign=JA1MOB/M&lat=35.65&lon=139.75&freq_khz=7074&power_w=50&antenna=whip&antenna_height_m=2.5&attenuation_db=3.0&heading_deg=245&speed_kmh=60&mode=HFIP24&rx_callsign=JA6MAR/MM&rx_lat=32.75&rx_lon=129.87",
			contains: []string{"Station Coverage Simulator", "Fwd TX Coverage Footprint", "Rev TX (Partner) Coverage Footprint", "pinnedOverlayStatus", "Both TX", "Auto-Move", "Partner (Rev TX) Quick RF Settings", "Managed Stations", "Bidirectional Link Check", "TX Power Comparison", "Antenna Comparison", "7074.0 kHz", "HF-IP 24 kHz", "24.0 kHz"},
		},
		{
			name:     "Japanese Mobile Coverage Footprint Simulator (?lang=ja)",
			path:     "/ui/components/mobile-sim?lang=ja&lat=35.65&lon=139.75&heading_deg=90&speed_kmh=0&mode=HFIP48&rx_callsign=JA6MAR/MM&rx_lat=32.75&rx_lon=129.87",
			contains: []string{"局 覆域シミュレーター", "往路TX 覆域 (カバレッジ) サマリー", "復路TX (相手局) 覆域サマリー", "pinnedOverlayStatus", "双方向TX 同時", "自動移動", "相手局 (復路TX) クイック設定", "登録・シミュレート中の局一覧", "双方向リンク成立チェック", "送信出力比較", "アンテナ比較", "進行方向", "速度", "HF-IP 48 kHz"},
		},
		{
			name:     "SSN ML Forecast Partial (Ridge ML)",
			path:     "/ui/components/solar-history?days=4015&forecast_days=60&algo=ridge-ml",
			contains: []string{"ridge-ml-v1", "Backtest MAE", "Ridge Regression ML"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			resp, err := client.Get(ts.URL + tc.path)
			require.NoError(t, err)
			defer func() { _ = resp.Body.Close() }()

			assert.Equal(t, http.StatusOK, resp.StatusCode)
			body, err := io.ReadAll(resp.Body)
			require.NoError(t, err)
			html := string(body)
			for _, sub := range tc.contains {
				assert.Contains(t, html, sub)
			}
		})
	}

	// Verify Accept-Language: ja-JP auto-detection works without ?lang= query.
	t.Run("Accept-Language Japanese Auto Detection", func(t *testing.T) {
		t.Parallel()
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, ts.URL+"/", nil)
		require.NoError(t, err)
		req.Header.Set("Accept-Language", "ja-JP,ja;q=0.9,en;q=0.8")
		resp, err := client.Do(req)
		require.NoError(t, err)
		defer func() { _ = resp.Body.Close() }()
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		assert.Contains(t, string(body), `<html lang="ja">`)
		assert.Contains(t, string(body), "表示レイヤー")
	})
}

func TestExportStaticSiteSSG(t *testing.T) {
	t.Parallel()
	uiSrv, _ := newTestUIServer(t)

	outDir := filepath.Join(t.TempDir(), "ssg-dist")
	require.NoError(t, uiSrv.ExportStaticSite(outDir, web.PageData{}))

	for _, rel := range []string{
		"index.html",
		"static/css/radar.css",
		"static/data/world_110m.geojson",
		"static/js/htmx.min.js",
		"static/js/radar_map.js",
		"static/vendor/leaflet/leaflet.min.js",
		"static/vendor/leaflet/leaflet.min.css",
	} {
		info, err := os.Stat(filepath.Join(outDir, rel))
		require.NoError(t, err)
		assert.Positive(t, info.Size())
	}
}

func TestDevDirLiveReloadMode(t *testing.T) {
	t.Parallel()
	uiSrv, err := web.NewUIServer(web.Dependencies{
		DevDir: ".",
	})
	require.NoError(t, err)
	ts := httptest.NewServer(uiSrv.Handler())
	t.Cleanup(ts.Close)

	resp, err := ts.Client().Get(ts.URL + "/")
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	cssResp, err := ts.Client().Get(ts.URL + "/static/css/radar.css")
	require.NoError(t, err)
	defer func() { _ = cssResp.Body.Close() }()
	assert.Equal(t, http.StatusOK, cssResp.StatusCode)
	assert.Equal(t, "no-store", cssResp.Header.Get("Cache-Control"))
}
