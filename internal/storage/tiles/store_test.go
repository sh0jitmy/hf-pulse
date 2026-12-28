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

package tiles_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sh0jitmy/hf-pulse/internal/storage/tiles"
)

func TestMBTilesAndDirectoryRoundTrip(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	tmp := t.TempDir()
	mbPath := filepath.Join(tmp, "japan.mbtiles")
	dirPath := filepath.Join(tmp, "tiles_dir")

	w, err := tiles.OpenWriter(ctx, mbPath, dirPath)
	require.NoError(t, err)
	pngBytes := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0x01, 0x02}
	require.NoError(t, w.PutTile(ctx, 4, 14, 6, pngBytes))
	require.NoError(t, w.Close())

	// Read back from MBTiles (verifying XYZ -> TMS Y flip)
	mbStore, err := tiles.Open(ctx, mbPath, "")
	require.NoError(t, err)
	t.Cleanup(func() { _ = mbStore.Close() })
	assert.True(t, mbStore.Enabled())

	got, ct, found, err := mbStore.GetTile(ctx, 4, 14, 6)
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, "image/png", ct)
	assert.Equal(t, pngBytes, got)

	_, _, foundMissing, err := mbStore.GetTile(ctx, 4, 1, 1)
	require.NoError(t, err)
	assert.False(t, foundMissing)

	// Read back from directory
	dirStore, err := tiles.Open(ctx, "", dirPath)
	require.NoError(t, err)
	gotDir, _, foundDir, err := dirStore.GetTile(ctx, 4, 14, 6)
	require.NoError(t, err)
	assert.True(t, foundDir)
	assert.Equal(t, pngBytes, gotDir)
}
