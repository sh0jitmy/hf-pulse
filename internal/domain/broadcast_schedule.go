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
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	minutesPerDay         = 24 * 60
	defaultBroadcastPower = 50000.0
	yamataDefaultPowerW   = 300000.0
	nagaraDefaultPowerW   = 50000.0
	minHFFreqKHz          = 1500.0
	maxHFFreqKHz          = 30000.0
)

// BroadcastImportOptions configures filtering when importing external HF broadcast schedules
// such as EiBi (eibispace.de) semicolon-delimited CSV or custom CSV files.
type BroadcastImportOptions struct {
	JapanOnly bool
	Source    string
}

type jpTxSite struct {
	name   string
	grid   string
	lat    float64
	lon    float64
	powerW float64
}

var knownJapanTxSites = map[string]jpTxSite{
	"yam": {name: "KDDI Yamata (Ibaraki)", grid: "PM96", lat: 36.171, lon: 139.821, powerW: yamataDefaultPowerW},
	"nag": {name: "Nagara (Chiba)", grid: "PM95", lat: 35.431, lon: 140.228, powerW: nagaraDefaultPowerW},
	"nem": {name: "Nemuro (Hokkaido)", grid: "QN23", lat: 43.330, lon: 145.585, powerW: nagaraDefaultPowerW},
	"kag": {name: "Kagoshima (JMA)", grid: "PM51", lat: 31.430, lon: 130.530, powerW: 5000},
}

// IsScheduleOnAir returns true if the given UTC time falls inside a schedule string
// like "2150-1500", "0000-2400", or comma-separated intervals "0000-0200,1100-1500".
func IsScheduleOnAir(scheduleUTC string, now time.Time) bool {
	s := strings.TrimSpace(scheduleUTC)
	if s == "" || s == "0000-2400" {
		return true
	}
	u := now.UTC()
	curMin := u.Hour()*minutesPerHour + u.Minute()

	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		bounds := strings.Split(part, "-")
		if len(bounds) != 2 {
			continue
		}
		startMin, ok1 := parseHHMM(bounds[0])
		endMin, ok2 := parseHHMM(bounds[1])
		if !ok1 || !ok2 {
			continue
		}
		if startMin == 0 && endMin >= minutesPerDay {
			return true
		}
		if startMin <= endMin {
			if curMin >= startMin && curMin < endMin {
				return true
			}
		} else {
			// Crosses UTC midnight (e.g. 2150-1500 = JST 06:50-24:00)
			if curMin >= startMin || curMin < endMin {
				return true
			}
		}
	}
	return false
}

func parseHHMM(raw string) (int, bool) {
	raw = strings.TrimSpace(raw)
	if len(raw) != 4 {
		return 0, false
	}
	h, err1 := strconv.Atoi(raw[:2])
	m, err2 := strconv.Atoi(raw[2:])
	if err1 != nil || err2 != nil || h < 0 || h > 24 || m < 0 || m > 59 {
		return 0, false
	}
	return h*minutesPerHour + m, true
}

// ParseBroadcastScheduleCSV parses either an EiBi shortwave schedule CSV (semicolon-delimited:
// kHz;Time(UTC);Days;ITU;Station;Lng;Target;Remarks;P;Start;Stop) or a standard comma-delimited
// CSV (callsign,name,country,site,grid,freq_khz,mode,power_w,schedule_utc,language,target).
func ParseBroadcastScheduleCSV(r io.Reader, opts BroadcastImportOptions) ([]ReferenceStation, error) {
	rawBytes, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("read broadcast csv: %w", err)
	}
	text := strings.TrimSpace(string(rawBytes))
	if text == "" {
		return nil, errors.New("empty broadcast schedule CSV")
	}

	firstLine := text
	if idx := strings.IndexByte(text, '\n'); idx >= 0 {
		firstLine = text[:idx]
	}
	if strings.Count(firstLine, ";") >= 4 {
		return parseEiBiSchedule(text, opts)
	}
	return parseCustomBroadcastCSV(text, opts)
}

func parseEiBiSchedule(text string, opts BroadcastImportOptions) ([]ReferenceStation, error) {
	cr := csv.NewReader(strings.NewReader(text))
	cr.Comma = ';'
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true

	rows, err := cr.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("parse EiBi CSV: %w", err)
	}

	src := opts.Source
	if src == "" {
		src = "eibi-csv"
	}

	grouped := make(map[string]*ReferenceStation)
	freqSet := make(map[string]map[float64]struct{})

	for idx, rec := range rows {
		if len(rec) < 6 {
			continue
		}
		if idx == 0 && strings.Contains(strings.ToLower(rec[0]), "khz") {
			continue
		}
		freqKHz, ferr := strconv.ParseFloat(strings.TrimSpace(rec[0]), 64)
		if ferr != nil || freqKHz < minHFFreqKHz || freqKHz > maxHFFreqKHz {
			continue
		}
		sched := strings.TrimSpace(rec[1])
		itu := strings.ToUpper(strings.TrimSpace(rec[3]))
		stationName := strings.TrimSpace(rec[4])
		lng := strings.TrimSpace(rec[5])
		target := ""
		if len(rec) > 6 {
			target = strings.TrimSpace(rec[6])
		}
		remarks := ""
		if len(rec) > 7 {
			remarks = strings.TrimSpace(rec[7])
		}

		isJapan := itu == "J" || strings.EqualFold(lng, "J") ||
			strings.Contains(strings.ToLower(stationName), "nikkei") ||
			strings.Contains(strings.ToLower(stationName), "nhk") ||
			strings.Contains(strings.ToLower(stationName), "shiokaze") ||
			strings.Contains(strings.ToLower(remarks), "yam") ||
			strings.Contains(strings.ToLower(remarks), "nag")

		if opts.JapanOnly && !isJapan {
			continue
		}

		site := resolveJapanTxSite(stationName, remarks)
		key := strings.ToUpper(stationName) + "|" + site.grid
		st, exists := grouped[key]
		if !exists {
			country := itu
			if isJapan {
				country = "Japan"
			}
			st = &ReferenceStation{
				Callsign:    normalizeBroadcastCallsign(stationName),
				Name:        stationName,
				Country:     country,
				Site:        site.name,
				Category:    StationCategoryBroadcast,
				Grid:        site.grid,
				Lat:         site.lat,
				Lon:         site.lon,
				Mode:        "AM",
				PowerW:      site.powerW,
				ScheduleUTC: sched,
				Language:    lng,
				TargetArea:  target,
				Source:      src,
			}
			grouped[key] = st
			freqSet[key] = make(map[float64]struct{})
		} else if sched != "" && !strings.Contains(st.ScheduleUTC, sched) {
			if st.ScheduleUTC == "" {
				st.ScheduleUTC = sched
			} else {
				st.ScheduleUTC += "," + sched
			}
		}
		freqSet[key][freqKHz] = struct{}{}
	}

	out := make([]ReferenceStation, 0, len(grouped))
	for key, st := range grouped {
		freqs := make([]float64, 0, len(freqSet[key]))
		for f := range freqSet[key] {
			freqs = append(freqs, f)
		}
		sort.Float64s(freqs)
		st.FreqsKHz = freqs
		out = append(out, *st)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	if len(out) == 0 {
		return nil, errors.New("no matching HF broadcast rows found in EiBi CSV")
	}
	return out, nil
}

func parseCustomBroadcastCSV(text string, opts BroadcastImportOptions) ([]ReferenceStation, error) {
	cr := csv.NewReader(strings.NewReader(text))
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true

	rows, err := cr.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("parse broadcast CSV: %w", err)
	}
	if len(rows) < 2 {
		return nil, errors.New("broadcast CSV requires header and at least one row")
	}

	colIdx := make(map[string]int, len(rows[0]))
	for i, h := range rows[0] {
		colIdx[strings.ToLower(strings.TrimSpace(h))] = i
	}
	getCol := func(rec []string, names ...string) string {
		for _, n := range names {
			if idx, ok := colIdx[n]; ok && idx < len(rec) {
				return strings.TrimSpace(rec[idx])
			}
		}
		return ""
	}

	src := opts.Source
	if src == "" {
		src = "custom-csv"
	}

	grouped := make(map[string]*ReferenceStation)
	freqSet := make(map[string]map[float64]struct{})

	for _, rec := range rows[1:] {
		name := getCol(rec, "name", "station")
		call := getCol(rec, "callsign", "id")
		if name == "" && call == "" {
			continue
		}
		if call == "" {
			call = normalizeBroadcastCallsign(name)
		}
		if name == "" {
			name = call
		}
		country := getCol(rec, "country", "itu")
		if opts.JapanOnly && !strings.EqualFold(country, "Japan") && !strings.EqualFold(country, "J") && !strings.EqualFold(country, "JP") {
			continue
		}
		freqStr := getCol(rec, "freq_khz", "khz", "frequency")
		freqKHz, ferr := strconv.ParseFloat(freqStr, 64)
		if ferr != nil || freqKHz < minHFFreqKHz || freqKHz > maxHFFreqKHz {
			continue
		}
		grid := strings.ToUpper(getCol(rec, "grid"))
		siteName := getCol(rec, "site", "tx_site")
		if grid == "" {
			s := resolveJapanTxSite(name, siteName)
			grid = s.grid
			if siteName == "" {
				siteName = s.name
			}
		}
		lat, lon, gerr := GridToLatLon(grid)
		if gerr != nil {
			lat, lon = 35.68, 139.76
		}
		powerW := defaultBroadcastPower
		if p, perr := strconv.ParseFloat(getCol(rec, "power_w"), 64); perr == nil && p > 0 {
			powerW = p
		}
		mode := getCol(rec, "mode")
		if mode == "" {
			mode = "AM"
		}
		sched := getCol(rec, "schedule_utc", "time_utc", "schedule")

		key := call + "|" + grid
		if _, exists := grouped[key]; !exists {
			grouped[key] = &ReferenceStation{
				Callsign:    call,
				Name:        name,
				Country:     country,
				Site:        siteName,
				Category:    StationCategoryBroadcast,
				Grid:        grid,
				Lat:         lat,
				Lon:         lon,
				Mode:        strings.ToUpper(mode),
				PowerW:      powerW,
				ScheduleUTC: sched,
				Language:    getCol(rec, "language", "lng"),
				TargetArea:  getCol(rec, "target", "target_area"),
				Source:      src,
			}
			freqSet[key] = make(map[float64]struct{})
		}
		freqSet[key][freqKHz] = struct{}{}
	}

	out := make([]ReferenceStation, 0, len(grouped))
	for key, st := range grouped {
		freqs := make([]float64, 0, len(freqSet[key]))
		for f := range freqSet[key] {
			freqs = append(freqs, f)
		}
		sort.Float64s(freqs)
		st.FreqsKHz = freqs
		out = append(out, *st)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	if len(out) == 0 {
		return nil, errors.New("no valid HF broadcast rows found in CSV")
	}
	return out, nil
}

func resolveJapanTxSite(stationName, remarks string) jpTxSite {
	combined := strings.ToLower(stationName + " " + remarks)
	switch {
	case strings.Contains(combined, "nikkei") || strings.Contains(combined, "nag") || strings.Contains(combined, "nagara"):
		return knownJapanTxSites["nag"]
	case strings.Contains(combined, "nem") || strings.Contains(combined, "nemuro"):
		return knownJapanTxSites["nem"]
	case strings.Contains(combined, "jmh") || strings.Contains(combined, "kag"):
		return knownJapanTxSites["kag"]
	default:
		return knownJapanTxSites["yam"]
	}
}

func normalizeBroadcastCallsign(stationName string) string {
	s := strings.ToUpper(strings.TrimSpace(stationName))
	s = strings.ReplaceAll(s, " ", "-")
	if len(s) > 16 {
		return s[:16]
	}
	if s == "" {
		return "HF-BC"
	}
	return s
}
