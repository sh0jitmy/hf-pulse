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

package web

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/sh0jitmy/hf-pulse/internal/domain"
	"github.com/sh0jitmy/hf-pulse/internal/version"
)

const (
	ssgDirPerm  = 0o755
	ssgFilePerm = 0o644
)

// ExportStaticSite renders the standalone HTMX Radar UI and copies embedded static assets
// into outDir for offline archival or GitHub Pages deployment (golang-htmx-frontend SSG).
func (s *UIServer) ExportStaticSite(outDir string, data PageData) error {
	if err := os.MkdirAll(outDir, ssgDirPerm); err != nil { // #nosec G301 -- public SSG output directory
		return fmt.Errorf("create ssg output dir: %w", err)
	}
	if data.Lang == "" {
		data.Lang = LangEN
	}
	if data.Title == "" {
		data.Title = Translate(data.Lang, "page_title")
	}
	if data.Version == "" {
		data.Version = version.Version
	}
	if data.StaticPrefix == "" {
		data.StaticPrefix = ssgStaticPrefix
	}
	if data.InitialSpaceWeather.ObservedAt.IsZero() {
		data.InitialSpaceWeather = domain.DefaultSpaceWeather(time.Now().UTC())
	}
	if data.InitialLastSpotAge == "" {
		data.InitialLastSpotAge = unknownSpotAgeLabel
	}

	var buf bytes.Buffer
	if err := s.pageTmpl.ExecuteTemplate(&buf, "layout", data); err != nil {
		return fmt.Errorf("render ssg index.html: %w", err)
	}
	if err := os.WriteFile(filepath.Join(outDir, "index.html"), buf.Bytes(), ssgFilePerm); err != nil { // #nosec G306 -- public SSG HTML asset
		return fmt.Errorf("write ssg index.html: %w", err)
	}

	subStatic, err := fs.Sub(assetsFS, "static")
	if err != nil {
		return fmt.Errorf("open embedded static fs: %w", err)
	}
	return fs.WalkDir(subStatic, ".", func(rel string, d fs.DirEntry, werr error) error {
		if werr != nil || rel == "." {
			return werr
		}
		target := filepath.Join(outDir, "static", filepath.FromSlash(rel))
		if d.IsDir() {
			return os.MkdirAll(target, ssgDirPerm) // #nosec G301 -- public SSG static directory
		}
		raw, rerr := fs.ReadFile(subStatic, rel)
		if rerr != nil {
			return fmt.Errorf("read static asset %s: %w", rel, rerr)
		}
		return os.WriteFile(target, raw, ssgFilePerm) // #nosec G306 -- public SSG static asset
	})
}
