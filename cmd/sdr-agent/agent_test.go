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
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sh0jitmy/hf-pulse/internal/app/ingest"
	"github.com/sh0jitmy/hf-pulse/internal/domain"
	"github.com/sh0jitmy/hf-pulse/internal/storage/sqlite"
)

func TestSDRAgentOutboxOfflineAndRecovery(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	db, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "outbox.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	outbox := sqlite.NewOutbox(db)

	var online atomic.Bool
	var received atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !online.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if r.Header.Get("Authorization") != "Bearer test-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var payload ingest.SDRPushPayload
		if derr := json.NewDecoder(r.Body).Decode(&payload); derr != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		received.Add(int64(len(payload.Observations)))
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	agent := NewAgent(AgentConfig{
		NodeID:      "sdr-home-01",
		Grid:        "PM95",
		APIEndpoint: srv.URL,
		BearerToken: "test-token",
	}, outbox, srv.Client(), nil)

	now := time.Now().UTC().Truncate(time.Second)
	require.NoError(t, agent.RecordDetection(ctx, domain.Observation{
		ObservedAt: now,
		TXGrid:     "PM95",
		RXGrid:     "CM87",
		FreqKHz:    14074.0,
		Mode:       "FT8",
		SNR:        -7,
	}, &domain.Node{
		NodeID:          "sdr-home-01",
		Grid:            "PM95",
		Online:          true,
		LastHeartbeatAt: now,
	}))

	// Offline: FlushOnce fails to deliver, item stays queued in SQLite Outbox (FR-SDR-02).
	sent, err := agent.FlushOnce(ctx, 10)
	require.NoError(t, err)
	assert.Equal(t, 0, sent)
	assert.Equal(t, int64(0), received.Load())

	// Come back online: FlushOnce delivers queued item cleanly.
	online.Store(true)
	sent, err = agent.FlushOnce(ctx, 10)
	require.NoError(t, err)
	assert.Equal(t, 1, sent)
	assert.Equal(t, int64(1), received.Load())

	// Subsequent flush has nothing left to send.
	sent, err = agent.FlushOnce(ctx, 10)
	require.NoError(t, err)
	assert.Equal(t, 0, sent)
}
