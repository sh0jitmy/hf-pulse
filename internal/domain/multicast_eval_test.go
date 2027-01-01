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
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sh0jitmy/hf-pulse/internal/domain"
)

func TestEvaluateMultiStationLinks_OneToNAndNToOne(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 6, 15, 4, 0, 0, 0, time.UTC)
	sw := domain.SpaceWeather{SFI: 155, SSN: 110, KIndex: 2, AIndex: 8, ObservedAt: now}

	hq := domain.MobileStation{
		Callsign:       "JA1HQ",
		Grid:           "PM95",
		Lat:            35.68,
		Lon:            139.77,
		FreqKHz:        7074,
		PowerW:         200,
		Antenna:        "yagi",
		AntennaHeightM: 15.0,
		AttenuationDB:  1.0,
		Mode:           "HFIP12",
		BandwidthHz:    domain.BandwidthForMode("HFIP12"),
	}
	peers := []domain.MobileStation{
		{
			Callsign:       "JA1MOB/M",
			Grid:           "PM95",
			Lat:            35.45,
			Lon:            139.35,
			FreqKHz:        7074,
			PowerW:         25,
			Antenna:        "whip",
			AntennaHeightM: 2.5,
			AttenuationDB:  3.5,
			Mode:           "HFIP12",
			SpeedKmh:       60,
		},
		{
			Callsign:       "JA6MAR/MM",
			Grid:           "PM52",
			Lat:            32.75,
			Lon:            129.87,
			FreqKHz:        7074,
			PowerW:         100,
			Antenna:        "vertical",
			AntennaHeightM: 6.0,
			AttenuationDB:  1.5,
			Mode:           "HFIP12",
			SpeedKmh:       22,
		},
	}

	oneToN, err := domain.EvaluateMultiStationLinks(domain.MultiLinkModeOneToN, hq, peers, sw, "test-v1", now)
	require.NoError(t, err)
	assert.Equal(t, domain.MultiLinkModeOneToN, oneToN.Mode)
	assert.Equal(t, 2, oneToN.TotalCount)
	assert.Len(t, oneToN.Peers, 2)
	assert.NotEmpty(t, oneToN.BestCommonBand)
	assert.NotEmpty(t, oneToN.BandSummaries)

	nToOne, err := domain.EvaluateMultiStationLinks(domain.MultiLinkModeNToOne, hq, peers, sw, "test-v1", now)
	require.NoError(t, err)
	assert.Equal(t, domain.MultiLinkModeNToOne, nToOne.Mode)
	assert.Equal(t, 2, nToOne.TotalCount)
	assert.Len(t, nToOne.Peers, 2)
	assert.NotEmpty(t, nToOne.BestCommonBand)
	// Base HQ (200W Yagi) -> JA1MOB/M should have stronger SNR than reverse (25W Whip -> HQ).
	assert.Greater(t, oneToN.Peers[0].SNR, nToOne.Peers[0].SNR)

	reach, err := domain.EvaluateStationReachability(hq, peers, sw, "test-v1", now)
	require.NoError(t, err)
	assert.Equal(t, "JA1HQ", reach.StationCallsign)
	assert.Equal(t, 2, reach.Outbound.TotalCount)
	assert.Equal(t, 2, reach.Inbound.TotalCount)
	assert.Equal(t, reach.Outbound.CoveredCount+len(reach.Outbound.UncoveredCalls), reach.Outbound.TotalCount)
	assert.Equal(t, reach.Inbound.CoveredCount+len(reach.Inbound.UncoveredCalls), reach.Inbound.TotalCount)

	// Ground-wave consistency: near station (~46 km) inside ground-wave footprint must be covered
	// even on a high band (20m at night) where skywave MUF is below frequency.
	nightUTC := time.Date(2026, 1, 1, 14, 0, 0, 0, time.UTC) // 23:00 JST
	hqNight20m := hq
	hqNight20m.FreqKHz = 14100
	nightReach, err := domain.EvaluateStationReachability(hqNight20m, peers[:1], sw, "test-v1", nightUTC)
	require.NoError(t, err)
	require.Len(t, nightReach.Outbound.Peers, 1)
	assert.Equal(t, "ground", nightReach.Outbound.Peers[0].TargetZone)
	assert.True(t, nightReach.Outbound.Peers[0].InFootprint)
	assert.True(t, nightReach.Outbound.Peers[0].Reachable)
	assert.True(t, nightReach.Outbound.AllCovered)
	assert.Greater(t, nightReach.Outbound.Peers[0].SNR, 0.0)
}
