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

package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/sh0jitmy/hf-pulse/internal/domain"
	"github.com/sh0jitmy/hf-pulse/internal/platform/auth"
	"github.com/sh0jitmy/hf-pulse/internal/platform/config"
	"github.com/sh0jitmy/hf-pulse/internal/platform/telemetry"
	"github.com/sh0jitmy/hf-pulse/internal/storage/sqlite"
	"github.com/sh0jitmy/hf-pulse/internal/version"
)

func main() {
	cfg := config.Load()
	logger := telemetry.NewLogger(cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := sqlite.Open(ctx, cfg.OutboxDBPath)
	if err != nil {
		logger.Error("failed to open sdr-agent outbox db", "err", err)
		os.Exit(1)
	}
	defer func() { _ = db.Close() }()

	httpClient := &http.Client{Timeout: 10 * time.Second}
	if cfg.AgentCertFile != "" || cfg.AgentCAFile != "" {
		tlsCfg, terr := auth.BuildClientTLSConfig(cfg.AgentCertFile, cfg.AgentKeyFile, cfg.AgentCAFile)
		if terr != nil {
			logger.Error("failed to build mTLS config", "err", terr)
			os.Exit(1)
		}
		httpClient.Transport = &http.Transport{TLSClientConfig: tlsCfg}
	}

	agent := NewAgent(AgentConfig{
		NodeID:      cfg.AgentNodeID,
		Grid:        cfg.AgentGrid,
		APIEndpoint: cfg.AgentAPIEndpoint,
		BearerToken: cfg.AgentToken,
	}, sqlite.NewOutbox(db), httpClient, logger)

	logger.Info("hf-pulse sdr-agent started",
		"node_id", cfg.AgentNodeID,
		"grid", cfg.AgentGrid,
		"endpoint", cfg.AgentAPIEndpoint,
		"version", version.Version,
	)

	ticker := time.NewTicker(cfg.AgentPushInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			logger.Info("hf-pulse sdr-agent shutting down")
			return
		case <-ticker.C:
			now := time.Now().UTC()
			node := &domain.Node{
				NodeID:          cfg.AgentNodeID,
				SourceType:      domain.SourceTypeSDR,
				Grid:            cfg.AgentGrid,
				Online:          true,
				LastHeartbeatAt: now,
				NoiseFloorDBm:   -118.0,
				OccupancyPct:    12.5,
			}
			obs := domain.Observation{
				SourceID:      cfg.AgentNodeID,
				SourceType:    domain.SourceTypeLocalPresence,
				ObservedAt:    now,
				RXGrid:        cfg.AgentGrid,
				FreqKHz:       14074.0,
				Mode:          "LOCAL",
				SNR:           -10.0,
				LocalPresence: true,
			}
			if rerr := agent.RecordDetection(ctx, obs, node); rerr != nil {
				logger.Warn("enqueue heartbeat failed", "err", rerr)
			}
			if sent, ferr := agent.FlushOnce(ctx, 50); ferr != nil {
				logger.Warn("flush outbox failed", "err", ferr)
			} else if sent > 0 {
				logger.Info("flushed outbox items", "sent", sent)
			}
		}
	}
}
