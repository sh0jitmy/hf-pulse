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
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sh0jitmy/hf-pulse/internal/domain"
)

func TestRFMetricsAndConcentricZones(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "S9", domain.FormatSMeter(-73.0))
	assert.Equal(t, "S9+20", domain.FormatSMeter(-53.0))
	assert.Equal(t, "S5", domain.FormatSMeter(-97.0))
	assert.Equal(t, "S0", domain.FormatSMeter(-140.0))

	assert.InDelta(t, 500.0, domain.BandwidthForMode("CW"), 0.1)
	assert.InDelta(t, 2400.0, domain.BandwidthForMode("SSB"), 0.1)
	assert.InDelta(t, 2500.0, domain.BandwidthForMode("FT8"), 0.1)

	nfLow := domain.HFNoiseFloorDBm(3.6, 2400)
	nfHigh := domain.HFNoiseFloorDBm(28.4, 2400)
	assert.Greater(t, nfLow, nfHigh, "lower HF bands have higher atmospheric noise floor")

	now := time.Date(2026, 6, 15, 2, 0, 0, 0, time.UTC)
	sw := domain.SpaceWeather{SFI: 150, SSN: 100, KIndex: 2, ObservedAt: now, TTLSec: 1800}

	zones20m, err := domain.EvaluateConcentricZones("PM95", "20m", 100, sw, now)
	require.NoError(t, err)
	assert.Positive(t, zones20m.GroundWaveKM)
	assert.Greater(t, zones20m.SkipZoneOuterKM, zones20m.GroundWaveKM)
	assert.Greater(t, zones20m.OneHopOuterKM, zones20m.SkipZoneOuterKM)
	assert.Greater(t, zones20m.TwoHopOuterKM, zones20m.OneHopOuterKM)
	assert.NotEmpty(t, zones20m.EstOneHopSMeter)

	zones80m, err := domain.EvaluateConcentricZones("PM95", "80m", 100, sw, now)
	require.NoError(t, err)
	assert.True(t, zones80m.NVISActive, "80m should support NVIS when freq <= foF2")
	assert.InDelta(t, 0.0, zones80m.SkipZoneOuterKM, 0.01)
}

func TestParseSpaceWeatherCSVAndForecast(t *testing.T) {
	t.Parallel()

	var sb strings.Builder
	sb.WriteString("date,sfi,ssn,k_index\n")
	base := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 40; i++ {
		d := base.AddDate(0, 0, i)
		ssn := 90.0 + 0.5*float64(i) + 12.0*math.Sin(2*math.Pi*float64(i)/27.2753)
		sfi := domain.EstimateSFIFromSSN(ssn)
		fmt.Fprintf(&sb, "%s,%.1f,%.1f,2\n", d.Format("2006-01-02"), sfi, ssn)
	}

	parsed, err := domain.ParseSpaceWeatherCSV(strings.NewReader(sb.String()), "test-csv")
	require.NoError(t, err)
	require.Len(t, parsed, 40)

	series := domain.ForecastSolarSeries(parsed, 30)
	assert.Equal(t, "holt-bartels27-v1", series.ModelVersion)
	assert.Len(t, series.History, 40)
	require.Len(t, series.Forecast, 30)
	for _, pt := range series.Forecast {
		assert.Equal(t, domain.SourceTypeModel, pt.SourceType)
		assert.GreaterOrEqual(t, pt.SSNUpper, pt.SSN)
		assert.LessOrEqual(t, pt.SSNLower, pt.SSN)
		assert.Greater(t, pt.SFI, 60.0)
	}

	// Empty history returns conservative baseline forecast.
	emptySeries := domain.ForecastSolarSeries(nil, 10)
	assert.Empty(t, emptySeries.History)
	assert.Len(t, emptySeries.Forecast, 10)
}

func TestBaselineSolarHistoryAndReferenceHFStations(t *testing.T) {
	t.Parallel()

	all := domain.BaselineSolarHistory(time.Time{})
	assert.GreaterOrEqual(t, len(all), 50, "expected >=50 Solar Cycle 24-25 baseline records")
	assert.Equal(t, 2014, all[0].ObservedAt.Year())
	for _, pt := range all {
		assert.Equal(t, "noaa-silso-baseline", pt.SourceID)
		assert.GreaterOrEqual(t, pt.SSN, 0.0)
		assert.Greater(t, pt.SFI, 60.0)
	}

	recent := domain.BaselineSolarHistory(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC))
	assert.NotEmpty(t, recent)
	assert.Less(t, len(recent), len(all))
	for _, pt := range recent {
		assert.False(t, pt.ObservedAt.Before(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)))
	}

	stations := domain.ReferenceHFStations()
	require.Len(t, stations, 29)
	ibpCount := 0
	timeCount := 0
	bcCount := 0
	for _, st := range stations {
		assert.NotEmpty(t, st.Callsign)
		assert.NotEmpty(t, st.Grid)
		assert.NotEmpty(t, st.FreqsKHz)
		assert.GreaterOrEqual(t, st.Lat, -90.0)
		assert.LessOrEqual(t, st.Lat, 90.0)
		assert.GreaterOrEqual(t, st.Lon, -180.0)
		assert.LessOrEqual(t, st.Lon, 180.0)
		switch st.Category {
		case domain.StationCategoryBeacon:
			ibpCount++
		case domain.StationCategoryTime:
			timeCount++
		case domain.StationCategoryBroadcast:
			bcCount++
		}
	}
	assert.Equal(t, 18, ibpCount)
	assert.Equal(t, 6, timeCount)
	assert.Equal(t, 5, bcCount)
}

func TestBroadcastScheduleParsingAndOnAir(t *testing.T) {
	t.Parallel()

	// Cross-midnight UTC schedule (Radio NIKKEI 1: 2150-1500 UTC = JST 06:50-24:00)
	assert.True(t, domain.IsScheduleOnAir("2150-1500", time.Date(2026, 6, 1, 22, 0, 0, 0, time.UTC)))
	assert.True(t, domain.IsScheduleOnAir("2150-1500", time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)))
	assert.False(t, domain.IsScheduleOnAir("2150-1500", time.Date(2026, 6, 1, 17, 0, 0, 0, time.UTC)))
	assert.True(t, domain.IsScheduleOnAir("0000-2400", time.Date(2026, 6, 1, 3, 0, 0, 0, time.UTC)))

	eibiCSV := strings.Join([]string{
		"kHz;Time(UTC);Days;ITU;Station;Lng;Target;Remarks;P;Start;Stop",
		"6055;2150-1500;;J;Radio Nikkei 1;J;J;nag;1;;",
		"9595;2150-1500;;J;Radio Nikkei 1;J;J;nag;1;;",
		"11815;0000-0200;;J;NHK World-Japan;J;SEAs;yam;1;;",
		"9420;0000-2400;;GRC;Voice of Greece;G;Eu;avl;1;;",
	}, "\n")

	parsed, err := domain.ParseBroadcastScheduleCSV(strings.NewReader(eibiCSV), domain.BroadcastImportOptions{
		JapanOnly: true,
	})
	require.NoError(t, err)
	require.Len(t, parsed, 2)
	assert.Equal(t, "NHK World-Japan", parsed[0].Name)
	assert.Equal(t, "PM96", parsed[0].Grid)
	assert.Equal(t, "Radio Nikkei 1", parsed[1].Name)
	assert.Equal(t, "PM95", parsed[1].Grid)
	assert.Equal(t, []float64{6055, 9595}, parsed[1].FreqsKHz)

	customCSV := strings.Join([]string{
		"callsign,name,country,site,grid,freq_khz,mode,power_w,schedule_utc,language,target",
		"JOZ-TEST,Radio NIKKEI Nemuro Test,Japan,Nemuro (Hokkaido),QN23,6055,AM,50000,2200-1400,Japanese,Japan",
	}, "\n")
	customParsed, err := domain.ParseBroadcastScheduleCSV(strings.NewReader(customCSV), domain.BroadcastImportOptions{
		JapanOnly: true,
	})
	require.NoError(t, err)
	require.Len(t, customParsed, 1)
	assert.Equal(t, "JOZ-TEST", customParsed[0].Callsign)
	assert.Equal(t, "QN23", customParsed[0].Grid)
}

func TestHFIPBandwidthsMobileParamsAndOptimalBand(t *testing.T) {
	t.Parallel()

	assert.InDelta(t, 6000.0, domain.BandwidthForMode("HFIP6"), 0.1)
	assert.InDelta(t, 12000.0, domain.BandwidthForMode("HFIP12"), 0.1)
	assert.InDelta(t, 24000.0, domain.BandwidthForMode("HFIP24"), 0.1)
	assert.InDelta(t, 48000.0, domain.BandwidthForMode("HFIP48"), 0.1)

	now := time.Date(2026, 6, 15, 2, 0, 0, 0, time.UTC)
	sw := domain.SpaceWeather{SFI: 155, SSN: 110, KIndex: 2, ObservedAt: now, TTLSec: 1800}

	resLowAtten, err := domain.EvaluatePropagation(domain.PredictionRequest{
		TXGrid:         "PM95",
		RXGrid:         "PM74",
		PowerW:         50,
		Antenna:        "whip",
		AntennaHeightM: 2.5,
		AttenuationDB:  1.0,
		BandwidthHz:    domain.BandwidthForMode("HFIP12"),
		TargetFreqKHz:  7074,
		Time:           now,
	}, sw, "test-v1", now)
	require.NoError(t, err)
	require.NotNil(t, resLowAtten.OptimalBand)
	require.NotNil(t, resLowAtten.CustomFreqEval)
	assert.InDelta(t, 12000.0, resLowAtten.BandwidthHz, 0.1)
	assert.InDelta(t, 2.5, resLowAtten.AntennaHeightM, 0.1)

	resHighAtten, err := domain.EvaluatePropagation(domain.PredictionRequest{
		TXGrid:         "PM95",
		RXGrid:         "PM74",
		PowerW:         50,
		Antenna:        "whip",
		AntennaHeightM: 2.5,
		AttenuationDB:  10.0,
		BandwidthHz:    domain.BandwidthForMode("HFIP48"),
		TargetFreqKHz:  7074,
		Time:           now,
	}, sw, "test-v1", now)
	require.NoError(t, err)
	assert.Less(t, resHighAtten.CustomFreqEval.SNR, resLowAtten.CustomFreqEval.SNR, "higher attenuation and wider 48kHz BW should lower SNR")

	cov, err := domain.EvaluateMobileCoverage(domain.MobileCoverageRequest{
		Lat:            35.65,
		Lon:            139.75,
		FreqKHz:        7074,
		PowerW:         50,
		Antenna:        "whip",
		AntennaHeightM: 2.5,
		AttenuationDB:  3.0,
		BandwidthHz:    domain.BandwidthForMode("HFIP12"),
		Time:           now,
	}, sw, "test-v1", now)
	require.NoError(t, err)
	assert.Positive(t, cov.Zones.GroundWaveKM)
	assert.Len(t, cov.RangeRecommendations, 3)
	assert.NotEmpty(t, cov.BandCoverages)

	adv, err := domain.EvaluateStationPairAdvisor(
		domain.MobileStation{Callsign: "JA1MOB/M", Lat: 35.45, Lon: 139.35, FreqKHz: 7074, PowerW: 50, Antenna: "whip", AntennaHeightM: 2.5, AttenuationDB: 3.0, Mode: "HFIP12"},
		domain.MobileStation{Callsign: "JA6MAR/MM", Lat: 32.75, Lon: 129.87, FreqKHz: 7074, PowerW: 100, Antenna: "vertical", AntennaHeightM: 6.0, AttenuationDB: 1.5, Mode: "HFIP12"},
		sw, "test-v1", now,
	)
	require.NoError(t, err)
	assert.Greater(t, adv.DistanceKM, 500.0)
	assert.NotEmpty(t, adv.Forward.OptimalBand)
	assert.NotEmpty(t, adv.Reverse.OptimalBand)
	assert.Len(t, adv.PowerOptions, 6)
	assert.Len(t, adv.AntennaOptions, 7)
}

func TestSolarForecastMLAlgorithmsAndBacktest(t *testing.T) {
	t.Parallel()

	hist := domain.BaselineSolarHistory(time.Time{})
	algos := []string{
		domain.SolarAlgoHoltBartels,
		domain.SolarAlgoRidgeML,
		domain.SolarAlgoKNNAnalog,
		domain.SolarAlgoHarmonic11y,
		domain.SolarAlgoEnsembleML,
	}

	for _, algo := range algos {
		res := domain.ForecastSolarSeriesWithAlgo(hist, 30, algo)
		assert.Equal(t, algo, res.Algorithm)
		assert.NotEmpty(t, res.ModelVersion)
		assert.Len(t, res.Forecast, 30)
		assert.NotEmpty(t, res.AvailableAlgos)
		assert.GreaterOrEqual(t, res.BacktestMAE, 0.0)
		assert.GreaterOrEqual(t, res.BacktestRMSE, 0.0)
		for _, pt := range res.Forecast {
			assert.GreaterOrEqual(t, pt.SSN, 0.0)
			assert.GreaterOrEqual(t, pt.SSNUpper, pt.SSN)
		}
	}
}
