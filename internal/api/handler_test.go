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

package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sh0jitmy/hf-pulse/internal/api"
	"github.com/sh0jitmy/hf-pulse/internal/app/ingest"
	"github.com/sh0jitmy/hf-pulse/internal/app/mapquery"
	"github.com/sh0jitmy/hf-pulse/internal/app/predict"
	"github.com/sh0jitmy/hf-pulse/internal/app/status"
	"github.com/sh0jitmy/hf-pulse/internal/connector/websdr"
	"github.com/sh0jitmy/hf-pulse/internal/domain"
	"github.com/sh0jitmy/hf-pulse/internal/platform/auth"
	"github.com/sh0jitmy/hf-pulse/internal/platform/ratelimit"
	"github.com/sh0jitmy/hf-pulse/internal/platform/telemetry"
	"github.com/sh0jitmy/hf-pulse/internal/storage/sqlite"
	"github.com/sh0jitmy/hf-pulse/internal/web"
)

func newTestServer(t *testing.T) (*httptest.Server, *sqlite.Repository) {
	t.Helper()
	ctx := context.Background()
	db, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "api.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	repo := sqlite.NewRepository(db)
	metrics := telemetry.NewMetrics()
	predSvc := predict.NewService(repo, predict.NewHeuristicPredictor(), metrics, 10*time.Minute)
	ws := websdr.New(false, "", nil)
	mapSvc := mapquery.NewService(repo, predSvc, ws, metrics, 10*time.Minute)
	statusSvc := status.NewService(repo, predSvc, metrics, 10*time.Minute)
	ingestSvc := ingest.NewService(repo, nil, nil, nil, metrics)

	uiSrv, err := web.NewUIServer(web.Dependencies{
		MapQuery: mapSvc,
		Predict:  predSvc,
		Status:   statusSvc,
	})
	require.NoError(t, err)

	srv := api.NewServer(api.Dependencies{
		MapQuery:  mapSvc,
		Predict:   predSvc,
		Status:    statusSvc,
		Ingest:    ingestSvc,
		WebSDR:    ws,
		Auth:      auth.NewAuthenticator(map[string]string{"secret-sdr-token": "ingest:sdr"}),
		Limiter:   ratelimit.NewKeyedLimiter(100, 200),
		Metrics:   metrics,
		UIHandler: uiSrv.Handler(),
	})
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts, repo
}

func TestAPIEndpointsAndAcceptanceCriteria(t *testing.T) {
	t.Parallel()
	ts, _ := newTestServer(t)
	client := ts.Client()

	// 1. Healthz & OpenAPI & Embedded Radar UI
	res, err := client.Get(ts.URL + "/v1/healthz")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, res.StatusCode)
	_ = res.Body.Close()

	res, err = client.Get(ts.URL + "/")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, res.StatusCode)
	_ = res.Body.Close()

	res, err = client.Get(ts.URL + "/v1/openapi.yaml")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, res.StatusCode)
	_ = res.Body.Close()

	// 2. Acceptance Criterion #1: Degraded mode when no external spot connectors are running.
	res, err = client.Get(ts.URL + "/v1/map/paths?window=15m&zoom=3")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, res.StatusCode)
	var pathsResp mapquery.PathsResponse
	require.NoError(t, json.NewDecoder(res.Body).Decode(&pathsResp))
	_ = res.Body.Close()
	assert.True(t, pathsResp.Degraded)
	assert.NotNil(t, pathsResp.FallbackEst)

	// 3. WebSDR check is disabled by default (403 Forbidden - FR-CONN-03).
	res, err = client.Post(ts.URL+"/v1/websdr/check", "application/json", bytes.NewBufferString(`{"freq_khz":14074,"mode":"FT8","grid":"PM95"}`))
	require.NoError(t, err)
	assert.Equal(t, http.StatusForbidden, res.StatusCode)
	_ = res.Body.Close()

	// 4. SDR Ingest rejects unauthenticated request (401).
	now := time.Now().UTC().Truncate(time.Second)
	sdrPayload := ingest.SDRPushPayload{
		Node: &domain.Node{
			NodeID:          "sdr-tokyo-01",
			SourceType:      domain.SourceTypeSDR,
			Grid:            "PM95",
			Online:          true,
			LastHeartbeatAt: now,
			NoiseFloorDBm:   -116,
			OccupancyPct:    18.5,
		},
		Observations: []domain.Observation{
			{
				SourceID:   "sdr-tokyo-01",
				SourceType: domain.SourceTypeSDR,
				ObservedAt: now,
				TXCallsign: "JA1ABC",
				RXCallsign: "SDR01",
				TXGrid:     "PM95",
				RXGrid:     "CM87",
				FreqKHz:    14074.0,
				Mode:       "FT8",
				SNR:        -3.0,
			},
		},
	}
	body, err := json.Marshal(sdrPayload)
	require.NoError(t, err)

	res, err = client.Post(ts.URL+"/v1/ingest/sdr", "application/json", bytes.NewReader(body))
	require.NoError(t, err)
	assert.Equal(t, http.StatusUnauthorized, res.StatusCode)
	_ = res.Body.Close()

	// 5. Authenticated SDR Ingest succeeds (200) and replays are deduplicated (Acceptance Criteria #3 & #4).
	req, err := http.NewRequest(http.MethodPost, ts.URL+"/v1/ingest/sdr", bytes.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer secret-sdr-token")
	req.Header.Set("Content-Type", "application/json")
	res, err = client.Do(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, res.StatusCode)
	var ingRes ingest.SDRPushResult
	require.NoError(t, json.NewDecoder(res.Body).Decode(&ingRes))
	_ = res.Body.Close()
	assert.Equal(t, 1, ingRes.Accepted)
	assert.Equal(t, 0, ingRes.Deduplicated)

	// Replay same payload -> deduplicated!
	req2, err := http.NewRequest(http.MethodPost, ts.URL+"/v1/ingest/sdr", bytes.NewReader(body))
	require.NoError(t, err)
	req2.Header.Set("Authorization", "Bearer secret-sdr-token")
	req2.Header.Set("Content-Type", "application/json")
	res, err = client.Do(req2)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, res.StatusCode)
	require.NoError(t, json.NewDecoder(res.Body).Decode(&ingRes))
	_ = res.Body.Close()
	assert.Equal(t, 0, ingRes.Accepted)
	assert.Equal(t, 1, ingRes.Deduplicated)

	// 6. Verify SDR event appears on /v1/map/paths and /v1/map/nodes without schema changes.
	res, err = client.Get(ts.URL + "/v1/map/paths?band=20m&window=15m&zoom=4")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, res.StatusCode)
	require.NoError(t, json.NewDecoder(res.Body).Decode(&pathsResp))
	_ = res.Body.Close()
	require.Len(t, pathsResp.Paths, 1)
	assert.Equal(t, 1, pathsResp.Paths[0].Count)
	assert.Contains(t, pathsResp.Paths[0].SourceTypes, domain.SourceTypeSDR)

	res, err = client.Get(ts.URL + "/v1/map/nodes?source_type=sdr")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, res.StatusCode)
	var nodesResp mapquery.NodesResponse
	require.NoError(t, json.NewDecoder(res.Body).Decode(&nodesResp))
	_ = res.Body.Close()
	require.Len(t, nodesResp.Nodes, 1)
	assert.Equal(t, "sdr-tokyo-01", nodesResp.Nodes[0].NodeID)

	// 7. Verify /v1/predict, /v1/status, /v1/space-weather, and /metrics.
	res, err = client.Get(ts.URL + "/v1/predict?tx_grid=PM95&rx_grid=CM87&power_w=100&antenna=yagi")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, res.StatusCode)
	_ = res.Body.Close()

	res, err = client.Get(ts.URL + "/v1/status?callsign=JA1ABC&window=15m")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, res.StatusCode)
	_ = res.Body.Close()

	res, err = client.Get(ts.URL + "/v1/space-weather")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, res.StatusCode)
	_ = res.Body.Close()

	// 8. Verify /v1/space-weather/history returns multi-year Solar Cycle baseline + forecast.
	res, err = client.Get(ts.URL + "/v1/space-weather/history?days=4015&forecast_days=90")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, res.StatusCode)
	var solarSeries domain.SolarSeriesResult
	require.NoError(t, json.NewDecoder(res.Body).Decode(&solarSeries))
	_ = res.Body.Close()
	assert.GreaterOrEqual(t, len(solarSeries.History), 40)
	assert.Len(t, solarSeries.Forecast, 90)

	// 9. Verify /v1/stations returns 29 curated HF beacons, time stations & JP HF broadcasts.
	res, err = client.Get(ts.URL + "/v1/stations")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, res.StatusCode)
	var stResp struct {
		Count    int                       `json:"count"`
		Stations []domain.ReferenceStation `json:"stations"`
	}
	require.NoError(t, json.NewDecoder(res.Body).Decode(&stResp))
	_ = res.Body.Close()
	assert.Equal(t, 29, stResp.Count)
	require.Len(t, stResp.Stations, 29)
	assert.Contains(t, stResp.Stations[0].WebSDRURL, "websdr")

	res, err = client.Get(ts.URL + "/v1/stations?category=hf_broadcast&country=Japan")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, res.StatusCode)
	require.NoError(t, json.NewDecoder(res.Body).Decode(&stResp))
	_ = res.Body.Close()
	assert.Equal(t, 5, stResp.Count)

	// 10. Verify POST /v1/stations/import parses EiBi schedule CSV and merges JP stations.
	eibiBody := "kHz;Time(UTC);Days;ITU;Station;Lng;Target;Remarks;P;Start;Stop\n6055;2150-1500;;J;Radio Nikkei EiBi;J;J;nag;1;;\n"
	res, err = client.Post(ts.URL+"/v1/stations/import?japan_only=true", "text/csv", bytes.NewBufferString(eibiBody))
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, res.StatusCode)
	var impResp struct {
		Imported int `json:"imported"`
	}
	require.NoError(t, json.NewDecoder(res.Body).Decode(&impResp))
	_ = res.Body.Close()
	assert.Equal(t, 1, impResp.Imported)

	res, err = client.Get(ts.URL + "/v1/stations?category=hf_broadcast&country=Japan")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, res.StatusCode)
	require.NoError(t, json.NewDecoder(res.Body).Decode(&stResp))
	_ = res.Body.Close()
	assert.Equal(t, 6, stResp.Count)

	// 11. Verify Mobile Station CRUD (/v1/mobiles) & HF-IP mobile prediction & ML solar algo.
	res, err = client.Get(ts.URL + "/v1/mobiles")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, res.StatusCode)
	var mobList struct {
		Count   int                    `json:"count"`
		Mobiles []domain.MobileStation `json:"mobiles"`
	}
	require.NoError(t, json.NewDecoder(res.Body).Decode(&mobList))
	_ = res.Body.Close()
	assert.GreaterOrEqual(t, mobList.Count, 2)

	mobJSON := `{"callsign":"JA3EXP/M","grid":"PM74","target_grid":"PM95","freq_khz":7074,"power_w":50,"antenna":"whip","antenna_height_m":3.0,"attenuation_db":2.5,"mode":"HFIP24"}`
	res, err = client.Post(ts.URL+"/v1/mobiles", "application/json", bytes.NewBufferString(mobJSON))
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, res.StatusCode)
	var createdMob domain.MobileStation
	require.NoError(t, json.NewDecoder(res.Body).Decode(&createdMob))
	_ = res.Body.Close()
	assert.Equal(t, "JA3EXP/M", createdMob.Callsign)
	assert.InDelta(t, 24000.0, createdMob.BandwidthHz, 0.1)

	delReq, err := http.NewRequestWithContext(context.Background(), http.MethodDelete, ts.URL+"/v1/mobiles/"+createdMob.ID, nil)
	require.NoError(t, err)
	res, err = client.Do(delReq)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, res.StatusCode)
	_ = res.Body.Close()

	res, err = client.Get(ts.URL + "/v1/predict?tx_grid=PM95&rx_grid=PM74&power_w=50&antenna=whip&antenna_height_m=2.5&attenuation_db=3&freq_khz=7074&mode=HFIP48")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, res.StatusCode)
	var predResp struct {
		Prediction domain.PredictionResult `json:"prediction"`
	}
	require.NoError(t, json.NewDecoder(res.Body).Decode(&predResp))
	_ = res.Body.Close()
	assert.InDelta(t, 48000.0, predResp.Prediction.BandwidthHz, 0.1)
	assert.NotNil(t, predResp.Prediction.OptimalBand)
	assert.NotNil(t, predResp.Prediction.CustomFreqEval)

	res, err = client.Get(ts.URL + "/v1/predict/coverage?lat=35.65&lon=139.75&freq_khz=7074&power_w=50&antenna=whip&antenna_height_m=2.5&attenuation_db=3&mode=HFIP24")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, res.StatusCode)
	var covResp struct {
		Coverage domain.MobileCoverageResult `json:"coverage"`
	}
	require.NoError(t, json.NewDecoder(res.Body).Decode(&covResp))
	_ = res.Body.Close()
	assert.InDelta(t, 24000.0, covResp.Coverage.BandwidthHz, 0.1)
	assert.Len(t, covResp.Coverage.RangeRecommendations, 3)

	advPayload := `{"from":{"callsign":"JA1MOB/M","lat":35.45,"lon":139.35,"freq_khz":7074,"power_w":50,"antenna":"whip","antenna_height_m":2.5,"attenuation_db":3,"mode":"HFIP12"},"to":{"callsign":"JA6MAR/MM","lat":32.75,"lon":129.87,"freq_khz":7074,"power_w":100,"antenna":"vertical","antenna_height_m":6,"attenuation_db":1.5,"mode":"HFIP12"}}`
	res, err = client.Post(ts.URL+"/v1/predict/advisor", "application/json", bytes.NewBufferString(advPayload))
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, res.StatusCode)
	var advResp struct {
		Advisor domain.StationPairAdvisorResult `json:"advisor"`
	}
	require.NoError(t, json.NewDecoder(res.Body).Decode(&advResp))
	_ = res.Body.Close()
	assert.Len(t, advResp.Advisor.PowerOptions, 6)
	assert.Len(t, advResp.Advisor.AntennaOptions, 7)

	mcPayload := `{"mode":"1_to_n","anchor":{"callsign":"JA1HQ","lat":35.68,"lon":139.77,"freq_khz":7074,"power_w":100,"antenna":"yagi","antenna_height_m":15,"attenuation_db":1,"mode":"HFIP12"}}`
	res, err = client.Post(ts.URL+"/v1/predict/multicast", "application/json", bytes.NewBufferString(mcPayload))
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, res.StatusCode)
	var mcResp struct {
		Multicast domain.MultiStationEvalResult `json:"multicast"`
	}
	require.NoError(t, json.NewDecoder(res.Body).Decode(&mcResp))
	_ = res.Body.Close()
	assert.Equal(t, domain.MultiLinkModeOneToN, mcResp.Multicast.Mode)
	assert.GreaterOrEqual(t, mcResp.Multicast.TotalCount, 2)
	assert.NotEmpty(t, mcResp.Multicast.BestCommonBand)

	mcRxPayload := `{"mode":"n_to_1","anchor":{"callsign":"JA1HQ","lat":35.68,"lon":139.77,"freq_khz":7074,"power_w":100,"antenna":"yagi","antenna_height_m":15,"attenuation_db":1,"mode":"HFIP12"}}`
	res, err = client.Post(ts.URL+"/v1/predict/multicast", "application/json", bytes.NewBufferString(mcRxPayload))
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, res.StatusCode)
	require.NoError(t, json.NewDecoder(res.Body).Decode(&mcResp))
	_ = res.Body.Close()
	assert.Equal(t, domain.MultiLinkModeNToOne, mcResp.Multicast.Mode)
	assert.GreaterOrEqual(t, mcResp.Multicast.TotalCount, 2)

	reachPayload := `{"station":{"callsign":"JA1HQ","lat":35.68,"lon":139.77,"freq_khz":7074,"power_w":100,"antenna":"yagi","antenna_height_m":15,"attenuation_db":1,"mode":"HFIP12"}}`
	res, err = client.Post(ts.URL+"/v1/predict/station-reach", "application/json", bytes.NewBufferString(reachPayload))
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, res.StatusCode)
	var reachResp struct {
		Reachability domain.StationReachabilityResult `json:"reachability"`
	}
	require.NoError(t, json.NewDecoder(res.Body).Decode(&reachResp))
	_ = res.Body.Close()
	assert.Equal(t, "JA1HQ", reachResp.Reachability.StationCallsign)
	assert.GreaterOrEqual(t, reachResp.Reachability.Outbound.TotalCount, 2)
	assert.GreaterOrEqual(t, reachResp.Reachability.Inbound.TotalCount, 2)

	res, err = client.Get(ts.URL + "/v1/space-weather/history?days=4015&forecast_days=30&algo=ensemble-ml")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, res.StatusCode)
	var mlSeries domain.SolarSeriesResult
	require.NoError(t, json.NewDecoder(res.Body).Decode(&mlSeries))
	_ = res.Body.Close()
	assert.Equal(t, domain.SolarAlgoEnsembleML, mlSeries.Algorithm)
	assert.NotEmpty(t, mlSeries.AvailableAlgos)

	res, err = client.Get(ts.URL + "/metrics")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, res.StatusCode)
	_ = res.Body.Close()
}
