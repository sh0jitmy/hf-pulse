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

// Command ingestor polls configured external spot and space-weather connectors,
// normalizes records into domain.Observation, and writes to SQLite.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/sh0jitmy/hf-pulse/internal/app/ingest"
	"github.com/sh0jitmy/hf-pulse/internal/connector/noaaswpc"
	"github.com/sh0jitmy/hf-pulse/internal/connector/pskreporter"
	"github.com/sh0jitmy/hf-pulse/internal/connector/rbn"
	"github.com/sh0jitmy/hf-pulse/internal/connector/wspr"
	"github.com/sh0jitmy/hf-pulse/internal/contract"
	"github.com/sh0jitmy/hf-pulse/internal/platform/config"
	"github.com/sh0jitmy/hf-pulse/internal/platform/telemetry"
	"github.com/sh0jitmy/hf-pulse/internal/storage/sqlite"
	"github.com/sh0jitmy/hf-pulse/internal/version"
)

func main() {
	cfg := config.Load()
	logger := telemetry.NewLogger(cfg.LogLevel)
	metrics := telemetry.NewMetrics()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := sqlite.Open(ctx, cfg.DBPath)
	if err != nil {
		logger.Error("failed to open sqlite db", "err", err)
		os.Exit(1)
	}
	defer func() { _ = db.Close() }()

	repo := sqlite.NewRepository(db)

	var connectors []contract.Connector
	if cfg.RBN.Enabled {
		connectors = append(connectors, rbn.New(cfg.RBN, nil))
	}
	if cfg.PSKReporter.Enabled {
		connectors = append(connectors, pskreporter.New(cfg.PSKReporter, nil))
	}
	if cfg.WSPR.Enabled {
		connectors = append(connectors, wspr.New(cfg.WSPR, nil))
	}

	var swConn contract.SpaceWeatherConnector
	if cfg.NOAASWPC.Enabled {
		swConn = noaaswpc.New(cfg.NOAASWPC, nil)
	}

	svc := ingest.NewService(repo, connectors, swConn, logger, metrics)

	logger.Info("hf-pulse ingestor started", "version", version.Version, "connectors", len(connectors))
	svc.PollOnce(ctx)

	pollTicker := time.NewTicker(60 * time.Second)
	defer pollTicker.Stop()
	pruneTicker := time.NewTicker(30 * time.Minute)
	defer pruneTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			logger.Info("hf-pulse ingestor shutting down")
			return
		case <-pollTicker.C:
			svc.PollOnce(ctx)
		case <-pruneTicker.C:
			if deleted, perr := repo.PruneExpired(ctx, time.Now().UTC()); perr != nil {
				logger.Warn("prune expired observations failed", "err", perr)
			} else if deleted > 0 {
				logger.Info("pruned expired observations", "deleted", deleted)
			}
		}
	}
}
