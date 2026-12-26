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

// Connector implements contract.SpaceWeatherConnector for NOAA SWPC.
type Connector struct {
	cfg     config.ConnectorConfig
	client  *http.Client
	limiter *ratelimit.Bucket
}

// New creates a NOAA SWPC connector.
func New(cfg config.ConnectorConfig, client *http.Client) *Connector {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	rps := cfg.RateLimitPerMin / 60.0
	if rps <= 0 {
		rps = 0.1
	}
	return &Connector{
		cfg:     cfg,
		client:  client,
		limiter: ratelimit.NewBucket(rps, 2),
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

	sfi, err := strconv.ParseFloat(p.Flux, 64)
	if err != nil || sfi <= 0 {
		sfi = 120
	}
	ssn, _ := strconv.ParseFloat(p.SSN, 64)
	if ssn <= 0 {
		ssn = (sfi - 60) * 1.1
		if ssn < 0 {
			ssn = 0
		}
	}
	kp, _ := strconv.ParseFloat(p.KIndex, 64)
	ap, _ := strconv.ParseFloat(p.AIndex, 64)
	if ap <= 0 {
		ap = kp * 4
	}
	storm := p.Storm
	if storm == "" {
		switch {
		case kp >= 7:
			storm = "G3"
		case kp >= 6:
			storm = "G2"
		case kp >= 5:
			storm = "G1"
		default:
			storm = "none"
		}
	}

	obsAt := time.Now().UTC()
	if p.TimeStamp != "" {
		for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05"} {
			if parsed, perr := time.Parse(layout, p.TimeStamp); perr == nil {
				obsAt = parsed.UTC()
				break
			}
		}
	}

	return domain.SpaceWeather{
		SourceID:   c.ID(),
		SFI:        sfi,
		SSN:        ssn,
		KIndex:     kp,
		AIndex:     ap,
		StormAlert: storm,
		ObservedAt: obsAt,
		TTLSec:     1800,
		Stale:      false,
	}, nil
}
