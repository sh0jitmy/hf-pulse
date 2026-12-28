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
	antennaGainYagiDB     = 6.0
	antennaGainDipoleDB   = 2.0
	antennaGainEFHWDB     = 0.5
	antennaGainVerticalDB = -1.0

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
)

// HourlyCell holds reliability (%) and SNR (dB) for a single UTC hour on one HF band.
type HourlyCell struct {
	HourUTC        int     `json:"hour_utc"`
	ReliabilityPct int     `json:"reliability_pct"`
	SNR            float64 `json:"snr"`
	Open           bool    `json:"open"`
	Tier           string  `json:"tier"` // strong, good, marginal, weak, closed
}

// BandHourlyRow represents one HF band across all 24 UTC hours (VOACAP-style matrix row).
type BandHourlyRow struct {
	Band    string       `json:"band"`
	FreqMHz float64      `json:"freq_mhz"`
	Cells   []HourlyCell `json:"cells"`
}

// PropagationMatrix24h is a VOACAP-style 24-hour × HF-band propagation chart.
type PropagationMatrix24h struct {
	SourceType   SourceType      `json:"source_type"`
	ModelVersion string          `json:"model_version"`
	TXGrid       string          `json:"tx_grid"`
	RXGrid       string          `json:"rx_grid"`
	DistanceKM   float64         `json:"distance_km"`
	BearingDeg   float64         `json:"bearing_deg"`
	CurrentHour  int             `json:"current_hour_utc"`
	SpaceWeather SpaceWeather    `json:"space_weather"`
	Rows         []BandHourlyRow `json:"rows"`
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
		for i := range res.Bands {
			bp := res.Bands[len(res.Bands)-1-i]
			rel := estimateReliabilityPct(bp)
			rows[i].Cells[h] = HourlyCell{
				HourUTC:        h,
				ReliabilityPct: rel,
				SNR:            bp.SNR,
				Open:           bp.Open,
				Tier:           classifyReliabilityTier(rel),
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
		CurrentHour:  baseDate.Hour(),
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

	allBands := AllHFBands()
	bands := make([]BandPrediction, 0, len(allBands))
	for _, b := range allBands {
		bands = append(bands, evaluateBand(b, muf, luf, distKM, hops, kp, powerGainDB, antGainDB, sw.Stale))
	}

	return PredictionResult{
		SourceType:   SourceTypeModel,
		ModelVersion: modelVersion,
		TXGrid:       txGrid,
		RXGrid:       rxGrid,
		DistanceKM:   math.Round(distKM*roundOneDecimal) / roundOneDecimal,
		BearingDeg:   math.Round(bearing*roundOneDecimal) / roundOneDecimal,
		MUF:          muf,
		LUF:          luf,
		Bands:        bands,
		SpaceWeather: sw,
		GeneratedAt:  now.UTC(),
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

func evaluateBand(b HFBandSpec, muf, luf, distKM, hops, kp, powerGainDB, antGainDB float64, stale bool) BandPrediction {
	f := b.CenterMHz
	fot := fotMUFRatio * muf
	open := f >= luf && f <= muf

	var snr, conf float64
	switch {
	case f > muf:
		snr = aboveMUFBaseSNR - (f-muf)*aboveMUFSlopePerMHz + powerGainDB + antGainDB - aboveMUFKpPenalty*kp
		conf = math.Max(aboveMUFMinConf, aboveMUFBaseConf-(f-muf)*aboveMUFConfSlope)
	case f < luf:
		snr = belowLUFBaseSNR - (luf-f)*belowLUFSlopePerMHz + powerGainDB + antGainDB - belowLUFKpPenalty*kp
		conf = math.Max(belowLUFMinConf, belowLUFBaseConf-(luf-f)*belowLUFConfSlope)
	default:
		distPenalty := inWindowDistPenaltyPerKM * distKM
		devPenalty := math.Abs(f-fot) * inWindowFOTDevSlope
		snr = inWindowBaseSNR - distPenalty - devPenalty + powerGainDB + antGainDB - inWindowKpPenalty*kp
		conf = math.Max(inWindowMinConf, math.Min(inWindowMaxConf,
			inWindowBaseConf-inWindowKpConfPenalty*kp-math.Abs(f-fot)/math.Max(inWindowFOTMinDenomMHz, muf)*inWindowFOTConfWeight))
	}
	if stale {
		conf = math.Max(staleWeatherMinConf, conf*staleWeatherConfFactor)
	}

	multipathMS := math.Round((multipathBaseMS+multipathPerHopMS*hops+multipathDistCoeff*distKM*(multipathRefFreqMHz/math.Max(multipathMinFreqMHz, f)))*roundTwoDecimals) / roundTwoDecimals

	return BandPrediction{
		Band:             b.Name,
		FreqMHz:          f,
		SNR:              math.Round(snr*roundOneDecimal) / roundOneDecimal,
		Confidence:       math.Round(conf*roundTwoDecimals) / roundTwoDecimals,
		MUF:              muf,
		LUF:              luf,
		MultipathDelayMS: multipathMS,
		Open:             open && snr >= openPathMinSNRDB,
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
	case "vertical":
		return antennaGainVerticalDB
	case "efhw":
		return antennaGainEFHWDB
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
