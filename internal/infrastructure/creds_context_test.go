// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package infrastructure

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/green-api/green-api-mcp-gateway/internal/domain"
)

func TestProxyAuthManager_ValidateCredentials_DoesNotTouchStore(t *testing.T) {
	store := NewCredentialManager()
	var gotCtxCreds *domain.InstanceCredentials
	client := &MockWhatsAppClient{
		GetStateInstanceFunc: func(ctx context.Context, _ uint64) (*domain.StateInstanceResponse, error) {
			gotCtxCreds, _ = GetCredentialsFromContext(ctx)
			return &domain.StateInstanceResponse{StateInstance: "authorized"}, nil
		},
	}
	manager := NewProxyAuthManager(client, 300)

	creds := &domain.InstanceCredentials{InstanceID: 7107, APIToken: "tok"}
	if err := manager.ValidateCredentials(context.Background(), creds); err != nil {
		t.Fatalf("ValidateCredentials: %v", err)
	}
	if gotCtxCreds != creds {
		t.Fatalf("expected credentials in client context, got %+v", gotCtxCreds)
	}
	if ids := store.ListInstances(); len(ids) != 0 {
		t.Fatalf("store must stay empty, got %v", ids)
	}
}

func TestOAuthServer_ValidateCredentials_KeepsExistingStoreEntry(t *testing.T) {
	store := NewCredentialManager()
	existing := &domain.InstanceCredentials{InstanceID: 7107, APIToken: "existing"}
	store.AddInstance(existing)

	o := NewOAuthServer("https://mcp.example.com", &MockWhatsAppClient{}, store)
	if err := o.validateCredentials(context.Background(), &domain.InstanceCredentials{InstanceID: 7107, APIToken: "new"}); err != nil {
		t.Fatalf("validateCredentials: %v", err)
	}
	got, err := store.GetCredentials(7107)
	if err != nil || got != existing {
		t.Fatalf("store entry changed: got %+v, err %v", got, err)
	}
}

func TestOAuthServer_Register(t *testing.T) {
	o := NewOAuthServer("https://mcp.example.com", &MockWhatsAppClient{}, NewCredentialManager())
	h := o.RegisterHandler()

	t.Run("issues client_id", func(t *testing.T) {
		body := `{"redirect_uris":["https://claude.ai/api/mcp/auth_callback"],"client_name":"Claude"}`
		rec := httptest.NewRecorder()
		h(rec, httptest.NewRequest(http.MethodPost, "/register", strings.NewReader(body)))

		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
		}
		var resp map[string]interface{}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if id, _ := resp["client_id"].(string); id == "" {
			t.Fatalf("missing client_id: %v", resp)
		}
		if resp["token_endpoint_auth_method"] != "none" || resp["client_name"] != "Claude" {
			t.Fatalf("unexpected metadata: %v", resp)
		}
	})

	for name, body := range map[string]string{
		"missing redirect_uris":  `{}`,
		"malformed redirect_uri": `{"redirect_uris":["not a url"]}`,
		"malformed json":         `{`,
	} {
		t.Run(name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h(rec, httptest.NewRequest(http.MethodPost, "/register", strings.NewReader(body)))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", rec.Code)
			}
		})
	}

	t.Run("GET not allowed", func(t *testing.T) {
		rec := httptest.NewRecorder()
		h(rec, httptest.NewRequest(http.MethodGet, "/register", nil))
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want 405", rec.Code)
		}
	})
}

func TestOAuthServer_MetadataAdvertisesRegistration(t *testing.T) {
	o := NewOAuthServer("https://mcp.example.com", &MockWhatsAppClient{}, NewCredentialManager())
	rec := httptest.NewRecorder()
	o.MetadataHandler()(rec, httptest.NewRequest(http.MethodGet, "/.well-known/oauth-authorization-server", nil))

	var meta map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &meta); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if meta["registration_endpoint"] != "https://mcp.example.com/register" {
		t.Fatalf("registration_endpoint = %v", meta["registration_endpoint"])
	}
}
