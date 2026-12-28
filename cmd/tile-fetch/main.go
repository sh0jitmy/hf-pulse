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

// Command tile-fetch downloads a rate-limited geographic subset of XYZ map tiles
// into an MBTiles archive or local directory for offline on-prem serving by cmd/api.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/sh0jitmy/hf-pulse/internal/platform/ratelimit"
	"github.com/sh0jitmy/hf-pulse/internal/storage/tiles"
)

const (
	defaultBBox        = "122,24,154,46" // Japan region default
	defaultMinZoom     = 2
	defaultMaxZoom     = 6
	defaultRPS         = 2.0
	defaultMaxTiles    = 5000
	defaultUserAgent   = "hf-pulse-tile-fetch/0.1 (+https://github.com/sh0jitmy/hf-pulse)"
	fetchTimeout       = 15 * time.Second
	maxTileBytes       = 4 << 20 // 4 MiB per tile safety cap
	approxKBPerTile    = 25.0
	degToRad           = math.Pi / 180.0
	mercatorMaxLatDeg  = 85.0511
	rateLimitSleepStep = 100 * time.Millisecond
)

// TileCoord identifies an XYZ slippy map tile.
type TileCoord struct {
	Z int
	X int
	Y int
}

// PlanTiles enumerates all XYZ tile coordinates intersecting bbox across [minZoom, maxZoom].
func PlanTiles(minLon, minLat, maxLon, maxLat float64, minZoom, maxZoom int) ([]TileCoord, error) {
	if minZoom < 0 || maxZoom < minZoom || maxZoom > 16 {
		return nil, fmt.Errorf("invalid zoom range [%d, %d]", minZoom, maxZoom)
	}
	if minLat >= maxLat || minLon >= maxLon {
		return nil, errors.New("invalid bbox: expected minLon < maxLon and minLat < maxLat")
	}

	var plan []TileCoord
	for z := minZoom; z <= maxZoom; z++ {
		xMin, yMax := latLonToTile(minLat, minLon, z)
		xMax, yMin := latLonToTile(maxLat, maxLon, z)
		for x := xMin; x <= xMax; x++ {
			for y := yMin; y <= yMax; y++ {
				plan = append(plan, TileCoord{Z: z, X: x, Y: y})
			}
		}
	}
	return plan, nil
}

func latLonToTile(lat, lon float64, zoom int) (x, y int) {
	lat = math.Max(-mercatorMaxLatDeg, math.Min(mercatorMaxLatDeg, lat))
	n := math.Exp2(float64(zoom))
	x = int(math.Floor((lon + 180.0) / 360.0 * n))
	latRad := lat * degToRad
	y = int(math.Floor((1.0 - math.Log(math.Tan(latRad)+1.0/math.Cos(latRad))/math.Pi) / 2.0 * n))
	maxIdx := int(n) - 1
	return max(0, min(maxIdx, x)), max(0, min(maxIdx, y))
}

// FetchTiles downloads planned tiles from urlTemplate into writer with rate limiting.
func FetchTiles(ctx context.Context, client *http.Client, urlTemplate, userAgent string, rps float64, plan []TileCoord, writer *tiles.Writer) (downloaded, failed int, err error) {
	if client == nil {
		client = &http.Client{Timeout: fetchTimeout}
	}
	limiter := ratelimit.NewRateLimiter(rps, 2)

	for _, tc := range plan {
		for !limiter.Allow() {
			select {
			case <-ctx.Done():
				return downloaded, failed, ctx.Err()
			case <-time.After(rateLimitSleepStep):
			}
		}

		tileURL := strings.NewReplacer(
			"{z}", fmt.Sprintf("%d", tc.Z),
			"{x}", fmt.Sprintf("%d", tc.X),
			"{y}", fmt.Sprintf("%d", tc.Y),
		).Replace(urlTemplate)

		req, rerr := http.NewRequestWithContext(ctx, http.MethodGet, tileURL, nil)
		if rerr != nil {
			failed++
			continue
		}
		if userAgent != "" {
			req.Header.Set("User-Agent", userAgent)
		}

		resp, derr := client.Do(req) // #nosec G704 -- operator-configured tile source URL
		if derr != nil {
			failed++
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxTileBytes))
		_ = resp.Body.Close()

		if readErr != nil || resp.StatusCode != http.StatusOK || len(body) == 0 {
			failed++
			continue
		}
		if werr := writer.PutTile(ctx, tc.Z, tc.X, tc.Y, body); werr != nil {
			return downloaded, failed, werr
		}
		downloaded++
	}
	return downloaded, failed, nil
}

func main() {
	bboxStr := flag.String("bbox", defaultBBox, "target bounding box: minLon,minLat,maxLon,maxLat")
	minZoom := flag.Int("min-zoom", defaultMinZoom, "minimum zoom level")
	maxZoom := flag.Int("max-zoom", defaultMaxZoom, "maximum zoom level")
	sourceURL := flag.String("source-url", "", "XYZ tile source URL template with {z}/{x}/{y} (must comply with provider ToS)")
	outMBTiles := flag.String("out-mbtiles", "", "output MBTiles SQLite archive path (e.g. tiles.mbtiles)")
	outDir := flag.String("out-dir", "", "output directory for {z}/{x}/{y}.png files")
	rps := flag.Float64("rps", defaultRPS, "max tile requests per second")
	maxTiles := flag.Int("max-tiles", defaultMaxTiles, "safety cap on total tiles per run")
	userAgent := flag.String("user-agent", defaultUserAgent, "HTTP User-Agent header")
	dryRun := flag.Bool("dry-run", false, "print tile count and size estimate without downloading")
	flag.Parse()

	var minLon, minLat, maxLon, maxLat float64
	if n, err := fmt.Sscanf(*bboxStr, "%f,%f,%f,%f", &minLon, &minLat, &maxLon, &maxLat); err != nil || n != 4 {
		fmt.Fprintf(os.Stderr, "invalid --bbox %q (expected minLon,minLat,maxLon,maxLat)\n", *bboxStr)
		os.Exit(1)
	}

	plan, err := PlanTiles(minLon, minLat, maxLon, maxLat, *minZoom, *maxZoom)
	if err != nil {
		fmt.Fprintf(os.Stderr, "plan tiles: %v\n", err)
		os.Exit(1)
	}

	estMB := float64(len(plan)) * approxKBPerTile / 1024.0
	fmt.Printf("Planned %d tiles (bbox=%s, zoom=%d..%d, est. %.1f MB)\n", len(plan), *bboxStr, *minZoom, *maxZoom, estMB)
	if *dryRun {
		return
	}
	if len(plan) > *maxTiles {
		fmt.Fprintf(os.Stderr, "planned %d tiles exceeds --max-tiles=%d (raise --max-tiles or narrow bbox/zoom)\n", len(plan), *maxTiles)
		os.Exit(1)
	}
	if strings.TrimSpace(*sourceURL) == "" {
		fmt.Fprintln(os.Stderr, "--source-url is required unless --dry-run is set")
		os.Exit(1)
	}
	if *outMBTiles == "" && *outDir == "" {
		fmt.Fprintln(os.Stderr, "specify --out-mbtiles and/or --out-dir")
		os.Exit(1)
	}

	ctx := context.Background()
	writer, err := tiles.OpenWriter(ctx, *outMBTiles, *outDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "open tile writer: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = writer.Close() }()

	dl, failed, err := FetchTiles(ctx, nil, *sourceURL, *userAgent, *rps, plan, writer)
	if err != nil {
		fmt.Fprintf(os.Stderr, "fetch tiles error: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Done: downloaded=%d failed=%d\n", dl, failed)
}
