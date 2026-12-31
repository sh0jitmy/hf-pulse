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

// Command api runs the hf-pulse HTTP REST/SSE API, Map LOD server, and Zero-npm HTMX Radar UI.
package main

import (
	"context"
	"errors"
	"flag"
	"net/http"
	"net/http/pprof"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/sh0jitmy/hf-pulse/internal/api"
	"github.com/sh0jitmy/hf-pulse/internal/app/ingest"
	"github.com/sh0jitmy/hf-pulse/internal/app/mapquery"
	"github.com/sh0jitmy/hf-pulse/internal/app/predict"
	"github.com/sh0jitmy/hf-pulse/internal/app/status"
	"github.com/sh0jitmy/hf-pulse/internal/connector/websdr"
	"github.com/sh0jitmy/hf-pulse/internal/platform/auth"
	"github.com/sh0jitmy/hf-pulse/internal/platform/config"
	"github.com/sh0jitmy/hf-pulse/internal/platform/ratelimit"
	"github.com/sh0jitmy/hf-pulse/internal/platform/telemetry"
	"github.com/sh0jitmy/hf-pulse/internal/storage/sqlite"
	"github.com/sh0jitmy/hf-pulse/internal/storage/tiles"
	"github.com/sh0jitmy/hf-pulse/internal/version"
	"github.com/sh0jitmy/hf-pulse/internal/web"
)

func main() {
	ssgExportDir := flag.String("ssg-export", "", "export standalone HTMX static site to directory and exit")
	flag.Parse()

	cfg := config.Load()
	logger := telemetry.NewLogger(cfg.LogLevel)

	if *ssgExportDir != "" {
		uiSrv, err := web.NewUIServer(web.Dependencies{})
		if err != nil {
			logger.Error("failed to initialize ui server for ssg", "err", err)
			os.Exit(1)
		}
		if err := uiSrv.ExportStaticSite(*ssgExportDir, web.PageData{}); err != nil {
			logger.Error("failed to export static site", "dir", *ssgExportDir, "err", err)
			os.Exit(1)
		}
		logger.Info("exported static site", "dir", *ssgExportDir, "version", version.Version)
		return
	}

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
	predictor := predict.NewHeuristicPredictor()
	predSvc := predict.NewService(repo, predictor, metrics, cfg.StaleAfter)
	websdrChecker := websdr.New(cfg.WebSDREnabled, cfg.WebSDRBaseURL, nil)
	mapSvc := mapquery.NewService(repo, predSvc, websdrChecker, metrics, cfg.StaleAfter)
	statusSvc := status.NewService(repo, predSvc, metrics, cfg.StaleAfter)
	ingestSvc := ingest.NewService(repo, nil, nil, logger, metrics)

	tileStore, terr := tiles.Open(ctx, cfg.TileMBTilesPath, cfg.TileDir)
	if terr != nil {
		logger.Warn("failed to open local tile store; falling back to vector basemap", "err", terr)
	} else if tileStore != nil {
		defer func() { _ = tileStore.Close() }()
	}

	tileURL := cfg.TileURL
	if tileURL == "" && tileStore != nil && tileStore.Enabled() {
		tileURL = "/tiles/{z}/{x}/{y}.png"
	}

	uiSrv, err := web.NewUIServer(web.Dependencies{
		MapQuery:        mapSvc,
		Predict:         predSvc,
		Status:          statusSvc,
		TileURL:         tileURL,
		TileAttribution: cfg.TileAttribution,
		DevDir:          cfg.WebDevDir,
	})
	if err != nil {
		logger.Error("failed to initialize htmx ui server", "err", err)
		os.Exit(1)
	}

	srv := api.NewServer(api.Dependencies{
		MapQuery:  mapSvc,
		Predict:   predSvc,
		Status:    statusSvc,
		Ingest:    ingestSvc,
		WebSDR:    websdrChecker,
		Tiles:     tileStore,
		Auth:      auth.NewAuthenticator(cfg.IngestTokens),
		Limiter:   ratelimit.NewKeyedLimiter(cfg.QueryRatePerSec, cfg.QueryBurst),
		Metrics:   metrics,
		Logger:    logger,
		UIHandler: uiSrv.Handler(),
	})

	httpSrv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// Localhost-only pprof server (network-design rule: never expose pprof publicly).
	var pprofSrv *http.Server
	if cfg.PprofAddr != "" {
		pmux := http.NewServeMux()
		pmux.HandleFunc("/debug/pprof/", pprof.Index)
		pmux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
		pmux.HandleFunc("/debug/pprof/profile", pprof.Profile)
		pmux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
		pmux.HandleFunc("/debug/pprof/trace", pprof.Trace)
		pprofSrv = &http.Server{
			Addr:              cfg.PprofAddr,
			Handler:           pmux,
			ReadHeaderTimeout: 5 * time.Second,
		}
		go func() {
			if perr := pprofSrv.ListenAndServe(); perr != nil && !errors.Is(perr, http.ErrServerClosed) {
				logger.Warn("pprof server stopped", "err", perr)
			}
		}()
	}

	go func() {
		logger.Info("hf-pulse api + htmx radar ui listening", "addr", cfg.ListenAddr, "version", version.Version)
		if serr := httpSrv.ListenAndServe(); serr != nil && !errors.Is(serr, http.ErrServerClosed) {
			logger.Error("http server failed", "err", serr)
			stop()
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down hf-pulse api")
	shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(shutCtx)
	if pprofSrv != nil {
		_ = pprofSrv.Shutdown(shutCtx)
	}
}
