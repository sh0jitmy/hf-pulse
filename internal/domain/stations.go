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

// StationCategory classifies fixed HF reference transmitting stations.
type StationCategory string

const (
	StationCategoryBeacon    StationCategory = "ibp_beacon"
	StationCategoryTime      StationCategory = "time_signal"
	StationCategoryBroadcast StationCategory = "hf_broadcast"
)

// ReferenceStation describes a well-known fixed HF transmitting hub (NCDXF/IARU
// International Beacon Project, Standard Time/Frequency station, or HF Broadcast station)
// used for propagation verification alongside VOACAP-style predictions and WebSDR listening.
type ReferenceStation struct {
	Callsign    string          `json:"callsign"`
	Name        string          `json:"name"`
	Country     string          `json:"country"`
	Site        string          `json:"site,omitempty"`
	Category    StationCategory `json:"category"`
	Grid        string          `json:"grid"`
	Lat         float64         `json:"lat"`
	Lon         float64         `json:"lon"`
	FreqsKHz    []float64       `json:"freqs_khz"`
	Mode        string          `json:"mode"`
	PowerW      float64         `json:"power_w"`
	SlotSeconds int             `json:"slot_seconds,omitempty"` // NCDXF 180s cycle offset (0..170)
	ScheduleUTC string          `json:"schedule_utc,omitempty"`
	Language    string          `json:"language,omitempty"`
	TargetArea  string          `json:"target_area,omitempty"`
	OnAir       bool            `json:"on_air"`
	Source      string          `json:"source,omitempty"`
	WebSDRURL   string          `json:"websdr_url,omitempty"`
}

var ibpFreqsKHz = []float64{14100.0, 18110.0, 21150.0, 24930.0, 28200.0}

// ReferenceHFStations returns the curated catalog of 18 NCDXF/IARU International
// Beacon Project HF transmitters and 6 standard HF time/frequency stations.
func ReferenceHFStations() []ReferenceStation {
	raw := []ReferenceStation{
		// 18 NCDXF/IARU International Beacon Project (IBP) worldwide HF beacons (100W->10W->1W->0.1W)
		{Callsign: "4U1UN", Name: "United Nations HQ", Country: "USA (NY)", Category: StationCategoryBeacon, Grid: "FN30", FreqsKHz: ibpFreqsKHz, Mode: "CW", PowerW: 100, SlotSeconds: 0},
		{Callsign: "VE8AT", Name: "Eureka, Nunavut", Country: "Canada", Category: StationCategoryBeacon, Grid: "EQ79", FreqsKHz: ibpFreqsKHz, Mode: "CW", PowerW: 100, SlotSeconds: 10},
		{Callsign: "W6WX", Name: "Mount Umunhum, CA", Country: "USA (CA)", Category: StationCategoryBeacon, Grid: "CM97", FreqsKHz: ibpFreqsKHz, Mode: "CW", PowerW: 100, SlotSeconds: 20},
		{Callsign: "KH6RS", Name: "Maui, Hawaii", Country: "USA (HI)", Category: StationCategoryBeacon, Grid: "BL10", FreqsKHz: ibpFreqsKHz, Mode: "CW", PowerW: 100, SlotSeconds: 30},
		{Callsign: "ZL6B", Name: "Masterton", Country: "New Zealand", Category: StationCategoryBeacon, Grid: "RE78", FreqsKHz: ibpFreqsKHz, Mode: "CW", PowerW: 100, SlotSeconds: 40},
		{Callsign: "VK6RBP", Name: "Rolystone, Perth", Country: "Australia", Category: StationCategoryBeacon, Grid: "OF87", FreqsKHz: ibpFreqsKHz, Mode: "CW", PowerW: 100, SlotSeconds: 50},
		{Callsign: "JA2IGY", Name: "Mount Asama, Mie", Country: "Japan", Category: StationCategoryBeacon, Grid: "PM84", FreqsKHz: ibpFreqsKHz, Mode: "CW", PowerW: 100, SlotSeconds: 60},
		{Callsign: "RR9O", Name: "Novosibirsk", Country: "Russia", Category: StationCategoryBeacon, Grid: "NO14", FreqsKHz: ibpFreqsKHz, Mode: "CW", PowerW: 100, SlotSeconds: 70},
		{Callsign: "VR2B", Name: "Hong Kong", Country: "Hong Kong", Category: StationCategoryBeacon, Grid: "OL72", FreqsKHz: ibpFreqsKHz, Mode: "CW", PowerW: 100, SlotSeconds: 80},
		{Callsign: "4S7B", Name: "Colombo", Country: "Sri Lanka", Category: StationCategoryBeacon, Grid: "MJ96", FreqsKHz: ibpFreqsKHz, Mode: "CW", PowerW: 100, SlotSeconds: 90},
		{Callsign: "ZS6DN", Name: "Johannesburg", Country: "South Africa", Category: StationCategoryBeacon, Grid: "KG33", FreqsKHz: ibpFreqsKHz, Mode: "CW", PowerW: 100, SlotSeconds: 100},
		{Callsign: "5Z4B", Name: "Nairobi", Country: "Kenya", Category: StationCategoryBeacon, Grid: "KI88", FreqsKHz: ibpFreqsKHz, Mode: "CW", PowerW: 100, SlotSeconds: 110},
		{Callsign: "4X6TU", Name: "Tel Aviv", Country: "Israel", Category: StationCategoryBeacon, Grid: "KM72", FreqsKHz: ibpFreqsKHz, Mode: "CW", PowerW: 100, SlotSeconds: 120},
		{Callsign: "OH2B", Name: "Espoo", Country: "Finland", Category: StationCategoryBeacon, Grid: "KP20", FreqsKHz: ibpFreqsKHz, Mode: "CW", PowerW: 100, SlotSeconds: 130},
		{Callsign: "CS3B", Name: "Madeira Island", Country: "Portugal", Category: StationCategoryBeacon, Grid: "IM12", FreqsKHz: ibpFreqsKHz, Mode: "CW", PowerW: 100, SlotSeconds: 140},
		{Callsign: "LU4AA", Name: "Buenos Aires", Country: "Argentina", Category: StationCategoryBeacon, Grid: "GF05", FreqsKHz: ibpFreqsKHz, Mode: "CW", PowerW: 100, SlotSeconds: 150},
		{Callsign: "OA4B", Name: "Lima", Country: "Peru", Category: StationCategoryBeacon, Grid: "FH17", FreqsKHz: ibpFreqsKHz, Mode: "CW", PowerW: 100, SlotSeconds: 160},
		{Callsign: "YV5B", Name: "Caracas", Country: "Venezuela", Category: StationCategoryBeacon, Grid: "FK60", FreqsKHz: ibpFreqsKHz, Mode: "CW", PowerW: 100, SlotSeconds: 170},

		// Standard HF Time & Frequency Reference Transmitters
		{Callsign: "WWV", Name: "NIST Fort Collins, CO", Country: "USA (CO)", Category: StationCategoryTime, Grid: "DN70", FreqsKHz: []float64{2500, 5000, 10000, 15000, 20000, 25000}, Mode: "AM", PowerW: 10000},
		{Callsign: "WWVH", Name: "NIST Kekaha, Kauai", Country: "USA (HI)", Category: StationCategoryTime, Grid: "BL01", FreqsKHz: []float64{2500, 5000, 10000, 15000}, Mode: "AM", PowerW: 10000},
		{Callsign: "CHU", Name: "NRC Ottawa", Country: "Canada", Category: StationCategoryTime, Grid: "FN25", FreqsKHz: []float64{3330, 7850, 14670}, Mode: "USB", PowerW: 10000},
		{Callsign: "BPM", Name: "NTSC Pucheng", Country: "China", Category: StationCategoryTime, Grid: "OM44", FreqsKHz: []float64{2500, 5000, 10000, 15000}, Mode: "AM", PowerW: 10000},
		{Callsign: "RWM", Name: "VNIIFTRI Moscow", Country: "Russia", Category: StationCategoryTime, Grid: "KO85", FreqsKHz: []float64{4996, 9996, 14996}, Mode: "CW", PowerW: 8000},
		{Callsign: "JJY-HF", Name: "NICT Reference QTH (Fukushima)", Country: "Japan", Category: StationCategoryTime, Grid: "PM97", FreqsKHz: []float64{5000, 10000, 15000}, Mode: "AM", PowerW: 10000},

		// Japan HF Shortwave Broadcast & Weather FAX Transmitters
		{
			Callsign:    "JOZ",
			Name:        "Radio NIKKEI 1 (ラジオNIKKEI第1)",
			Country:     "Japan",
			Site:        "Nagara (Chiba)",
			Category:    StationCategoryBroadcast,
			Grid:        "PM95",
			Lat:         35.431,
			Lon:         140.228,
			FreqsKHz:    []float64{3925, 6055, 9595},
			Mode:        "AM",
			PowerW:      50000,
			ScheduleUTC: "2150-1500",
			Language:    "Japanese",
			TargetArea:  "Japan Domestic",
		},
		{
			Callsign:    "JOZ4",
			Name:        "Radio NIKKEI 2 (ラジオNIKKEI第2)",
			Country:     "Japan",
			Site:        "Nagara (Chiba)",
			Category:    StationCategoryBroadcast,
			Grid:        "PM95",
			Lat:         35.431,
			Lon:         140.228,
			FreqsKHz:    []float64{3945, 6115, 9760},
			Mode:        "AM",
			PowerW:      50000,
			ScheduleUTC: "2300-1400",
			Language:    "Japanese",
			TargetArea:  "Japan Domestic",
		},
		{
			Callsign:    "NHK-RJ",
			Name:        "NHK World-Japan (Radio Japan)",
			Country:     "Japan",
			Site:        "KDDI Yamata (Ibaraki)",
			Category:    StationCategoryBroadcast,
			Grid:        "PM96",
			Lat:         36.171,
			Lon:         139.821,
			FreqsKHz:    []float64{6190, 9625, 11815, 15195, 17810},
			Mode:        "AM",
			PowerW:      300000,
			ScheduleUTC: "0000-2400",
			Language:    "Japanese/Multilingual",
			TargetArea:  "Asia / Pacific / Global",
		},
		{
			Callsign:    "JSR",
			Name:        "Shiokaze (しおかぜ)",
			Country:     "Japan",
			Site:        "KDDI Yamata (Ibaraki)",
			Category:    StationCategoryBroadcast,
			Grid:        "PM96",
			Lat:         36.171,
			Lon:         139.821,
			FreqsKHz:    []float64{5910, 5985, 6165},
			Mode:        "AM",
			PowerW:      100000,
			ScheduleUTC: "1300-1700",
			Language:    "Japanese/Korean",
			TargetArea:  "East Asia",
		},
		{
			Callsign:    "JMH",
			Name:        "JMA Weather FAX (気象庁 気象無線模写通報)",
			Country:     "Japan",
			Site:        "Kagoshima (JMA)",
			Category:    StationCategoryBroadcast,
			Grid:        "PM51",
			Lat:         31.430,
			Lon:         130.530,
			FreqsKHz:    []float64{3622.5, 7795, 13988.5},
			Mode:        "USB",
			PowerW:      5000,
			ScheduleUTC: "0000-2400",
			Language:    "FAX",
			TargetArea:  "NW Pacific / Japan",
		},
	}

	out := make([]ReferenceStation, 0, len(raw))
	for _, st := range raw {
		if st.Lat == 0 && st.Lon == 0 {
			if lat, lon, err := GridToLatLon(st.Grid); err == nil {
				st.Lat = lat
				st.Lon = lon
			}
		}
		if st.Source == "" {
			st.Source = "builtin"
		}
		out = append(out, st)
	}
	return out
}
