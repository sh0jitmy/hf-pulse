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
	"fmt"
	"math"
	"time"
)

const (
	asymmetricSNRThresholdDB = 8.0
	usableLinkMinRelPct      = 40
)

// DirectionalLinkSummary holds one-way link evaluation between two stations.
type DirectionalLinkSummary struct {
	FromCallsign      string  `json:"from_callsign"`
	ToCallsign        string  `json:"to_callsign"`
	FromGrid          string  `json:"from_grid"`
	ToGrid            string  `json:"to_grid"`
	PowerW            float64 `json:"power_w"`
	Antenna           string  `json:"antenna"`
	AntennaHeightM    float64 `json:"antenna_height_m"`
	AttenuationDB     float64 `json:"attenuation_db"`
	OptimalBand       string  `json:"optimal_band"`
	OptimalFreqMHz    float64 `json:"optimal_freq_mhz"`
	ReliabilityPct    int     `json:"reliability_pct"`
	SNR               float64 `json:"snr"`
	CNdB              float64 `json:"cn_db"`
	FieldStrengthDBuV float64 `json:"field_strength_dbuvm"`
	SMeter            string  `json:"s_meter"`
	EstThroughputKbps float64 `json:"est_throughput_kbps,omitempty"`
	Open              bool    `json:"open"`
	TargetZone        string  `json:"target_zone"` // ground, skip, 1hop, 2hop, out
}

// EquipmentOptionEval represents a What-If evaluation for a candidate power level or antenna type.
type EquipmentOptionEval struct {
	Label             string  `json:"label"`
	Value             string  `json:"value"`
	OptimalBand       string  `json:"optimal_band"`
	ReliabilityPct    int     `json:"reliability_pct"`
	SNR               float64 `json:"snr"`
	SMeter            string  `json:"s_meter"`
	EstThroughputKbps float64 `json:"est_throughput_kbps,omitempty"`
	Usable            bool    `json:"usable"`
	Recommended       bool    `json:"recommended"`
}

// StationPairAdvisorResult provides bidirectional link quality (From->To and To->From)
// plus power and antenna What-If comparisons to help pick optimal HF/HF-IP equipment.
type StationPairAdvisorResult struct {
	DistanceKM          float64                `json:"distance_km"`
	BearingDeg          float64                `json:"bearing_deg"`
	BandwidthHz         float64                `json:"bandwidth_hz"`
	Forward             DirectionalLinkSummary `json:"forward"`
	Reverse             DirectionalLinkSummary `json:"reverse"`
	AsymmetricLink      bool                   `json:"asymmetric_link"`
	BottleneckDirection string                 `json:"bottleneck_direction"` // forward, reverse, balanced
	MinRecommendedPower float64                `json:"min_recommended_power_w"`
	PowerOptions        []EquipmentOptionEval  `json:"power_options"`
	AntennaOptions      []EquipmentOptionEval  `json:"antenna_options"`
}

// EvaluateStationPairAdvisor evaluates bidirectional propagation between two stations
// (From -> To and To -> From) and computes Power & Antenna What-If comparison tables.
func EvaluateStationPairAdvisor(from, to MobileStation, sw SpaceWeather, modelVersion string, now time.Time) (StationPairAdvisorResult, error) {
	bwHz := from.BandwidthHz
	if bwHz <= 0 {
		bwHz = BandwidthForMode(from.Mode)
	}

	evalDir := func(tx, rx MobileStation) (DirectionalLinkSummary, PredictionResult, error) {
		pW := tx.PowerW
		if pW <= 0 {
			pW = 50
		}
		hM := tx.AntennaHeightM
		if hM <= 0 {
			hM = defaultAntennaHeightM
		}
		ant := tx.Antenna
		if ant == "" {
			ant = "dipole"
		}
		txBW := tx.BandwidthHz
		if txBW <= 0 {
			txBW = bwHz
		}

		res, err := EvaluatePropagation(PredictionRequest{
			TXGrid:         tx.Grid,
			TXLat:          tx.Lat,
			TXLon:          tx.Lon,
			RXGrid:         rx.Grid,
			RXLat:          rx.Lat,
			RXLon:          rx.Lon,
			PowerW:         pW,
			Antenna:        ant,
			AntennaHeightM: hM,
			AttenuationDB:  tx.AttenuationDB,
			BandwidthHz:    txBW,
			Time:           now,
		}, sw, modelVersion, now)
		if err != nil {
			return DirectionalLinkSummary{}, PredictionResult{}, err
		}

		// Determine which coverage zone RX falls into for TX's selected frequency.
		cov, _ := EvaluateMobileCoverage(MobileCoverageRequest{
			Grid:           tx.Grid,
			Lat:            tx.Lat,
			Lon:            tx.Lon,
			FreqKHz:        tx.FreqKHz,
			PowerW:         pW,
			Antenna:        ant,
			AntennaHeightM: hM,
			AttenuationDB:  tx.AttenuationDB,
			BandwidthHz:    txBW,
			Time:           now,
		}, sw, modelVersion, now)

		targetZone := classifyTargetZone(res.DistanceKM, cov.Zones)
		var best BandPrediction
		if res.OptimalBand != nil {
			for _, b := range res.Bands {
				if b.Band == res.OptimalBand.Band {
					best = b
					break
				}
			}
		} else if len(res.Bands) > 0 {
			best = res.Bands[0]
		}

		return DirectionalLinkSummary{
			FromCallsign:      tx.Callsign,
			ToCallsign:        rx.Callsign,
			FromGrid:          res.TXGrid,
			ToGrid:            res.RXGrid,
			PowerW:            pW,
			Antenna:           ant,
			AntennaHeightM:    hM,
			AttenuationDB:     tx.AttenuationDB,
			OptimalBand:       best.Band,
			OptimalFreqMHz:    best.FreqMHz,
			ReliabilityPct:    best.ReliabilityPct,
			SNR:               best.SNR,
			CNdB:              best.CNdB,
			FieldStrengthDBuV: best.FieldStrengthDBuVm,
			SMeter:            best.SMeter,
			EstThroughputKbps: best.EstThroughputKbps,
			Open:              best.Open,
			TargetZone:        targetZone,
		}, res, nil
	}

	fwd, fwdRes, err := evalDir(from, to)
	if err != nil {
		return StationPairAdvisorResult{}, fmt.Errorf("evaluate forward link: %w", err)
	}
	rev, _, err := evalDir(to, from)
	if err != nil {
		return StationPairAdvisorResult{}, fmt.Errorf("evaluate reverse link: %w", err)
	}

	asym := (fwd.Open != rev.Open) || math.Abs(fwd.SNR-rev.SNR) >= asymmetricSNRThresholdDB
	bottleneck := "balanced"
	if fwd.SNR+2.0 < rev.SNR {
		bottleneck = "forward"
	} else if rev.SNR+2.0 < fwd.SNR {
		bottleneck = "reverse"
	}

	// Power What-If sweep for the Forward (From -> To) transmitter.
	powerLevels := []float64{10, 25, 50, 100, 250, 500}
	powerOpts := make([]EquipmentOptionEval, 0, len(powerLevels))
	minRecPower := 0.0
	for _, pW := range powerLevels {
		cand := from
		cand.PowerW = pW
		s, _, perr := evalDir(cand, to)
		if perr != nil {
			continue
		}
		usable := s.Open && s.ReliabilityPct >= usableLinkMinRelPct
		rec := false
		if usable && minRecPower == 0 {
			minRecPower = pW
			rec = true
		}
		powerOpts = append(powerOpts, EquipmentOptionEval{
			Label:             fmt.Sprintf("%.0f W", pW),
			Value:             fmt.Sprintf("%.0f", pW),
			OptimalBand:       s.OptimalBand,
			ReliabilityPct:    s.ReliabilityPct,
			SNR:               s.SNR,
			SMeter:            s.SMeter,
			EstThroughputKbps: s.EstThroughputKbps,
			Usable:            usable,
			Recommended:       rec,
		})
	}

	// Antenna What-If sweep for the Forward (From -> To) transmitter.
	antSpecs := []struct {
		id    string
		label string
	}{
		{"whip", "Whip (Mobile)"},
		{"loop", "Mag Loop"},
		{"vertical", "Vertical"},
		{"efhw", "EFHW"},
		{"inverted_v", "Inverted-V"},
		{"dipole", "Dipole"},
		{"yagi", "Yagi"},
	}
	antOpts := make([]EquipmentOptionEval, 0, len(antSpecs))
	bestAntIdx := -1
	bestAntScore := -1e9
	for i, a := range antSpecs {
		cand := from
		cand.Antenna = a.id
		s, _, aerr := evalDir(cand, to)
		if aerr != nil {
			continue
		}
		usable := s.Open && s.ReliabilityPct >= usableLinkMinRelPct
		score := float64(s.ReliabilityPct)*2.0 + s.SNR
		if score > bestAntScore {
			bestAntScore = score
			bestAntIdx = i
		}
		antOpts = append(antOpts, EquipmentOptionEval{
			Label:             a.label,
			Value:             a.id,
			OptimalBand:       s.OptimalBand,
			ReliabilityPct:    s.ReliabilityPct,
			SNR:               s.SNR,
			SMeter:            s.SMeter,
			EstThroughputKbps: s.EstThroughputKbps,
			Usable:            usable,
		})
	}
	if bestAntIdx >= 0 && bestAntIdx < len(antOpts) {
		antOpts[bestAntIdx].Recommended = true
	}

	return StationPairAdvisorResult{
		DistanceKM:          fwdRes.DistanceKM,
		BearingDeg:          fwdRes.BearingDeg,
		BandwidthHz:         bwHz,
		Forward:             fwd,
		Reverse:             rev,
		AsymmetricLink:      asym,
		BottleneckDirection: bottleneck,
		MinRecommendedPower: minRecPower,
		PowerOptions:        powerOpts,
		AntennaOptions:      antOpts,
	}, nil
}

func classifyTargetZone(distKM float64, z ConcentricPropagationZones) string {
	switch {
	case distKM <= z.GroundWaveKM:
		return "ground"
	case !z.NVISActive && distKM <= z.SkipZoneOuterKM:
		return "skip"
	case z.OneHopOuterKM > 0 && distKM <= z.OneHopOuterKM:
		return "1hop"
	case z.TwoHopOuterKM > 0 && distKM <= z.TwoHopOuterKM:
		return "2hop"
	default:
		return "out"
	}
}
