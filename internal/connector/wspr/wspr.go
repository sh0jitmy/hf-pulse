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

// Package wspr implements an external spot connector for WSPRnet-compatible feeds.
package wspr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/sh0jitmy/hf-pulse/internal/domain"
	"github.com/sh0jitmy/hf-pulse/internal/platform/config"
	"github.com/sh0jitmy/hf-pulse/internal/platform/ratelimit"
)

// Connector implements contract.Connector for WSPR feeds.
type Connector struct {
	cfg     config.ConnectorConfig
	client  *http.Client
	limiter *ratelimit.RateLimiter
}

// New creates a WSPR connector.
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
		limiter: ratelimit.NewRateLimiter(rps, 2),
	}
}

func (c *Connector) ID() string                    { return "wspr" }
func (c *Connector) SourceType() domain.SourceType { return domain.SourceTypeSpot }
func (c *Connector) Redistributable() bool         { return c.cfg.Redistributable }
func (c *Connector) PollInterval() time.Duration   { return c.cfg.PollInterval }

type wsprRecord struct {
	TXCall     string  `json:"tx_call"`
	RXCall     string  `json:"rx_call"`
	TXGrid     string  `json:"tx_grid"`
	RXGrid     string  `json:"rx_grid"`
	FreqMHz    float64 `json:"freq_mhz"`
	SNR        float64 `json:"snr"`
	PowerW     float64 `json:"power_w"`
	ObservedAt string  `json:"observed_at"`
}

// Fetch retrieves and normalizes WSPR spots.
func (c *Connector) Fetch(ctx context.Context) ([]domain.Observation, error) {
	if !c.cfg.Enabled || c.cfg.Endpoint == "" {
		return nil, nil
	}
	if !c.limiter.Allow() {
		return nil, errors.New("wspr rate limit exceeded")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.Endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("build wspr request: %w", err)
	}
	if c.cfg.UserAgent != "" {
		req.Header.Set("User-Agent", c.cfg.UserAgent)
	}

	resp, err := c.client.Do(req) // #nosec G704 -- operator-configured WSPR endpoint
	if err != nil {
		return nil, fmt.Errorf("fetch wspr: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("wspr status %d", resp.StatusCode)
	}

	var raw []wsprRecord
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, fmt.Errorf("decode wspr json: %w", err)
	}

	now := time.Now().UTC()
	out := make([]domain.Observation, 0, len(raw))
	for _, r := range raw {
		obsAt := now
		if r.ObservedAt != "" {
			if parsed, perr := time.Parse(time.RFC3339, r.ObservedAt); perr == nil {
				obsAt = parsed.UTC()
			}
		}
		o := domain.Observation{
			SourceID:        c.ID(),
			SourceType:      domain.SourceTypeSpot,
			ObservedAt:      obsAt,
			IngestedAt:      now,
			TTLSec:          1800,
			Confidence:      0.92,
			TXCallsign:      r.TXCall,
			RXCallsign:      r.RXCall,
			TXGrid:          r.TXGrid,
			RXGrid:          r.RXGrid,
			FreqKHz:         r.FreqMHz * 1000.0,
			Mode:            "WSPR",
			SNR:             r.SNR,
			PowerW:          r.PowerW,
			Redistributable: c.cfg.Redistributable,
		}
		if err := o.Normalize(now); err == nil {
			out = append(out, o)
		}
	}
	return out, nil
}
