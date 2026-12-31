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
// geospatial/ionospheric calculations with zero external I/O dependencies.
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

const (
	// Observation defaults and clock-skew thresholds.
	DefaultObservationTTLSec  = 900 // 15 minutes
	DefaultSpaceWeatherTTLSec = 1800
	defaultSpotConfidence     = 0.85
	localPresenceConfidence   = 0.50
	maxConfidence             = 1.0
	freqHashRoundScale        = 10.0 // 0.1 kHz precision for idempotency hash
	maxFutureClockSkew        = 2 * time.Minute
	maxPastHeartbeatSkew      = 15 * time.Minute

	// Conservative fallback space weather values (quiet mid-cycle baseline).
	DefaultFallbackSFI    = 120.0
	DefaultFallbackSSN    = 70.0
	DefaultFallbackKIndex = 2.0
	DefaultFallbackAIndex = 8.0

	// Supported radar time window durations.
	Window5m  = 5 * time.Minute
	Window15m = 15 * time.Minute
	Window60m = 60 * time.Minute
	Window24h = 24 * time.Hour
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
	freqRounded := math.Round(freqKHz*freqHashRoundScale) / freqHashRoundScale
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

	// LocationZone uses the 4-character Maidenhead grid square (field + square, ~110x220 km)
	// so observations can be spatially grouped without exposing precise station coordinates.
	if o.LocationZone == "" {
		switch {
		case len(o.RXGrid) >= Grid4Length:
			o.LocationZone = o.RXGrid[:Grid4Length]
		case len(o.TXGrid) >= Grid4Length:
			o.LocationZone = o.TXGrid[:Grid4Length]
		default:
			o.LocationZone = "GLOBAL"
		}
	}

	if o.TTLSec <= 0 {
		o.TTLSec = DefaultObservationTTLSec
	}
	if o.Confidence <= 0 {
		if o.SourceType == SourceTypeLocalPresence || o.LocalPresence {
			o.Confidence = localPresenceConfidence
		} else {
			o.Confidence = defaultSpotConfidence
		}
	}
	if o.Confidence > maxConfidence {
		o.Confidence = maxConfidence
	}

	// Clock skew detection: flag observations timestamped significantly in the future.
	if o.ObservedAt.Sub(o.IngestedAt) > maxFutureClockSkew {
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

// NormalizeBatch applies default source metadata and Normalize to each observation,
// returning valid observations and the newest ObservedAt timestamp.
func NormalizeBatch(obs []Observation, defaultSourceID string, defaultSourceType SourceType, now time.Time) (valid []Observation, latest time.Time) {
	valid = make([]Observation, 0, len(obs))
	latest = now.UTC()
	for i := range obs {
		o := obs[i]
		if o.SourceID == "" {
			o.SourceID = defaultSourceID
		}
		if o.LocalPresence {
			o.SourceType = SourceTypeLocalPresence
		} else if o.SourceType == "" {
			o.SourceType = defaultSourceType
		}
		if err := o.Normalize(now); err != nil {
			continue
		}
		if len(valid) == 0 || o.ObservedAt.After(latest) {
			latest = o.ObservedAt
		}
		valid = append(valid, o)
	}
	return valid, latest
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

// Normalize validates the node, detects NTP clock skew on its heartbeat,
// and snaps coordinates to the Maidenhead grid center for privacy (UI-LOD-03).
func (n *Node) Normalize(now time.Time) error {
	if strings.TrimSpace(n.NodeID) == "" {
		return errors.New("node.node_id is required")
	}
	if n.SourceType == "" {
		n.SourceType = SourceTypeSDR
	}
	if n.LastHeartbeatAt.IsZero() {
		n.LastHeartbeatAt = now.UTC()
	} else {
		n.LastHeartbeatAt = n.LastHeartbeatAt.UTC()
	}

	if n.LastHeartbeatAt.Sub(now.UTC()) > maxFutureClockSkew || now.UTC().Sub(n.LastHeartbeatAt) > maxPastHeartbeatSkew {
		n.ClockSkewSuspect = true
	}

	if n.Grid != "" {
		if lat, lon, err := GridToLatLon(n.Grid); err == nil {
			n.Lat = lat
			n.Lon = lon
			if norm, nerr := NormalizeGrid(n.Grid); nerr == nil {
				n.Grid = norm
			}
		}
	}
	return nil
}

// PredictionRequest specifies inputs for HF propagation prediction (FR-PRED-01).
type PredictionRequest struct {
	TXGrid         string    `json:"tx_grid,omitempty"`
	TXLat          float64   `json:"tx_lat,omitempty"`
	TXLon          float64   `json:"tx_lon,omitempty"`
	RXGrid         string    `json:"rx_grid,omitempty"`
	RXLat          float64   `json:"rx_lat,omitempty"`
	RXLon          float64   `json:"rx_lon,omitempty"`
	Time           time.Time `json:"time"`
	PowerW         float64   `json:"power_w"`
	Antenna        string    `json:"antenna"`
	AntennaHeightM float64   `json:"antenna_height_m,omitempty"`
	AttenuationDB  float64   `json:"attenuation_db,omitempty"`
	BandwidthHz    float64   `json:"bandwidth_hz,omitempty"`
	TargetFreqKHz  float64   `json:"target_freq_khz,omitempty"`
}

// BandPrediction holds per-band propagation estimates including RF power/field strength metrics.
type BandPrediction struct {
	Band               string  `json:"band"`
	FreqMHz            float64 `json:"freq_mhz"`
	SNR                float64 `json:"snr"`
	CNdB               float64 `json:"cn_db"`
	FieldStrengthDBuVm float64 `json:"field_strength_dbuvm"`
	RxPowerDBm         float64 `json:"rx_power_dbm"`
	NoiseFloorDBm      float64 `json:"noise_floor_dbm"`
	SMeter             string  `json:"s_meter"`
	Confidence         float64 `json:"confidence"`
	ReliabilityPct     int     `json:"reliability_pct"`
	EstThroughputKbps  float64 `json:"est_throughput_kbps,omitempty"`
	HeightGainDB       float64 `json:"height_gain_db,omitempty"`
	MUF                float64 `json:"muf"`
	LUF                float64 `json:"luf"`
	MultipathDelayMS   float64 `json:"multipath_delay_ms"`
	Open               bool    `json:"open"`
}

// BandRecommendation highlights the optimal HF band for the requested link and equipment.
type BandRecommendation struct {
	Band              string  `json:"band"`
	FreqMHz           float64 `json:"freq_mhz"`
	ReliabilityPct    int     `json:"reliability_pct"`
	SNR               float64 `json:"snr"`
	CNdB              float64 `json:"cn_db"`
	SMeter            string  `json:"s_meter"`
	EstThroughputKbps float64 `json:"est_throughput_kbps,omitempty"`
	Reason            string  `json:"reason"`
}

// PredictionResult is the model output returned separately from factual observations (FR-STATUS-02).
type PredictionResult struct {
	SourceType     SourceType          `json:"source_type"`
	ModelVersion   string              `json:"model_version"`
	TXGrid         string              `json:"tx_grid"`
	RXGrid         string              `json:"rx_grid"`
	DistanceKM     float64             `json:"distance_km"`
	BearingDeg     float64             `json:"bearing_deg"`
	BandwidthHz    float64             `json:"bandwidth_hz"`
	AntennaHeightM float64             `json:"antenna_height_m"`
	AttenuationDB  float64             `json:"attenuation_db"`
	MUF            float64             `json:"muf"`
	LUF            float64             `json:"luf"`
	OptimalBand    *BandRecommendation `json:"optimal_band,omitempty"`
	CustomFreqEval *BandPrediction     `json:"custom_freq_eval,omitempty"`
	Bands          []BandPrediction    `json:"bands"`
	SpaceWeather   SpaceWeather        `json:"space_weather"`
	GeneratedAt    time.Time           `json:"generated_at"`
}

// MobileStation represents a mobile or portable HF station with configurable RF equipment.
type MobileStation struct {
	ID             string    `json:"id"`
	Callsign       string    `json:"callsign"`
	Name           string    `json:"name"`
	VehicleType    string    `json:"vehicle_type"` // vehicle, maritime, portable, aero
	Grid           string    `json:"grid"`
	Lat            float64   `json:"lat"`
	Lon            float64   `json:"lon"`
	TargetGrid     string    `json:"target_grid"`
	FreqKHz        float64   `json:"freq_khz"`
	PowerW         float64   `json:"power_w"`
	Antenna        string    `json:"antenna"`
	AntennaHeightM float64   `json:"antenna_height_m"`
	AttenuationDB  float64   `json:"attenuation_db"`
	Mode           string    `json:"mode"`
	BandwidthHz    float64   `json:"bandwidth_hz"`
	HeadingDeg     float64   `json:"heading_deg,omitempty"`
	SpeedKmh       float64   `json:"speed_kmh,omitempty"`
	Locked         bool      `json:"locked,omitempty"`
	UpdatedAt      time.Time `json:"updated_at"`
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
	return lon >= b.MinLon || lon <= b.MaxLon
}

// ParseWindow parses supported radar time window strings ("5m", "15m", "60m", "24h").
func ParseWindow(w string) (time.Duration, error) {
	switch strings.ToLower(strings.TrimSpace(w)) {
	case "", "15m":
		return Window15m, nil
	case "5m":
		return Window5m, nil
	case "60m", "1h":
		return Window60m, nil
	case "24h":
		return Window24h, nil
	default:
		return 0, fmt.Errorf("unsupported window %q (allowed: 5m, 15m, 60m, 24h)", w)
	}
}
