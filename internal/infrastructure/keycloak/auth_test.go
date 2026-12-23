// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package keycloak

import (
	"bufio"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/coreos/go-oidc/v3/oidc"
	jose "github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure/instancestore"
	"github.com/redis/go-redis/v9"
)

func oauthS256(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func newTestStore(t *testing.T) *instancestore.Store {
	t.Helper()
	sealer, err := instancestore.ParseKeys("k1:" + base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if err != nil {
		t.Fatal(err)
	}
	return instancestore.New(redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()}), sealer)
}

func newTestAuth(t *testing.T, realm *fakeRealm) *Auth {
	t.Helper()
	a, err := NewAuth(NewTokenVerifier(realm.keys(), realm.issuer(), testResource), newTestStore(t), realm.issuer(), testResource, []string{"mcp-gateway"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func call(h http.Handler, token string) (*httptest.ResponseRecorder, infrastructure.Principal, bool) {
	var got infrastructure.Principal
	var ok bool
	wrapped := h.(interface {
		Wrap(http.Handler) http.Handler
	}).Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, _, ok = infrastructure.UserFromContext(r.Context())
	}))
	req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	if token != "" {
		req.Header.Set("Authorization", token)
	}
	rec := httptest.NewRecorder()
	wrapped.ServeHTTP(rec, req)
	return rec, got, ok
}

type authHandler struct{ *Auth }

func (a authHandler) ServeHTTP(http.ResponseWriter, *http.Request) {}

func TestValidAccessTokenSetsTheUser(t *testing.T) {
	realm := newFakeRealm(t)
	rec, p, ok := call(authHandler{newTestAuth(t, realm)}, "Bearer "+realm.accessToken(nil))
	if !ok || rec.Code != http.StatusOK || p.Subject != "user-a" || p.SessionID != "session-1" || p.ClientID != "claude-code" {
		t.Fatalf("code %d, principal %+v, ok %v", rec.Code, p, ok)
	}
	if _, _, ok := call(authHandler{newTestAuth(t, realm)}, "bearer "+realm.accessToken(nil)); !ok {
		t.Fatal("lower-case scheme refused")
	}
}

func TestRejectedTokens(t *testing.T) {
	realm := newFakeRealm(t)
	other := newFakeRealm(t)
	for name, token := range map[string]string{
		"no header":             "",
		"basic":                 "Basic dXNlcjpwYXNz",
		"garbage":               "Bearer not-a-jwt",
		"wrong audience":        "Bearer " + realm.accessToken(func(c map[string]any) { c["aud"] = "https://other.example/mcp" }),
		"console audience":      "Bearer " + realm.accessToken(func(c map[string]any) { c["aud"] = "sapi" }),
		"wrong issuer":          "Bearer " + realm.accessToken(func(c map[string]any) { c["iss"] = "https://kc.example/realms/onec" }),
		"expired":               "Bearer " + realm.accessToken(func(c map[string]any) { c["exp"] = time.Now().Add(-time.Minute).Unix() }),
		"ID token":              "Bearer " + realm.accessToken(func(c map[string]any) { c["typ"] = "ID" }),
		"no user session":       "Bearer " + realm.accessToken(func(c map[string]any) { delete(c, "sid") }),
		"no subject":            "Bearer " + realm.accessToken(func(c map[string]any) { delete(c, "sub") }),
		"signed by another key": "Bearer " + other.accessToken(func(c map[string]any) { c["iss"] = realm.issuer() }),
	} {
		t.Run(name, func(t *testing.T) {
			rec, _, ok := call(authHandler{newTestAuth(t, realm)}, token)
			if ok || rec.Code != http.StatusUnauthorized {
				t.Fatalf("accepted: code %d", rec.Code)
			}
			challenge := rec.Header().Get("WWW-Authenticate")
			if !strings.Contains(challenge, `resource_metadata="https://mcp.example/.well-known/oauth-protected-resource/mcp"`) ||
				!strings.Contains(challenge, `scope="mcp-gateway"`) {
				t.Fatalf("challenge %q", challenge)
			}
			if token != "" && strings.HasPrefix(token, "Bearer") && !strings.Contains(challenge, `error="invalid_token"`) {
				t.Fatalf("challenge without invalid_token: %q", challenge)
			}
		})
	}
}

func TestUnauthorizedOverHTTP(t *testing.T) {
	old := drainTimeout
	drainTimeout = 200 * time.Millisecond
	t.Cleanup(func() { drainTimeout = old })
	srv := httptest.NewServer(newTestAuth(t, newFakeRealm(t)).Wrap(http.NotFoundHandler()))
	t.Cleanup(srv.Close)

	const body = `{"jsonrpc":"2.0","id":1,"method":"initialize"}`
	for name, req := range map[string]string{
		"connection close": "POST /mcp HTTP/1.1\r\nHost: x\r\nConnection: close\r\nContent-Type: application/json\r\nContent-Length: " +
			strconv.Itoa(len(body)) + "\r\n\r\n" + body,
		"body never sent": "POST /mcp HTTP/1.1\r\nHost: x\r\nContent-Type: application/json\r\nContent-Length: 1000\r\n\r\n{",
	} {
		t.Run(name, func(t *testing.T) {
			conn, err := net.Dial("tcp", srv.Listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = conn.Close() }()
			_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
			start := time.Now()
			if _, err := conn.Write([]byte(req)); err != nil {
				t.Fatal(err)
			}
			resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
			if err != nil {
				t.Fatalf("no response: %v", err)
			}
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusUnauthorized || !strings.Contains(resp.Header.Get("WWW-Authenticate"), "resource_metadata=") ||
				time.Since(start) > 2*time.Second {
				t.Fatalf("%d after %v, challenge %q", resp.StatusCode, time.Since(start), resp.Header.Get("WWW-Authenticate"))
			}
		})
	}
}

func TestKeysAreFetchedAtMostOncePerInterval(t *testing.T) {
	realm := newFakeRealm(t)
	forger := newFakeRealm(t)
	keys := NewKeySet(realm.issuer() + "/protocol/openid-connect/certs")
	now := time.Now()
	keys.now = func() time.Time { return now }
	verifier := NewTokenVerifier(keys, realm.issuer(), testResource)
	ctx := t.Context()

	if _, err := verifier.Verify(ctx, realm.accessToken(nil)); err != nil || realm.fetches.Load() != 1 {
		t.Fatalf("valid token: %v, %d fetches", err, realm.fetches.Load())
	}
	for range 20 {
		forged := forger.accessToken(func(c map[string]any) { c["iss"] = realm.issuer() })
		if _, err := verifier.Verify(ctx, forged); err == nil {
			t.Fatal("forged token accepted")
		}
	}
	if n := realm.fetches.Load(); n != 1 {
		t.Fatalf("forged tokens fetched the keys %d times", n-1)
	}

	realm.rotate()
	now = now.Add(keyRefreshInterval)
	if _, err := verifier.Verify(ctx, realm.accessToken(nil)); err != nil || realm.fetches.Load() != 2 {
		t.Fatalf("rotated key: %v, %d fetches", err, realm.fetches.Load())
	}
}

func TestKeysAreRetriedSoonAfterAFailedFetch(t *testing.T) {
	realm := newFakeRealm(t)
	keys := NewKeySet(realm.issuer() + "/protocol/openid-connect/certs")
	now := time.Now()
	keys.now = func() time.Time { return now }
	verifier := NewTokenVerifier(keys, realm.issuer(), testResource)
	ctx := t.Context()
	token := realm.accessToken(nil)

	realm.down.Store(true)
	for range 10 {
		if _, err := verifier.Verify(ctx, token); err == nil {
			t.Fatal("verified without keys")
		}
	}
	if n := realm.fetches.Load(); n != 1 {
		t.Fatalf("Keycloak down: %d fetches", n)
	}
	realm.down.Store(false)
	now = now.Add(keyRetryInterval - time.Second)
	if _, err := verifier.Verify(ctx, token); err == nil || realm.fetches.Load() != 1 {
		t.Fatalf("fetched again before keyRetryInterval: %v, %d fetches", err, realm.fetches.Load())
	}
	now = now.Add(time.Second)
	if _, err := verifier.Verify(ctx, token); err != nil || realm.fetches.Load() != 2 {
		t.Fatalf("Keycloak back: %v, %d fetches", err, realm.fetches.Load())
	}

	realm.down.Store(true)
	now = now.Add(keyRefreshInterval)
	forged := newFakeRealm(t).accessToken(func(c map[string]any) { c["iss"] = realm.issuer() })
	if _, err := verifier.Verify(ctx, forged); err == nil || realm.fetches.Load() != 3 {
		t.Fatalf("unknown key: %v, %d fetches", err, realm.fetches.Load())
	}
	if _, err := verifier.Verify(ctx, realm.accessToken(nil)); err != nil {
		t.Fatalf("the keys already fetched were dropped: %v", err)
	}
}

func TestRemovedKeysStopVerifying(t *testing.T) {
	realm := newFakeRealm(t)
	keys := NewKeySet(realm.issuer() + "/protocol/openid-connect/certs")
	now := time.Now()
	keys.now = func() time.Time { return now }
	verifier := NewTokenVerifier(keys, realm.issuer(), testResource)
	ctx := t.Context()

	old := realm.accessToken(nil)
	if _, err := verifier.Verify(ctx, old); err != nil {
		t.Fatal(err)
	}
	realm.rotate()
	now = now.Add(keyMaxAge - time.Minute)
	if _, err := verifier.Verify(ctx, old); err != nil || realm.fetches.Load() != 1 {
		t.Fatalf("within keyMaxAge: %v, %d fetches", err, realm.fetches.Load())
	}
	now = now.Add(2 * time.Minute)
	if _, err := verifier.Verify(ctx, old); err == nil || realm.fetches.Load() != 2 {
		t.Fatalf("removed key still verifies: %v, %d fetches", err, realm.fetches.Load())
	}
	if _, err := verifier.Verify(ctx, realm.accessToken(nil)); err != nil {
		t.Fatalf("current key: %v", err)
	}
}

func TestOldKeysDuringAnOutage(t *testing.T) {
	realm := newFakeRealm(t)
	keys := NewKeySet(realm.issuer() + "/protocol/openid-connect/certs")
	now := time.Now()
	keys.now = func() time.Time { return now }
	verifier := NewTokenVerifier(keys, realm.issuer(), testResource)
	ctx := t.Context()

	old := realm.accessToken(nil)
	if _, err := verifier.Verify(ctx, old); err != nil || realm.fetches.Load() != 1 {
		t.Fatalf("first token: %v, %d fetches", err, realm.fetches.Load())
	}
	realm.down.Store(true)
	now = now.Add(keyMaxAge + time.Minute)
	for range 10 {
		if _, err := verifier.Verify(ctx, old); err != nil {
			t.Fatalf("Keycloak down: a valid token was refused: %v", err)
		}
	}
	if n := realm.fetches.Load(); n != 2 {
		t.Fatalf("Keycloak down: %d fetches, want 2 (one try per keyRetryInterval)", n)
	}

	realm.rotate()
	realm.down.Store(false)
	now = now.Add(keyRetryInterval)
	if _, err := verifier.Verify(ctx, old); err == nil || realm.fetches.Load() != 3 {
		t.Fatalf("Keycloak back: old key %v, %d fetches", err, realm.fetches.Load())
	}
	if _, err := verifier.Verify(ctx, realm.accessToken(nil)); err != nil {
		t.Fatalf("current key: %v", err)
	}
}

func TestProtectedResourceMetadata(t *testing.T) {
	realm := newFakeRealm(t)
	mux := http.NewServeMux()
	newTestAuth(t, realm).Register(mux)
	for _, path := range []string{"/.well-known/oauth-protected-resource", "/.well-known/oauth-protected-resource/mcp"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		var doc struct {
			Resource string   `json:"resource"`
			Servers  []string `json:"authorization_servers"`
			Scopes   []string `json:"scopes_supported"`
		}
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &doc) != nil || doc.Resource != testResource ||
			len(doc.Servers) != 1 || doc.Servers[0] != realm.issuer() || len(doc.Scopes) != 1 || doc.Scopes[0] != "mcp-gateway" {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
		}
	}
}

type fakeRealm struct {
	t        *testing.T
	srv      *httptest.Server
	key      *rsa.PrivateKey
	signer   jose.Signer
	mu       sync.Mutex
	codes    map[string]codeGrant
	lastForm url.Values
	fetches  atomic.Int32
	down     atomic.Bool
}

type codeGrant struct {
	subject, nonce, verifier string
}

const (
	testResource = "https://mcp.example/mcp"
	testClient   = "mcp-connect"
	testSecret   = "connect-secret"
)

func newFakeRealm(t *testing.T) *fakeRealm {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: jose.JSONWebKey{Key: key, KeyID: "k1"}},
		(&jose.SignerOptions{}).WithType("JWT"))
	if err != nil {
		t.Fatal(err)
	}
	r := &fakeRealm{t: t, key: key, signer: signer, codes: map[string]codeGrant{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/realms/mcp/protocol/openid-connect/certs", func(w http.ResponseWriter, _ *http.Request) {
		r.fetches.Add(1)
		if r.down.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		r.mu.Lock()
		public := &r.key.PublicKey
		r.mu.Unlock()
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: public, KeyID: "k1", Algorithm: "RS256", Use: "sig"}}})
	})
	mux.HandleFunc("/realms/mcp/protocol/openid-connect/token", func(w http.ResponseWriter, req *http.Request) {
		_ = req.ParseForm()
		id, secret, _ := req.BasicAuth()
		r.mu.Lock()
		r.lastForm = req.PostForm
		grant, ok := r.codes[req.PostForm.Get("code")]
		delete(r.codes, req.PostForm.Get("code"))
		r.mu.Unlock()
		if !ok || id != testClient || secret != testSecret || oauthS256(req.PostForm.Get("code_verifier")) != grant.verifier {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		idToken := r.sign(map[string]any{"iss": r.issuer(), "aud": testClient, "sub": grant.subject, "nonce": grant.nonce,
			"typ": "ID", "azp": testClient, "exp": time.Now().Add(5 * time.Minute).Unix(), "iat": time.Now().Unix()})
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "opaque", "token_type": "Bearer", "expires_in": 60, "id_token": idToken})
	})
	r.srv = httptest.NewServer(mux)
	t.Cleanup(r.srv.Close)
	return r
}

func (r *fakeRealm) issuer() string { return r.srv.URL + "/realms/mcp" }

func (r *fakeRealm) keys() oidc.KeySet {
	return NewKeySet(r.issuer() + "/protocol/openid-connect/certs")
}

func (r *fakeRealm) rotate() {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		r.t.Fatal(err)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: jose.JSONWebKey{Key: key, KeyID: "k1"}},
		(&jose.SignerOptions{}).WithType("JWT"))
	if err != nil {
		r.t.Fatal(err)
	}
	r.mu.Lock()
	r.key, r.signer = key, signer
	r.mu.Unlock()
}

func (r *fakeRealm) sign(claims map[string]any) string {
	r.mu.Lock()
	signer := r.signer
	r.mu.Unlock()
	raw, err := jwt.Signed(signer).Claims(claims).Serialize()
	if err != nil {
		r.t.Fatal(err)
	}
	return raw
}

func (r *fakeRealm) accessToken(change func(map[string]any)) string {
	claims := map[string]any{"iss": r.issuer(), "aud": testResource, "sub": "user-a", "sid": "session-1",
		"azp": "claude-code", "typ": "Bearer", "scope": "openid mcp-gateway",
		"exp": time.Now().Add(time.Minute).Unix(), "iat": time.Now().Unix()}
	if change != nil {
		change(claims)
	}
	return r.sign(claims)
}

func (r *fakeRealm) expectCode(code, subject, nonce, challenge string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.codes[code] = codeGrant{subject: subject, nonce: nonce, verifier: challenge}
}
