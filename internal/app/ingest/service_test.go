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

package ingest_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sh0jitmy/hf-pulse/internal/app/ingest"
	"github.com/sh0jitmy/hf-pulse/internal/contract"
	"github.com/sh0jitmy/hf-pulse/internal/domain"
	"github.com/sh0jitmy/hf-pulse/internal/platform/telemetry"
	"github.com/sh0jitmy/hf-pulse/internal/storage/sqlite"
)

type stubConnector struct {
	id  string
	obs []domain.Observation
	err error
}

func (s *stubConnector) ID() string                    { return s.id }
func (s *stubConnector) SourceType() domain.SourceType { return domain.SourceTypeSpot }
func (s *stubConnector) Redistributable() bool         { return true }
func (s *stubConnector) PollInterval() time.Duration   { return time.Minute }
func (s *stubConnector) Fetch(_ context.Context) ([]domain.Observation, error) {
	return s.obs, s.err
}

type stubSWConnector struct {
	sw  domain.SpaceWeather
	err error
}

func (s *stubSWConnector) ID() string                  { return "noaa-swpc" }
func (s *stubSWConnector) PollInterval() time.Duration { return time.Minute }
func (s *stubSWConnector) FetchSpaceWeather(_ context.Context) (domain.SpaceWeather, error) {
	return s.sw, s.err
}

func TestIngestPollOnceAndSDRBatch(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	db, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "ingest.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	repo := sqlite.NewRepository(db)

	now := time.Now().UTC().Truncate(time.Second)
	okConn := &stubConnector{
		id: "rbn",
		obs: []domain.Observation{
			{
				ObservedAt: now,
				TXCallsign: "JA1ABC",
				RXCallsign: "W6DEF",
				TXGrid:     "PM95",
				RXGrid:     "CM87",
				FreqKHz:    14025.0,
				Mode:       "CW",
				SNR:        12,
			},
		},
	}
	failConn := &stubConnector{id: "wspr", err: errors.New("upstream timeout")}
	swConn := &stubSWConnector{sw: domain.SpaceWeather{
		SourceID:   "noaa-swpc",
		SFI:        155,
		KIndex:     2,
		ObservedAt: now,
		TTLSec:     1800,
	}}

	svc := ingest.NewService(repo, []contract.Connector{okConn, failConn}, swConn, nil, telemetry.NewMetrics())
	svc.PollOnce(ctx)

	health, err := repo.GetSourceHealth(ctx)
	require.NoError(t, err)
	assert.True(t, health["rbn"].Healthy)
	assert.False(t, health["wspr"].Healthy)
	assert.True(t, health["noaa-swpc"].Healthy)

	// SDR push with local presence and clock skew detection
	res, err := svc.IngestSDRBatch(ctx, ingest.SDRPushPayload{
		Node: &domain.Node{
			NodeID:          "sdr-ja1",
			Grid:            "PM95sq",
			Online:          true,
			LastHeartbeatAt: now.Add(5 * time.Minute), // future skew -> clock_skew_suspect
			NoiseFloorDBm:   -118,
			OccupancyPct:    15,
		},
		Observations: []domain.Observation{
			{
				ObservedAt:    now,
				TXGrid:        "PM95",
				RXGrid:        "PM95",
				FreqKHz:       7074,
				SNR:           -6,
				LocalPresence: true,
			},
		},
	})
	require.NoError(t, err)
	assert.Equal(t, 1, res.Accepted)
	assert.Equal(t, 0, res.Deduplicated)
	assert.True(t, res.ClockSkew)

	// Replay same payload -> deduplicated!
	res2, err := svc.IngestSDRBatch(ctx, ingest.SDRPushPayload{
		Observations: []domain.Observation{
			{
				SourceID:      "sdr-ja1",
				ObservedAt:    now,
				TXGrid:        "PM95",
				RXGrid:        "PM95",
				FreqKHz:       7074,
				SNR:           -6,
				LocalPresence: true,
			},
		},
	})
	require.NoError(t, err)
	assert.Equal(t, 0, res2.Accepted)
	assert.Equal(t, 1, res2.Deduplicated)
}
