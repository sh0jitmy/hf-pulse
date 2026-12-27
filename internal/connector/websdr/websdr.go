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

// Package websdr provides opt-in, on-demand single WebSDR reference checks (FR-CONN-03).
// It is disabled by default and never participates in continuous background polling.
package websdr

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/sh0jitmy/hf-pulse/internal/domain"
	"github.com/sh0jitmy/hf-pulse/internal/platform/ratelimit"
)

// ErrDisabled is returned when on-demand WebSDR checks are invoked while opt-in is disabled.
var ErrDisabled = errors.New("websdr opt-in is disabled")

// Checker implements contract.WebSDRChecker.
type Checker struct {
	enabled bool
	baseURL string
	client  *http.Client
	limiter *ratelimit.RateLimiter
}

// New creates an opt-in WebSDR checker. When enabled is false, Check returns ErrDisabled.
func New(enabled bool, baseURL string, client *http.Client) *Checker {
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second}
	}
	if strings.TrimSpace(baseURL) == "" {
		baseURL = "http://websdr.ewi.utwente.nl:8901"
	}
	return &Checker{
		enabled: enabled,
		baseURL: strings.TrimRight(baseURL, "/"),
		client:  client,
		limiter: ratelimit.NewRateLimiter(0.2, 1), // strictly single on-demand check
	}
}

func (c *Checker) Enabled() bool { return c.enabled }

// ReferenceURL builds a deep link to tune the WebSDR receiver to freqKHz and mode.
func (c *Checker) ReferenceURL(freqKHz float64, mode string) string {
	m := strings.ToLower(strings.TrimSpace(mode))
	switch m {
	case "cw":
		m = "cw"
	case "lsb":
		m = "lsb"
	default:
		m = "usb"
	}
	u, err := url.Parse(c.baseURL)
	if err != nil {
		return c.baseURL
	}
	q := u.Query()
	q.Set("tune", fmt.Sprintf("%.1f%s", freqKHz, m))
	u.RawQuery = q.Encode()
	return u.String()
}

// Check performs an explicit, single on-demand reachability verification against the configured WebSDR.
func (c *Checker) Check(ctx context.Context, freqKHz float64, mode, grid string) (*domain.Observation, error) {
	if !c.enabled {
		return nil, ErrDisabled
	}
	if !c.limiter.Allow() {
		return nil, errors.New("websdr on-demand rate limit exceeded")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodHead, c.baseURL, nil)
	if err != nil {
		return nil, fmt.Errorf("build websdr check: %w", err)
	}
	resp, err := c.client.Do(req) // #nosec G704 -- operator-configured opt-in WebSDR URL
	if err != nil {
		return nil, fmt.Errorf("websdr check failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	now := time.Now().UTC()
	obs := &domain.Observation{
		SourceID:        "websdr-ondemand",
		SourceType:      domain.SourceTypeWebSDR,
		ObservedAt:      now,
		IngestedAt:      now,
		TTLSec:          180,
		Confidence:      0.65,
		RXGrid:          grid,
		FreqKHz:         freqKHz,
		Mode:            mode,
		SNR:             0,
		Redistributable: false,
	}
	if err := obs.Normalize(now); err != nil {
		return nil, err
	}
	return obs, nil
}
