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

package predict_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sh0jitmy/hf-pulse/internal/app/predict"
	"github.com/sh0jitmy/hf-pulse/internal/domain"
	"github.com/sh0jitmy/hf-pulse/internal/platform/telemetry"
	"github.com/sh0jitmy/hf-pulse/internal/storage/sqlite"
)

func TestPredictWithSpaceWeatherAndStaleFallback(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	db, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "pred.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	repo := sqlite.NewRepository(db)

	metrics := telemetry.NewMetrics()
	svc := predict.NewService(repo, predict.NewHeuristicPredictor(), metrics, 10*time.Minute)

	// 1. No space weather in DB yet -> returns fallback stale=true and degraded=true (FR-PRED-02).
	evalTime := time.Date(2026, 6, 15, 2, 0, 0, 0, time.UTC)
	resp, err := svc.Predict(ctx, domain.PredictionRequest{
		TXGrid:  "PM95",
		RXGrid:  "CM87",
		PowerW:  100,
		Antenna: "yagi",
		Time:    evalTime,
	})
	require.NoError(t, err)
	assert.True(t, resp.Degraded)
	assert.True(t, resp.Prediction.SpaceWeather.Stale)
	assert.Equal(t, domain.SourceTypeModel, resp.Prediction.SourceType)
	assert.NotEmpty(t, resp.Prediction.Bands)
	assert.Greater(t, resp.Prediction.MUF, resp.Prediction.LUF)

	// 2. Save fresh space weather and healthy source -> stale=false, degraded=false.
	now := time.Now().UTC()
	require.NoError(t, repo.SaveSpaceWeather(ctx, domain.SpaceWeather{
		SourceID:   "noaa-swpc",
		SFI:        180,
		SSN:        130,
		KIndex:     1.5,
		AIndex:     6,
		StormAlert: "none",
		ObservedAt: now,
		TTLSec:     1800,
	}))
	require.NoError(t, repo.RecordSourceHealth(ctx, "noaa-swpc", now, true, ""))

	resp2, err := svc.Predict(ctx, domain.PredictionRequest{
		TXGrid:  "PM95",
		RXGrid:  "CM87",
		PowerW:  500,
		Antenna: "yagi",
		Time:    evalTime,
	})
	require.NoError(t, err)
	assert.False(t, resp2.Degraded)
	assert.False(t, resp2.Prediction.SpaceWeather.Stale)
	assert.Greater(t, resp2.Prediction.MUF, resp.Prediction.MUF, "higher SFI should raise MUF")

	// 3. Second call with same parameters hits cache.
	resp3, err := svc.Predict(ctx, domain.PredictionRequest{
		TXGrid:  "PM95",
		RXGrid:  "CM87",
		PowerW:  500,
		Antenna: "yagi",
		Time:    evalTime,
	})
	require.NoError(t, err)
	assert.InDelta(t, resp2.Prediction.MUF, resp3.Prediction.MUF, 0.001)
}
