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

// Package auth provides mTLS client certificate verification and short-lived
// Bearer token RBAC authentication for the SDR ingest endpoint.
package auth

import (
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
)

// Authenticator validates requests via mTLS verified client certificates or Bearer tokens with RBAC.
type Authenticator struct {
	tokens map[string]string // token -> role
}

// NewAuthenticator creates an Authenticator from a token->role map.
func NewAuthenticator(tokens map[string]string) *Authenticator {
	cp := make(map[string]string, len(tokens))
	for k, v := range tokens {
		cp[k] = v
	}
	return &Authenticator{tokens: cp}
}

// Authenticate checks mTLS peer certificate or Authorization Bearer token and verifies requiredRole.
func (a *Authenticator) Authenticate(r *http.Request, requiredRole string) (principal string, err error) {
	// 1. Verified mTLS client certificate takes precedence.
	if r.TLS != nil && len(r.TLS.VerifiedChains) > 0 && len(r.TLS.PeerCertificates) > 0 {
		cn := r.TLS.PeerCertificates[0].Subject.CommonName
		if cn != "" {
			return "mtls:" + cn, nil
		}
		return "mtls:verified", nil
	}

	// 2. Fallback to Bearer token with constant-time comparison and RBAC role check.
	hdr := strings.TrimSpace(r.Header.Get("Authorization"))
	if !strings.HasPrefix(hdr, "Bearer ") {
		return "", errors.New("missing bearer token or verified mTLS client certificate")
	}
	presented := strings.TrimSpace(strings.TrimPrefix(hdr, "Bearer "))
	if presented == "" {
		return "", errors.New("empty bearer token")
	}

	var matchedRole string
	matched := false
	for tok, role := range a.tokens {
		if subtle.ConstantTimeCompare([]byte(presented), []byte(tok)) == 1 {
			matchedRole = role
			matched = true
			break
		}
	}
	if !matched {
		return "", errors.New("invalid bearer token")
	}
	if requiredRole != "" && matchedRole != requiredRole && matchedRole != "admin" {
		return "", fmt.Errorf("role %q lacks required permission %q", matchedRole, requiredRole)
	}
	return "token:" + matchedRole, nil
}

// BuildClientTLSConfig builds a TLS 1.3 client configuration for mTLS outbound connections (sdr-agent).
func BuildClientTLSConfig(certFile, keyFile, caFile string) (*tls.Config, error) {
	cfg := &tls.Config{
		MinVersion: tls.VersionTLS13,
	}
	if certFile != "" && keyFile != "" {
		cert, err := tls.LoadX509KeyPair(certFile, keyFile)
		if err != nil {
			return nil, fmt.Errorf("load client keypair: %w", err)
		}
		cfg.Certificates = []tls.Certificate{cert}
	}
	if caFile != "" {
		pemBytes, err := os.ReadFile(caFile) // #nosec G304 -- explicit operator config path
		if err != nil {
			return nil, fmt.Errorf("read CA file: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pemBytes) {
			return nil, errors.New("failed to parse CA PEM")
		}
		cfg.RootCAs = pool
	}
	return cfg, nil
}
