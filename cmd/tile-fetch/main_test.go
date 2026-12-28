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
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sh0jitmy/hf-pulse/internal/storage/tiles"
)

func TestPlanAndFetchTilesIntoMBTiles(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	plan, err := PlanTiles(135, 34, 141, 37, 2, 3)
	require.NoError(t, err)
	require.NotEmpty(t, plan)

	fakePNG := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0xaa, 0xbb}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(fakePNG)
	}))
	t.Cleanup(srv.Close)

	mbPath := filepath.Join(t.TempDir(), "out.mbtiles")
	writer, err := tiles.OpenWriter(ctx, mbPath, "")
	require.NoError(t, err)

	dl, failed, err := FetchTiles(ctx, srv.Client(), srv.URL+"/{z}/{x}/{y}.png", "test-agent", 100.0, plan, writer)
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	assert.Equal(t, len(plan), dl)
	assert.Equal(t, 0, failed)

	store, err := tiles.Open(ctx, mbPath, "")
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })

	data, ct, found, err := store.GetTile(ctx, plan[0].Z, plan[0].X, plan[0].Y)
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, "image/png", ct)
	assert.Equal(t, fakePNG, data)
}
