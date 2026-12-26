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

package domain_test

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sh0jitmy/hf-pulse/internal/domain"
)

func TestMaidenheadGridRoundTrip(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		grid      string
		wantNorm  string
		wantLat   float64
		wantLon   float64
		tolerance float64
	}{
		{name: "Tokyo PM95", grid: "pm95", wantNorm: "PM95", wantLat: 35.5, wantLon: 139.0, tolerance: 0.6},
		{name: "Tokyo PM95sq", grid: "PM95SQ", wantNorm: "PM95sq", wantLat: 35.68, wantLon: 139.54, tolerance: 0.1},
		{name: "San Francisco CM87", grid: "CM87", wantNorm: "CM87", wantLat: 37.5, wantLon: -123.0, tolerance: 0.6},
		{name: "London IO91", grid: "IO91", wantNorm: "IO91", wantLat: 51.5, wantLon: -1.0, tolerance: 0.6},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			norm, err := domain.NormalizeGrid(tc.grid)
			require.NoError(t, err)
			assert.Equal(t, tc.wantNorm, norm)

			lat, lon, err := domain.GridToLatLon(tc.grid)
			require.NoError(t, err)
			assert.InDelta(t, tc.wantLat, lat, tc.tolerance)
			assert.InDelta(t, tc.wantLon, lon, tc.tolerance)

			back := domain.LatLonToGrid(lat, lon, len(tc.wantNorm))
			assert.Equal(t, tc.wantNorm, back)
			assert.Equal(t, tc.wantNorm[:4], domain.Grid4(tc.grid))
		})
	}

	_, err := domain.NormalizeGrid("ZZ99")
	require.Error(t, err)
	_, err = domain.NormalizeGrid("PM9")
	require.Error(t, err)
}

func TestGreatCircleAntimeridianAndPolarSplitting(t *testing.T) {
	t.Parallel()

	// Acceptance Criterion #2: Tokyo (PM95) -> San Francisco (CM87) crosses ±180° Pacific antimeridian.
	txLat, txLon, err := domain.GridToLatLon("PM95")
	require.NoError(t, err)
	rxLat, rxLon, err := domain.GridToLatLon("CM87")
	require.NoError(t, err)

	segs := domain.GreatCircleSegments(txLat, txLon, rxLat, rxLon, 32)
	require.GreaterOrEqual(t, len(segs), 2, "trans-Pacific path must split across ±180° antimeridian")

	for sIdx, seg := range segs {
		require.GreaterOrEqual(t, len(seg), 2, "segment %d must have at least 2 points", sIdx)
		for i := 1; i < len(seg); i++ {
			dlon := math.Abs(seg[i].Lon - seg[i-1].Lon)
			assert.LessOrEqual(t, dlon, 180.0, "segment %d point %d has screen-crossing jump %.2f", sIdx, i, dlon)
		}
	}

	// Polar path (North polar crossing) should produce finite valid coordinates without NaN.
	polarSegs := domain.GreatCircleSegments(75.0, 10.0, 75.0, -170.0, 24)
	require.NotEmpty(t, polarSegs)
	for _, seg := range polarSegs {
		for _, pt := range seg {
			assert.False(t, math.IsNaN(pt.Lat))
			assert.False(t, math.IsNaN(pt.Lon))
			assert.GreaterOrEqual(t, pt.Lat, -90.0)
			assert.LessOrEqual(t, pt.Lat, 90.0)
		}
	}

	dist := domain.DistanceKM(txLat, txLon, rxLat, rxLon)
	assert.InDelta(t, 8250.0, dist, 300.0)
	brng := domain.BearingDeg(txLat, txLon, rxLat, rxLon)
	assert.Greater(t, brng, 40.0)
	assert.Less(t, brng, 70.0)
}

func TestObservationNormalizeAndClockSkew(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)

	obs := domain.Observation{
		SourceID:   "rbn",
		SourceType: domain.SourceTypeSpot,
		ObservedAt: now.Add(-10 * time.Second),
		TXCallsign: "ja1abc",
		RXCallsign: "k6xyz",
		TXGrid:     "pm95sq",
		RXGrid:     "cm87",
		FreqKHz:    14074.0,
		Mode:       "ft8",
		SNR:        -8.0,
	}
	require.NoError(t, obs.Normalize(now))
	assert.Equal(t, "20m", obs.Band)
	assert.Equal(t, "FT8", obs.Mode)
	assert.Equal(t, "JA1ABC", obs.TXCallsign)
	assert.Equal(t, "PM95sq", obs.TXGrid)
	assert.Equal(t, "CM87", obs.LocationZone)
	assert.NotEmpty(t, obs.EventHash)
	assert.False(t, obs.ClockSkewSuspect)

	// Future observed_at > 2m triggers clock_skew_suspect.
	skewed := domain.Observation{
		SourceID:   "sdr-01",
		SourceType: domain.SourceTypeSDR,
		ObservedAt: now.Add(5 * time.Minute),
		RXGrid:     "PM95",
		FreqKHz:    7074.0,
	}
	require.NoError(t, skewed.Normalize(now))
	assert.True(t, skewed.ClockSkewSuspect)
	assert.Equal(t, "40m", skewed.Band)
}

func TestBBoxAndWindowParsing(t *testing.T) {
	t.Parallel()

	d, err := domain.ParseWindow("")
	require.NoError(t, err)
	assert.Equal(t, 15*time.Minute, d)

	d24, err := domain.ParseWindow("24h")
	require.NoError(t, err)
	assert.Equal(t, 24*time.Hour, d24)

	_, err = domain.ParseWindow("99d")
	require.Error(t, err)

	// Antimeridian-wrapping BBox [130, -110]
	box := domain.BBox{MinLon: 130, MaxLon: -110, MinLat: 20, MaxLat: 50, Valid: true}
	assert.True(t, box.Contains(35.5, 139.5))
	assert.True(t, box.Contains(37.5, -122.0))
	assert.False(t, box.Contains(51.5, 0.0))

	assert.True(t, domain.SourceTypeSpot.IsFact())
	assert.True(t, domain.SourceTypeSDR.IsFact())
	assert.False(t, domain.SourceTypeModel.IsFact())
}
