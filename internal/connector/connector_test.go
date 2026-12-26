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

package connector_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sh0jitmy/hf-pulse/internal/connector/noaaswpc"
	"github.com/sh0jitmy/hf-pulse/internal/connector/pskreporter"
	"github.com/sh0jitmy/hf-pulse/internal/connector/rbn"
	"github.com/sh0jitmy/hf-pulse/internal/connector/websdr"
	"github.com/sh0jitmy/hf-pulse/internal/connector/wspr"
	"github.com/sh0jitmy/hf-pulse/internal/domain"
	"github.com/sh0jitmy/hf-pulse/internal/platform/config"
)

func TestConnectorsFetchAndOptInWebSDR(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	mux := http.NewServeMux()
	mux.HandleFunc("/noaa", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"Flux":"162","KIndex":"3","TimeStamp":"2026-12-26 10:00:00"}`))
	})
	mux.HandleFunc("/rbn", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[{"dx_call":"JA1ABC","spotter":"K6XYZ","tx_grid":"PM95","rx_grid":"CM87","freq_khz":14025,"mode":"CW","snr":14}]`))
	})
	mux.HandleFunc("/psk", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[{"sender_call":"JA1ABC","receiver_call":"W6DEF","sender_grid":"PM95","receiver_grid":"CM87","freq_hz":14074000,"mode":"FT8","snr":-6}]`))
	})
	mux.HandleFunc("/wspr", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[{"tx_call":"JA1ABC","rx_call":"VK2XYZ","tx_grid":"PM95","rx_grid":"QF56","freq_mhz":14.097,"snr":-18,"power_w":0.2}]`))
	})
	mux.HandleFunc("/websdr", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)

	baseCfg := func(path string) config.ConnectorConfig {
		return config.ConnectorConfig{
			Enabled:         true,
			Endpoint:        ts.URL + path,
			PollInterval:    time.Minute,
			UserAgent:       "hf-pulse-test",
			Redistributable: true,
			RateLimitPerMin: 60,
		}
	}

	sw, err := noaaswpc.New(baseCfg("/noaa"), ts.Client()).FetchSpaceWeather(ctx)
	require.NoError(t, err)
	assert.InDelta(t, 162.0, sw.SFI, 0.01)
	assert.InDelta(t, 3.0, sw.KIndex, 0.01)

	rbnObs, err := rbn.New(baseCfg("/rbn"), ts.Client()).Fetch(ctx)
	require.NoError(t, err)
	require.Len(t, rbnObs, 1)
	assert.Equal(t, domain.SourceTypeSpot, rbnObs[0].SourceType)
	assert.Equal(t, "20m", rbnObs[0].Band)

	pskObs, err := pskreporter.New(baseCfg("/psk"), ts.Client()).Fetch(ctx)
	require.NoError(t, err)
	require.Len(t, pskObs, 1)
	assert.Equal(t, "FT8", pskObs[0].Mode)

	wsprObs, err := wspr.New(baseCfg("/wspr"), ts.Client()).Fetch(ctx)
	require.NoError(t, err)
	require.Len(t, wsprObs, 1)
	assert.Equal(t, "WSPR", wsprObs[0].Mode)

	// WebSDR disabled by default
	wsDisabled := websdr.New(false, ts.URL+"/websdr", ts.Client())
	assert.False(t, wsDisabled.Enabled())
	_, err = wsDisabled.Check(ctx, 14074, "FT8", "PM95")
	require.ErrorIs(t, err, websdr.ErrDisabled)
	assert.Contains(t, wsDisabled.ReferenceURL(14074, "FT8"), "tune=14074.0usb")

	// WebSDR opt-in enabled
	wsEnabled := websdr.New(true, ts.URL+"/websdr", ts.Client())
	obs, err := wsEnabled.Check(ctx, 14074, "FT8", "PM95")
	require.NoError(t, err)
	assert.Equal(t, domain.SourceTypeWebSDR, obs.SourceType)
}
