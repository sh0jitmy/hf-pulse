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

// Package tiles provides on-prem local map tile storage and serving from either
// an MBTiles (SQLite) archive or a {z}/{x}/{y}.png directory.
package tiles

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite" // PureGo SQLite driver for MBTiles
)

const (
	mbtilesSchemaDDL = `
CREATE TABLE IF NOT EXISTS metadata (name TEXT, value TEXT);
CREATE TABLE IF NOT EXISTS tiles (
	zoom_level  INTEGER NOT NULL,
	tile_column INTEGER NOT NULL,
	tile_row    INTEGER NOT NULL,
	tile_data   BLOB    NOT NULL,
	PRIMARY KEY (zoom_level, tile_column, tile_row)
);
`
	maxTileZoom    = 20
	tileDirPerm    = 0o750
	tileFilePerm   = 0o600
	defaultTileCT  = "image/png"
	jpegMagicByte0 = 0xFF
	jpegMagicByte1 = 0xD8
	webpMagic0     = 'R'
	webpMagic1     = 'I'
	webpMagic2     = 'F'
	webpMagic3     = 'F'
)

// Store reads map tiles from an MBTiles SQLite file and/or a local filesystem directory.
type Store struct {
	mbtilesDB *sql.DB
	dir       string
}

// Open opens a local tile Store from an optional MBTiles path and/or directory path.
func Open(ctx context.Context, mbtilesPath, dir string) (*Store, error) {
	s := &Store{dir: dir}
	if mbtilesPath != "" {
		db, err := sql.Open("sqlite", mbtilesPath)
		if err != nil {
			return nil, fmt.Errorf("open mbtiles %q: %w", mbtilesPath, err)
		}
		db.SetMaxOpenConns(1)
		if err := db.PingContext(ctx); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("ping mbtiles %q: %w", mbtilesPath, err)
		}
		s.mbtilesDB = db
	}
	return s, nil
}

// Close closes any underlying MBTiles database handle.
func (s *Store) Close() error {
	if s.mbtilesDB != nil {
		return s.mbtilesDB.Close()
	}
	return nil
}

// Enabled reports whether at least one local tile source (MBTiles or directory) is configured.
func (s *Store) Enabled() bool {
	return s != nil && (s.mbtilesDB != nil || s.dir != "")
}

// GetTile looks up an XYZ tile (z, x, y). Returns found=false when the tile is not stored locally.
func (s *Store) GetTile(ctx context.Context, z, x, y int) (data []byte, contentType string, found bool, err error) {
	if z < 0 || z > maxTileZoom || x < 0 || y < 0 {
		return nil, "", false, nil
	}
	maxCoord := 1 << z
	if x >= maxCoord || y >= maxCoord {
		return nil, "", false, nil
	}

	if s.mbtilesDB != nil {
		// MBTiles uses TMS Y-axis (origin at south), so flip XYZ y -> TMS row.
		tmsY := (maxCoord - 1) - y
		var blob []byte
		qerr := s.mbtilesDB.QueryRowContext(ctx,
			`SELECT tile_data FROM tiles WHERE zoom_level = ? AND tile_column = ? AND tile_row = ?`,
			z, x, tmsY,
		).Scan(&blob)
		if qerr == nil && len(blob) > 0 {
			return blob, detectTileContentType(blob), true, nil
		}
		if qerr != nil && !errors.Is(qerr, sql.ErrNoRows) {
			return nil, "", false, fmt.Errorf("query mbtiles %d/%d/%d: %w", z, x, y, qerr)
		}
	}

	if s.dir != "" {
		p := filepath.Join(s.dir, fmt.Sprintf("%d", z), fmt.Sprintf("%d", x), fmt.Sprintf("%d.png", y))
		raw, rerr := os.ReadFile(p) // #nosec G304 -- validated integer z/x/y path components under operator-configured dir
		if rerr == nil && len(raw) > 0 {
			return raw, detectTileContentType(raw), true, nil
		}
		if rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
			return nil, "", false, fmt.Errorf("read tile file %s: %w", p, rerr)
		}
	}

	return nil, "", false, nil
}

// Writer writes downloaded XYZ tiles into an MBTiles SQLite archive or a local directory.
type Writer struct {
	db  *sql.DB
	dir string
}

// OpenWriter creates or opens an MBTiles archive and/or directory for writing tiles.
func OpenWriter(ctx context.Context, mbtilesPath, dir string) (*Writer, error) {
	w := &Writer{dir: dir}
	if mbtilesPath != "" {
		if err := os.MkdirAll(filepath.Dir(mbtilesPath), tileDirPerm); err != nil {
			return nil, fmt.Errorf("create mbtiles parent dir: %w", err)
		}
		db, err := sql.Open("sqlite", mbtilesPath)
		if err != nil {
			return nil, fmt.Errorf("open mbtiles writer: %w", err)
		}
		db.SetMaxOpenConns(1)
		if _, err := db.ExecContext(ctx, mbtilesSchemaDDL); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("init mbtiles schema: %w", err)
		}
		w.db = db
	}
	if dir != "" {
		if err := os.MkdirAll(dir, tileDirPerm); err != nil {
			_ = w.Close()
			return nil, fmt.Errorf("create tile output dir: %w", err)
		}
	}
	return w, nil
}

// PutTile stores a single XYZ tile into MBTiles (flipping to TMS Y) and/or directory.
func (w *Writer) PutTile(ctx context.Context, z, x, y int, data []byte) error {
	if w.db != nil {
		tmsY := ((1 << z) - 1) - y
		if _, err := w.db.ExecContext(ctx,
			`INSERT OR REPLACE INTO tiles (zoom_level, tile_column, tile_row, tile_data) VALUES (?, ?, ?, ?)`,
			z, x, tmsY, data,
		); err != nil {
			return fmt.Errorf("insert mbtiles %d/%d/%d: %w", z, x, y, err)
		}
	}
	if w.dir != "" {
		sub := filepath.Join(w.dir, fmt.Sprintf("%d", z), fmt.Sprintf("%d", x))
		if err := os.MkdirAll(sub, tileDirPerm); err != nil {
			return fmt.Errorf("mkdir tile dir: %w", err)
		}
		if err := os.WriteFile(filepath.Join(sub, fmt.Sprintf("%d.png", y)), data, tileFilePerm); err != nil {
			return fmt.Errorf("write tile file: %w", err)
		}
	}
	return nil
}

// Close releases writer resources.
func (w *Writer) Close() error {
	if w.db != nil {
		return w.db.Close()
	}
	return nil
}

func detectTileContentType(b []byte) string {
	if len(b) >= 2 && b[0] == jpegMagicByte0 && b[1] == jpegMagicByte1 {
		return "image/jpeg"
	}
	if len(b) >= 4 && b[0] == webpMagic0 && b[1] == webpMagic1 && b[2] == webpMagic2 && b[3] == webpMagic3 {
		return "image/webp"
	}
	return defaultTileCT
}
