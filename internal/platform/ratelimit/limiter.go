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

// Package ratelimit implements concurrency-safe token bucket limiters for
// per-connector throttling and per-client API query protection.
package ratelimit

import (
	"sync"
	"time"
)

// Bucket is a single token bucket rate limiter.
type Bucket struct {
	mu       sync.Mutex
	rate     float64 // tokens per second
	burst    float64
	tokens   float64
	lastTick time.Time
	nowFn    func() time.Time
}

// NewBucket creates a token bucket refilling at rate tokens/sec with capacity burst.
func NewBucket(rate float64, burst int) *Bucket {
	if rate <= 0 {
		rate = 1
	}
	if burst <= 0 {
		burst = 1
	}
	now := time.Now()
	return &Bucket{
		rate:     rate,
		burst:    float64(burst),
		tokens:   float64(burst),
		lastTick: now,
		nowFn:    time.Now,
	}
}

// Allow consumes one token if available and returns true; otherwise returns false.
func (b *Bucket) Allow() bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	now := b.nowFn()
	elapsed := now.Sub(b.lastTick).Seconds()
	if elapsed > 0 {
		b.tokens += elapsed * b.rate
		if b.tokens > b.burst {
			b.tokens = b.burst
		}
		b.lastTick = now
	}
	if b.tokens < 1.0 {
		return false
	}
	b.tokens -= 1.0
	return true
}

// KeyedLimiter maintains independent token buckets per key (e.g. IP or connector ID).
type KeyedLimiter struct {
	mu      sync.Mutex
	rate    float64
	burst   int
	buckets map[string]*Bucket
}

// NewKeyedLimiter creates a keyed rate limiter.
func NewKeyedLimiter(rate float64, burst int) *KeyedLimiter {
	return &KeyedLimiter{
		rate:    rate,
		burst:   burst,
		buckets: make(map[string]*Bucket),
	}
}

// Allow checks whether the given key is allowed to proceed.
func (kl *KeyedLimiter) Allow(key string) bool {
	kl.mu.Lock()
	b, ok := kl.buckets[key]
	if !ok {
		if len(kl.buckets) > 4096 {
			// Bound memory usage by resetting map when it grows large.
			kl.buckets = make(map[string]*Bucket)
		}
		b = NewBucket(kl.rate, kl.burst)
		kl.buckets[key] = b
	}
	kl.mu.Unlock()
	return b.Allow()
}
