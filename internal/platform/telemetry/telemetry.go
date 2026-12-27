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

// Package telemetry sets up structured logging (log/slog), Prometheus metrics,
// and OpenTelemetry tracing for hf-pulse.
package telemetry

import (
	"log/slog"
	"os"
	"strings"

	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/trace"
)

// Metrics holds Prometheus collectors for NFR observability requirements.
type Metrics struct {
	Registry             *prometheus.Registry
	PredictionDuration   *prometheus.HistogramVec
	UpstreamErrors       *prometheus.CounterVec
	CacheHits            *prometheus.CounterVec
	CacheMisses          *prometheus.CounterVec
	OfflineNodes         prometheus.Gauge
	IngestedObservations *prometheus.CounterVec
}

// NewLogger creates a structured JSON slog.Logger at the requested level.
func NewLogger(level string) *slog.Logger {
	var lvl slog.Level
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		lvl = slog.LevelDebug
	case "warn", "warning":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: lvl}))
}

// NewMetrics creates and registers hf-pulse Prometheus metrics on a dedicated registry.
func NewMetrics() *Metrics {
	reg := prometheus.NewRegistry()
	m := &Metrics{
		Registry: reg,
		PredictionDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: "hf_pulse",
			Name:      "prediction_duration_seconds",
			Help:      "Latency of HF propagation prediction calculations.",
			Buckets:   []float64{0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5},
		}, []string{"model_version"}),
		UpstreamErrors: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "hf_pulse",
			Name:      "upstream_errors_total",
			Help:      "Total upstream connector fetch errors.",
		}, []string{"source_id"}),
		CacheHits: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "hf_pulse",
			Name:      "cache_hits_total",
			Help:      "Total cache hits by cache name.",
		}, []string{"cache"}),
		CacheMisses: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "hf_pulse",
			Name:      "cache_misses_total",
			Help:      "Total cache misses by cache name.",
		}, []string{"cache"}),
		OfflineNodes: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "hf_pulse",
			Name:      "offline_nodes",
			Help:      "Number of currently offline SDR/receiver nodes.",
		}),
		IngestedObservations: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "hf_pulse",
			Name:      "ingested_observations_total",
			Help:      "Total observations ingested by source_id and source_type.",
		}, []string{"source_id", "source_type"}),
	}
	reg.MustRegister(
		m.PredictionDuration,
		m.UpstreamErrors,
		m.CacheHits,
		m.CacheMisses,
		m.OfflineNodes,
		m.IngestedObservations,
	)
	return m
}

// Tracer returns an OpenTelemetry tracer for the given component.
func Tracer(name string) trace.Tracer {
	return otel.Tracer("github.com/sh0jitmy/hf-pulse/" + name)
}
