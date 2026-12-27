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
	"strings"
)

const (
	earthRadiusKM = 6371.0

	// Maidenhead Grid Locator lengths (field+square = 4 chars, +subsquare = 6 chars).
	Grid4Length = 4
	Grid6Length = 6

	// Maidenhead coordinate system spans and offsets (degrees).
	maidenheadLonOffset      = 180.0
	maidenheadLatOffset      = 90.0
	maidenheadFieldLonDeg    = 20.0
	maidenheadFieldLatDeg    = 10.0
	maidenheadSquareLonDeg   = 2.0
	maidenheadSquareLatDeg   = 1.0
	maidenheadSubDivisions   = 24.0
	maidenheadSubLonPerDeg   = 12.0 // 24 subsquares / 2 deg
	maidenheadSubLatPerDeg   = 24.0 // 24 subsquares / 1 deg
	maidenheadHalfSquareLon  = maidenheadSquareLonDeg / 2.0
	maidenheadHalfSquareLat  = maidenheadSquareLatDeg / 2.0
	maidenheadSubLonDeg      = maidenheadSquareLonDeg / maidenheadSubDivisions
	maidenheadSubLatDeg      = maidenheadSquareLatDeg / maidenheadSubDivisions
	maidenheadHalfSubLonDeg  = maidenheadSubLonDeg / 2.0
	maidenheadHalfSubLatDeg  = maidenheadSubLatDeg / 2.0
	maidenheadMaxFieldIndex  = 17
	maidenheadMaxSquareIndex = 9
	maidenheadMaxSubIndex    = 23

	// WGS84 coordinate bounds and clamping margins.
	minLatitudeDeg   = -90.0
	maxLatitudeDeg   = 90.0
	clampLatitudeDeg = 89.9999
	minLongitudeDeg  = -180.0
	maxLongitudeDeg  = 180.0
	clampMaxLonDeg   = 179.9999
	fullCircleDeg    = 360.0
	halfCircleDeg    = 180.0

	// Great-circle interpolation constraints and precision.
	minArcSteps      = 2
	maxArcSteps      = 128
	slerpEpsilon     = 1e-6
	interpEpsilon    = 1e-9
	coordRoundFactor = 1e4
	midpointFraction = 0.5
	degToRadFactor   = math.Pi / 180.0
	radToDegFactor   = 180.0 / math.Pi

	// Additional band definitions outside 80m-10m.
	band160mMinKHz   = 1800.0
	band160mMaxKHz   = 2000.0
	band160mCenterMH = 1.9
	defaultCenterMHz = 14.15
)

// NormalizeGrid validates and normalizes a 4- or 6-character Maidenhead grid locator.
func NormalizeGrid(grid string) (string, error) {
	g := strings.TrimSpace(grid)
	if len(g) != Grid4Length && len(g) != Grid6Length {
		return "", fmt.Errorf("invalid maidenhead grid length %d for %q", len(g), grid)
	}
	f0 := strings.ToUpper(g[0:1])[0]
	f1 := strings.ToUpper(g[1:2])[0]
	if f0 < 'A' || f0 > 'R' || f1 < 'A' || f1 > 'R' {
		return "", fmt.Errorf("invalid maidenhead field in %q", grid)
	}
	if g[2] < '0' || g[2] > '9' || g[3] < '0' || g[3] > '9' {
		return "", fmt.Errorf("invalid maidenhead square in %q", grid)
	}
	if len(g) == Grid4Length {
		return string([]byte{f0, f1, g[2], g[3]}), nil
	}
	s4 := strings.ToLower(g[4:5])[0]
	s5 := strings.ToLower(g[5:6])[0]
	if s4 < 'a' || s4 > 'x' || s5 < 'a' || s5 > 'x' {
		return "", fmt.Errorf("invalid maidenhead subsquare in %q", grid)
	}
	return string([]byte{f0, f1, g[2], g[3], s4, s5}), nil
}

// Grid4 extracts the 4-character Maidenhead grid square (for LOD/privacy aggregation).
func Grid4(grid string) string {
	norm, err := NormalizeGrid(grid)
	if err != nil {
		if len(grid) >= Grid4Length {
			return strings.ToUpper(grid[:Grid4Length])
		}
		return ""
	}
	return norm[:Grid4Length]
}

// GridToLatLon converts a 4- or 6-character Maidenhead grid locator to its center coordinates.
// Using the grid center enforces UI-LOD-03 privacy in public/shared modes.
func GridToLatLon(grid string) (lat, lon float64, err error) {
	g, err := NormalizeGrid(grid)
	if err != nil {
		return 0, 0, err
	}
	lon = float64(g[0]-'A')*maidenheadFieldLonDeg - maidenheadLonOffset
	lat = float64(g[1]-'A')*maidenheadFieldLatDeg - maidenheadLatOffset
	lon += float64(g[2]-'0') * maidenheadSquareLonDeg
	lat += float64(g[3]-'0') * maidenheadSquareLatDeg

	if len(g) == Grid6Length {
		lon += float64(g[4]-'a')*maidenheadSubLonDeg + maidenheadHalfSubLonDeg
		lat += float64(g[5]-'a')*maidenheadSubLatDeg + maidenheadHalfSubLatDeg
	} else {
		lon += maidenheadHalfSquareLon
		lat += maidenheadHalfSquareLat
	}
	return lat, lon, nil
}

// LatLonToGrid converts latitude/longitude to a 6-character (or 4-character when precision==Grid4Length) Maidenhead locator.
func LatLonToGrid(lat, lon float64, precision int) string {
	lat = math.Max(-clampLatitudeDeg, math.Min(clampLatitudeDeg, lat))
	lon = normalizeLon(lon)
	if lon >= maxLongitudeDeg {
		lon = clampMaxLonDeg
	}

	adjLon := lon + maidenheadLonOffset
	adjLat := lat + maidenheadLatOffset

	fieldLon := int(adjLon / maidenheadFieldLonDeg)
	fieldLat := int(adjLat / maidenheadFieldLatDeg)
	remLon := adjLon - float64(fieldLon)*maidenheadFieldLonDeg
	remLat := adjLat - float64(fieldLat)*maidenheadFieldLatDeg

	sqLon := int(remLon / maidenheadSquareLonDeg)
	sqLat := int(remLat / maidenheadSquareLatDeg)
	remLon -= float64(sqLon) * maidenheadSquareLonDeg
	remLat -= float64(sqLat) * maidenheadSquareLatDeg

	const (
		fieldChars = "ABCDEFGHIJKLMNOPQR"
		digitChars = "0123456789"
		subChars   = "abcdefghijklmnopqrstuvwx"
	)
	fieldLon = max(0, min(maidenheadMaxFieldIndex, fieldLon))
	fieldLat = max(0, min(maidenheadMaxFieldIndex, fieldLat))
	sqLon = max(0, min(maidenheadMaxSquareIndex, sqLon))
	sqLat = max(0, min(maidenheadMaxSquareIndex, sqLat))

	out := []byte{
		fieldChars[fieldLon],
		fieldChars[fieldLat],
		digitChars[sqLon],
		digitChars[sqLat],
	}
	if precision == Grid4Length {
		return string(out)
	}

	subLon := max(0, min(maidenheadMaxSubIndex, int(remLon*maidenheadSubLonPerDeg)))
	subLat := max(0, min(maidenheadMaxSubIndex, int(remLat*maidenheadSubLatPerDeg)))
	out = append(out, subChars[subLon], subChars[subLat])
	return string(out)
}

// DistanceKM computes the great-circle distance in kilometers using the haversine formula.
func DistanceKM(lat1, lon1, lat2, lon2 float64) float64 {
	phi1 := deg2rad(lat1)
	phi2 := deg2rad(lat2)
	dPhi := deg2rad(lat2 - lat1)
	dLambda := deg2rad(lon2 - lon1)

	sinHalfPhi := math.Sin(dPhi / 2)
	sinHalfLam := math.Sin(dLambda / 2)
	a := sinHalfPhi*sinHalfPhi + math.Cos(phi1)*math.Cos(phi2)*sinHalfLam*sinHalfLam
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(math.Max(0, 1-a)))
	return earthRadiusKM * c
}

// BearingDeg computes the initial great-circle bearing in degrees [0, 360).
func BearingDeg(lat1, lon1, lat2, lon2 float64) float64 {
	phi1 := deg2rad(lat1)
	phi2 := deg2rad(lat2)
	dLambda := deg2rad(lon2 - lon1)

	y := math.Sin(dLambda) * math.Cos(phi2)
	x := math.Cos(phi1)*math.Sin(phi2) - math.Sin(phi1)*math.Cos(phi2)*math.Cos(dLambda)
	brng := rad2deg(math.Atan2(y, x))
	return math.Mod(brng+fullCircleDeg, fullCircleDeg)
}

// GreatCircleSegments computes subdivided great-circle arc points between two coordinates,
// splitting cleanly at the antimeridian (±180°) and handling polar paths via 3D slerp so
// rendering never produces horizontal screen-crossing artifacts (UI-MAP-02).
func GreatCircleSegments(lat1, lon1, lat2, lon2 float64, steps int) [][]Point {
	steps = max(minArcSteps, min(maxArcSteps, steps))

	v1 := latLonToVec3(lat1, lon1)
	v2 := latLonToVec3(lat2, lon2)

	dot := math.Max(-1.0, math.Min(1.0, v1[0]*v2[0]+v1[1]*v2[1]+v1[2]*v2[2]))
	omega := math.Acos(dot)

	raw := make([]Point, 0, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		x, y, z := slerpVec3(v1, v2, omega, t)
		lat, lon := vec3ToLatLon(x, y, z)
		raw = append(raw, Point{
			Lat: math.Round(lat*coordRoundFactor) / coordRoundFactor,
			Lon: math.Round(lon*coordRoundFactor) / coordRoundFactor,
		})
	}

	return splitAntimeridian(raw)
}

func slerpVec3(v1, v2 [3]float64, omega, t float64) (x, y, z float64) {
	switch {
	case omega < slerpEpsilon:
		return (1-t)*v1[0] + t*v2[0], (1-t)*v1[1] + t*v2[1], (1-t)*v1[2] + t*v2[2]
	case math.Abs(math.Pi-omega) < slerpEpsilon:
		// Antipodal points: pick an orthogonal axis through the north pole.
		axis := [3]float64{-v1[1], v1[0], 0}
		norm := math.Hypot(axis[0], axis[1])
		if norm < slerpEpsilon {
			axis = [3]float64{1, 0, 0}
		} else {
			axis[0] /= norm
			axis[1] /= norm
		}
		angle := t * math.Pi
		c, s := math.Cos(angle), math.Sin(angle)
		return c*v1[0] + s*axis[0], c*v1[1] + s*axis[1], c*v1[2] + s*axis[2]
	default:
		sinOmega := math.Sin(omega)
		w1 := math.Sin((1-t)*omega) / sinOmega
		w2 := math.Sin(t*omega) / sinOmega
		return w1*v1[0] + w2*v2[0], w1*v1[1] + w2*v2[1], w1*v1[2] + w2*v2[2]
	}
}

func splitAntimeridian(pts []Point) [][]Point {
	if len(pts) == 0 {
		return nil
	}
	var segments [][]Point
	cur := []Point{pts[0]}

	for i := 1; i < len(pts); i++ {
		prev := cur[len(cur)-1]
		next := pts[i]
		dlon := next.Lon - prev.Lon

		if math.Abs(dlon) > halfCircleDeg {
			var edgePrev, edgeNext, unwrappedNextLon float64
			if dlon > halfCircleDeg {
				edgePrev = minLongitudeDeg
				edgeNext = maxLongitudeDeg
				unwrappedNextLon = next.Lon - fullCircleDeg
			} else {
				edgePrev = maxLongitudeDeg
				edgeNext = minLongitudeDeg
				unwrappedNextLon = next.Lon + fullCircleDeg
			}
			denom := unwrappedNextLon - prev.Lon
			frac := midpointFraction
			if math.Abs(denom) > interpEpsilon {
				frac = math.Max(0, math.Min(1, (edgePrev-prev.Lon)/denom))
			}
			crossLat := math.Round((prev.Lat+frac*(next.Lat-prev.Lat))*coordRoundFactor) / coordRoundFactor

			cur = append(cur, Point{Lat: crossLat, Lon: edgePrev})
			segments = append(segments, cur)
			cur = []Point{{Lat: crossLat, Lon: edgeNext}, next}
		} else {
			cur = append(cur, next)
		}
	}
	if len(cur) > 0 {
		segments = append(segments, cur)
	}
	return segments
}

func latLonToVec3(lat, lon float64) [3]float64 {
	phi := deg2rad(lat)
	lam := deg2rad(lon)
	cosPhi := math.Cos(phi)
	return [3]float64{
		cosPhi * math.Cos(lam),
		cosPhi * math.Sin(lam),
		math.Sin(phi),
	}
}

func vec3ToLatLon(x, y, z float64) (lat, lon float64) {
	norm := math.Sqrt(x*x + y*y + z*z)
	if norm == 0 {
		return 0, 0
	}
	x /= norm
	y /= norm
	z /= norm
	lat = rad2deg(math.Asin(math.Max(-1, math.Min(1, z))))
	lon = rad2deg(math.Atan2(y, x))
	return lat, normalizeLon(lon)
}

func normalizeLon(lon float64) float64 {
	for lon > maxLongitudeDeg {
		lon -= fullCircleDeg
	}
	for lon < minLongitudeDeg {
		lon += fullCircleDeg
	}
	return lon
}

func deg2rad(d float64) float64 { return d * degToRadFactor }
func rad2deg(r float64) float64 { return r * radToDegFactor }

// HFBandSpec describes an amateur HF band.
type HFBandSpec struct {
	Name      string
	MinKHz    float64
	MaxKHz    float64
	CenterMHz float64
}

var hfBands = []HFBandSpec{
	{Name: "80m", MinKHz: 3500, MaxKHz: 4000, CenterMHz: 3.6},
	{Name: "60m", MinKHz: 5250, MaxKHz: 5450, CenterMHz: 5.35},
	{Name: "40m", MinKHz: 7000, MaxKHz: 7300, CenterMHz: 7.1},
	{Name: "30m", MinKHz: 10100, MaxKHz: 10150, CenterMHz: 10.125},
	{Name: "20m", MinKHz: 14000, MaxKHz: 14350, CenterMHz: 14.15},
	{Name: "17m", MinKHz: 18068, MaxKHz: 18168, CenterMHz: 18.1},
	{Name: "15m", MinKHz: 21000, MaxKHz: 21450, CenterMHz: 21.2},
	{Name: "12m", MinKHz: 24890, MaxKHz: 24990, CenterMHz: 24.94},
	{Name: "10m", MinKHz: 28000, MaxKHz: 29700, CenterMHz: 28.4},
}

// AllHFBands returns the canonical list of HF bands (3-30 MHz).
func AllHFBands() []HFBandSpec {
	out := make([]HFBandSpec, len(hfBands))
	copy(out, hfBands)
	return out
}

// FreqToBand maps a frequency in kHz to its HF band name (e.g. 14074 -> "20m").
func FreqToBand(freqKHz float64) string {
	for _, b := range hfBands {
		if freqKHz >= b.MinKHz && freqKHz <= b.MaxKHz {
			return b.Name
		}
	}
	if freqKHz >= band160mMinKHz && freqKHz <= band160mMaxKHz {
		return "160m"
	}
	return "hf"
}

// BandCenterMHz returns the representative center frequency in MHz for a band.
func BandCenterMHz(band string) float64 {
	bLower := strings.ToLower(strings.TrimSpace(band))
	for _, b := range hfBands {
		if b.Name == bLower {
			return b.CenterMHz
		}
	}
	if bLower == "160m" {
		return band160mCenterMH
	}
	return defaultCenterMHz
}
