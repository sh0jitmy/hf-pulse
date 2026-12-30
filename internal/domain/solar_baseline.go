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

// solarMonthlyRef stores a historical monthly mean International Sunspot Number (SSN)
// and 10.7 cm solar flux (SFI) from Solar Cycle 24 peak through Solar Cycle 25 (2014-2026).
// Source: Public Domain NOAA SWPC / SILSO historical solar cycle reference baseline.
type solarMonthlyRef struct {
	year  int
	month time.Month
	ssn   float64
	sfi   float64
	kp    float64
}

var historicalSolarCycleBaseline = []solarMonthlyRef{
	// 2014 (Solar Cycle 24 Maximum)
	{2014, time.January, 117.0, 158.0, 2.0}, {2014, time.April, 112.5, 144.0, 2.1},
	{2014, time.July, 100.2, 137.0, 1.9}, {2014, time.October, 90.0, 153.0, 2.3},
	// 2015
	{2015, time.January, 93.0, 141.0, 2.4}, {2015, time.April, 75.3, 129.0, 2.5},
	{2015, time.July, 65.8, 107.0, 2.2}, {2015, time.October, 63.6, 104.0, 2.6},
	// 2016
	{2016, time.January, 57.0, 103.0, 2.1}, {2016, time.April, 37.9, 93.0, 2.2},
	{2016, time.July, 32.3, 85.0, 2.0}, {2016, time.October, 33.2, 86.0, 2.4},
	// 2017
	{2017, time.January, 26.1, 77.0, 2.1}, {2017, time.April, 32.3, 81.0, 2.3},
	{2017, time.July, 17.8, 77.0, 2.0}, {2017, time.October, 13.2, 76.0, 2.2},
	// 2018
	{2018, time.January, 6.8, 70.0, 1.7}, {2018, time.April, 8.9, 70.0, 1.8},
	{2018, time.July, 1.6, 68.0, 1.5}, {2018, time.October, 4.9, 69.0, 1.7},
	// 2019 (Solar Cycle 24/25 Minimum)
	{2019, time.January, 7.7, 71.0, 1.5}, {2019, time.April, 9.1, 72.0, 1.6},
	{2019, time.July, 0.9, 67.0, 1.4}, {2019, time.October, 0.4, 67.0, 1.5},
	{2019, time.December, 1.5, 70.0, 1.4},
	// 2020 (Solar Cycle 25 Rise)
	{2020, time.March, 1.5, 70.0, 1.6}, {2020, time.June, 5.8, 70.0, 1.5},
	{2020, time.September, 0.6, 70.0, 1.8}, {2020, time.December, 23.1, 82.0, 1.7},
	// 2021
	{2021, time.March, 17.2, 77.0, 2.0}, {2021, time.June, 25.4, 79.0, 1.8},
	{2021, time.September, 52.8, 86.0, 2.1}, {2021, time.December, 67.6, 102.0, 2.0},
	// 2022
	{2022, time.March, 78.5, 118.0, 2.4}, {2022, time.June, 70.5, 117.0, 2.2},
	{2022, time.September, 94.6, 134.0, 2.6}, {2022, time.December, 113.1, 146.0, 2.3},
	// 2023
	{2023, time.February, 110.9, 168.0, 2.5}, {2023, time.April, 96.4, 152.0, 2.7},
	{2023, time.June, 163.4, 164.0, 2.4}, {2023, time.August, 114.8, 156.0, 2.3},
	{2023, time.October, 99.4, 146.0, 2.5}, {2023, time.December, 113.5, 157.0, 2.4},
	// 2024 (Solar Cycle 25 Maximum)
	{2024, time.February, 124.7, 173.0, 2.5}, {2024, time.April, 136.5, 178.0, 2.8},
	{2024, time.May, 171.7, 198.0, 3.6}, {2024, time.July, 196.5, 204.0, 2.7},
	{2024, time.August, 215.5, 226.0, 3.0}, {2024, time.October, 166.4, 195.0, 3.1},
	{2024, time.December, 154.5, 189.0, 2.5},
	// 2025
	{2025, time.February, 154.0, 186.0, 2.4}, {2025, time.April, 140.6, 174.0, 2.6},
	{2025, time.June, 132.4, 166.0, 2.5}, {2025, time.August, 128.0, 162.0, 2.3},
	{2025, time.October, 121.5, 158.0, 2.4}, {2025, time.December, 116.2, 154.0, 2.2},
	// 2026 (Declining phase of Solar Cycle 25)
	{2026, time.February, 112.0, 150.0, 2.2}, {2026, time.April, 108.5, 147.0, 2.3},
	{2026, time.June, 105.0, 145.0, 2.1}, {2026, time.August, 101.2, 142.0, 2.2},
	{2026, time.September, 98.5, 140.0, 2.0}, {2026, time.October, 104.0, 144.0, 2.1},
	{2026, time.November, 109.5, 148.0, 2.2}, {2026, time.December, 115.0, 153.0, 2.1},
}

// BaselineSolarHistory returns the bundled Solar Cycle 24-25 historical SSN/SFI dataset
// filtered to entries on or after since (used when on-prem DB has limited historical records).
func BaselineSolarHistory(since time.Time) []SpaceWeather {
	out := make([]SpaceWeather, 0, len(historicalSolarCycleBaseline))
	for _, r := range historicalSolarCycleBaseline {
		ts := time.Date(r.year, r.month, 15, 0, 0, 0, 0, time.UTC)
		if !since.IsZero() && ts.Before(since.UTC()) {
			continue
		}
		out = append(out, SpaceWeather{
			SourceID:   "noaa-silso-baseline",
			SFI:        r.sfi,
			SSN:        r.ssn,
			KIndex:     r.kp,
			AIndex:     EstimateAIndexFromKp(r.kp),
			StormAlert: ClassifyGeomagneticStorm(r.kp),
			ObservedAt: ts,
			TTLSec:     DefaultSpaceWeatherTTLSec,
			Stale:      false,
		})
	}
	return out
}
