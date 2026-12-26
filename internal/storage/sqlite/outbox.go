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

package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/sh0jitmy/hf-pulse/internal/contract"
)

// Outbox implements contract.OutboxStore backed by SQLite for cmd/sdr-agent (FR-SDR-02).
type Outbox struct {
	db *sql.DB
}

// NewOutbox constructs an Outbox store using an open SQLite database.
func NewOutbox(db *sql.DB) *Outbox {
	return &Outbox{db: db}
}

// Enqueue adds a payload to the outbox idempotently by (source_id, event_hash).
func (o *Outbox) Enqueue(ctx context.Context, item contract.OutboxItem) error {
	createdAt := item.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	_, err := o.db.ExecContext(ctx, `
INSERT INTO outbox (source_id, event_hash, payload_json, created_at)
VALUES (?, ?, ?, ?)
ON CONFLICT(source_id, event_hash) DO NOTHING
`, item.SourceID, item.EventHash, item.PayloadJSON, createdAt.UTC().Unix())
	if err != nil {
		return fmt.Errorf("enqueue outbox %s/%s: %w", item.SourceID, item.EventHash, err)
	}
	return nil
}

// PeekPending returns up to limit unsent outbox entries in FIFO order.
func (o *Outbox) PeekPending(ctx context.Context, limit int) ([]contract.OutboxItem, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := o.db.QueryContext(ctx, `
SELECT id, source_id, event_hash, payload_json, created_at, attempts, last_error
FROM outbox
WHERE sent_at IS NULL
ORDER BY id ASC
LIMIT ?
`, limit)
	if err != nil {
		return nil, fmt.Errorf("peek outbox: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var items []contract.OutboxItem
	for rows.Next() {
		var it contract.OutboxItem
		var createdUnix int64
		if err := rows.Scan(
			&it.ID, &it.SourceID, &it.EventHash, &it.PayloadJSON,
			&createdUnix, &it.Attempts, &it.LastError,
		); err != nil {
			return nil, fmt.Errorf("scan outbox item: %w", err)
		}
		it.CreatedAt = time.Unix(createdUnix, 0).UTC()
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate outbox: %w", err)
	}
	return items, nil
}

// MarkSent marks the given outbox row IDs as delivered.
func (o *Outbox) MarkSent(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	placeholders := make([]string, len(ids))
	args := make([]any, 0, len(ids)+1)
	args = append(args, time.Now().UTC().Unix())
	for i, id := range ids {
		placeholders[i] = "?"
		args = append(args, id)
	}
	query := "UPDATE outbox SET sent_at = ? WHERE id IN (" + strings.Join(placeholders, ",") + ")" // #nosec G202 -- placeholders are static '?' tokens
	if _, err := o.db.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("mark outbox sent: %w", err)
	}
	return nil
}

// MarkFailed increments the retry counter and stores the last error for an outbox entry.
func (o *Outbox) MarkFailed(ctx context.Context, id int64, errMsg string) error {
	_, err := o.db.ExecContext(ctx, `
UPDATE outbox
SET attempts = attempts + 1, last_error = ?
WHERE id = ?
`, errMsg, id)
	if err != nil {
		return fmt.Errorf("mark outbox failed %d: %w", id, err)
	}
	return nil
}
