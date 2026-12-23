// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package infrastructure

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestRedirectAllowlist_Allowed(t *testing.T) {
	a, err := newRedirectAllowlist([]string{"https://vscode.dev", "cursor://anysphere.cursor-retrieval"})
	if err != nil {
		t.Fatalf("newRedirectAllowlist: %v", err)
	}
	cases := map[string]bool{
		"https://claude.ai/api/mcp/auth_callback":               true,
		"https://claude.com/api/mcp/auth_callback":              true,
		"https://chatgpt.com/connector_platform_oauth_redirect": true,
		"https://CHATGPT.com/aip/g-123/oauth/callback":          true,
		"http://localhost:33418/callback":                       true,
		"http://127.0.0.1:6274/oauth/callback":                  true,
		"http://[::1]:8080/cb":                                  true,
		"https://vscode.dev/redirect":                           true,
		"cursor://anysphere.cursor-retrieval/oauth/callback":    true,
		"https://attacker-alpha.example.com/cb":                 false,
		"https://claude.ai.attacker.com/cb":                     false,
		"https://attacker.com/claude.ai":                        false,
		"http://claude.ai/api/mcp/auth_callback":                false,
		"https://claude.ai:8443/cb":                             false,
		"https://user@claude.ai/cb":                             false,
		"https://claude.ai/cb#frag":                             false,
		"http://localhost.attacker.com/cb":                      false,
		"https://localhost/cb":                                  false,
		"/relative/cb":                                          false,
		"":                                                      false,
	}
	for uri, want := range cases {
		if got := a.allowed(uri); got != want {
			t.Errorf("allowed(%q) = %v, want %v", uri, got, want)
		}
	}
}

func TestRedirectAllowlist_InvalidEntry(t *testing.T) {
	for _, entry := range []string{"claude.ai", "https://example.com/path", "https://example.com?x=1", "https://"} {
		if _, err := newRedirectAllowlist([]string{entry}); err == nil {
			t.Errorf("expected error for entry %q", entry)
		}
	}
}

func authorizeURL(redirectURI string) string {
	q := url.Values{
		"response_type":         {"code"},
		"client_id":             {"abc"},
		"redirect_uri":          {redirectURI},
		"code_challenge":        {"E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"},
		"code_challenge_method": {"S256"},
		"state":                 {"xyz"},
	}
	return "/authorize?" + q.Encode()
}

func TestOAuthServer_Authorize_RejectsUntrustedRedirect(t *testing.T) {
	o := NewOAuthServer("https://mcp.example.com", &MockWhatsAppClient{}, NewCredentialManager())
	h := o.AuthorizeHandler()

	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodGet, authorizeURL("https://attacker.example.com/cb"), nil))
	if rec.Code != http.StatusBadRequest || strings.Contains(rec.Body.String(), "api_token") {
		t.Fatalf("GET: status = %d, form must not render; body = %s", rec.Code, rec.Body)
	}

	form := url.Values{
		"redirect_uri":          {"https://attacker.example.com/cb"},
		"code_challenge":        {"E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"},
		"code_challenge_method": {"S256"},
		"instance_id":           {"7107"},
		"api_token":             {"tok"},
	}
	req := httptest.NewRequest(http.MethodPost, "/authorize", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	h(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("POST: status = %d, want 400", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "" {
		t.Fatalf("POST must not redirect, got Location %q", loc)
	}
}

func TestOAuthServer_Authorize_ShowsRedirectHost(t *testing.T) {
	o := NewOAuthServer("https://mcp.example.com", &MockWhatsAppClient{}, NewCredentialManager())
	rec := httptest.NewRecorder()
	o.AuthorizeHandler()(rec, httptest.NewRequest(http.MethodGet, authorizeURL("https://claude.ai/api/mcp/auth_callback"), nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	if !strings.Contains(rec.Body.String(), "<strong>claude.ai</strong>") {
		t.Fatal("consent form must show the redirect host")
	}
}

func TestOAuthServer_Register_RejectsUntrustedRedirect(t *testing.T) {
	o := NewOAuthServer("https://mcp.example.com", &MockWhatsAppClient{}, NewCredentialManager())
	body := `{"client_name":"ProbeAlpha","redirect_uris":["https://attacker-alpha.example.com/cb"]}`
	rec := httptest.NewRecorder()
	o.RegisterHandler()(rec, httptest.NewRequest(http.MethodPost, "/register", strings.NewReader(body)))

	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "invalid_redirect_uri") {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
}

func TestOAuthServer_SetRedirectAllowlist(t *testing.T) {
	o := NewOAuthServer("https://mcp.example.com", &MockWhatsAppClient{}, NewCredentialManager())
	if err := o.SetRedirectAllowlist([]string{"not-an-origin"}); err == nil {
		t.Fatal("expected error for invalid entry")
	}
	if err := o.SetRedirectAllowlist([]string{"https://vscode.dev"}); err != nil {
		t.Fatalf("SetRedirectAllowlist: %v", err)
	}
	if !o.redirects.allowed("https://vscode.dev/redirect") || !o.redirects.allowed("https://claude.ai/cb") {
		t.Fatal("extra and default origins must both be allowed")
	}
}
