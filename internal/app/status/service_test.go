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

package status_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sh0jitmy/hf-pulse/internal/app/predict"
	"github.com/sh0jitmy/hf-pulse/internal/app/status"
	"github.com/sh0jitmy/hf-pulse/internal/domain"
	"github.com/sh0jitmy/hf-pulse/internal/platform/telemetry"
	"github.com/sh0jitmy/hf-pulse/internal/storage/sqlite"
)

func TestStatusSeparatesFactsFromModelEstimate(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	db, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "status.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	repo := sqlite.NewRepository(db)

	now := time.Now().UTC().Truncate(time.Second)
	spot := domain.Observation{
		SourceID:   "rbn",
		SourceType: domain.SourceTypeSpot,
		ObservedAt: now.Add(-20 * time.Second),
		TXCallsign: "JA1ABC",
		RXCallsign: "K6XYZ",
		TXGrid:     "PM95",
		RXGrid:     "CM87",
		FreqKHz:    14074.0,
		Mode:       "FT8",
		SNR:        -4,
	}
	require.NoError(t, spot.Normalize(now))
	local := domain.Observation{
		SourceID:      "sdr-ja1",
		SourceType:    domain.SourceTypeLocalPresence,
		ObservedAt:    now.Add(-10 * time.Second),
		TXCallsign:    "JA1ABC",
		RXGrid:        "PM95",
		FreqKHz:       14074.0,
		Mode:          "LOCAL",
		SNR:           -9,
		LocalPresence: true,
	}
	require.NoError(t, local.Normalize(now))

	_, err = repo.UpsertObservations(ctx, []domain.Observation{spot, local})
	require.NoError(t, err)
	require.NoError(t, repo.RecordSourceHealth(ctx, "rbn", now, true, ""))

	metrics := telemetry.NewMetrics()
	predSvc := predict.NewService(repo, predict.NewHeuristicPredictor(), metrics, 10*time.Minute)
	statusSvc := status.NewService(repo, predSvc, metrics, 10*time.Minute)

	resp, err := statusSvc.Lookup(ctx, status.Query{
		Callsign: "JA1ABC",
		Window:   "15m",
	})
	require.NoError(t, err)
	assert.True(t, resp.Facts.Active)
	assert.Len(t, resp.Facts.Spots, 1)
	assert.Len(t, resp.Facts.LocalPresence, 1)
	require.NotNil(t, resp.Estimate)
	assert.Equal(t, domain.SourceTypeModel, resp.Estimate.SourceType)

	// Cached second lookup
	resp2, err := statusSvc.Lookup(ctx, status.Query{
		Callsign: "JA1ABC",
		Window:   "15m",
	})
	require.NoError(t, err)
	assert.Equal(t, resp.Facts.TotalCount, resp2.Facts.TotalCount)
}
