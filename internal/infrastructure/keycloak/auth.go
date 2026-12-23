// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package keycloak

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"

	"github.com/green-api/green-api-mcp-gateway/internal/application"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure"
)

type TokenVerifier struct {
	verifier *oidc.IDTokenVerifier
}

func NewTokenVerifier(keys oidc.KeySet, issuer, resource string) *TokenVerifier {
	return &TokenVerifier{verifier: oidc.NewVerifier(issuer, keys, &oidc.Config{
		ClientID:             resource,
		SupportedSigningAlgs: []string{oidc.RS256},
	})}
}

var errNotAccessToken = errors.New("not an access token")

func (v *TokenVerifier) Verify(ctx context.Context, raw string) (infrastructure.Principal, error) {
	tok, err := v.verifier.Verify(ctx, raw)
	if err != nil {
		return infrastructure.Principal{}, err
	}
	var claims struct {
		Typ string `json:"typ"`
		Sid string `json:"sid"`
		Azp string `json:"azp"`
	}
	if err := tok.Claims(&claims); err != nil {
		return infrastructure.Principal{}, err
	}
	if claims.Typ != "Bearer" {
		return infrastructure.Principal{}, errNotAccessToken
	}
	if tok.Subject == "" || claims.Sid == "" {
		return infrastructure.Principal{}, errors.New("token has no user session")
	}
	return infrastructure.Principal{Subject: tok.Subject, SessionID: claims.Sid, ClientID: claims.Azp}, nil
}

type Auth struct {
	tokens      *TokenVerifier
	store       application.UserInstanceStore
	issuer      string
	resource    string
	scopes      []string
	metadataURL string
	page        *Page
}

func NewAuth(tokens *TokenVerifier, store application.UserInstanceStore, issuer, resource string, scopes []string, page *Page) (*Auth, error) {
	u, err := url.Parse(resource)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, fmt.Errorf("resource %q must be an absolute URL", resource)
	}
	return &Auth{
		tokens:      tokens,
		store:       store,
		issuer:      issuer,
		resource:    resource,
		scopes:      scopes,
		metadataURL: u.Scheme + "://" + u.Host + "/.well-known/oauth-protected-resource" + strings.TrimRight(u.Path, "/"),
		page:        page,
	}, nil
}

func (a *Auth) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scheme, raw, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		if !strings.EqualFold(scheme, "Bearer") || strings.TrimSpace(raw) == "" {
			a.unauthorized(w, r, "")
			return
		}
		principal, err := a.tokens.Verify(r.Context(), strings.TrimSpace(raw))
		if err != nil {
			a.unauthorized(w, r, "invalid_token")
			return
		}
		next.ServeHTTP(w, r.WithContext(infrastructure.WithUser(r.Context(), principal, a.store)))
	})
}

var drainTimeout = 2 * time.Second

func (a *Auth) unauthorized(w http.ResponseWriter, r *http.Request, errorCode string) {
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(drainTimeout))
	_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 64<<10))
	challenge := fmt.Sprintf(`Bearer resource_metadata=%q`, a.metadataURL)
	if len(a.scopes) > 0 {
		challenge += fmt.Sprintf(`, scope=%q`, strings.Join(a.scopes, " "))
	}
	if errorCode != "" {
		challenge += fmt.Sprintf(`, error=%q`, errorCode)
	}
	w.Header().Set("WWW-Authenticate", challenge)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
}

func (a *Auth) Register(mux *http.ServeMux) {
	metadata := a.metadataHandler()
	mux.HandleFunc("/.well-known/oauth-protected-resource", metadata)
	if u, _ := url.Parse(a.metadataURL); u != nil && u.Path != "/.well-known/oauth-protected-resource" {
		mux.HandleFunc(u.Path, metadata)
	}
	if a.page != nil {
		a.page.Register(mux)
	}
}

func (a *Auth) Start(context.Context) {}

func (a *Auth) metadataHandler() http.HandlerFunc {
	metadata := map[string]any{
		"resource":                 a.resource,
		"authorization_servers":    []string{a.issuer},
		"bearer_methods_supported": []string{"header"},
		"resource_name":            "GREEN-API",
	}
	if len(a.scopes) > 0 {
		metadata["scopes_supported"] = a.scopes
	}
	body, _ := json.Marshal(metadata)
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		_, _ = w.Write(body)
	}
}
