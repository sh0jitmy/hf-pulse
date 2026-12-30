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
	"math"
	"sort"
	"strings"
	"time"
)

const (
	SolarAlgoHoltBartels = "holt-bartels27"
	SolarAlgoRidgeML     = "ridge-ml"
	SolarAlgoKNNAnalog   = "knn-analog"
	SolarAlgoHarmonic11y = "solar-cycle-harmonic"
	SolarAlgoEnsembleML  = "ensemble-ml"

	schwabeCycleDays    = 4018.0 // ~11.0 years
	halfSchwabeDays     = 2009.0 // ~5.5 years
	ridgeRegularization = 2.5
	ridgeFeatureCount   = 8
	knnWindowSize       = 4
	knnNeighborCount    = 3
	minBacktestSamples  = 12
	maxBacktestHoldout  = 6
	maxSSNClamp         = 320.0
)

// AvailableSolarAlgorithms lists all selectable SSN/SFI forecasting models.
func AvailableSolarAlgorithms() []SolarAlgoInfo {
	return []SolarAlgoInfo{
		{ID: SolarAlgoEnsembleML, Name: "Ensemble ML (Ridge + k-NN + Holt)", Category: "ensemble", Description: "Inverse-error weighted ensemble combining ML & smoothing"},
		{ID: SolarAlgoRidgeML, Name: "Ridge Regression ML (Lag + Fourier)", Category: "ml", Description: "L2-regularized ML regression on lag & solar cycle features"},
		{ID: SolarAlgoKNNAnalog, Name: "k-NN Analog Solar Cycle (ML)", Category: "ml", Description: "Non-parametric k-Nearest-Neighbors waveform analog forecast"},
		{ID: SolarAlgoHarmonic11y, Name: "11y Solar Cycle Harmonic (Schwabe)", Category: "physics", Description: "11y + 5.5y + 27d harmonic least-squares cycle fit"},
		{ID: SolarAlgoHoltBartels, Name: "Holt Damped Trend + Bartels 27d", Category: "statistical", Description: "Double exponential smoothing with 27.28-day solar rotation"},
	}
}

// NormalizeSolarAlgo returns a supported algorithm ID, defaulting to SolarAlgoHoltBartels.
func NormalizeSolarAlgo(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case SolarAlgoRidgeML, "ridge", "ml":
		return SolarAlgoRidgeML
	case SolarAlgoKNNAnalog, "knn", "analog":
		return SolarAlgoKNNAnalog
	case SolarAlgoHarmonic11y, "harmonic", "schwabe":
		return SolarAlgoHarmonic11y
	case SolarAlgoEnsembleML, "ensemble":
		return SolarAlgoEnsembleML
	default:
		return SolarAlgoHoltBartels
	}
}

// ForecastSolarSeriesWithAlgo predicts future daily SSN and SFI values using the selected
// statistical or PureGo machine-learning algorithm, along with holdout backtest MAE/RMSE.
func ForecastSolarSeriesWithAlgo(history []SpaceWeather, horizonDays int, algo string) SolarSeriesResult {
	selected := NormalizeSolarAlgo(algo)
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
		base := ForecastSolarSeries(nil, horizonDays)
		base.Algorithm = selected
		base.AvailableAlgos = AvailableSolarAlgorithms()
		return base
	}

	var res SolarSeriesResult
	switch selected {
	case SolarAlgoRidgeML:
		res = forecastRidgeML(sorted, horizonDays)
	case SolarAlgoKNNAnalog:
		res = forecastKNNAnalog(sorted, horizonDays)
	case SolarAlgoHarmonic11y:
		res = forecastSolarHarmonic(sorted, horizonDays)
	case SolarAlgoEnsembleML:
		res = forecastEnsembleML(sorted, horizonDays)
	default:
		res = ForecastSolarSeries(sorted, horizonDays)
		res.Algorithm = SolarAlgoHoltBartels
	}

	mae, rmse := evaluateBacktest(sorted, selected)
	res.Algorithm = selected
	res.BacktestMAE = mae
	res.BacktestRMSE = rmse
	res.AvailableAlgos = AvailableSolarAlgorithms()
	return res
}

func forecastRidgeML(sorted []SpaceWeather, horizonDays int) SolarSeriesResult {
	if len(sorted) < 8 {
		fb := ForecastSolarSeries(sorted, horizonDays)
		fb.Algorithm = SolarAlgoRidgeML
		fb.ModelVersion = "ridge-ml-v1"
		return fb
	}

	t0 := sorted[0].ObservedAt.UTC()
	dayOffset := func(ts time.Time) float64 {
		return ts.UTC().Sub(t0).Hours() / 24.0
	}

	// Build supervised training pairs: features(t_i, lag1, lag2) -> target SSN_i
	n := len(sorted)
	var xtx [ridgeFeatureCount][ridgeFeatureCount]float64
	var xty [ridgeFeatureCount]float64

	for i := 2; i < n; i++ {
		feat := buildRidgeFeatures(dayOffset(sorted[i].ObservedAt), sorted[i-1].SSN, sorted[i-2].SSN)
		y := sorted[i].SSN
		for r := 0; r < ridgeFeatureCount; r++ {
			xty[r] += feat[r] * y
			for c := 0; c < ridgeFeatureCount; c++ {
				xtx[r][c] += feat[r] * feat[c]
			}
		}
	}
	// L2 regularization on non-bias weights.
	for i := 1; i < ridgeFeatureCount; i++ {
		xtx[i][i] += ridgeRegularization
	}

	weights, ok := solveLinearSystem(xtx, xty)
	if !ok {
		fb := ForecastSolarSeries(sorted, horizonDays)
		fb.Algorithm = SolarAlgoRidgeML
		fb.ModelVersion = "ridge-ml-v1"
		return fb
	}

	// Compute training residual std dev for prediction interval.
	residuals := make([]float64, 0, n-2)
	for i := 2; i < n; i++ {
		feat := buildRidgeFeatures(dayOffset(sorted[i].ObservedAt), sorted[i-1].SSN, sorted[i-2].SSN)
		pred := dotProduct(weights, feat)
		residuals = append(residuals, sorted[i].SSN-pred)
	}
	sigma := math.Max(minForecastConfidenceSD, residualStdDev(residuals))

	lastDate := sorted[n-1].ObservedAt.UTC().Truncate(hoursPerDayDuration)
	lag1 := sorted[n-1].SSN
	lag2 := sorted[n-2].SSN
	fc := make([]SolarForecastPoint, horizonDays)

	for d := 1; d <= horizonDays; d++ {
		dt := lastDate.Add(time.Duration(d) * hoursPerDayDuration)
		feat := buildRidgeFeatures(dayOffset(dt), lag1, lag2)
		pred := math.Max(0, math.Min(maxSSNClamp, dotProduct(weights, feat)))
		// Smooth autoregressive step so daily steps stay physically stable even when training data is monthly.
		ssn := math.Round((0.85*lag1+0.15*pred)*roundOneDecimal) / roundOneDecimal
		lag2 = lag1
		lag1 = ssn
		fc[d-1] = buildForecastPoint(dt, ssn, sigma, d)
	}

	return SolarSeriesResult{
		Algorithm:    SolarAlgoRidgeML,
		ModelVersion: "ridge-ml-v1",
		History:      sorted,
		Forecast:     fc,
	}
}

func buildRidgeFeatures(day float64, lag1, lag2 float64) [ridgeFeatureCount]float64 {
	ang11 := 2.0 * math.Pi * day / schwabeCycleDays
	ang5 := 2.0 * math.Pi * day / halfSchwabeDays
	ang27 := 2.0 * math.Pi * day / bartelsRotationDays
	return [ridgeFeatureCount]float64{
		1.0,
		lag1 / 100.0,
		(lag1 - lag2) / 50.0,
		math.Cos(ang11),
		math.Sin(ang11),
		math.Cos(ang5),
		math.Cos(ang27),
		math.Sin(ang27),
	}
}

func forecastKNNAnalog(sorted []SpaceWeather, horizonDays int) SolarSeriesResult {
	n := len(sorted)
	if n < knnWindowSize+4 {
		fb := ForecastSolarSeries(sorted, horizonDays)
		fb.Algorithm = SolarAlgoKNNAnalog
		fb.ModelVersion = "knn-analog-v1"
		return fb
	}

	// Recent query pattern of length knnWindowSize.
	query := make([]float64, knnWindowSize)
	for i := 0; i < knnWindowSize; i++ {
		query[i] = sorted[n-knnWindowSize+i].SSN
	}

	type neighbor struct {
		idx  int
		dist float64
	}
	candidates := make([]neighbor, 0, n-knnWindowSize-1)
	for i := 0; i <= n-knnWindowSize-2; i++ {
		sumSq := 0.0
		for j := 0; j < knnWindowSize; j++ {
			diff := sorted[i+j].SSN - query[j]
			sumSq += diff * diff
		}
		candidates = append(candidates, neighbor{idx: i, dist: math.Sqrt(sumSq) + 0.5})
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].dist < candidates[j].dist })

	k := min(knnNeighborCount, len(candidates))
	// Compute weighted average next-step delta per step from k nearest historical analogs.
	avgStepDays := 30.0
	if n >= 2 {
		span := sorted[n-1].ObservedAt.Sub(sorted[0].ObservedAt).Hours() / 24.0
		avgStepDays = math.Max(1.0, span/float64(n-1))
	}

	lastDate := sorted[n-1].ObservedAt.UTC().Truncate(hoursPerDayDuration)
	lastSSN := sorted[n-1].SSN
	fc := make([]SolarForecastPoint, horizonDays)

	for d := 1; d <= horizonDays; d++ {
		stepOffset := int(math.Max(1, math.Round(float64(d)/avgStepDays)))
		wSum := 0.0
		deltaSum := 0.0
		for m := 0; m < k; m++ {
			cand := candidates[m]
			basePos := cand.idx + knnWindowSize - 1
			targetPos := min(n-1, basePos+stepOffset)
			w := 1.0 / cand.dist
			wSum += w
			deltaSum += w * (sorted[targetPos].SSN - sorted[basePos].SSN)
		}
		delta := 0.0
		if wSum > 0 {
			delta = deltaSum / wSum
		}
		// Interpolate smoothly along the analog trajectory.
		frac := math.Min(1.0, float64(d)/(avgStepDays*float64(stepOffset)))
		ssn := math.Max(0, math.Min(maxSSNClamp, lastSSN+delta*frac))
		ssn = math.Round(ssn*roundOneDecimal) / roundOneDecimal
		dt := lastDate.Add(time.Duration(d) * hoursPerDayDuration)
		fc[d-1] = buildForecastPoint(dt, ssn, minForecastConfidenceSD*1.35, d)
	}

	return SolarSeriesResult{
		Algorithm:    SolarAlgoKNNAnalog,
		ModelVersion: "knn-analog-v1",
		History:      sorted,
		Forecast:     fc,
	}
}

func forecastSolarHarmonic(sorted []SpaceWeather, horizonDays int) SolarSeriesResult {
	n := len(sorted)
	if n < 6 {
		fb := ForecastSolarSeries(sorted, horizonDays)
		fb.Algorithm = SolarAlgoHarmonic11y
		fb.ModelVersion = "solar-harmonic11y-v1"
		return fb
	}

	t0 := sorted[0].ObservedAt.UTC()
	dayOffset := func(ts time.Time) float64 {
		return ts.UTC().Sub(t0).Hours() / 24.0
	}

	// Fit [1, cos11y, sin11y, cos5.5y, sin5.5y, cos27d, sin27d, linear_t] with ridge damping.
	var xtx [ridgeFeatureCount][ridgeFeatureCount]float64
	var xty [ridgeFeatureCount]float64
	for i := 0; i < n; i++ {
		feat := buildHarmonicFeatures(dayOffset(sorted[i].ObservedAt))
		y := sorted[i].SSN
		for r := 0; r < ridgeFeatureCount; r++ {
			xty[r] += feat[r] * y
			for c := 0; c < ridgeFeatureCount; c++ {
				xtx[r][c] += feat[r] * feat[c]
			}
		}
	}
	for i := 1; i < ridgeFeatureCount; i++ {
		xtx[i][i] += 0.5
	}

	weights, ok := solveLinearSystem(xtx, xty)
	if !ok {
		fb := ForecastSolarSeries(sorted, horizonDays)
		fb.Algorithm = SolarAlgoHarmonic11y
		fb.ModelVersion = "solar-harmonic11y-v1"
		return fb
	}

	residuals := make([]float64, n)
	for i := 0; i < n; i++ {
		residuals[i] = sorted[i].SSN - dotProduct(weights, buildHarmonicFeatures(dayOffset(sorted[i].ObservedAt)))
	}
	sigma := math.Max(minForecastConfidenceSD, residualStdDev(residuals))
	anchorBias := residuals[n-1]

	lastDate := sorted[n-1].ObservedAt.UTC().Truncate(hoursPerDayDuration)
	fc := make([]SolarForecastPoint, horizonDays)
	for d := 1; d <= horizonDays; d++ {
		dt := lastDate.Add(time.Duration(d) * hoursPerDayDuration)
		rawPred := dotProduct(weights, buildHarmonicFeatures(dayOffset(dt)))
		// Exponentially decay boundary residual so forecast joins smoothly with latest observation.
		decay := math.Exp(-float64(d) / 45.0)
		ssn := math.Max(0, math.Min(maxSSNClamp, rawPred+anchorBias*decay))
		ssn = math.Round(ssn*roundOneDecimal) / roundOneDecimal
		fc[d-1] = buildForecastPoint(dt, ssn, sigma, d)
	}

	return SolarSeriesResult{
		Algorithm:    SolarAlgoHarmonic11y,
		ModelVersion: "solar-harmonic11y-v1",
		History:      sorted,
		Forecast:     fc,
	}
}

func buildHarmonicFeatures(day float64) [ridgeFeatureCount]float64 {
	ang11 := 2.0 * math.Pi * day / schwabeCycleDays
	ang5 := 2.0 * math.Pi * day / halfSchwabeDays
	ang27 := 2.0 * math.Pi * day / bartelsRotationDays
	return [ridgeFeatureCount]float64{
		1.0,
		math.Cos(ang11),
		math.Sin(ang11),
		math.Cos(ang5),
		math.Sin(ang5),
		math.Cos(ang27),
		math.Sin(ang27),
		day / schwabeCycleDays,
	}
}

func forecastEnsembleML(sorted []SpaceWeather, horizonDays int) SolarSeriesResult {
	rHolt := ForecastSolarSeries(sorted, horizonDays)
	rRidge := forecastRidgeML(sorted, horizonDays)
	rKNN := forecastKNNAnalog(sorted, horizonDays)

	mHolt, _ := evaluateBacktest(sorted, SolarAlgoHoltBartels)
	mRidge, _ := evaluateBacktest(sorted, SolarAlgoRidgeML)
	mKNN, _ := evaluateBacktest(sorted, SolarAlgoKNNAnalog)

	wHolt := 1.0 / (mHolt + 5.0)
	wRidge := 1.0 / (mRidge + 5.0)
	wKNN := 1.0 / (mKNN + 5.0)
	wTotal := wHolt + wRidge + wKNN

	fc := make([]SolarForecastPoint, horizonDays)
	for i := 0; i < horizonDays; i++ {
		ssn := (wHolt*rHolt.Forecast[i].SSN + wRidge*rRidge.Forecast[i].SSN + wKNN*rKNN.Forecast[i].SSN) / wTotal
		ssn = math.Round(math.Max(0, ssn)*roundOneDecimal) / roundOneDecimal
		lower := math.Min(rHolt.Forecast[i].SSNLower, math.Min(rRidge.Forecast[i].SSNLower, rKNN.Forecast[i].SSNLower))
		upper := math.Max(rHolt.Forecast[i].SSNUpper, math.Max(rRidge.Forecast[i].SSNUpper, rKNN.Forecast[i].SSNUpper))
		fc[i] = SolarForecastPoint{
			Date:       rHolt.Forecast[i].Date,
			SSN:        ssn,
			SFI:        EstimateSFIFromSSN(ssn),
			SSNLower:   math.Round(math.Max(0, lower)*roundOneDecimal) / roundOneDecimal,
			SSNUpper:   math.Round(upper*roundOneDecimal) / roundOneDecimal,
			SourceType: SourceTypeModel,
		}
	}

	return SolarSeriesResult{
		Algorithm:    SolarAlgoEnsembleML,
		ModelVersion: "ensemble-ml-v1",
		History:      sorted,
		Forecast:     fc,
	}
}

func evaluateBacktest(sorted []SpaceWeather, algo string) (mae, rmse float64) {
	n := len(sorted)
	if n < minBacktestSamples {
		return 0, 0
	}
	holdout := min(maxBacktestHoldout, n/4)
	train := sorted[:n-holdout]
	test := sorted[n-holdout:]

	spanDays := int(math.Ceil(test[len(test)-1].ObservedAt.Sub(train[len(train)-1].ObservedAt).Hours() / 24.0))
	if spanDays < 1 {
		spanDays = 1
	}
	if spanDays > maxForecastHorizon {
		spanDays = maxForecastHorizon
	}

	var predRes SolarSeriesResult
	switch algo {
	case SolarAlgoRidgeML:
		predRes = forecastRidgeML(train, spanDays)
	case SolarAlgoKNNAnalog:
		predRes = forecastKNNAnalog(train, spanDays)
	case SolarAlgoHarmonic11y:
		predRes = forecastSolarHarmonic(train, spanDays)
	case SolarAlgoEnsembleML:
		rH := ForecastSolarSeries(train, spanDays)
		rR := forecastRidgeML(train, spanDays)
		rK := forecastKNNAnalog(train, spanDays)
		fc := make([]SolarForecastPoint, spanDays)
		for i := 0; i < spanDays; i++ {
			fc[i] = SolarForecastPoint{
				Date: rH.Forecast[i].Date,
				SSN:  (rH.Forecast[i].SSN + rR.Forecast[i].SSN + rK.Forecast[i].SSN) / 3.0,
			}
		}
		predRes = SolarSeriesResult{Forecast: fc}
	default:
		predRes = ForecastSolarSeries(train, spanDays)
	}

	if len(predRes.Forecast) == 0 {
		return 0, 0
	}

	sumAbs := 0.0
	sumSq := 0.0
	count := 0
	lastTrainDate := train[len(train)-1].ObservedAt.UTC()
	for _, actual := range test {
		dIdx := int(math.Round(actual.ObservedAt.UTC().Sub(lastTrainDate).Hours()/24.0)) - 1
		if dIdx < 0 {
			dIdx = 0
		}
		if dIdx >= len(predRes.Forecast) {
			dIdx = len(predRes.Forecast) - 1
		}
		diff := actual.SSN - predRes.Forecast[dIdx].SSN
		sumAbs += math.Abs(diff)
		sumSq += diff * diff
		count++
	}
	if count == 0 {
		return 0, 0
	}
	mae = math.Round((sumAbs/float64(count))*roundOneDecimal) / roundOneDecimal
	rmse = math.Round(math.Sqrt(sumSq/float64(count))*roundOneDecimal) / roundOneDecimal
	return mae, rmse
}

func buildForecastPoint(dt time.Time, ssn, sigma float64, dayStep int) SolarForecastPoint {
	band := confidenceIntervalZ * sigma * math.Sqrt(1.0+float64(dayStep)/bartelsRotationDays)
	return SolarForecastPoint{
		Date:       dt,
		SSN:        ssn,
		SFI:        EstimateSFIFromSSN(ssn),
		SSNLower:   math.Round(math.Max(0, ssn-band)*roundOneDecimal) / roundOneDecimal,
		SSNUpper:   math.Round((ssn+band)*roundOneDecimal) / roundOneDecimal,
		SourceType: SourceTypeModel,
	}
}

func dotProduct(a, b [ridgeFeatureCount]float64) float64 {
	sum := 0.0
	for i := 0; i < ridgeFeatureCount; i++ {
		sum += a[i] * b[i]
	}
	return sum
}

// solveLinearSystem solves A*x = b for an 8x8 system via Gaussian elimination with partial pivoting.
func solveLinearSystem(a [ridgeFeatureCount][ridgeFeatureCount]float64, b [ridgeFeatureCount]float64) ([ridgeFeatureCount]float64, bool) {
	var x [ridgeFeatureCount]float64
	const eps = 1e-9

	for col := 0; col < ridgeFeatureCount; col++ {
		pivot := col
		for r := col + 1; r < ridgeFeatureCount; r++ {
			if math.Abs(a[r][col]) > math.Abs(a[pivot][col]) {
				pivot = r
			}
		}
		if math.Abs(a[pivot][col]) < eps {
			return x, false
		}
		if pivot != col {
			a[col], a[pivot] = a[pivot], a[col]
			b[col], b[pivot] = b[pivot], b[col]
		}
		for r := col + 1; r < ridgeFeatureCount; r++ {
			factor := a[r][col] / a[col][col]
			for c := col; c < ridgeFeatureCount; c++ {
				a[r][c] -= factor * a[col][c]
			}
			b[r] -= factor * b[col]
		}
	}
	for r := ridgeFeatureCount - 1; r >= 0; r-- {
		sum := b[r]
		for c := r + 1; c < ridgeFeatureCount; c++ {
			sum -= a[r][c] * x[c]
		}
		x[r] = sum / a[r][r]
	}
	return x, true
}
