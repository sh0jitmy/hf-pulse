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

package sqlite_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sh0jitmy/hf-pulse/internal/contract"
	"github.com/sh0jitmy/hf-pulse/internal/domain"
	"github.com/sh0jitmy/hf-pulse/internal/storage/sqlite"
)

func openTestDB(t *testing.T) (*sqlite.Repository, *sqlite.Outbox) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := sqlite.Open(context.Background(), dbPath)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return sqlite.NewRepository(db), sqlite.NewOutbox(db)
}

func TestIdempotencyAndObservedAtOrdering(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo, _ := openTestDB(t)

	now := time.Now().UTC().Truncate(time.Second)

	// Acceptance Criterion #3: Duplicate spot with same (source_id, event_hash) must not double-count.
	spot := domain.Observation{
		SourceID:   "rbn",
		SourceType: domain.SourceTypeSpot,
		ObservedAt: now.Add(-30 * time.Second),
		TXCallsign: "JA1ABC",
		RXCallsign: "K6XYZ",
		TXGrid:     "PM95",
		RXGrid:     "CM87",
		FreqKHz:    14074.0,
		Mode:       "FT8",
		SNR:        -5.0,
	}
	require.NoError(t, spot.Normalize(now))

	n1, err := repo.UpsertObservations(ctx, []domain.Observation{spot})
	require.NoError(t, err)
	assert.Equal(t, 1, n1)

	n2, err := repo.UpsertObservations(ctx, []domain.Observation{spot})
	require.NoError(t, err)
	assert.Equal(t, 0, n2, "duplicate observation must be ignored")

	rows, err := repo.QueryObservations(ctx, contract.ObservationFilter{Since: now.Add(-5 * time.Minute)})
	require.NoError(t, err)
	assert.Len(t, rows, 1)

	// Acceptance Criterion #3: Older node heartbeat must NOT overwrite newer state.
	newerNode := domain.Node{
		NodeID:          "sdr-tokyo-1",
		SourceType:      domain.SourceTypeSDR,
		Grid:            "PM95",
		Lat:             35.5,
		Lon:             139.0,
		Online:          true,
		LastHeartbeatAt: now,
		NoiseFloorDBm:   -115.0,
		OccupancyPct:    22.0,
	}
	require.NoError(t, repo.UpsertNode(ctx, newerNode))

	olderNode := newerNode
	olderNode.LastHeartbeatAt = now.Add(-10 * time.Minute)
	olderNode.NoiseFloorDBm = -99.0
	olderNode.Online = false
	require.NoError(t, repo.UpsertNode(ctx, olderNode))

	nodes, err := repo.QueryNodes(ctx, contract.NodeFilter{})
	require.NoError(t, err)
	require.Len(t, nodes, 1)
	assert.True(t, nodes[0].Online)
	assert.InDelta(t, -115.0, nodes[0].NoiseFloorDBm, 0.01)

	// SpaceWeather returns newest by observed_at DESC even if older snapshot is inserted later.
	require.NoError(t, repo.SaveSpaceWeather(ctx, domain.SpaceWeather{
		SourceID:   "noaa-swpc",
		SFI:        165,
		KIndex:     2,
		ObservedAt: now,
		TTLSec:     1800,
	}))
	require.NoError(t, repo.SaveSpaceWeather(ctx, domain.SpaceWeather{
		SourceID:   "noaa-swpc",
		SFI:        90,
		KIndex:     5,
		ObservedAt: now.Add(-1 * time.Hour),
		TTLSec:     1800,
	}))
	latest, err := repo.LatestSpaceWeather(ctx)
	require.NoError(t, err)
	require.NotNil(t, latest)
	assert.InDelta(t, 165.0, latest.SFI, 0.01)
}

func TestOutboxQueueLifecycle(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	_, outbox := openTestDB(t)

	it := contract.OutboxItem{
		SourceID:    "sdr-01",
		EventHash:   "hash-abc",
		PayloadJSON: []byte(`{"observations":[]}`),
		CreatedAt:   time.Now().UTC(),
	}
	require.NoError(t, outbox.Enqueue(ctx, it))
	// Duplicate enqueue is idempotent.
	require.NoError(t, outbox.Enqueue(ctx, it))

	pending, err := outbox.PeekPending(ctx, 10)
	require.NoError(t, err)
	require.Len(t, pending, 1)

	require.NoError(t, outbox.MarkFailed(ctx, pending[0].ID, "connection refused"))
	pending2, err := outbox.PeekPending(ctx, 10)
	require.NoError(t, err)
	require.Len(t, pending2, 1)
	assert.Equal(t, 1, pending2[0].Attempts)
	assert.Equal(t, "connection refused", pending2[0].LastError)

	require.NoError(t, outbox.MarkSent(ctx, []int64{pending2[0].ID}))
	pending3, err := outbox.PeekPending(ctx, 10)
	require.NoError(t, err)
	assert.Empty(t, pending3)
}
