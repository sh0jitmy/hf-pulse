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

// Package domain defines core HF propagation and observation types and pure
// geospatial calculations with zero external I/O dependencies.
package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

// SourceType distinguishes factual observations from model predictions.
type SourceType string

const (
	SourceTypeSpot          SourceType = "spot"
	SourceTypeSDR           SourceType = "sdr"
	SourceTypeWebSDR        SourceType = "websdr"
	SourceTypeModel         SourceType = "model"
	SourceTypeLocalPresence SourceType = "local_presence"
)

// IsFact returns true when the source type represents an observed measurement rather than a model estimate.
func (s SourceType) IsFact() bool {
	return s == SourceTypeSpot || s == SourceTypeSDR || s == SourceTypeWebSDR || s == SourceTypeLocalPresence
}

// Valid returns true if s is a recognized SourceType.
func (s SourceType) Valid() bool {
	switch s {
	case SourceTypeSpot, SourceTypeSDR, SourceTypeWebSDR, SourceTypeModel, SourceTypeLocalPresence:
		return true
	default:
		return false
	}
}

// Observation is the normalized record for all ingested RF observations (FR-CONN-01).
type Observation struct {
	SourceID         string     `json:"source_id"`
	EventHash        string     `json:"event_hash"`
	LocationZone     string     `json:"location_zone"`
	SourceType       SourceType `json:"source_type"`
	ObservedAt       time.Time  `json:"observed_at"`
	IngestedAt       time.Time  `json:"ingested_at"`
	TTLSec           int        `json:"ttl_sec"`
	Confidence       float64    `json:"confidence"`
	TXCallsign       string     `json:"tx_callsign,omitempty"`
	RXCallsign       string     `json:"rx_callsign,omitempty"`
	TXGrid           string     `json:"tx_grid"`
	RXGrid           string     `json:"rx_grid"`
	FreqKHz          float64    `json:"freq_khz"`
	Band             string     `json:"band"`
	Mode             string     `json:"mode"`
	SNR              float64    `json:"snr"`
	PowerW           float64    `json:"power_w,omitempty"`
	LocalPresence    bool       `json:"local_presence,omitempty"`
	ClockSkewSuspect bool       `json:"clock_skew_suspect,omitempty"`
	Redistributable  bool       `json:"redistributable"`
}

// ComputeEventHash returns a deterministic SHA-256 hex digest identifying an observation
// for idempotency keyed by (source_id, event_hash).
func ComputeEventHash(sourceID, txCall, rxCall, txGrid, rxGrid, band, mode string, freqKHz float64, observedAt time.Time) string {
	// Truncate observedAt to second precision so re-delivered events match deterministically.
	ts := observedAt.UTC().Truncate(time.Second).Format(time.RFC3339)
	freqRounded := math.Round(freqKHz*10) / 10
	raw := fmt.Sprintf("%s|%s|%s|%s|%s|%s|%s|%.1f|%s",
		strings.TrimSpace(sourceID),
		strings.ToUpper(strings.TrimSpace(txCall)),
		strings.ToUpper(strings.TrimSpace(rxCall)),
		strings.ToUpper(strings.TrimSpace(txGrid)),
		strings.ToUpper(strings.TrimSpace(rxGrid)),
		strings.ToLower(strings.TrimSpace(band)),
		strings.ToUpper(strings.TrimSpace(mode)),
		freqRounded,
		ts,
	)
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// Normalize fills derived fields (Band, LocationZone, EventHash, TTLSec, Confidence)
// and validates core invariants.
func (o *Observation) Normalize(now time.Time) error {
	if strings.TrimSpace(o.SourceID) == "" {
		return errors.New("source_id is required")
	}
	if !o.SourceType.Valid() {
		return fmt.Errorf("invalid source_type: %q", o.SourceType)
	}
	if o.ObservedAt.IsZero() {
		return errors.New("observed_at is required")
	}
	o.ObservedAt = o.ObservedAt.UTC()
	if o.IngestedAt.IsZero() {
		o.IngestedAt = now.UTC()
	} else {
		o.IngestedAt = o.IngestedAt.UTC()
	}

	o.TXCallsign = strings.ToUpper(strings.TrimSpace(o.TXCallsign))
	o.RXCallsign = strings.ToUpper(strings.TrimSpace(o.RXCallsign))
	o.Mode = strings.ToUpper(strings.TrimSpace(o.Mode))
	if o.Mode == "" {
		if o.LocalPresence {
			o.Mode = "LOCAL"
		} else {
			o.Mode = "UNKNOWN"
		}
	}

	if o.TXGrid != "" {
		if g, err := NormalizeGrid(o.TXGrid); err == nil {
			o.TXGrid = g
		}
	}
	if o.RXGrid != "" {
		if g, err := NormalizeGrid(o.RXGrid); err == nil {
			o.RXGrid = g
		}
	}

	if o.Band == "" && o.FreqKHz > 0 {
		o.Band = FreqToBand(o.FreqKHz)
	}
	o.Band = strings.ToLower(strings.TrimSpace(o.Band))

	if o.LocationZone == "" {
		switch {
		case len(o.RXGrid) >= 4:
			o.LocationZone = o.RXGrid[:4]
		case len(o.TXGrid) >= 4:
			o.LocationZone = o.TXGrid[:4]
		default:
			o.LocationZone = "GLOBAL"
		}
	}

	if o.TTLSec <= 0 {
		o.TTLSec = 900 // 15 minutes default
	}
	if o.Confidence <= 0 {
		if o.SourceType == SourceTypeLocalPresence || o.LocalPresence {
			o.Confidence = 0.5
		} else {
			o.Confidence = 0.85
		}
	}
	if o.Confidence > 1.0 {
		o.Confidence = 1.0
	}

	// Clock skew detection: if observed_at is more than 2 minutes in the future or 15 minutes skewed on real-time SDR push.
	const maxFutureSkew = 2 * time.Minute
	if o.ObservedAt.Sub(o.IngestedAt) > maxFutureSkew {
		o.ClockSkewSuspect = true
	}

	if o.EventHash == "" {
		o.EventHash = ComputeEventHash(
			o.SourceID, o.TXCallsign, o.RXCallsign,
			o.TXGrid, o.RXGrid, o.Band, o.Mode,
			o.FreqKHz, o.ObservedAt,
		)
	}
	return nil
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
		SFI:        120,
		SSN:        70,
		KIndex:     2.0,
		AIndex:     8.0,
		StormAlert: "none",
		ObservedAt: now.UTC(),
		TTLSec:     1800,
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
		ttl = 1800
	}
	return now.UTC().Sub(sw.ObservedAt.UTC()) > time.Duration(ttl)*time.Second
}

// Node represents a receiver node (SDR agent, WebSDR reference, or spotter) on the map.
type Node struct {
	NodeID           string            `json:"node_id"`
	SourceType       SourceType        `json:"source_type"`
	Grid             string            `json:"grid"`
	Lat              float64           `json:"lat"`
	Lon              float64           `json:"lon"`
	Online           bool              `json:"online"`
	LastHeartbeatAt  time.Time         `json:"last_heartbeat_at"`
	NoiseFloorDBm    float64           `json:"noise_floor_dbm"`
	OccupancyPct     float64           `json:"occupancy_pct"`
	ClockSkewSuspect bool              `json:"clock_skew_suspect"`
	WebSDRURL        string            `json:"websdr_url,omitempty"`
	Metadata         map[string]string `json:"metadata,omitempty"`
}

// PredictionRequest specifies inputs for HF propagation prediction (FR-PRED-01).
type PredictionRequest struct {
	TXGrid  string    `json:"tx_grid,omitempty"`
	TXLat   float64   `json:"tx_lat,omitempty"`
	TXLon   float64   `json:"tx_lon,omitempty"`
	RXGrid  string    `json:"rx_grid,omitempty"`
	RXLat   float64   `json:"rx_lat,omitempty"`
	RXLon   float64   `json:"rx_lon,omitempty"`
	Time    time.Time `json:"time"`
	PowerW  float64   `json:"power_w"`
	Antenna string    `json:"antenna"`
}

// BandPrediction holds per-band propagation estimates.
type BandPrediction struct {
	Band             string  `json:"band"`
	FreqMHz          float64 `json:"freq_mhz"`
	SNR              float64 `json:"snr"`
	Confidence       float64 `json:"confidence"`
	MUF              float64 `json:"muf"`
	LUF              float64 `json:"luf"`
	MultipathDelayMS float64 `json:"multipath_delay_ms"`
	Open             bool    `json:"open"`
}

// PredictionResult is the model output returned separately from factual observations (FR-STATUS-02).
type PredictionResult struct {
	SourceType   SourceType       `json:"source_type"`
	ModelVersion string           `json:"model_version"`
	TXGrid       string           `json:"tx_grid"`
	RXGrid       string           `json:"rx_grid"`
	DistanceKM   float64          `json:"distance_km"`
	BearingDeg   float64          `json:"bearing_deg"`
	MUF          float64          `json:"muf"`
	LUF          float64          `json:"luf"`
	Bands        []BandPrediction `json:"bands"`
	SpaceWeather SpaceWeather     `json:"space_weather"`
	GeneratedAt  time.Time        `json:"generated_at"`
}

// ResponseMeta is the mandatory metadata block included in all API responses.
type ResponseMeta struct {
	Degraded    bool             `json:"degraded"`
	GeneratedAt time.Time        `json:"generated_at"`
	SourceAges  map[string]int64 `json:"source_ages"`
}

// Point represents a WGS84 latitude/longitude coordinate in degrees.
type Point struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

// BBox represents a geographic bounding box.
type BBox struct {
	MinLat float64
	MinLon float64
	MaxLat float64
	MaxLon float64
	Valid  bool
}

// Contains reports whether (lat, lon) lies within the bounding box, handling antimeridian wrap.
func (b BBox) Contains(lat, lon float64) bool {
	if !b.Valid {
		return true
	}
	if lat < b.MinLat || lat > b.MaxLat {
		return false
	}
	if b.MinLon <= b.MaxLon {
		return lon >= b.MinLon && lon <= b.MaxLon
	}
	// Wrapped across ±180°
	return lon >= b.MinLon || lon <= b.MaxLon
}

// ParseWindow parses supported radar time window strings ("5m", "15m", "60m", "24h").
func ParseWindow(w string) (time.Duration, error) {
	switch strings.ToLower(strings.TrimSpace(w)) {
	case "", "15m":
		return 15 * time.Minute, nil
	case "5m":
		return 5 * time.Minute, nil
	case "60m", "1h":
		return 60 * time.Minute, nil
	case "24h":
		return 24 * time.Hour, nil
	default:
		return 0, fmt.Errorf("unsupported window %q (allowed: 5m, 15m, 60m, 24h)", w)
	}
}
