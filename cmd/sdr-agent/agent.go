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

// Command sdr-agent is the Append-ready on-prem SDR agent that buffers
// detections/heartbeats in a local SQLite Outbox and pushes them over
// outbound HTTPS/mTLS or Bearer token to cmd/api (FR-SDR-01..03).
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/sh0jitmy/hf-pulse/internal/app/ingest"
	"github.com/sh0jitmy/hf-pulse/internal/contract"
	"github.com/sh0jitmy/hf-pulse/internal/domain"
)

// AgentConfig configures the SDR agent runtime.
type AgentConfig struct {
	NodeID      string
	Grid        string
	APIEndpoint string
	BearerToken string
}

// Agent queues local SDR observations/heartbeats in SQLite Outbox and flushes them to cmd/api.
type Agent struct {
	cfg    AgentConfig
	outbox contract.OutboxStore
	client *http.Client
	logger *slog.Logger
}

// NewAgent constructs an SDR Agent.
func NewAgent(cfg AgentConfig, outbox contract.OutboxStore, client *http.Client, logger *slog.Logger) *Agent {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Agent{
		cfg:    cfg,
		outbox: outbox,
		client: client,
		logger: logger,
	}
}

// RecordDetection stores an SDR observation (or Local Presence) durably in the local Outbox.
func (a *Agent) RecordDetection(ctx context.Context, obs domain.Observation, node *domain.Node) error {
	now := time.Now().UTC()
	if obs.SourceID == "" {
		obs.SourceID = a.cfg.NodeID
	}
	if obs.LocalPresence {
		obs.SourceType = domain.SourceTypeLocalPresence
	} else if obs.SourceType == "" {
		obs.SourceType = domain.SourceTypeSDR
	}
	if obs.ObservedAt.IsZero() {
		obs.ObservedAt = now
	}
	if err := obs.Normalize(now); err != nil {
		return fmt.Errorf("normalize sdr observation: %w", err)
	}

	payload := ingest.SDRPushPayload{
		Node:         node,
		Observations: []domain.Observation{obs},
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal sdr payload: %w", err)
	}

	return a.outbox.Enqueue(ctx, contract.OutboxItem{
		SourceID:    obs.SourceID,
		EventHash:   obs.EventHash,
		PayloadJSON: raw,
		CreatedAt:   now,
	})
}

// FlushOnce pushes up to batchSize pending Outbox items to cmd/api.
// Items remain queued if the API is unreachable and will be retried with the same idempotency key.
func (a *Agent) FlushOnce(ctx context.Context, batchSize int) (sent int, err error) {
	items, err := a.outbox.PeekPending(ctx, batchSize)
	if err != nil {
		return 0, fmt.Errorf("peek outbox: %w", err)
	}
	if len(items) == 0 {
		return 0, nil
	}

	var sentIDs []int64
	for _, it := range items {
		req, rerr := http.NewRequestWithContext(ctx, http.MethodPost, a.cfg.APIEndpoint, bytes.NewReader(it.PayloadJSON))
		if rerr != nil {
			_ = a.outbox.MarkFailed(ctx, it.ID, rerr.Error())
			continue
		}
		req.Header.Set("Content-Type", "application/json")
		if a.cfg.BearerToken != "" {
			req.Header.Set("Authorization", "Bearer "+a.cfg.BearerToken)
		}

		resp, derr := a.client.Do(req) // #nosec G704 -- operator-configured API endpoint
		if derr != nil {
			_ = a.outbox.MarkFailed(ctx, it.ID, derr.Error())
			a.logger.WarnContext(ctx, "outbox push failed; will retry", "id", it.ID, "err", derr)
			continue
		}
		_ = resp.Body.Close()

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			sentIDs = append(sentIDs, it.ID)
		} else {
			_ = a.outbox.MarkFailed(ctx, it.ID, fmt.Sprintf("http %d", resp.StatusCode))
			a.logger.WarnContext(ctx, "outbox push rejected", "id", it.ID, "status", resp.StatusCode)
		}
	}

	if len(sentIDs) > 0 {
		if merr := a.outbox.MarkSent(ctx, sentIDs); merr != nil {
			return len(sentIDs), fmt.Errorf("mark sent: %w", merr)
		}
	}
	return len(sentIDs), nil
}
