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

// Package config loads typed configuration for hf-pulse binaries from environment variables.
package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// ConnectorConfig holds external connector policy settings (FR-CONN-02).
type ConnectorConfig struct {
	Enabled         bool
	Endpoint        string
	PollInterval    time.Duration
	UserAgent       string
	MaxBackoff      time.Duration
	Redistributable bool
	RateLimitPerMin float64
}

// Config aggregates runtime configuration across api, ingestor, and sdr-agent.
type Config struct {
	ListenAddr       string
	PprofAddr        string
	DBPath           string
	OutboxDBPath     string
	LogLevel         string
	StaleAfter       time.Duration
	QueryRatePerSec  float64
	QueryBurst       int
	IngestTokens     map[string]string // token -> role
	MTLSClientCAFile string
	WebSDREnabled    bool
	WebSDRBaseURL    string
	TileURL          string
	TileAttribution  string
	TileMBTilesPath  string
	TileDir          string
	WebDevDir        string

	// Connectors
	NOAASWPC    ConnectorConfig
	RBN         ConnectorConfig
	PSKReporter ConnectorConfig
	WSPR        ConnectorConfig

	// SDR Agent settings
	AgentNodeID       string
	AgentGrid         string
	AgentAPIEndpoint  string
	AgentToken        string
	AgentPushInterval time.Duration
	AgentCertFile     string
	AgentKeyFile      string
	AgentCAFile       string
}

// Load reads Config from environment variables with safe defaults.
func Load() Config {
	ua := getEnv("HF_PULSE_USER_AGENT", "hf-pulse/0.1 (+https://github.com/sh0jitmy/hf-pulse)")
	tokens := parseTokens(getEnv("HF_PULSE_INGEST_TOKENS", "dev-sdr-token:ingest:sdr"))

	return Config{
		ListenAddr:       getEnv("HF_PULSE_LISTEN_ADDR", ":8080"),
		PprofAddr:        getEnv("HF_PULSE_PPROF_ADDR", "127.0.0.1:6060"),
		DBPath:           getEnv("HF_PULSE_DB_PATH", "hf_pulse.db"),
		OutboxDBPath:     getEnv("HF_PULSE_OUTBOX_DB_PATH", "sdr_outbox.db"),
		LogLevel:         getEnv("HF_PULSE_LOG_LEVEL", "info"),
		StaleAfter:       getDuration("HF_PULSE_STALE_AFTER", 10*time.Minute),
		QueryRatePerSec:  getFloat("HF_PULSE_QUERY_RATE_PER_SEC", 20.0),
		QueryBurst:       getInt("HF_PULSE_QUERY_BURST", 40),
		IngestTokens:     tokens,
		MTLSClientCAFile: os.Getenv("HF_PULSE_MTLS_CLIENT_CA"),
		WebSDREnabled:    getBool("HF_PULSE_WEBSDR_ENABLED", false), // Opt-in, disabled by default (FR-CONN-03)
		WebSDRBaseURL:    getEnv("HF_PULSE_WEBSDR_BASE_URL", "http://websdr.ewi.utwente.nl:8901"),
		TileURL:          os.Getenv("HF_PULSE_TILE_URL"),
		TileAttribution:  os.Getenv("HF_PULSE_TILE_ATTRIBUTION"),
		TileMBTilesPath:  os.Getenv("HF_PULSE_TILE_MBTILES"),
		TileDir:          os.Getenv("HF_PULSE_TILE_DIR"),
		WebDevDir:        os.Getenv("HF_PULSE_WEB_DEV_DIR"),

		NOAASWPC: ConnectorConfig{
			Enabled:         getBool("HF_PULSE_NOAA_ENABLED", true),
			Endpoint:        getEnv("HF_PULSE_NOAA_ENDPOINT", "https://services.swpc.noaa.gov/products/summary/10cm-flux.json"),
			PollInterval:    getDuration("HF_PULSE_NOAA_POLL_INTERVAL", 10*time.Minute),
			UserAgent:       ua,
			MaxBackoff:      15 * time.Minute,
			Redistributable: true,
			RateLimitPerMin: 6,
		},
		RBN: ConnectorConfig{
			Enabled:         getBool("HF_PULSE_RBN_ENABLED", true),
			Endpoint:        getEnv("HF_PULSE_RBN_ENDPOINT", ""),
			PollInterval:    getDuration("HF_PULSE_RBN_POLL_INTERVAL", 60*time.Second),
			UserAgent:       ua,
			MaxBackoff:      10 * time.Minute,
			Redistributable: getBool("HF_PULSE_RBN_REDISTRIBUTABLE", true),
			RateLimitPerMin: 10,
		},
		PSKReporter: ConnectorConfig{
			Enabled:         getBool("HF_PULSE_PSK_ENABLED", true),
			Endpoint:        getEnv("HF_PULSE_PSK_ENDPOINT", ""),
			PollInterval:    getDuration("HF_PULSE_PSK_POLL_INTERVAL", 5*time.Minute),
			UserAgent:       ua,
			MaxBackoff:      15 * time.Minute,
			Redistributable: getBool("HF_PULSE_PSK_REDISTRIBUTABLE", false),
			RateLimitPerMin: 2,
		},
		WSPR: ConnectorConfig{
			Enabled:         getBool("HF_PULSE_WSPR_ENABLED", true),
			Endpoint:        getEnv("HF_PULSE_WSPR_ENDPOINT", ""),
			PollInterval:    getDuration("HF_PULSE_WSPR_POLL_INTERVAL", 2*time.Minute),
			UserAgent:       ua,
			MaxBackoff:      10 * time.Minute,
			Redistributable: getBool("HF_PULSE_WSPR_REDISTRIBUTABLE", true),
			RateLimitPerMin: 6,
		},

		AgentNodeID:       getEnv("HF_PULSE_AGENT_NODE_ID", "sdr-node-01"),
		AgentGrid:         getEnv("HF_PULSE_AGENT_GRID", "PM95"),
		AgentAPIEndpoint:  getEnv("HF_PULSE_AGENT_API_ENDPOINT", "http://127.0.0.1:8080/v1/ingest/sdr"),
		AgentToken:        getEnv("HF_PULSE_AGENT_TOKEN", "dev-sdr-token"),
		AgentPushInterval: getDuration("HF_PULSE_AGENT_PUSH_INTERVAL", 15*time.Second),
		AgentCertFile:     os.Getenv("HF_PULSE_AGENT_CERT_FILE"),
		AgentKeyFile:      os.Getenv("HF_PULSE_AGENT_KEY_FILE"),
		AgentCAFile:       os.Getenv("HF_PULSE_AGENT_CA_FILE"),
	}
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func getBool(key string, fallback bool) bool {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return b
}

func getInt(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func getFloat(key string, fallback float64) float64 {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return fallback
	}
	return f
}

func getDuration(key string, fallback time.Duration) time.Duration {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return fallback
	}
	return d
}

// parseTokens parses "token1:role1,token2:role2" into a map.
func parseTokens(raw string) map[string]string {
	out := make(map[string]string)
	for _, entry := range strings.Split(raw, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		tok, role, ok := strings.Cut(entry, ":")
		if !ok {
			out[tok] = "ingest:sdr"
			continue
		}
		out[strings.TrimSpace(tok)] = strings.TrimSpace(role)
	}
	return out
}
