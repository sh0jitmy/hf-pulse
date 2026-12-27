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

// Package cache provides bounded, concurrency-safe in-memory TTL caching
// for application services.
package cache

import (
	"sync"
	"time"
)

// DefaultMaxEntries is the default capacity cap before the cache resets to bound memory usage.
const DefaultMaxEntries = 2048

type entry[V any] struct {
	value     V
	expiresAt time.Time
}

// TTLCache is a concurrency-safe bounded in-memory key-value cache with per-entry expiration.
type TTLCache[V any] struct {
	mu         sync.RWMutex
	maxEntries int
	items      map[string]entry[V]
}

// NewTTLCache creates a TTLCache with the specified maximum entry count.
func NewTTLCache[V any](maxEntries int) *TTLCache[V] {
	if maxEntries <= 0 {
		maxEntries = DefaultMaxEntries
	}
	return &TTLCache[V]{
		maxEntries: maxEntries,
		items:      make(map[string]entry[V]),
	}
}

// Get retrieves the cached value if present and unexpired at now.
func (c *TTLCache[V]) Get(key string, now time.Time) (V, bool) {
	c.mu.RLock()
	it, ok := c.items[key]
	c.mu.RUnlock()
	if !ok || now.After(it.expiresAt) {
		var zero V
		return zero, false
	}
	return it.value, true
}

// Set stores val under key until expiresAt, resetting storage if maxEntries is exceeded.
func (c *TTLCache[V]) Set(key string, val V, expiresAt time.Time) {
	c.mu.Lock()
	if len(c.items) >= c.maxEntries {
		c.items = make(map[string]entry[V])
	}
	c.items[key] = entry[V]{value: val, expiresAt: expiresAt}
	c.mu.Unlock()
}
