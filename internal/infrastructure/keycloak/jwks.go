// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package keycloak

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	jose "github.com/go-jose/go-jose/v4"
)

const (
	keyRefreshInterval = 30 * time.Second
	keyRetryInterval   = 5 * time.Second
	keyMaxAge          = 10 * time.Minute
)

type KeySet struct {
	url    string
	client *http.Client
	now    func() time.Time

	keys      atomic.Pointer[oidc.StaticKeySet]
	fetchedAt atomic.Int64
	fetchMu   sync.Mutex
	nextFetch time.Time
}

func NewKeySet(jwksURL string) *KeySet {
	k := &KeySet{url: jwksURL, client: &http.Client{Timeout: 10 * time.Second}, now: time.Now}
	k.keys.Store(&oidc.StaticKeySet{})
	return k
}

func (k *KeySet) VerifySignature(ctx context.Context, jwt string) ([]byte, error) {
	if k.now().UnixNano()-k.fetchedAt.Load() > int64(keyMaxAge) && k.fetchMu.TryLock() {
		k.fetch(ctx)
		k.fetchMu.Unlock()
	}
	if payload, err := k.keys.Load().VerifySignature(ctx, jwt); err == nil {
		return payload, nil
	}
	k.refresh(ctx)
	return k.keys.Load().VerifySignature(ctx, jwt)
}

func (k *KeySet) refresh(ctx context.Context) {
	k.fetchMu.Lock()
	defer k.fetchMu.Unlock()
	k.fetch(ctx)
}

func (k *KeySet) fetch(ctx context.Context) {
	if k.now().Before(k.nextFetch) {
		return
	}

	keys, err := fetchKeys(context.WithoutCancel(ctx), k.client, k.url)
	if err != nil {
		slog.Warn("keycloak: fetching the realm's signing keys failed", "error", err)
		k.nextFetch = k.now().Add(keyRetryInterval)
		return
	}
	k.keys.Store(keys)
	k.fetchedAt.Store(k.now().UnixNano())
	k.nextFetch = k.now().Add(keyRefreshInterval)
}

func fetchKeys(ctx context.Context, client *http.Client, jwksURL string) (*oidc.StaticKeySet, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, jwksURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	var set jose.JSONWebKeySet
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&set); err != nil {
		return nil, fmt.Errorf("reading JWKS: %w", err)
	}
	keys := &oidc.StaticKeySet{}
	for _, key := range set.Keys {
		if key.Use != "" && key.Use != "sig" {
			continue
		}
		switch key.Key.(type) {
		case *rsa.PublicKey, *ecdsa.PublicKey, ed25519.PublicKey:
			keys.PublicKeys = append(keys.PublicKeys, key.Key)
		}
	}
	if len(keys.PublicKeys) == 0 {
		return nil, errors.New("JWKS has no signature keys")
	}
	return keys, nil
}
