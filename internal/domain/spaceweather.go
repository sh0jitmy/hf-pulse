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

import "time"

const (
	// Empirical linear approximation relating 10.7 cm solar radio flux (SFI, sfu) to
	// International Sunspot Number (SSN): quiet-sun baseline is ~60 sfu, with a slope
	// of ~1.1 sunspots per sfu above baseline (ITU-R P.371 simplified linear form).
	sfiQuietSunBaseline = 60.0
	sfiToSSNSlope       = 1.1

	// Simplified linear approximation from planetary Kp index to daily Ap index
	// when upstream feeds omit Ap (valid for quiet-to-unsettled Kp <= 4).
	kpToAIndexApproxFactor = 4.0

	// NOAA Space Weather Scale for Geomagnetic Storms (G1-G5) mapped from Kp index:
	// https://www.swpc.noaa.gov/noaa-scales-explanation
	//   G5 (Extreme):  Kp >= 9
	//   G4 (Severe):   Kp >= 8
	//   G3 (Strong):   Kp >= 7
	//   G2 (Moderate): Kp >= 6
	//   G1 (Minor):    Kp >= 5
	kpThresholdG5 = 9.0
	kpThresholdG4 = 8.0
	kpThresholdG3 = 7.0
	kpThresholdG2 = 6.0
	kpThresholdG1 = 5.0

	stormAlertNone = "none"
)

// kpStormLevel binds a minimum planetary Kp index to its NOAA G-scale storm alert label.
type kpStormLevel struct {
	minKp float64
	alert string
}

// noaaGeomagneticStormScale is ordered from highest severity (G5) to lowest (G1)
// following the official NOAA SWPC Geomagnetic Storm Scale.
var noaaGeomagneticStormScale = []kpStormLevel{
	{minKp: kpThresholdG5, alert: "G5"},
	{minKp: kpThresholdG4, alert: "G4"},
	{minKp: kpThresholdG3, alert: "G3"},
	{minKp: kpThresholdG2, alert: "G2"},
	{minKp: kpThresholdG1, alert: "G1"},
}

// SpaceWeather holds solar and geomagnetic indices used by propagation models (FR-PRED-02).
type SpaceWeather struct {
	SourceID   string    `json:"source_id"`
	SFI        float64   `json:"sfi"`
	SSN        float64   `json:"ssn"`
	KIndex     float64   `json:"k_index"`
	AIndex     float64   `json:"a_index"`
	StormAlert string    `json:"storm_alert"`
	ObservedAt time.Time `json:"observed_at"`
	TTLSec     int       `json:"ttl_sec"`
	Stale      bool      `json:"stale"`
}

// DefaultSpaceWeather returns a conservative fallback snapshot marked stale.
func DefaultSpaceWeather(now time.Time) SpaceWeather {
	return SpaceWeather{
		SourceID:   "fallback",
		SFI:        DefaultFallbackSFI,
		SSN:        DefaultFallbackSSN,
		KIndex:     DefaultFallbackKIndex,
		AIndex:     DefaultFallbackAIndex,
		StormAlert: stormAlertNone,
		ObservedAt: now.UTC(),
		TTLSec:     DefaultSpaceWeatherTTLSec,
		Stale:      true,
	}
}

// IsExpired returns true when the space weather reading has exceeded its TTL.
func (sw SpaceWeather) IsExpired(now time.Time) bool {
	if sw.ObservedAt.IsZero() {
		return true
	}
	ttl := sw.TTLSec
	if ttl <= 0 {
		ttl = DefaultSpaceWeatherTTLSec
	}
	return now.UTC().Sub(sw.ObservedAt.UTC()) > time.Duration(ttl)*time.Second
}

// EstimateSSNFromSFI estimates Sunspot Number from 10.7 cm Solar Flux Index using the
// simplified ITU-R linear approximation (SSN = max(0, (SFI - 60) * 1.1)).
func EstimateSSNFromSFI(sfi float64) float64 {
	ssn := (sfi - sfiQuietSunBaseline) * sfiToSSNSlope
	if ssn < 0 {
		return 0
	}
	return ssn
}

// EstimateAIndexFromKp provides a fallback linear A-index estimate when Ap is absent.
func EstimateAIndexFromKp(kp float64) float64 {
	if kp <= 0 {
		return 0
	}
	return kp * kpToAIndexApproxFactor
}

// ClassifyGeomagneticStorm maps a planetary Kp index to its NOAA G-scale alert string.
func ClassifyGeomagneticStorm(kp float64) string {
	for _, lvl := range noaaGeomagneticStormScale {
		if kp >= lvl.minKp {
			return lvl.alert
		}
	}
	return stormAlertNone
}
