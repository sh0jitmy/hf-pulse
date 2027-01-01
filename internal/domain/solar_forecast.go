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

package domain

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	// Solar forecast model constants (Holt's damped linear trend + 27-day Bartels solar rotation).
	solarForecastModelVersion = "holt-bartels27-v1"
	bartelsRotationDays       = 27.2753
	holtAlpha                 = 0.35
	holtBeta                  = 0.12
	holtTrendDamping          = 0.92
	defaultForecastHorizon    = 30
	maxForecastHorizon        = 180
	minForecastConfidenceSD   = 8.0
	confidenceIntervalZ       = 1.64 // ~90% prediction interval
	minSFIValue               = 62.0
	hoursPerDayDuration       = 24 * time.Hour
)

// SolarForecastPoint represents a single forecasted day of SSN and SFI (source_type="model").
type SolarForecastPoint struct {
	Date       time.Time  `json:"date"`
	SSN        float64    `json:"ssn"`
	SFI        float64    `json:"sfi"`
	SSNLower   float64    `json:"ssn_lower"`
	SSNUpper   float64    `json:"ssn_upper"`
	SourceType SourceType `json:"source_type"`
}

// SolarAlgoInfo describes a selectable SSN/SFI time-series forecasting algorithm.
type SolarAlgoInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Category    string `json:"category"` // statistical, ml, physics, ensemble
	Description string `json:"description"`
}

// SolarSeriesResult strictly separates historical observations (facts) from time-series forecasts (model).
type SolarSeriesResult struct {
	Algorithm      string               `json:"algorithm"`
	ModelVersion   string               `json:"model_version"`
	BacktestMAE    float64              `json:"backtest_mae"`
	BacktestRMSE   float64              `json:"backtest_rmse"`
	AvailableAlgos []SolarAlgoInfo      `json:"available_algos,omitempty"`
	History        []SpaceWeather       `json:"history"`
	Forecast       []SolarForecastPoint `json:"forecast"`
}

// EstimateSFIFromSSN is the inverse of EstimateSSNFromSFI (SFI = 60 + SSN / 1.1).
func EstimateSFIFromSSN(ssn float64) float64 {
	if ssn < 0 {
		ssn = 0
	}
	sfi := sfiQuietSunBaseline + ssn/sfiToSSNSlope
	if sfi < minSFIValue {
		sfi = minSFIValue
	}
	return math.Round(sfi*roundOneDecimal) / roundOneDecimal
}

// ParseSpaceWeatherCSV parses historical solar/geomagnetic CSV records for on-prem import.
// Expected columns (case-insensitive header): date (or observed_at), sfi, ssn, k_index, a_index.
func ParseSpaceWeatherCSV(r io.Reader, sourceID string) ([]SpaceWeather, error) {
	if strings.TrimSpace(sourceID) == "" {
		sourceID = "csv-import"
	}
	cr := csv.NewReader(r)
	cr.TrimLeadingSpace = true
	cr.FieldsPerRecord = -1

	header, err := cr.Read()
	if err != nil {
		return nil, fmt.Errorf("read csv header: %w", err)
	}
	colIdx := mapCSVColumns(header)
	dateIdx, hasDate := colIdx["date"]
	if !hasDate {
		return nil, errors.New("csv header must include 'date' or 'observed_at' column")
	}

	var out []SpaceWeather
	for {
		rec, rerr := cr.Read()
		if errors.Is(rerr, io.EOF) {
			break
		}
		if rerr != nil {
			return nil, fmt.Errorf("read csv row: %w", rerr)
		}
		if dateIdx >= len(rec) || strings.TrimSpace(rec[dateIdx]) == "" {
			continue
		}
		ts, perr := parseSolarDate(rec[dateIdx])
		if perr != nil {
			continue
		}

		sfi := parseOptionalFloat(rec, colIdx, "sfi")
		ssn := parseOptionalFloat(rec, colIdx, "ssn")
		kp := parseOptionalFloat(rec, colIdx, "k_index")
		ap := parseOptionalFloat(rec, colIdx, "a_index")

		if sfi <= 0 && ssn <= 0 {
			continue
		}
		if ssn <= 0 {
			ssn = math.Round(EstimateSSNFromSFI(sfi)*roundOneDecimal) / roundOneDecimal
		}
		if sfi <= 0 {
			sfi = EstimateSFIFromSSN(ssn)
		}
		if ap <= 0 && kp > 0 {
			ap = EstimateAIndexFromKp(kp)
		}

		out = append(out, SpaceWeather{
			SourceID:   sourceID,
			SFI:        sfi,
			SSN:        ssn,
			KIndex:     kp,
			AIndex:     ap,
			StormAlert: ClassifyGeomagneticStorm(kp),
			ObservedAt: ts,
			TTLSec:     DefaultSpaceWeatherTTLSec,
			Stale:      false,
		})
	}

	sort.Slice(out, func(i, j int) bool { return out[i].ObservedAt.Before(out[j].ObservedAt) })
	return out, nil
}

// ForecastSolarSeries predicts future daily SSN and SFI values from historical observations
// using Holt's damped linear trend plus a 27.2753-day Bartels solar rotation harmonic.
func ForecastSolarSeries(history []SpaceWeather, horizonDays int) SolarSeriesResult {
	if horizonDays <= 0 {
		horizonDays = defaultForecastHorizon
	}
	if horizonDays > maxForecastHorizon {
		horizonDays = maxForecastHorizon
	}

	sorted := make([]SpaceWeather, len(history))
	copy(sorted, history)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].ObservedAt.Before(sorted[j].ObservedAt) })

	if len(sorted) == 0 {
		now := time.Now().UTC().Truncate(hoursPerDayDuration)
		baseline := DefaultSpaceWeather(now)
		fc := make([]SolarForecastPoint, horizonDays)
		for d := 1; d <= horizonDays; d++ {
			fc[d-1] = SolarForecastPoint{
				Date:       now.Add(time.Duration(d) * hoursPerDayDuration),
				SSN:        baseline.SSN,
				SFI:        baseline.SFI,
				SSNLower:   math.Max(0, baseline.SSN-minForecastConfidenceSD*confidenceIntervalZ),
				SSNUpper:   baseline.SSN + minForecastConfidenceSD*confidenceIntervalZ,
				SourceType: SourceTypeModel,
			}
		}
		return SolarSeriesResult{
			ModelVersion: solarForecastModelVersion,
			History:      []SpaceWeather{},
			Forecast:     fc,
		}
	}

	// Holt's double exponential smoothing for level & trend.
	level := sorted[0].SSN
	trend := 0.0
	if len(sorted) > 1 {
		trend = sorted[1].SSN - sorted[0].SSN
	}
	residuals := make([]float64, 0, len(sorted))
	for i := 1; i < len(sorted); i++ {
		val := sorted[i].SSN
		pred := level + trend
		residuals = append(residuals, val-pred)
		nextLevel := holtAlpha*val + (1.0-holtAlpha)*(level+trend)
		trend = holtBeta*(nextLevel-level) + (1.0-holtBeta)*trend
		level = nextLevel
	}

	// Fit 27-day Bartels solar rotation harmonic (cos/sin) to residuals when enough points exist.
	var aCos, bSin float64
	if len(residuals) >= 14 {
		var sumC, sumS float64
		n := float64(len(residuals))
		for i, r := range residuals {
			ang := 2.0 * math.Pi * float64(i) / bartelsRotationDays
			sumC += r * math.Cos(ang)
			sumS += r * math.Sin(ang)
		}
		aCos = (2.0 / n) * sumC
		bSin = (2.0 / n) * sumS
	}

	sigma := residualStdDev(residuals)
	if sigma < minForecastConfidenceSD {
		sigma = minForecastConfidenceSD
	}

	lastDate := sorted[len(sorted)-1].ObservedAt.UTC().Truncate(hoursPerDayDuration)
	baseIdx := len(residuals)
	fc := make([]SolarForecastPoint, horizonDays)
	dampedSum := 0.0
	dampPow := holtTrendDamping

	for d := 1; d <= horizonDays; d++ {
		dampedSum += dampPow
		dampPow *= holtTrendDamping

		ang := 2.0 * math.Pi * float64(baseIdx+d) / bartelsRotationDays
		rotComp := aCos*math.Cos(ang) + bSin*math.Sin(ang)
		ssn := math.Max(0, level+dampedSum*trend+rotComp)
		ssn = math.Round(ssn*roundOneDecimal) / roundOneDecimal
		sfi := EstimateSFIFromSSN(ssn)

		band := confidenceIntervalZ * sigma * math.Sqrt(1.0+float64(d)/bartelsRotationDays)
		fc[d-1] = SolarForecastPoint{
			Date:       lastDate.Add(time.Duration(d) * hoursPerDayDuration),
			SSN:        ssn,
			SFI:        sfi,
			SSNLower:   math.Round(math.Max(0, ssn-band)*roundOneDecimal) / roundOneDecimal,
			SSNUpper:   math.Round((ssn+band)*roundOneDecimal) / roundOneDecimal,
			SourceType: SourceTypeModel,
		}
	}

	return SolarSeriesResult{
		ModelVersion: solarForecastModelVersion,
		History:      sorted,
		Forecast:     fc,
	}
}

func mapCSVColumns(header []string) map[string]int {
	idx := make(map[string]int, len(header))
	for i, raw := range header {
		h := strings.ToLower(strings.TrimSpace(raw))
		switch h {
		case "date", "observed_at", "timestamp", "time":
			idx["date"] = i
		case "sfi", "flux", "f107", "f10.7":
			idx["sfi"] = i
		case "ssn", "sunspot", "sunspots", "r":
			idx["ssn"] = i
		case "k_index", "kp", "k":
			idx["k_index"] = i
		case "a_index", "ap", "a":
			idx["a_index"] = i
		}
	}
	return idx
}

func parseOptionalFloat(rec []string, colIdx map[string]int, key string) float64 {
	i, ok := colIdx[key]
	if !ok || i >= len(rec) {
		return 0
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(rec[i]), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

func parseSolarDate(raw string) (time.Time, error) {
	s := strings.TrimSpace(raw)
	for _, layout := range []string{time.RFC3339, "2006-01-02", "2006/01/02", "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("unsupported date %q", raw)
}

func residualStdDev(vals []float64) float64 {
	if len(vals) < 2 {
		return minForecastConfidenceSD
	}
	var sum float64
	for _, v := range vals {
		sum += v * v
	}
	return math.Sqrt(sum / float64(len(vals)))
}
