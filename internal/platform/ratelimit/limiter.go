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

// Package ratelimit implements concurrency-safe permit-based rate limiters for
// per-connector throttling and per-client API query protection.
package ratelimit

import (
	"sync"
	"time"
)

const (
	defaultPermitsPerSec  = 1.0
	defaultMaxPermits     = 1
	singleRequestPermit   = 1.0
	defaultMaxTrackedKeys = 4096
)

// RateLimiter is a single permit-based rate limiter refilling at permitsPerSec up to maxPermits.
type RateLimiter struct {
	mu               sync.Mutex
	permitsPerSec    float64
	maxPermits       float64
	availablePermits float64
	lastRefillAt     time.Time
	nowFn            func() time.Time
}

// NewRateLimiter creates a RateLimiter refilling at permitsPerSec with burst capacity maxPermits.
func NewRateLimiter(permitsPerSec float64, maxPermits int) *RateLimiter {
	if permitsPerSec <= 0 {
		permitsPerSec = defaultPermitsPerSec
	}
	if maxPermits <= 0 {
		maxPermits = defaultMaxPermits
	}
	now := time.Now()
	return &RateLimiter{
		permitsPerSec:    permitsPerSec,
		maxPermits:       float64(maxPermits),
		availablePermits: float64(maxPermits),
		lastRefillAt:     now,
		nowFn:            time.Now,
	}
}

// Allow consumes one permit if available and returns true; otherwise returns false.
func (rl *RateLimiter) Allow() bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := rl.nowFn()
	elapsed := now.Sub(rl.lastRefillAt).Seconds()
	if elapsed > 0 {
		rl.availablePermits += elapsed * rl.permitsPerSec
		if rl.availablePermits > rl.maxPermits {
			rl.availablePermits = rl.maxPermits
		}
		rl.lastRefillAt = now
	}
	if rl.availablePermits < singleRequestPermit {
		return false
	}
	rl.availablePermits -= singleRequestPermit
	return true
}

// KeyedLimiter maintains independent RateLimiters per key (e.g. client IP or connector ID).
type KeyedLimiter struct {
	mu            sync.Mutex
	permitsPerSec float64
	maxPermits    int
	limiters      map[string]*RateLimiter
}

// NewKeyedLimiter creates a keyed rate limiter.
func NewKeyedLimiter(permitsPerSec float64, maxPermits int) *KeyedLimiter {
	return &KeyedLimiter{
		permitsPerSec: permitsPerSec,
		maxPermits:    maxPermits,
		limiters:      make(map[string]*RateLimiter),
	}
}

// Allow checks whether the given key is allowed to proceed.
func (kl *KeyedLimiter) Allow(key string) bool {
	kl.mu.Lock()
	rl, ok := kl.limiters[key]
	if !ok {
		if len(kl.limiters) >= defaultMaxTrackedKeys {
			// Bound memory usage by resetting map when it grows large.
			kl.limiters = make(map[string]*RateLimiter)
		}
		rl = NewRateLimiter(kl.permitsPerSec, kl.maxPermits)
		kl.limiters[key] = rl
	}
	kl.mu.Unlock()
	return rl.Allow()
}
