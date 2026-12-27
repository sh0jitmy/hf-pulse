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

// Package noaaswpc fetches solar flux and geomagnetic indices from NOAA SWPC.
package noaaswpc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/sh0jitmy/hf-pulse/internal/domain"
	"github.com/sh0jitmy/hf-pulse/internal/platform/config"
	"github.com/sh0jitmy/hf-pulse/internal/platform/ratelimit"
)

const (
	defaultHTTPTimeout   = 10 * time.Second
	defaultPermitsPerSec = 0.1
	defaultBurstPermits  = 2
	secondsPerMinute     = 60.0
	noaaLegacyTimeLayout = "2006-01-02 15:04:05"
)

// Connector implements contract.SpaceWeatherConnector for NOAA SWPC.
type Connector struct {
	cfg     config.ConnectorConfig
	client  *http.Client
	limiter *ratelimit.RateLimiter
}

// New creates a NOAA SWPC connector.
func New(cfg config.ConnectorConfig, client *http.Client) *Connector {
	if client == nil {
		client = &http.Client{Timeout: defaultHTTPTimeout}
	}
	rps := cfg.RateLimitPerMin / secondsPerMinute
	if rps <= 0 {
		rps = defaultPermitsPerSec
	}
	return &Connector{
		cfg:     cfg,
		client:  client,
		limiter: ratelimit.NewRateLimiter(rps, defaultBurstPermits),
	}
}

func (c *Connector) ID() string                  { return "noaa-swpc" }
func (c *Connector) PollInterval() time.Duration { return c.cfg.PollInterval }

type fluxPayload struct {
	Flux      string `json:"Flux"`
	TimeStamp string `json:"TimeStamp"`
	SSN       string `json:"SSN,omitempty"`
	KIndex    string `json:"KIndex,omitempty"`
	AIndex    string `json:"AIndex,omitempty"`
	Storm     string `json:"StormAlert,omitempty"`
}

// FetchSpaceWeather queries the configured NOAA SWPC endpoint and parses solar/geomagnetic metrics.
func (c *Connector) FetchSpaceWeather(ctx context.Context) (domain.SpaceWeather, error) {
	if !c.cfg.Enabled {
		return domain.SpaceWeather{}, errors.New("noaa-swpc connector is disabled")
	}
	if c.cfg.Endpoint == "" {
		return domain.SpaceWeather{}, errors.New("noaa-swpc endpoint not configured")
	}
	if !c.limiter.Allow() {
		return domain.SpaceWeather{}, errors.New("noaa-swpc rate limit exceeded")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.Endpoint, nil)
	if err != nil {
		return domain.SpaceWeather{}, fmt.Errorf("build noaa request: %w", err)
	}
	if c.cfg.UserAgent != "" {
		req.Header.Set("User-Agent", c.cfg.UserAgent)
	}

	resp, err := c.client.Do(req) // #nosec G704 -- operator-configured NOAA SWPC endpoint
	if err != nil {
		return domain.SpaceWeather{}, fmt.Errorf("fetch noaa-swpc: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return domain.SpaceWeather{}, fmt.Errorf("noaa-swpc status %d", resp.StatusCode)
	}

	var p fluxPayload
	if derr := json.NewDecoder(resp.Body).Decode(&p); derr != nil {
		return domain.SpaceWeather{}, fmt.Errorf("decode noaa-swpc json: %w", derr)
	}

	return parseSpaceWeatherPayload(p, c.ID(), time.Now().UTC()), nil
}

func parseSpaceWeatherPayload(p fluxPayload, sourceID string, now time.Time) domain.SpaceWeather {
	sfi, err := strconv.ParseFloat(p.Flux, 64)
	if err != nil || sfi <= 0 {
		sfi = domain.DefaultFallbackSFI
	}
	ssn, _ := strconv.ParseFloat(p.SSN, 64)
	if ssn <= 0 {
		ssn = domain.EstimateSSNFromSFI(sfi)
	}
	kp, _ := strconv.ParseFloat(p.KIndex, 64)
	ap, _ := strconv.ParseFloat(p.AIndex, 64)
	if ap <= 0 {
		ap = domain.EstimateAIndexFromKp(kp)
	}
	storm := p.Storm
	if storm == "" {
		storm = domain.ClassifyGeomagneticStorm(kp)
	}

	return domain.SpaceWeather{
		SourceID:   sourceID,
		SFI:        sfi,
		SSN:        ssn,
		KIndex:     kp,
		AIndex:     ap,
		StormAlert: storm,
		ObservedAt: parseNOAATimestamp(p.TimeStamp, now),
		TTLSec:     domain.DefaultSpaceWeatherTTLSec,
		Stale:      false,
	}
}

func parseNOAATimestamp(raw string, fallback time.Time) time.Time {
	if raw == "" {
		return fallback.UTC()
	}
	for _, layout := range []string{time.RFC3339, noaaLegacyTimeLayout} {
		if parsed, err := time.Parse(layout, raw); err == nil {
			return parsed.UTC()
		}
	}
	return fallback.UTC()
}
