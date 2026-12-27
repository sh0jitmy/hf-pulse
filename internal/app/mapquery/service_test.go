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

package mapquery_test

import (
	"context"
	"fmt"
	"math"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sh0jitmy/hf-pulse/internal/app/mapquery"
	"github.com/sh0jitmy/hf-pulse/internal/app/predict"
	"github.com/sh0jitmy/hf-pulse/internal/connector/websdr"
	"github.com/sh0jitmy/hf-pulse/internal/domain"
	"github.com/sh0jitmy/hf-pulse/internal/platform/telemetry"
	"github.com/sh0jitmy/hf-pulse/internal/storage/sqlite"
)

func TestMapQueryDegradedModeAndFallbackEstimate(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	db, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "map_degraded.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	repo := sqlite.NewRepository(db)

	// Mark external spot connector as stopped/unhealthy.
	require.NoError(t, repo.RecordSourceHealth(ctx, "rbn", time.Time{}, false, "connector stopped"))

	metrics := telemetry.NewMetrics()
	predSvc := predict.NewService(repo, predict.NewHeuristicPredictor(), metrics, 10*time.Minute)
	mapSvc := mapquery.NewService(repo, predSvc, websdr.New(false, "", nil), metrics, 10*time.Minute)

	// Acceptance Criterion #1: returns valid response with degraded=true and recent model estimate.
	resp, err := mapSvc.QueryPaths(ctx, mapquery.PathsRequest{
		Window: "15m",
		Zoom:   3,
	})
	require.NoError(t, err)
	assert.True(t, resp.Degraded)
	assert.Contains(t, resp.SourceAges, "rbn")
	require.NotNil(t, resp.FallbackEst)
	assert.Equal(t, domain.SourceTypeModel, resp.FallbackEst.SourceType)
}

func TestMapQueryAntimeridianLODCapAndSDRAppend(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	db, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "map_lod.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	repo := sqlite.NewRepository(db)

	now := time.Now().UTC().Truncate(time.Second)
	require.NoError(t, repo.RecordSourceHealth(ctx, "rbn", now, true, ""))
	require.NoError(t, repo.SaveSpaceWeather(ctx, domain.SpaceWeather{
		SourceID:   "noaa-swpc",
		SFI:        150,
		KIndex:     2,
		ObservedAt: now,
		TTLSec:     1800,
	}))
	require.NoError(t, repo.RecordSourceHealth(ctx, "noaa-swpc", now, true, ""))

	// Insert trans-Pacific spot + SDR Append observation + many distinct grid paths for LOD cap test.
	obs := make([]domain.Observation, 0, 220)
	pacific := domain.Observation{
		SourceID:   "rbn",
		SourceType: domain.SourceTypeSpot,
		ObservedAt: now.Add(-1 * time.Minute),
		TXCallsign: "JA1ABC",
		RXCallsign: "K6XYZ",
		TXGrid:     "PM95",
		RXGrid:     "CM87",
		FreqKHz:    14074,
		Mode:       "FT8",
		SNR:        5,
	}
	require.NoError(t, pacific.Normalize(now))
	obs = append(obs, pacific)

	// Acceptance Criterion #4: Append source_type="sdr" on the same path without schema changes.
	sdrObs := domain.Observation{
		SourceID:   "sdr-node-01",
		SourceType: domain.SourceTypeSDR,
		ObservedAt: now.Add(-30 * time.Second),
		TXCallsign: "JA1ABC",
		RXCallsign: "SDR01",
		TXGrid:     "PM95",
		RXGrid:     "CM87",
		FreqKHz:    14074,
		Mode:       "FT8",
		SNR:        8,
	}
	require.NoError(t, sdrObs.Normalize(now))
	obs = append(obs, sdrObs)

	// Generate 200 distinct grid4 pairs to verify LOD cap at low zoom (limit=150).
	for i := 0; i < 200; i++ {
		txG := fmt.Sprintf("%cN%02d", 'J'+(i/100), i%100)
		rxG := fmt.Sprintf("FN%02d", (i*7)%100)
		o := domain.Observation{
			SourceID:   "rbn",
			SourceType: domain.SourceTypeSpot,
			ObservedAt: now.Add(-2 * time.Minute),
			TXGrid:     txG,
			RXGrid:     rxG,
			FreqKHz:    7074,
			Mode:       "FT8",
			SNR:        -10,
		}
		require.NoError(t, o.Normalize(now))
		obs = append(obs, o)
	}
	_, err = repo.UpsertObservations(ctx, obs)
	require.NoError(t, err)

	metrics := telemetry.NewMetrics()
	predSvc := predict.NewService(repo, predict.NewHeuristicPredictor(), metrics, 10*time.Minute)
	mapSvc := mapquery.NewService(repo, predSvc, websdr.New(false, "", nil), metrics, 10*time.Minute)

	// Acceptance Criterion #2: Low zoom (zoom=2) caps elements at 150.
	respLow, err := mapSvc.QueryPaths(ctx, mapquery.PathsRequest{
		Window: "15m",
		Zoom:   2,
	})
	require.NoError(t, err)
	assert.False(t, respLow.Degraded)
	assert.LessOrEqual(t, len(respLow.Paths), 150)
	assert.Greater(t, respLow.TotalMatched, 150)

	// Verify trans-Pacific path has antimeridian-split arc_points and includes both spot & sdr source_types.
	resp20m, err := mapSvc.QueryPaths(ctx, mapquery.PathsRequest{
		Band:   "20m",
		Window: "15m",
		Zoom:   6,
	})
	require.NoError(t, err)
	require.Len(t, resp20m.Paths, 1)
	p := resp20m.Paths[0]
	assert.Equal(t, "PM95", p.TXGrid4)
	assert.Equal(t, "CM87", p.RXGrid4)
	assert.Equal(t, 2, p.Count)
	assert.Contains(t, p.SourceTypes, domain.SourceTypeSpot)
	assert.Contains(t, p.SourceTypes, domain.SourceTypeSDR)
	require.GreaterOrEqual(t, len(p.ArcPoints), 2)
	for _, seg := range p.ArcPoints {
		for i := 1; i < len(seg); i++ {
			assert.LessOrEqual(t, math.Abs(seg[i].Lon-seg[i-1].Lon), 180.0)
		}
	}
	require.NotNil(t, p.Estimate)
	assert.Equal(t, domain.SourceTypeModel, p.Estimate.SourceType)

	// BBox parsing helper test
	bb, err := mapquery.ParseBBox("120,20,150,50")
	require.NoError(t, err)
	assert.True(t, bb.Valid)
	_, err = mapquery.ParseBBox("bad")
	require.Error(t, err)
}
