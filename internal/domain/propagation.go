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
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

const (
	// Default transmit power (reference 100 W = 0 dB relative power gain).
	defaultReferencePowerW = 100.0
	powerLogFactorDB       = 10.0

	// Antenna gain estimates (dBi relative to reference dipole baseline).
	antennaGainYagiDB      = 6.0
	antennaGainDipoleDB    = 2.0
	antennaGainInvertedVDB = 1.5
	antennaGainEFHWDB      = 0.5
	antennaGainVerticalDB  = -1.0
	antennaGainLoopDB      = -1.5
	antennaGainWhipDB      = -3.5

	// Antenna height & attenuation physical modeling constants.
	defaultAntennaHeightM = 10.0
	speedOfLightMPerMHz   = 300.0
	nvisDistanceMaxKM     = 500.0
	maxHeightGainBonusDB  = 3.5
	minHeightGainPenalty  = -6.0
	maxAttenuationDB      = 40.0
	hfipModemEfficiency   = 0.45
	khzPerMHz             = 1000.0
	bpsPerKbps            = 1000.0

	// Solar zenith and seasonal declination constants.
	earthAxialTiltDeg   = 23.44
	vernalEquinoxDay    = 81.0
	daysPerYear         = 365.0
	degreesPerHour      = 15.0
	solarNoonHour       = 12.0
	minutesPerHour      = 60.0
	dayFactorMin        = 0.25
	dayFactorMax        = 1.0
	dayFactorElevOffset = 15.0
	dayFactorElevSpan   = 75.0
	minKpIndex          = 0.0
	maxKpIndex          = 9.0

	// Ionospheric F2 MUF / D-layer LUF heuristic model parameters.
	maxSecantBonus       = 2.2
	secantDistanceScale  = 2200.0
	foF2BaseMHz          = 3.2
	foF2SFICoeff         = 0.032
	foF2NightFloor       = 0.55
	foF2DayWeight        = 0.45
	mufKpPenaltyPerUnit  = 0.06
	mufMinKpFactor       = 0.45
	minMUFMHz            = 4.0
	maxMUFMHz            = 38.0
	lufBaseMHz           = 2.2
	lufDayCoeff          = 3.2
	lufDistCoeff         = 0.00045
	lufKpCoeff           = 0.45
	minLUFMHz            = 2.5
	minMUFToLUFMarginMHz = 1.5
	fotMUFRatio          = 0.85

	// Multi-hop and SNR/confidence/multipath estimation constants.
	singleHopMaxKM           = 3200.0
	aboveMUFBaseSNR          = -22.0
	aboveMUFSlopePerMHz      = 3.2
	aboveMUFKpPenalty        = 1.5
	aboveMUFBaseConf         = 0.35
	aboveMUFConfSlope        = 0.05
	aboveMUFMinConf          = 0.05
	belowLUFBaseSNR          = -18.0
	belowLUFSlopePerMHz      = 2.8
	belowLUFKpPenalty        = 1.8
	belowLUFBaseConf         = 0.45
	belowLUFConfSlope        = 0.06
	belowLUFMinConf          = 0.10
	inWindowBaseSNR          = 6.0
	inWindowDistPenaltyPerKM = 0.0011
	inWindowFOTDevSlope      = 0.75
	inWindowKpPenalty        = 1.6
	inWindowBaseConf         = 0.90
	inWindowKpConfPenalty    = 0.04
	inWindowFOTConfWeight    = 0.35
	inWindowFOTMinDenomMHz   = 10.0
	inWindowMinConf          = 0.35
	inWindowMaxConf          = 0.95
	staleWeatherConfFactor   = 0.85
	staleWeatherMinConf      = 0.10
	openPathMinSNRDB         = -20.0

	// Multipath delay spread constants (ms).
	multipathBaseMS     = 0.6
	multipathPerHopMS   = 0.45
	multipathDistCoeff  = 0.00012
	multipathRefFreqMHz = 14.0
	multipathMinFreqMHz = 3.5

	roundOneDecimal  = 10.0
	roundTwoDecimals = 100.0

	hoursPerDay          = 24
	relStrongThreshold   = 75
	relGoodThreshold     = 50
	relMarginalThreshold = 25
	relWeakThreshold     = 10
	relSNRFloorDB        = -26.0
	relSNRSpanDB         = 34.0

	// RF noise floor, receiver bandwidth, and field-strength conversion constants (ITU-R P.372 / 50 ohm).
	defaultBandwidthHz        = 2400.0 // Standard SSB/HF channel bandwidth
	cwBandwidthHz             = 500.0
	ft8BandwidthHz            = 2500.0
	amBandwidthHz             = 6000.0
	hfip6kBandwidthHz         = 6000.0
	hfip12kBandwidthHz        = 12000.0
	hfip24kBandwidthHz        = 24000.0
	hfip48kBandwidthHz        = 48000.0
	thermalNoiseDBmPerHz      = -174.0
	hfExternalNoiseRefFreqMHz = 10.0
	hfExternalNoiseAt10MHzDB  = 38.0 // Quiet residential external noise figure Fa at 10 MHz (dB above kTB)
	hfExternalNoiseFreqSlope  = 24.0 // Fa decreases with log10(f/10MHz) across HF
	cnToSNBandwidthRefHz      = 2400.0
	// E(dBuV/m) = Pr(dBm) + 77.2 + 20*log10(f_MHz) for isotropic antenna in 50-ohm system.
	fieldStrengthIsoConstDB = 77.2
	fieldStrengthFreqFactor = 20.0

	// IARU S-Meter scale constants (S9 = -73 dBm, 6 dB per S-unit).
	sMeterS9DBm      = -73.0
	sMeterDBPerUnit  = 6.0
	sMeterBaseUnit   = 9
	sMeterMinUnit    = 0
	sMeterOverStepDB = 10
	sMeterMaxOverDB  = 60

	// HF concentric propagation zone geometry constants (km).
	f2VirtualHeightKM      = 300.0
	groundWaveRefFreqMHz   = 3.5
	groundWaveBaseRadiusKM = 110.0
	groundWaveMinRadiusKM  = 35.0
	oneHopMaxRadiusKM      = 3400.0
	twoHopMaxRadiusKM      = 6800.0
	skipZoneMaxRadiusKM    = 2600.0
)

// BandwidthForMode returns the nominal receiver passband in Hz for an HF operating mode,
// including wideband HF-IP channels (6 kHz, 12 kHz, 24 kHz, 48 kHz).
func BandwidthForMode(mode string) float64 {
	switch strings.ToUpper(strings.TrimSpace(mode)) {
	case "CW":
		return cwBandwidthHz
	case "FT8", "DIGI", "WSPR":
		return ft8BandwidthHz
	case "AM":
		return amBandwidthHz
	case "HFIP6", "HFIP-6K", "HF-IP-6K", "6KHZ", "6K":
		return hfip6kBandwidthHz
	case "HFIP12", "HFIP-12K", "HF-IP-12K", "12KHZ", "12K":
		return hfip12kBandwidthHz
	case "HFIP24", "HFIP-24K", "HF-IP-24K", "24KHZ", "24K":
		return hfip24kBandwidthHz
	case "HFIP48", "HFIP-48K", "HF-IP-48K", "48KHZ", "48K":
		return hfip48kBandwidthHz
	default:
		return defaultBandwidthHz
	}
}

// FormatSMeter converts a 50-ohm receiver input power in dBm to standard IARU S-meter notation.
func FormatSMeter(rxPowerDBm float64) string {
	if rxPowerDBm >= sMeterS9DBm {
		over := int(math.Round((rxPowerDBm-sMeterS9DBm)/float64(sMeterOverStepDB))) * sMeterOverStepDB
		if over <= 0 {
			return "S9"
		}
		if over > sMeterMaxOverDB {
			over = sMeterMaxOverDB
		}
		return fmt.Sprintf("S9+%d", over)
	}
	diffUnits := int(math.Round((sMeterS9DBm - rxPowerDBm) / sMeterDBPerUnit))
	unit := sMeterBaseUnit - diffUnits
	if unit <= sMeterMinUnit {
		return "S0"
	}
	return fmt.Sprintf("S%d", unit)
}

// HFNoiseFloorDBm approximates the ITU-R P.372 external atmospheric/man-made HF noise floor
// at freqMHz within bandwidthHz (dBm).
func HFNoiseFloorDBm(freqMHz, bandwidthHz float64) float64 {
	if freqMHz <= 0 {
		freqMHz = defaultCenterMHz
	}
	if bandwidthHz <= 0 {
		bandwidthHz = defaultBandwidthHz
	}
	fa := hfExternalNoiseAt10MHzDB - hfExternalNoiseFreqSlope*math.Log10(freqMHz/hfExternalNoiseRefFreqMHz)
	if fa < 0 {
		fa = 0
	}
	return math.Round((thermalNoiseDBmPerHz+fa+powerLogFactorDB*math.Log10(bandwidthHz))*roundOneDecimal) / roundOneDecimal
}

// ConcentricPropagationZones describes HF omnidirectional coverage geometry centered at QTH:
// Ground wave circle -> Skip (dead) zone ring -> 1-hop Skywave ring -> 2-hop Skywave ring.
type ConcentricPropagationZones struct {
	TXGrid            string  `json:"tx_grid"`
	TXLat             float64 `json:"tx_lat"`
	TXLon             float64 `json:"tx_lon"`
	Band              string  `json:"band"`
	FreqMHz           float64 `json:"freq_mhz"`
	FoF2MHz           float64 `json:"fof2_mhz"`
	GroundWaveKM      float64 `json:"ground_wave_km"`
	SkipZoneOuterKM   float64 `json:"skip_zone_outer_km"`
	OneHopOuterKM     float64 `json:"one_hop_outer_km"`
	TwoHopOuterKM     float64 `json:"two_hop_outer_km"`
	NVISActive        bool    `json:"nvis_active"`
	EstOneHopFieldDBu float64 `json:"est_one_hop_field_dbuvm"`
	EstOneHopSMeter   string  `json:"est_one_hop_s_meter"`
	EstOneHopCNdB     float64 `json:"est_one_hop_cn_db"`
	EstOneHopSNR      float64 `json:"est_one_hop_snr_db,omitempty"`
	EstOneHopKbps     float64 `json:"est_one_hop_kbps,omitempty"`
	EffectiveReachKM  float64 `json:"effective_reach_km,omitempty"`
	CoverageTier      string  `json:"coverage_tier,omitempty"`
}

// MobileCoverageRequest specifies an arbitrary map point and mobile station RF equipment
// to evaluate its omnidirectional HF coverage footprint (ground wave, skip zone, 1-hop, 2-hop).
type MobileCoverageRequest struct {
	Grid           string    `json:"grid,omitempty"`
	Lat            float64   `json:"lat,omitempty"`
	Lon            float64   `json:"lon,omitempty"`
	FreqKHz        float64   `json:"freq_khz,omitempty"`
	PowerW         float64   `json:"power_w"`
	Antenna        string    `json:"antenna"`
	AntennaHeightM float64   `json:"antenna_height_m,omitempty"`
	AttenuationDB  float64   `json:"attenuation_db,omitempty"`
	BandwidthHz    float64   `json:"bandwidth_hz,omitempty"`
	Time           time.Time `json:"time,omitempty"`
}

// RangeBandRecommendation identifies the optimal HF band for a target coverage distance range.
type RangeBandRecommendation struct {
	RangeID           string  `json:"range_id"`    // near, regional, dx
	RangeLabel        string  `json:"range_label"` // e.g. "0–400 km (NVIS)"
	Band              string  `json:"band"`
	FreqMHz           float64 `json:"freq_mhz"`
	ReliabilityPct    int     `json:"reliability_pct"`
	SNR               float64 `json:"snr"`
	SMeter            string  `json:"s_meter"`
	EstThroughputKbps float64 `json:"est_throughput_kbps,omitempty"`
	NVISActive        bool    `json:"nvis_active"`
}

// BandCoverageSummary summarizes omnidirectional coverage radii and RF metrics for one HF band.
type BandCoverageSummary struct {
	Band               string  `json:"band"`
	FreqMHz            float64 `json:"freq_mhz"`
	GroundWaveKM       float64 `json:"ground_wave_km"`
	SkipZoneOuterKM    float64 `json:"skip_zone_outer_km"`
	OneHopOuterKM      float64 `json:"one_hop_outer_km"`
	TwoHopOuterKM      float64 `json:"two_hop_outer_km"`
	NVISActive         bool    `json:"nvis_active"`
	ReliabilityPct     int     `json:"reliability_pct"`
	SNR                float64 `json:"snr"`
	CNdB               float64 `json:"cn_db"`
	FieldStrengthDBuVm float64 `json:"field_strength_dbuvm"`
	SMeter             string  `json:"s_meter"`
	EstThroughputKbps  float64 `json:"est_throughput_kbps,omitempty"`
	Open               bool    `json:"open"`
}

// MobileCoverageResult contains the omnidirectional coverage footprint for the selected
// frequency/equipment plus distance-range optimal band recommendations and all-band summaries.
type MobileCoverageResult struct {
	SourceType           SourceType                 `json:"source_type"`
	ModelVersion         string                     `json:"model_version"`
	Lat                  float64                    `json:"lat"`
	Lon                  float64                    `json:"lon"`
	Grid                 string                     `json:"grid"`
	FreqKHz              float64                    `json:"freq_khz"`
	PowerW               float64                    `json:"power_w"`
	Antenna              string                     `json:"antenna"`
	AntennaHeightM       float64                    `json:"antenna_height_m"`
	AttenuationDB        float64                    `json:"attenuation_db"`
	BandwidthHz          float64                    `json:"bandwidth_hz"`
	SpaceWeather         SpaceWeather               `json:"space_weather"`
	Zones                ConcentricPropagationZones `json:"zones"`
	RangeRecommendations []RangeBandRecommendation  `json:"range_recommendations"`
	BandCoverages        []BandCoverageSummary      `json:"band_coverages"`
	GeneratedAt          time.Time                  `json:"generated_at"`
}

// EvaluateMobileCoverage computes the omnidirectional HF coverage footprint (ground wave,
// skip zone, 1-hop, 2-hop, effective reach) from any arbitrary lat/lon or grid point,
// taking into account frequency, power, antenna, antenna height, attenuation, and HF-IP bandwidth.
func EvaluateMobileCoverage(req MobileCoverageRequest, sw SpaceWeather, modelVersion string, now time.Time) (MobileCoverageResult, error) {
	lat, lon, normGrid, err := resolvePredictionPoint(req.Grid, req.Lat, req.Lon)
	if err != nil {
		return MobileCoverageResult{}, fmt.Errorf("invalid mobile location: %w", err)
	}
	ts := now.UTC()
	if !req.Time.IsZero() {
		ts = req.Time.UTC()
	}

	powerW := req.PowerW
	if powerW <= 0 {
		powerW = 50.0
	}
	heightM := req.AntennaHeightM
	if heightM <= 0 {
		heightM = defaultAntennaHeightM
	}
	attenDB := math.Max(0, math.Min(maxAttenuationDB, req.AttenuationDB))
	bwHz := req.BandwidthHz
	if bwHz <= 0 {
		bwHz = defaultBandwidthHz
	}
	freqKHz := req.FreqKHz
	if freqKHz < minHFFreqKHz || freqKHz > maxHFFreqKHz {
		freqKHz = 7074.0
	}
	freqMHz := freqKHz / khzPerMHz
	bandName := FreqToBand(freqKHz)
	if bandName == "other" {
		bandName = fmt.Sprintf("%.3fMHz", freqMHz)
	}

	sfi := sw.SFI
	if sfi <= 0 {
		sfi = DefaultFallbackSFI
	}
	kp := math.Max(minKpIndex, math.Min(maxKpIndex, sw.KIndex))
	dayFactor := solarDayFactor(lat, lon, ts)
	foF2 := (foF2BaseMHz + foF2SFICoeff*sfi) * (foF2NightFloor + foF2DayWeight*dayFactor) * math.Max(mufMinKpFactor, 1.0-mufKpPenaltyPerUnit*kp)
	foF2 = math.Round(foF2*roundOneDecimal) / roundOneDecimal

	powerGainDB := powerLogFactorDB * math.Log10(powerW/defaultReferencePowerW)
	antGainDB := antennaGainDB(req.Antenna)

	evalZonesFor := func(bName string, fMHz float64) (ConcentricPropagationZones, BandPrediction) {
		// Ground-wave radius scales with wavelength and link margin (power + antenna - attenuation).
		gwMarginFactor := math.Pow(10.0, (powerGainDB+antGainDB-attenDB)/40.0)
		groundKM := groundWaveBaseRadiusKM * math.Sqrt(groundWaveRefFreqMHz/math.Max(1.8, fMHz)) * math.Max(0.45, math.Min(1.8, gwMarginFactor))
		groundKM = math.Round(math.Max(20.0, math.Min(260.0, groundKM)))

		nvis := fMHz <= foF2
		skipOuterKM := 0.0
		if !nvis && foF2 > 0 {
			ratio := fMHz / foF2
			skipOuterKM = 2.0 * f2VirtualHeightKM * math.Sqrt(math.Max(0, ratio*ratio-1.0))
			skipOuterKM = math.Round(math.Min(skipZoneMaxRadiusKM, math.Max(groundKM, skipOuterKM)))
		}

		sampleDist := 900.0
		if !nvis {
			sampleDist = math.Max(900.0, (skipOuterKM+oneHopMaxRadiusKM)/2.0)
		}
		muf, luf := computeMUFAndLUF(sfi, kp, dayFactor, sampleDist)
		bp := evaluateBand(HFBandSpec{Name: bName, CenterMHz: fMHz}, muf, luf, sampleDist, 1.0, kp, powerGainDB, antGainDB, heightM, attenDB, bwHz, sw.Stale)

		// Scale effective 1-hop / 2-hop coverage radius by actual SNR margin so attenuation & wide HF-IP BW visibly shrink footprint.
		oneHopKM := 0.0
		twoHopKM := 0.0
		if bp.Open {
			reachScale := math.Max(0.35, math.Min(1.0, (bp.SNR-openPathMinSNRDB)/22.0))
			oneHopKM = math.Round(math.Max(skipOuterKM+150.0, oneHopMaxRadiusKM*reachScale))
			if bp.SNR >= -8.0 {
				twoHopKM = math.Round(math.Max(oneHopKM+400.0, twoHopMaxRadiusKM*reachScale))
			}
		}
		effReach := groundKM
		if oneHopKM > effReach {
			effReach = oneHopKM
		}

		z := ConcentricPropagationZones{
			TXGrid:            normGrid,
			TXLat:             lat,
			TXLon:             lon,
			Band:              bName,
			FreqMHz:           math.Round(fMHz*roundTwoDecimals) / roundTwoDecimals,
			FoF2MHz:           foF2,
			GroundWaveKM:      groundKM,
			SkipZoneOuterKM:   skipOuterKM,
			OneHopOuterKM:     oneHopKM,
			TwoHopOuterKM:     twoHopKM,
			NVISActive:        nvis,
			EstOneHopFieldDBu: bp.FieldStrengthDBuVm,
			EstOneHopSMeter:   bp.SMeter,
			EstOneHopCNdB:     bp.CNdB,
			EstOneHopSNR:      bp.SNR,
			EstOneHopKbps:     bp.EstThroughputKbps,
			EffectiveReachKM:  effReach,
			CoverageTier:      classifyReliabilityTier(bp.ReliabilityPct),
		}
		return z, bp
	}

	selectedZones, _ := evalZonesFor(bandName, freqMHz)

	allBands := AllHFBands()
	summaries := make([]BandCoverageSummary, 0, len(allBands))
	for _, b := range allBands {
		z, bp := evalZonesFor(b.Name, b.CenterMHz)
		summaries = append(summaries, BandCoverageSummary{
			Band:               b.Name,
			FreqMHz:            b.CenterMHz,
			GroundWaveKM:       z.GroundWaveKM,
			SkipZoneOuterKM:    z.SkipZoneOuterKM,
			OneHopOuterKM:      z.OneHopOuterKM,
			TwoHopOuterKM:      z.TwoHopOuterKM,
			NVISActive:         z.NVISActive,
			ReliabilityPct:     bp.ReliabilityPct,
			SNR:                bp.SNR,
			CNdB:               bp.CNdB,
			FieldStrengthDBuVm: bp.FieldStrengthDBuVm,
			SMeter:             bp.SMeter,
			EstThroughputKbps:  bp.EstThroughputKbps,
			Open:               bp.Open,
		})
	}

	// Distance-range optimal band recommendations (Near NVIS / Regional / DX).
	type rangeSpec struct {
		id     string
		label  string
		distKM float64
	}
	rangeSpecs := []rangeSpec{
		{id: "near", label: "0–400 km (NVIS)", distKM: 200.0},
		{id: "regional", label: "400–1,500 km (Regional)", distKM: 900.0},
		{id: "dx", label: "1,500–4,000 km (DX)", distKM: 2600.0},
	}
	recs := make([]RangeBandRecommendation, 0, len(rangeSpecs))
	for _, rs := range rangeSpecs {
		muf, luf := computeMUFAndLUF(sfi, kp, dayFactor, rs.distKM)
		hops := math.Max(1.0, math.Ceil(rs.distKM/singleHopMaxKM))
		candidates := make([]BandPrediction, 0, len(allBands))
		for _, b := range allBands {
			candidates = append(candidates, evaluateBand(b, muf, luf, rs.distKM, hops, kp, powerGainDB, antGainDB, heightM, attenDB, bwHz, sw.Stale))
		}
		opt := selectOptimalBand(candidates, muf, luf)
		if opt != nil {
			recs = append(recs, RangeBandRecommendation{
				RangeID:           rs.id,
				RangeLabel:        rs.label,
				Band:              opt.Band,
				FreqMHz:           opt.FreqMHz,
				ReliabilityPct:    opt.ReliabilityPct,
				SNR:               opt.SNR,
				SMeter:            opt.SMeter,
				EstThroughputKbps: opt.EstThroughputKbps,
				NVISActive:        opt.FreqMHz <= foF2,
			})
		}
	}

	return MobileCoverageResult{
		SourceType:           SourceTypeModel,
		ModelVersion:         modelVersion,
		Lat:                  math.Round(lat*10000.0) / 10000.0,
		Lon:                  math.Round(lon*10000.0) / 10000.0,
		Grid:                 normGrid,
		FreqKHz:              freqKHz,
		PowerW:               powerW,
		Antenna:              req.Antenna,
		AntennaHeightM:       heightM,
		AttenuationDB:        attenDB,
		BandwidthHz:          bwHz,
		SpaceWeather:         sw,
		Zones:                selectedZones,
		RangeRecommendations: recs,
		BandCoverages:        summaries,
		GeneratedAt:          now.UTC(),
	}, nil
}

// EvaluateConcentricZones computes omnidirectional HF ground-wave, skip-zone, and
// 1-hop/2-hop skywave radii around txGrid for a given band and space weather state.
func EvaluateConcentricZones(txGrid, band string, powerW float64, sw SpaceWeather, now time.Time) (ConcentricPropagationZones, error) {
	lat, lon, norm, err := resolvePredictionPoint(txGrid, 0, 0)
	if err != nil {
		return ConcentricPropagationZones{}, fmt.Errorf("invalid tx_grid: %w", err)
	}
	freqMHz := BandCenterMHz(band)
	sfi := sw.SFI
	if sfi <= 0 {
		sfi = DefaultFallbackSFI
	}
	kp := math.Max(minKpIndex, math.Min(maxKpIndex, sw.KIndex))
	dayFactor := solarDayFactor(lat, lon, now.UTC())

	foF2 := (foF2BaseMHz + foF2SFICoeff*sfi) * (foF2NightFloor + foF2DayWeight*dayFactor) * math.Max(mufMinKpFactor, 1.0-mufKpPenaltyPerUnit*kp)
	foF2 = math.Round(foF2*roundOneDecimal) / roundOneDecimal

	groundKM := math.Max(groundWaveMinRadiusKM, groundWaveBaseRadiusKM*math.Sqrt(groundWaveRefFreqMHz/math.Max(1.8, freqMHz)))
	groundKM = math.Round(groundKM)

	nvis := freqMHz <= foF2
	skipOuterKM := 0.0
	if !nvis && foF2 > 0 {
		ratio := freqMHz / foF2
		skipOuterKM = 2.0 * f2VirtualHeightKM * math.Sqrt(math.Max(0, ratio*ratio-1.0))
		skipOuterKM = math.Round(math.Min(skipZoneMaxRadiusKM, math.Max(groundKM, skipOuterKM)))
	}

	// Estimate representative 1-hop RF metrics at midpoint of the 1-hop ring.
	sampleDist := (skipOuterKM + oneHopMaxRadiusKM) / 2.0
	if powerW <= 0 {
		powerW = defaultReferencePowerW
	}
	powerGainDB := powerLogFactorDB * math.Log10(powerW/defaultReferencePowerW)
	muf, luf := computeMUFAndLUF(sfi, kp, dayFactor, sampleDist)
	bp := evaluateBand(HFBandSpec{Name: band, CenterMHz: freqMHz}, muf, luf, sampleDist, 1.0, kp, powerGainDB, antennaGainDipoleDB, defaultAntennaHeightM, 0, defaultBandwidthHz, sw.Stale)

	return ConcentricPropagationZones{
		TXGrid:            norm,
		TXLat:             lat,
		TXLon:             lon,
		Band:              band,
		FreqMHz:           freqMHz,
		FoF2MHz:           foF2,
		GroundWaveKM:      groundKM,
		SkipZoneOuterKM:   skipOuterKM,
		OneHopOuterKM:     oneHopMaxRadiusKM,
		TwoHopOuterKM:     twoHopMaxRadiusKM,
		NVISActive:        nvis,
		EstOneHopFieldDBu: bp.FieldStrengthDBuVm,
		EstOneHopSMeter:   bp.SMeter,
		EstOneHopCNdB:     bp.CNdB,
	}, nil
}

// HourlyCell holds reliability (%) and RF signal metrics for a single UTC hour on one HF band.
type HourlyCell struct {
	HourUTC            int     `json:"hour_utc"`
	ReliabilityPct     int     `json:"reliability_pct"`
	SNR                float64 `json:"snr"`
	CNdB               float64 `json:"cn_db"`
	FieldStrengthDBuVm float64 `json:"field_strength_dbuvm"`
	RxPowerDBm         float64 `json:"rx_power_dbm"`
	SMeter             string  `json:"s_meter"`
	Open               bool    `json:"open"`
	Tier               string  `json:"tier"` // strong, good, marginal, weak, closed
}

// BandHourlyRow represents one HF band across all 24 UTC hours (VOACAP-style matrix row).
type BandHourlyRow struct {
	Band    string       `json:"band"`
	FreqMHz float64      `json:"freq_mhz"`
	Cells   []HourlyCell `json:"cells"`
}

// PropagationMatrix24h is a VOACAP-style 24-hour × HF-band propagation chart.
type PropagationMatrix24h struct {
	SourceType   SourceType          `json:"source_type"`
	ModelVersion string              `json:"model_version"`
	TXGrid       string              `json:"tx_grid"`
	RXGrid       string              `json:"rx_grid"`
	DistanceKM   float64             `json:"distance_km"`
	BearingDeg   float64             `json:"bearing_deg"`
	BandwidthHz  float64             `json:"bandwidth_hz"`
	CurrentHour  int                 `json:"current_hour_utc"`
	OptimalNow   *BandRecommendation `json:"optimal_now,omitempty"`
	BestBand24h  string              `json:"best_band_24h,omitempty"`
	BestHour24h  int                 `json:"best_hour_24h"`
	BestRel24h   int                 `json:"best_rel_24h"`
	SpaceWeather SpaceWeather        `json:"space_weather"`
	Rows         []BandHourlyRow     `json:"rows"`
}

// Evaluate24hMatrix computes a VOACAP-style 24-hour × HF-band propagation reliability matrix
// ordered from highest frequency (10m) down to lowest (80m).
func Evaluate24hMatrix(req PredictionRequest, sw SpaceWeather, modelVersion string, now time.Time) (PropagationMatrix24h, error) {
	baseDate := now.UTC()
	if !req.Time.IsZero() {
		baseDate = req.Time.UTC()
	}
	dayStart := time.Date(baseDate.Year(), baseDate.Month(), baseDate.Day(), 0, 0, 0, 0, time.UTC)

	allBands := AllHFBands()
	// VOACAP displays highest frequency (10m) at the top down to lowest (80m) at the bottom.
	rows := make([]BandHourlyRow, len(allBands))
	for i := range allBands {
		b := allBands[len(allBands)-1-i]
		rows[i] = BandHourlyRow{
			Band:    b.Name,
			FreqMHz: b.CenterMHz,
			Cells:   make([]HourlyCell, hoursPerDay),
		}
	}

	var firstRes PredictionResult
	var curHourOpt *BandRecommendation
	bestBand24h := ""
	bestHour24h := 0
	bestRel24h := -1

	for h := 0; h < hoursPerDay; h++ {
		hReq := req
		hReq.Time = dayStart.Add(time.Duration(h) * time.Hour)
		res, err := EvaluatePropagation(hReq, sw, modelVersion, now)
		if err != nil {
			return PropagationMatrix24h{}, err
		}
		if h == 0 {
			firstRes = res
		}
		if h == baseDate.Hour() {
			curHourOpt = res.OptimalBand
		}
		for i := range res.Bands {
			bp := res.Bands[len(res.Bands)-1-i]
			rel := bp.ReliabilityPct
			if rel > bestRel24h {
				bestRel24h = rel
				bestBand24h = bp.Band
				bestHour24h = h
			}
			rows[i].Cells[h] = HourlyCell{
				HourUTC:            h,
				ReliabilityPct:     rel,
				SNR:                bp.SNR,
				CNdB:               bp.CNdB,
				FieldStrengthDBuVm: bp.FieldStrengthDBuVm,
				RxPowerDBm:         bp.RxPowerDBm,
				SMeter:             bp.SMeter,
				Open:               bp.Open,
				Tier:               classifyReliabilityTier(rel),
			}
		}
	}

	return PropagationMatrix24h{
		SourceType:   SourceTypeModel,
		ModelVersion: modelVersion,
		TXGrid:       firstRes.TXGrid,
		RXGrid:       firstRes.RXGrid,
		DistanceKM:   firstRes.DistanceKM,
		BearingDeg:   firstRes.BearingDeg,
		BandwidthHz:  firstRes.BandwidthHz,
		CurrentHour:  baseDate.Hour(),
		OptimalNow:   curHourOpt,
		BestBand24h:  bestBand24h,
		BestHour24h:  bestHour24h,
		BestRel24h:   max(0, bestRel24h),
		SpaceWeather: sw,
		Rows:         rows,
	}, nil
}

func estimateReliabilityPct(bp BandPrediction) int {
	snrNorm := math.Max(0, math.Min(1, (bp.SNR-relSNRFloorDB)/relSNRSpanDB))
	rel := int(math.Round(snrNorm * bp.Confidence * roundTwoDecimals))
	if !bp.Open && rel > relWeakThreshold {
		rel = relWeakThreshold
	}
	return max(0, min(int(roundTwoDecimals), rel))
}

func classifyReliabilityTier(rel int) string {
	switch {
	case rel >= relStrongThreshold:
		return "strong"
	case rel >= relGoodThreshold:
		return "good"
	case rel >= relMarginalThreshold:
		return "marginal"
	case rel >= relWeakThreshold:
		return "weak"
	default:
		return "closed"
	}
}

// EvaluatePropagation computes band-by-band HF propagation estimates (SNR, confidence,
// MUF/LUF, and multipath delay) using solar zenith, SFI, Kp, distance, power, and antenna gain.
func EvaluatePropagation(req PredictionRequest, sw SpaceWeather, modelVersion string, now time.Time) (PredictionResult, error) {
	txLat, txLon, txGrid, err := resolvePredictionPoint(req.TXGrid, req.TXLat, req.TXLon)
	if err != nil {
		return PredictionResult{}, fmt.Errorf("invalid tx location: %w", err)
	}
	rxLat, rxLon, rxGrid, err := resolvePredictionPoint(req.RXGrid, req.RXLat, req.RXLon)
	if err != nil {
		return PredictionResult{}, fmt.Errorf("invalid rx location: %w", err)
	}

	ts := req.Time
	if ts.IsZero() {
		ts = now.UTC()
	} else {
		ts = ts.UTC()
	}

	powerW := req.PowerW
	if powerW <= 0 {
		powerW = defaultReferencePowerW
	}
	antGainDB := antennaGainDB(req.Antenna)

	distKM := DistanceKM(txLat, txLon, rxLat, rxLon)
	bearing := BearingDeg(txLat, txLon, rxLat, rxLon)

	midLat := (txLat + rxLat) / 2.0
	midLon := midpointLon(txLon, rxLon)
	dayFactor := solarDayFactor(midLat, midLon, ts)

	sfi := sw.SFI
	if sfi <= 0 {
		sfi = DefaultFallbackSFI
	}
	kp := math.Max(minKpIndex, math.Min(maxKpIndex, sw.KIndex))

	muf, luf := computeMUFAndLUF(sfi, kp, dayFactor, distKM)
	hops := math.Max(1.0, math.Ceil(distKM/singleHopMaxKM))
	powerGainDB := powerLogFactorDB * math.Log10(powerW/defaultReferencePowerW)

	bwHz := req.BandwidthHz
	if bwHz <= 0 {
		bwHz = defaultBandwidthHz
	}
	heightM := req.AntennaHeightM
	if heightM <= 0 {
		heightM = defaultAntennaHeightM
	}
	attenDB := math.Max(0, math.Min(maxAttenuationDB, req.AttenuationDB))

	allBands := AllHFBands()
	bands := make([]BandPrediction, 0, len(allBands))
	for _, b := range allBands {
		bands = append(bands, evaluateBand(b, muf, luf, distKM, hops, kp, powerGainDB, antGainDB, heightM, attenDB, bwHz, sw.Stale))
	}

	var customEval *BandPrediction
	if req.TargetFreqKHz >= minHFFreqKHz && req.TargetFreqKHz <= maxHFFreqKHz {
		freqMHz := req.TargetFreqKHz / khzPerMHz
		bName := FreqToBand(req.TargetFreqKHz)
		if bName == "other" {
			bName = fmt.Sprintf("%.3fMHz", freqMHz)
		}
		ev := evaluateBand(HFBandSpec{Name: bName, CenterMHz: freqMHz}, muf, luf, distKM, hops, kp, powerGainDB, antGainDB, heightM, attenDB, bwHz, sw.Stale)
		customEval = &ev
	}

	optimal := selectOptimalBand(bands, muf, luf)

	return PredictionResult{
		SourceType:     SourceTypeModel,
		ModelVersion:   modelVersion,
		TXGrid:         txGrid,
		RXGrid:         rxGrid,
		DistanceKM:     math.Round(distKM*roundOneDecimal) / roundOneDecimal,
		BearingDeg:     math.Round(bearing*roundOneDecimal) / roundOneDecimal,
		BandwidthHz:    bwHz,
		AntennaHeightM: heightM,
		AttenuationDB:  attenDB,
		MUF:            muf,
		LUF:            luf,
		OptimalBand:    optimal,
		CustomFreqEval: customEval,
		Bands:          bands,
		SpaceWeather:   sw,
		GeneratedAt:    now.UTC(),
	}, nil
}

func computeMUFAndLUF(sfi, kp, dayFactor, distKM float64) (muf, luf float64) {
	secantFactor := 1.0 + math.Min(maxSecantBonus, distKM/secantDistanceScale)
	foF2 := (foF2BaseMHz + foF2SFICoeff*sfi) * (foF2NightFloor + foF2DayWeight*dayFactor)
	muf = foF2 * secantFactor * math.Max(mufMinKpFactor, 1.0-mufKpPenaltyPerUnit*kp)
	muf = math.Round(math.Max(minMUFMHz, math.Min(maxMUFMHz, muf))*roundOneDecimal) / roundOneDecimal

	luf = lufBaseMHz + lufDayCoeff*dayFactor + lufDistCoeff*distKM + lufKpCoeff*kp
	if luf >= muf-minMUFToLUFMarginMHz {
		luf = math.Max(minLUFMHz, muf-minMUFToLUFMarginMHz)
	}
	luf = math.Round(luf*roundOneDecimal) / roundOneDecimal
	return muf, luf
}

func evaluateBand(b HFBandSpec, muf, luf, distKM, hops, kp, powerGainDB, antGainDB, heightM, attenDB, bwHz float64, stale bool) BandPrediction {
	f := b.CenterMHz
	fot := fotMUFRatio * muf
	open := f >= luf && f <= muf
	hGainDB := antennaHeightGainDB(heightM, f, distKM)
	netGainDB := powerGainDB + antGainDB + hGainDB - attenDB

	var baseSN float64
	var conf float64
	switch {
	case f > muf:
		baseSN = aboveMUFBaseSNR - (f-muf)*aboveMUFSlopePerMHz + netGainDB - aboveMUFKpPenalty*kp
		conf = math.Max(aboveMUFMinConf, aboveMUFBaseConf-(f-muf)*aboveMUFConfSlope)
	case f < luf:
		baseSN = belowLUFBaseSNR - (luf-f)*belowLUFSlopePerMHz + netGainDB - belowLUFKpPenalty*kp
		conf = math.Max(belowLUFMinConf, belowLUFBaseConf-(luf-f)*belowLUFConfSlope)
	default:
		distPenalty := inWindowDistPenaltyPerKM * distKM
		devPenalty := math.Abs(f-fot) * inWindowFOTDevSlope
		baseSN = inWindowBaseSNR - distPenalty - devPenalty + netGainDB - inWindowKpPenalty*kp
		conf = math.Max(inWindowMinConf, math.Min(inWindowMaxConf,
			inWindowBaseConf-inWindowKpConfPenalty*kp-math.Abs(f-fot)/math.Max(inWindowFOTMinDenomMHz, muf)*inWindowFOTConfWeight))
	}
	if stale {
		conf = math.Max(staleWeatherMinConf, conf*staleWeatherConfFactor)
	}

	// Adjust S/N for receiver passband relative to 2400 Hz SSB reference; C/N reflects carrier-to-channel noise.
	bwAdjustDB := powerLogFactorDB * math.Log10(cnToSNBandwidthRefHz/math.Max(1.0, bwHz))
	snr := baseSN + bwAdjustDB
	cnDB := snr + powerLogFactorDB*math.Log10(math.Max(1.0, bwHz)/cwBandwidthHz)*0.25
	noiseFloorDBm := HFNoiseFloorDBm(f, bwHz)
	rxPowerDBm := noiseFloorDBm + snr
	fieldStrength := rxPowerDBm + fieldStrengthIsoConstDB + fieldStrengthFreqFactor*math.Log10(math.Max(1.0, f))

	multipathMS := math.Round((multipathBaseMS+multipathPerHopMS*hops+multipathDistCoeff*distKM*(multipathRefFreqMHz/math.Max(multipathMinFreqMHz, f)))*roundTwoDecimals) / roundTwoDecimals

	bp := BandPrediction{
		Band:               b.Name,
		FreqMHz:            f,
		SNR:                math.Round(snr*roundOneDecimal) / roundOneDecimal,
		CNdB:               math.Round(cnDB*roundOneDecimal) / roundOneDecimal,
		FieldStrengthDBuVm: math.Round(fieldStrength*roundOneDecimal) / roundOneDecimal,
		RxPowerDBm:         math.Round(rxPowerDBm*roundOneDecimal) / roundOneDecimal,
		NoiseFloorDBm:      noiseFloorDBm,
		SMeter:             FormatSMeter(rxPowerDBm),
		Confidence:         math.Round(conf*roundTwoDecimals) / roundTwoDecimals,
		HeightGainDB:       math.Round(hGainDB*roundOneDecimal) / roundOneDecimal,
		MUF:                muf,
		LUF:                luf,
		MultipathDelayMS:   multipathMS,
		Open:               open && snr >= openPathMinSNRDB,
	}
	bp.ReliabilityPct = estimateReliabilityPct(bp)
	bp.EstThroughputKbps = estimateHFIPThroughputKbps(bwHz, snr, bp.Open)
	return bp
}

// antennaHeightGainDB models ground-reflection / take-off angle gain (dB) as a function of
// electrical height h/lambda and path distance (low heights favor NVIS, >=0.5 lambda favors DX).
func antennaHeightGainDB(heightM, freqMHz, distKM float64) float64 {
	if heightM <= 0 || freqMHz <= 0 {
		return 0
	}
	wavelengthM := speedOfLightMPerMHz / freqMHz
	hLambda := heightM / wavelengthM

	var gain float64
	if distKM <= nvisDistanceMaxKM {
		// Short-range NVIS favors ~0.15-0.25 wavelength height.
		gain = 2.0 - math.Abs(hLambda-0.22)*4.0
	} else {
		// DX skywave favors low take-off angle (h >= 0.5 lambda); very low mobile whips suffer ground loss.
		switch {
		case hLambda >= 0.5:
			gain = math.Min(maxHeightGainBonusDB, 1.5+math.Log2(hLambda/0.5)*1.2)
		case hLambda >= 0.25:
			gain = (hLambda - 0.25) * 6.0
		default:
			gain = -5.0 * (1.0 - hLambda/0.25)
		}
	}
	return math.Max(minHeightGainPenalty, math.Min(maxHeightGainBonusDB, gain))
}

// estimateHFIPThroughputKbps estimates practical HF-IP modem throughput (kbps) from channel
// bandwidth (6/12/24/48 kHz etc.) and channel SNR using an efficiency-scaled Shannon-Hartley bound.
func estimateHFIPThroughputKbps(bwHz, snrDB float64, open bool) float64 {
	if !open || bwHz <= 0 || snrDB < -12.0 {
		return 0
	}
	snrLin := math.Pow(10.0, snrDB/powerLogFactorDB)
	capBps := bwHz * math.Log2(1.0+snrLin) * hfipModemEfficiency
	return math.Round((capBps/bpsPerKbps)*roundOneDecimal) / roundOneDecimal
}

func selectOptimalBand(bands []BandPrediction, muf, luf float64) *BandRecommendation {
	if len(bands) == 0 {
		return nil
	}
	best := bands[0]
	bestScore := -1e9
	for _, b := range bands {
		score := float64(b.ReliabilityPct)*2.0 + b.SNR
		if b.Open {
			score += 30.0
		}
		if score > bestScore {
			bestScore = score
			best = b
		}
	}
	reason := fmt.Sprintf("Closest to FOT (%.1f MHz) within LUF %.1f–MUF %.1f MHz", fotMUFRatio*muf, luf, muf)
	if !best.Open {
		reason = fmt.Sprintf("Best available marginal band (MUF %.1f MHz / LUF %.1f MHz)", muf, luf)
	}
	return &BandRecommendation{
		Band:              best.Band,
		FreqMHz:           best.FreqMHz,
		ReliabilityPct:    best.ReliabilityPct,
		SNR:               best.SNR,
		CNdB:              best.CNdB,
		SMeter:            best.SMeter,
		EstThroughputKbps: best.EstThroughputKbps,
		Reason:            reason,
	}
}

func resolvePredictionPoint(grid string, lat, lon float64) (float64, float64, string, error) {
	if strings.TrimSpace(grid) != "" {
		glat, glon, err := GridToLatLon(grid)
		if err != nil {
			return 0, 0, "", err
		}
		norm, _ := NormalizeGrid(grid)
		return glat, glon, norm, nil
	}
	if lat < minLatitudeDeg || lat > maxLatitudeDeg || lon < minLongitudeDeg || lon > maxLongitudeDeg {
		return 0, 0, "", errors.New("lat/lon out of range")
	}
	return lat, lon, LatLonToGrid(lat, lon, Grid6Length), nil
}

func antennaGainDB(ant string) float64 {
	switch strings.ToLower(strings.TrimSpace(ant)) {
	case "yagi", "beam":
		return antennaGainYagiDB
	case "inverted_v", "inv_v":
		return antennaGainInvertedVDB
	case "vertical":
		return antennaGainVerticalDB
	case "efhw":
		return antennaGainEFHWDB
	case "loop", "magloop":
		return antennaGainLoopDB
	case "whip", "mobile_whip":
		return antennaGainWhipDB
	default:
		return antennaGainDipoleDB
	}
}

func midpointLon(lon1, lon2 float64) float64 {
	diff := lon2 - lon1
	if math.Abs(diff) <= halfCircleDeg {
		return (lon1 + lon2) / 2.0
	}
	mid := (lon1 + lon2 + fullCircleDeg) / 2.0
	if mid > maxLongitudeDeg {
		mid -= fullCircleDeg
	}
	return mid
}

func solarDayFactor(lat, lon float64, t time.Time) float64 {
	dayOfYear := float64(t.YearDay())
	decl := earthAxialTiltDeg * math.Sin(2*math.Pi*(dayOfYear-vernalEquinoxDay)/daysPerYear)
	utcHours := float64(t.Hour()) + float64(t.Minute())/minutesPerHour
	solarTime := utcHours + lon/degreesPerHour
	hourAngle := (solarTime - solarNoonHour) * degreesPerHour

	latR := deg2rad(lat)
	declR := deg2rad(decl)
	haR := deg2rad(hourAngle)

	sinElev := math.Sin(latR)*math.Sin(declR) + math.Cos(latR)*math.Cos(declR)*math.Cos(haR)
	sinElev = math.Max(-1, math.Min(1, sinElev))
	elevDeg := rad2deg(math.Asin(sinElev))
	return math.Max(dayFactorMin, math.Min(dayFactorMax, (elevDeg+dayFactorElevOffset)/dayFactorElevSpan))
}
