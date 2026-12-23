// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package keycloak

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/green-api/green-api-mcp-gateway/internal/domain"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure/greenapi"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure/instancestore"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure/monitoring"
)

const goodToken = "good-token-0123456789"

const otherMessengerToken = "whatsapp-token-0123456789"

const busyToken = "busy-token-0123456789"

type refused struct{}

func (refused) Error() string   { return "authentication error (HTTP 401)" }
func (refused) HTTPStatus() int { return http.StatusUnauthorized }

type pageRig struct {
	t         *testing.T
	realm     *fakeRealm
	page      *Page
	mux       *http.ServeMux
	store     *instancestore.Store
	cookies   map[string]*http.Cookie
	validated []domain.InstanceCredentials
	target    string
	forValue  string
}

func newPageRig(t *testing.T, opts ...func(*PageConfig)) *pageRig {
	t.Helper()
	r := &pageRig{t: t, realm: newFakeRealm(t), store: newTestStore(t), cookies: map[string]*http.Cookie{}}
	cfg := PageConfig{
		PublicBaseURL:   "https://mcp.example",
		Issuer:          r.realm.issuer(),
		ClientID:        testClient,
		ClientSecret:    testSecret,
		SessionKey:      bytes.Repeat([]byte{7}, 32),
		AllowedAPIHosts: []string{"api.green-api.com", "*.api.greenapi.com", "http://127.0.0.1"},
		MaxPerUser:      2,
		Keys:            r.realm.keys(),
		Store:           r.store,
		Validate: func(_ context.Context, c *domain.InstanceCredentials) error {
			r.validated = append(r.validated, *c)
			if c.APIToken == busyToken {
				return errors.New("GREEN-API request failed: context deadline exceeded")
			}
			if c.APIToken == otherMessengerToken {
				return WrongMessengerError{Messenger: "Telegram"}
			}
			if c.APIToken != goodToken {
				return refused{}
			}
			return nil
		},
	}
	for _, opt := range opts {
		opt(&cfg)
	}
	page, err := NewPage(cfg)
	if err != nil {
		t.Fatal(err)
	}
	r.page = page
	r.mux = http.NewServeMux()
	page.Register(r.mux)
	return r
}

func (r *pageRig) do(method, target string, form url.Values, headers map[string]string) *httptest.ResponseRecorder {
	var body *strings.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	} else {
		body = strings.NewReader("")
	}
	req := httptest.NewRequest(method, "https://mcp.example"+target, body)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Sec-Fetch-Site", "same-origin")
	}
	for k, v := range headers {
		if v == "" {
			req.Header.Del(k)
		} else {
			req.Header.Set(k, v)
		}
	}
	for _, c := range r.cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	r.mux.ServeHTTP(rec, req)
	for _, c := range rec.Result().Cookies() {
		name := strings.TrimPrefix(c.Name, "__Host-")
		if c.MaxAge < 0 {
			delete(r.cookies, name)
		} else {
			r.cookies[name] = c
		}
	}
	return rec
}

func (r *pageRig) signIn(subject string) {
	r.t.Helper()
	r.target, r.forValue = linkTarget(r.t, r.connectURL(subject))
	if loc := r.signInVia(r.target, subject); loc != r.target {
		r.t.Fatalf("after sign-in the browser goes to %q, want the link %q", loc, r.target)
	}
}

func (r *pageRig) connectURL(subject string) string {
	r.t.Helper()
	link, err := r.page.ConnectURL(subject)
	if err != nil {
		r.t.Fatal(err)
	}
	return link
}

func (r *pageRig) form(csrf string, fields url.Values) url.Values {
	fields.Set("csrf", csrf)
	fields.Set("for", r.forValue)
	return fields
}

func (r *pageRig) signInVia(target, subject string) string {
	r.t.Helper()
	rec := r.authorize(target, subject)
	if rec.Code != http.StatusSeeOther || r.cookies[sessionCookie] == nil {
		r.t.Fatalf("callback: %d %s", rec.Code, rec.Body)
	}
	return rec.Header().Get("Location")
}

func (r *pageRig) authorize(target, subject string) *httptest.ResponseRecorder {
	r.t.Helper()
	rec := r.do(http.MethodGet, target, nil, nil)
	if rec.Code != http.StatusFound {
		r.t.Fatalf("page without session: %d %s", rec.Code, rec.Body)
	}
	auth, _ := url.Parse(rec.Header().Get("Location"))
	q := auth.Query()
	if !strings.HasPrefix(auth.String(), r.realm.issuer()+"/protocol/openid-connect/auth") || q.Get("client_id") != testClient ||
		q.Get("code_challenge_method") != "S256" || q.Get("redirect_uri") != "https://mcp.example/instances/callback" ||
		q.Get("scope") != "openid" || q.Get("nonce") == "" || q.Get("state") == "" {
		r.t.Fatalf("authorization request %s", auth)
	}
	r.realm.expectCode("code-"+subject, subject, q.Get("nonce"), q.Get("code_challenge"))
	return r.do(http.MethodGet, "/instances/callback?code=code-"+subject+"&state="+url.QueryEscape(q.Get("state")), nil, nil)
}

var csrfField = regexp.MustCompile(`name="csrf" value="([^"]+)"`)

func (r *pageRig) csrf() string {
	r.t.Helper()
	rec := r.do(http.MethodGet, r.target, nil, nil)
	m := csrfField.FindStringSubmatch(rec.Body.String())
	if rec.Code != 200 || m == nil {
		r.t.Fatalf("page: %d %s", rec.Code, rec.Body)
	}
	return m[1]
}

func TestSignInAttachDetach(t *testing.T) {
	r := newPageRig(t)
	r.signIn("user-a")
	csrf := r.csrf()

	rec := r.do(http.MethodPost, "/instances/attach", r.form(csrf, url.Values{"instance_id": {"1001"}, "api_token": {goodToken}}), nil)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != r.target {
		t.Fatalf("attach: %d %s", rec.Code, rec.Body)
	}
	got, err := r.store.Get(context.Background(), "user-a", 1001)
	if err != nil || got.APIToken != goodToken || got.APIURL != "https://api.green-api.com" {
		t.Fatalf("stored %+v %v", got, err)
	}
	if _, err := r.store.Get(context.Background(), "user-b", 1001); !errors.Is(err, domain.ErrInstanceNotAttached) {
		t.Fatal("attached for another user")
	}
	page := r.do(http.MethodGet, r.target, nil, nil)
	if !strings.Contains(page.Body.String(), "<strong>1001</strong>") || strings.Contains(page.Body.String(), goodToken) ||
		strings.Contains(page.Body.String(), "user-a") {
		t.Fatalf("page must list the instance and never the token or the account:\n%s", page.Body)
	}
	csp := page.Header().Get("Content-Security-Policy")
	if page.Header().Get("Referrer-Policy") != "same-origin" || !strings.Contains(csp, "frame-ancestors 'none'") ||
		!strings.Contains(csp, "form-action 'self' "+r.realm.srv.URL+";") {
		t.Fatalf("security headers %v", page.Header())
	}

	rec = r.do(http.MethodPost, "/instances/detach", r.form(csrf, url.Values{"instance_id": {"1001"}}), nil)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != r.target {
		t.Fatalf("detach: %d", rec.Code)
	}
	if _, err := r.store.Get(context.Background(), "user-a", 1001); !errors.Is(err, domain.ErrInstanceNotAttached) {
		t.Fatal("still attached")
	}
}

func TestAttachRefusals(t *testing.T) {
	r := newPageRig(t)
	r.signIn("user-a")
	csrf := r.csrf()
	form := func(change func(url.Values)) url.Values {
		v := r.form(csrf, url.Values{"instance_id": {"1001"}, "api_token": {goodToken}})
		change(v)
		return v
	}
	for _, tt := range []struct {
		name    string
		form    url.Values
		headers map[string]string
		status  int
	}{
		{"no CSRF token", form(func(v url.Values) { v.Del("csrf") }), nil, http.StatusForbidden},
		{"wrong CSRF token", form(func(v url.Values) { v.Set("csrf", "x") }), nil, http.StatusForbidden},
		{"cross-site post", form(func(url.Values) {}), map[string]string{"Sec-Fetch-Site": "cross-site"}, http.StatusForbidden},
		{"no fetch metadata, foreign origin", form(func(url.Values) {}), map[string]string{"Sec-Fetch-Site": "", "Origin": "https://evil.example"}, http.StatusForbidden},
		{"rejected by GREEN-API", form(func(v url.Values) { v.Set("api_token", "bad") }), nil, http.StatusUnprocessableEntity},
		{"not a number", form(func(v url.Values) { v.Set("instance_id", "abc") }), nil, http.StatusUnprocessableEntity},
		{"no token", form(func(v url.Values) { v.Set("api_token", "") }), nil, http.StatusUnprocessableEntity},
		{"foreign API host", form(func(v url.Values) { v.Set("api_url", "https://evil.example") }), nil, http.StatusUnprocessableEntity},
		{"lookalike host", form(func(v url.Values) { v.Set("api_url", "https://api.green-api.com.evil.example") }), nil, http.StatusUnprocessableEntity},
		{"plain HTTP", form(func(v url.Values) { v.Set("api_url", "http://api.green-api.com") }), nil, http.StatusUnprocessableEntity},
		{"URL with a path", form(func(v url.Values) { v.Set("api_url", "https://api.green-api.com/x") }), nil, http.StatusUnprocessableEntity},
		{"credentials in URL", form(func(v url.Values) { v.Set("api_url", "https://u:p@api.green-api.com") }), nil, http.StatusUnprocessableEntity},
		{"another port", form(func(v url.Values) { v.Set("api_url", "https://api.green-api.com:8443") }), nil, http.StatusUnprocessableEntity},
		{"instance ID a tool cannot name", form(func(v url.Values) { v.Set("instance_id", "9007199254740993") }), nil, http.StatusUnprocessableEntity},
		{"token with a slash", form(func(v url.Values) { v.Set("api_token", "abc/../x") }), nil, http.StatusUnprocessableEntity},
		{"token with a query", form(func(v url.Values) { v.Set("api_token", "abc?x=1") }), nil, http.StatusUnprocessableEntity},
		{"token with a fragment", form(func(v url.Values) { v.Set("api_token", "abc#x") }), nil, http.StatusUnprocessableEntity},
		{"token with an escape", form(func(v url.Values) { v.Set("api_token", "abc%2Fx") }), nil, http.StatusUnprocessableEntity},
		{"token with a space", form(func(v url.Values) { v.Set("api_token", "abc def") }), nil, http.StatusUnprocessableEntity},
		{"dot segment", form(func(v url.Values) { v.Set("api_token", "..") }), nil, http.StatusUnprocessableEntity},
	} {
		t.Run(tt.name, func(t *testing.T) {
			before := len(r.validated)
			rec := r.do(http.MethodPost, "/instances/attach", tt.form, tt.headers)
			if rec.Code != tt.status {
				t.Fatalf("status %d, want %d: %s", rec.Code, tt.status, rec.Body)
			}
			if list, _ := r.store.List(context.Background(), "user-a"); len(list) != 0 {
				t.Fatalf("stored %+v", list)
			}
			if tt.status == http.StatusForbidden && len(r.validated) != before {
				t.Fatal("validated a refused post")
			}
		})
	}
}

func TestAllowedHostsAndLimit(t *testing.T) {
	r := newPageRig(t)
	r.signIn("user-a")
	csrf := r.csrf()
	attach := func(id, apiURL, token string) int {
		return r.do(http.MethodPost, "/instances/attach", r.form(csrf, url.Values{"instance_id": {id}, "api_token": {token}, "api_url": {apiURL}}), nil).Code
	}
	if code := attach("7103", "https://7103.api.greenapi.com", goodToken); code != http.StatusSeeOther {
		t.Fatalf("wildcard host: %d", code)
	}
	if code := attach("1002", "http://127.0.0.1", goodToken); code != http.StatusSeeOther {
		t.Fatalf("explicit http host: %d", code)
	}
	if code := attach("7104", "https://7104.api.greenapi.com:443", goodToken); code != http.StatusUnprocessableEntity {
		t.Fatalf("third instance over the limit of 2 (the standard port is accepted): %d", code)
	}
	if got, _ := normalizeAPIURL("https://API.green-api.com:443/", r.page.cfg.AllowedAPIHosts); got != "https://api.green-api.com" {
		t.Fatalf("normalized %q", got)
	}
	if got, _ := normalizeAPIURL("http://127.0.0.1:8767", r.page.cfg.AllowedAPIHosts); got != "http://127.0.0.1:8767" {
		t.Fatalf("development host with a port: %q", got)
	}
	if code := attach("1003", "", goodToken); code != http.StatusUnprocessableEntity {
		t.Fatalf("third instance over the limit of 2: %d", code)
	}
	if code := attach("1002", "http://127.0.0.1", goodToken); code != http.StatusSeeOther {
		t.Fatalf("replacing an attached instance at the limit: %d", code)
	}
}

type listFails struct{ *instancestore.Store }

func (listFails) List(context.Context, string) ([]domain.AttachedInstance, error) {
	return nil, instancestore.ErrUnavailable
}

func TestListFailureIsNotAnEmptyList(t *testing.T) {
	r := newPageRig(t)
	r.signIn(subjectA)
	r.page.cfg.Store = listFails{r.store}
	page := r.do(http.MethodGet, r.target, nil, nil)
	body := page.Body.String()
	if page.Code != http.StatusInternalServerError || !strings.Contains(body, msgListFailed) || strings.Contains(body, "No instances attached") ||
		strings.Contains(body, `name="api_token"`) || !strings.Contains(body, ">Retry<") {
		t.Fatalf("%d %s", page.Code, body)
	}
}

func TestAttachWhileGreenAPIUnavailable(t *testing.T) {
	r := newPageRig(t)
	r.signIn(subjectA)
	rec := r.do(http.MethodPost, "/instances/attach", r.form(r.csrf(), url.Values{"instance_id": {"1001"}, "api_token": {busyToken}}), nil)
	body := rec.Body.String()
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(body, "Unable to verify instance credentials.") || strings.Contains(body, "Check the instance ID") ||
		!strings.Contains(body, `name="api_token"`) {
		t.Fatalf("unavailable check: %d %s", rec.Code, body)
	}
	if list, _ := r.store.List(context.Background(), subjectA); len(list) != 0 {
		t.Fatalf("stored without a check: %+v", list)
	}
}

func TestConcurrentSignIns(t *testing.T) {
	r := newPageRig(t)
	target, _ := linkTarget(t, r.connectURL(subjectA))
	start := func() url.Values {
		rec := r.do(http.MethodGet, target, nil, nil)
		auth, _ := url.Parse(rec.Header().Get("Location"))
		return auth.Query()
	}
	first := start()
	second := start()
	r.realm.expectCode("code-1", subjectA, first.Get("nonce"), first.Get("code_challenge"))
	if rec := r.do(http.MethodGet, "/instances/callback?code=code-1&state="+url.QueryEscape(first.Get("state")), nil, nil); rec.Code != http.StatusBadRequest ||
		r.cookies[sessionCookie] != nil || r.cookies[loginCookie] == nil {
		t.Fatalf("older tab: %d, or it dropped the latest sign-in", rec.Code)
	}
	r.realm.expectCode("code-2", subjectA, second.Get("nonce"), second.Get("code_challenge"))
	if rec := r.do(http.MethodGet, "/instances/callback?code=code-2&state="+url.QueryEscape(second.Get("state")), nil, nil); rec.Code != http.StatusSeeOther ||
		rec.Header().Get("Location") != target || r.cookies[sessionCookie] == nil || r.cookies[loginCookie] != nil {
		t.Fatalf("latest tab: %d", rec.Code)
	}
}

func TestPostWithoutSessionOrStaleLogin(t *testing.T) {
	r := newPageRig(t)
	if rec := r.do(http.MethodPost, "/instances/attach", url.Values{"instance_id": {"1"}, "api_token": {goodToken}}, nil); rec.Code != http.StatusBadRequest || len(r.validated) != 0 {
		t.Fatalf("attach without session: %d", rec.Code)
	}
	if rec := r.do(http.MethodGet, "/instances/callback?code=x&state=y", nil, nil); rec.Code != http.StatusBadRequest || r.cookies[sessionCookie] != nil {
		t.Fatalf("callback without transaction: %d", rec.Code)
	}
	target, _ := linkTarget(t, r.connectURL("user-a"))
	r.do(http.MethodGet, target, nil, nil)
	if rec := r.do(http.MethodGet, "/instances/callback?code=x&state=forged", nil, nil); rec.Code != http.StatusBadRequest ||
		r.cookies[sessionCookie] != nil || r.cookies[loginCookie] == nil {
		t.Fatalf("forged state: %d, or the current sign-in was dropped", rec.Code)
	}
	r.cookies[sessionCookie] = &http.Cookie{Name: "__Host-" + sessionCookie, Value: "AAAA"}
	if rec := r.do(http.MethodGet, target, nil, nil); rec.Code != http.StatusFound {
		t.Fatalf("tampered session accepted: %d", rec.Code)
	}
}

func TestSignOut(t *testing.T) {
	r := newPageRig(t)
	r.signIn(subjectA)
	if r.page.SignOutURL() != "https://mcp.example/instances/sign-out" {
		t.Fatalf("sign-out URL %q", r.page.SignOutURL())
	}
	if page := r.do(http.MethodGet, r.target, nil, nil); !strings.Contains(page.Body.String(), signOutLink) {
		t.Fatalf("the page has no sign-out link:\n%s", page.Body)
	}
	want := r.realm.issuer() + "/protocol/openid-connect/logout?client_id=" + testClient
	rec := r.do(http.MethodGet, "/instances/sign-out", nil, nil)
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != want || r.cookies[sessionCookie] != nil {
		t.Fatalf("sign out: %d to %q, page session kept %v", rec.Code, rec.Header().Get("Location"), r.cookies[sessionCookie] != nil)
	}
	if rec := r.do(http.MethodGet, r.target, nil, nil); rec.Code != http.StatusFound || !strings.HasPrefix(rec.Header().Get("Location"), r.realm.issuer()) {
		t.Fatalf("page after signing out: %d", rec.Code)
	}
	fresh := newPageRig(t)
	if rec := fresh.do(http.MethodGet, "/instances/sign-out", nil, nil); rec.Code != http.StatusFound || !strings.HasPrefix(rec.Header().Get("Location"), fresh.realm.issuer()+"/protocol/openid-connect/logout?") {
		t.Fatalf("sign out without a page session: %d", rec.Code)
	}
	for _, path := range []string{"/instances/signout", "/instances/logout", "/instances/end-session"} {
		if rec := r.do(http.MethodGet, path, nil, nil); rec.Code != http.StatusNotFound {
			t.Fatalf("%s: %d, an old sign-out route", path, rec.Code)
		}
	}
}

func TestPageRequiresALink(t *testing.T) {
	r := newPageRig(t)
	page := r.do(http.MethodGet, "/instances", nil, nil)
	if page.Code != http.StatusBadRequest || !strings.Contains(page.Body.String(), msgNoLink) ||
		!strings.Contains(page.Body.String(), "Request a new link from your AI client.") || strings.Contains(page.Body.String(), ">Retry<") ||
		strings.Contains(page.Body.String(), "<form") || !strings.Contains(page.Body.String(), signOutLink) || r.cookies[loginCookie] != nil {
		t.Fatalf("page without a link: %d\n%s", page.Code, page.Body)
	}

	r.signIn("user-a")
	csrf := r.csrf()
	for _, path := range []string{"/instances/attach", "/instances/detach"} {
		rec := r.do(http.MethodPost, path, url.Values{"csrf": {csrf}, "instance_id": {"1001"}, "api_token": {goodToken}}, nil)
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/instances" {
			t.Fatalf("%s without a link: %d %q", path, rec.Code, rec.Header().Get("Location"))
		}
	}
	if len(r.validated) != 0 {
		t.Fatalf("validated a post without a link: %d", len(r.validated))
	}

	for _, req := range [][2]string{{http.MethodPost, "/instances/signout"}, {http.MethodGet, "/instances/login"}} {
		if rec := r.do(req[0], req[1], url.Values{"csrf": {csrf}, "for": {r.forValue}}, nil); rec.Code != http.StatusNotFound {
			t.Fatalf("%s %s: %d", req[0], req[1], rec.Code)
		}
	}
	if r.cookies[sessionCookie] == nil {
		t.Fatal("page session ended")
	}
}

const signOutLink = `<a href="/instances/sign-out">Sign out</a>`

const (
	subjectA = "aaaa1111-0000-4000-8000-000000000001"
	subjectB = "bbbb2222-0000-4000-8000-000000000002"
)

func linkTarget(t *testing.T, link string) (string, string) {
	t.Helper()
	u, err := url.Parse(link)
	if err != nil || u.Scheme+"://"+u.Host != "https://mcp.example" || u.Path != "/instances" || u.Query().Get("for") == "" {
		t.Fatalf("connect link %q", link)
	}
	return u.RequestURI(), u.Query().Get("for")
}

func TestConnectLinkRefusesAnotherAccount(t *testing.T) {
	r := newPageRig(t)
	target, forValue := linkTarget(t, r.connectURL(subjectA))

	rec := r.authorize(target, subjectB)
	body := rec.Body.String()
	if rec.Code != http.StatusConflict || r.cookies[sessionCookie] != nil ||
		!strings.Contains(body, "Sign in to manage instances") || !strings.Contains(body, `action="/instances/sign-out"`) ||
		!strings.Contains(body, signOutLink) ||
		!strings.Contains(body, `name="for" value="`+forValue+`"`) || !strings.Contains(body, "may disconnect other AI clients") ||
		strings.Contains(body, `name="api_token"`) || strings.Contains(body, `name="csrf"`) || strings.Contains(body, "Detach") ||
		strings.Contains(body, "aaaa1111") || strings.Contains(body, "bbbb2222") || strings.Contains(body, "private window") {
		t.Fatalf("another account: %d\n%s", rec.Code, body)
	}
	rec = r.do(http.MethodPost, "/instances/attach", url.Values{"csrf": {"x"}, "for": {forValue}, "instance_id": {"1001"}, "api_token": {goodToken}}, nil)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), msgFormExpired) || len(r.validated) != 0 {
		t.Fatalf("attach without a page session: %d, validated %d", rec.Code, len(r.validated))
	}
	for _, sub := range []string{subjectA, subjectB} {
		if list, _ := r.store.List(context.Background(), sub); len(list) != 0 {
			t.Fatalf("stored for %s: %+v", sub, list)
		}
	}
	if loc := r.signInVia(target, subjectA); loc != target {
		t.Fatalf("after sign-in the browser goes to %q", loc)
	}
	if page := r.do(http.MethodGet, target, nil, nil); page.Code != http.StatusOK || !strings.Contains(page.Body.String(), `name="for" value="`+forValue+`"`) {
		t.Fatalf("matching account: %d\n%s", page.Code, page.Body)
	}
}

func (r *pageRig) signInAgain(forValue string) url.Values {
	r.t.Helper()
	rec := r.do(http.MethodPost, "/instances/sign-out", url.Values{"for": {forValue}}, nil)
	logout, _ := url.Parse(rec.Header().Get("Location"))
	q := logout.Query()
	if rec.Code != http.StatusSeeOther || !strings.HasPrefix(logout.String(), r.realm.issuer()+"/protocol/openid-connect/logout?") ||
		q.Get("client_id") != testClient || q.Get("post_logout_redirect_uri") != "https://mcp.example/instances/resume" ||
		q.Get("state") == "" || q.Has("id_token_hint") || r.cookies[resumeCookie] == nil ||
		r.cookies[sessionCookie] != nil || r.cookies[loginCookie] != nil {
		r.t.Fatalf("sign in again: %d to %s", rec.Code, logout)
	}
	return q
}

func (r *pageRig) resumeAs(state, subject string) (*httptest.ResponseRecorder, string) {
	r.t.Helper()
	rec := r.do(http.MethodGet, "/instances/resume?state="+url.QueryEscape(state), nil, nil)
	auth, _ := url.Parse(rec.Header().Get("Location"))
	q := auth.Query()
	if rec.Code != http.StatusFound || !strings.HasPrefix(auth.String(), r.realm.issuer()+"/protocol/openid-connect/auth") ||
		r.cookies[resumeCookie] != nil || r.cookies[loginCookie] == nil {
		r.t.Fatalf("resume: %d to %s", rec.Code, auth)
	}
	r.realm.expectCode("code-"+subject, subject, q.Get("nonce"), q.Get("code_challenge"))
	return r.do(http.MethodGet, "/instances/callback?code=code-"+subject+"&state="+url.QueryEscape(q.Get("state")), nil, nil), q.Get("state")
}

func TestSignInAgainResumesForTheSameLink(t *testing.T) {
	r := newPageRig(t)
	target, forValue := linkTarget(t, r.connectURL(subjectA))
	if rec := r.authorize(target, subjectB); rec.Code != http.StatusConflict {
		t.Fatalf("mismatch: %d", rec.Code)
	}

	logout := r.signInAgain(forValue)
	rec, firstState := r.resumeAs(logout.Get("state"), subjectB)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "Sign in again") || r.cookies[sessionCookie] != nil {
		t.Fatalf("wrong account again: %d", rec.Code)
	}

	logout = r.signInAgain(forValue)
	rec, secondState := r.resumeAs(logout.Get("state"), subjectA)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != target || r.cookies[sessionCookie] == nil || firstState == secondState {
		t.Fatalf("link's account: %d to %q", rec.Code, rec.Header().Get("Location"))
	}
	page := r.do(http.MethodGet, target, nil, nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), `name="api_token"`) {
		t.Fatalf("page after recovery: %d", page.Code)
	}
	csrf := csrfField.FindStringSubmatch(page.Body.String())[1]
	if rec := r.do(http.MethodPost, "/instances/attach", url.Values{"csrf": {csrf}, "for": {forValue}, "instance_id": {"1001"}, "api_token": {goodToken}}, nil); rec.Code != http.StatusSeeOther {
		t.Fatalf("attach after recovery: %d", rec.Code)
	}
	if _, err := r.store.Get(context.Background(), subjectA, 1001); err != nil {
		t.Fatalf("attached for the link's account: %v", err)
	}
	if list, _ := r.store.List(context.Background(), subjectB); len(list) != 0 {
		t.Fatalf("attached for B: %+v", list)
	}
}

func TestSignInAgainRefusals(t *testing.T) {
	r := newPageRig(t)
	start := time.Now()
	r.page.now = func() time.Time { return start }
	target, forValue := linkTarget(t, r.connectURL(subjectA))
	r.authorize(target, subjectB)

	rec := r.do(http.MethodPost, "/instances/sign-out", url.Values{"for": {forValue}}, map[string]string{"Sec-Fetch-Site": "cross-site"})
	if rec.Code != http.StatusForbidden || r.cookies[resumeCookie] != nil {
		t.Fatalf("cross-origin sign in again: %d", rec.Code)
	}
	if rec := r.do(http.MethodPost, "/instances/sign-out", url.Values{"for": {"A" + forValue}}, nil); rec.Code != http.StatusBadRequest || r.cookies[resumeCookie] != nil {
		t.Fatalf("forged link: %d", rec.Code)
	}

	logout := r.signInAgain(forValue)
	if rec := r.do(http.MethodGet, "/instances/resume?state=forged", nil, nil); rec.Code != http.StatusBadRequest || r.cookies[loginCookie] != nil || r.cookies[resumeCookie] == nil {
		t.Fatalf("forged state: %d", rec.Code)
	}
	if rec := r.do(http.MethodGet, "/instances/resume?state="+url.QueryEscape(logout.Get("state")), nil, nil); rec.Code != http.StatusFound || r.cookies[resumeCookie] != nil {
		t.Fatalf("genuine return after a forged one: %d", rec.Code)
	}
	delete(r.cookies, loginCookie)
	if rec := r.do(http.MethodGet, "/instances/resume?state=x", nil, nil); rec.Code != http.StatusBadRequest || r.cookies[loginCookie] != nil {
		t.Fatalf("no continuation: %d", rec.Code)
	}

	logout = r.signInAgain(forValue)
	if rec := r.do(http.MethodGet, "/instances/sign-out", nil, nil); rec.Code != http.StatusFound || r.cookies[resumeCookie] != nil {
		t.Fatalf("sign-out kept the continuation: %d", rec.Code)
	}
	if rec := r.do(http.MethodGet, "/instances/resume?state="+url.QueryEscape(logout.Get("state")), nil, nil); rec.Code != http.StatusBadRequest || r.cookies[loginCookie] != nil {
		t.Fatalf("resumed after an ordinary sign-out: %d", rec.Code)
	}

	r.page.now = func() time.Time { return start.Add(bindingLifetime - time.Minute) }
	logout = r.signInAgain(forValue)
	r.page.now = func() time.Time { return start.Add(bindingLifetime + time.Minute) }
	rec = r.do(http.MethodGet, "/instances/resume?state="+url.QueryEscape(logout.Get("state")), nil, nil)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), msgLinkRejected) || r.cookies[loginCookie] != nil {
		t.Fatalf("resume after the link expired: %d", rec.Code)
	}
}

func TestStalePageSessionOfAnotherAccount(t *testing.T) {
	r := newPageRig(t)
	r.signIn(subjectA)
	csrf := r.csrf()
	if rec := r.do(http.MethodPost, "/instances/attach", r.form(csrf, url.Values{"instance_id": {"1001"}, "api_token": {goodToken}}), nil); rec.Code != http.StatusSeeOther {
		t.Fatalf("attach for A: %d", rec.Code)
	}

	targetB, forB := linkTarget(t, r.connectURL(subjectB))
	rec := r.do(http.MethodGet, targetB, nil, nil)
	if rec.Code != http.StatusFound || r.cookies[sessionCookie] != nil || r.cookies[loginCookie] == nil {
		t.Fatalf("B's link with A's page session: %d, session kept %v", rec.Code, r.cookies[sessionCookie] != nil)
	}
	if loc := r.signInVia(targetB, subjectB); loc != targetB {
		t.Fatalf("after sign-in as B the browser goes to %q", loc)
	}
	page := r.do(http.MethodGet, targetB, nil, nil)
	if page.Code != http.StatusOK || strings.Contains(page.Body.String(), "<strong>1001</strong>") ||
		!strings.Contains(page.Body.String(), `name="for" value="`+forB+`"`) {
		t.Fatalf("B's page: %d\n%s", page.Code, page.Body)
	}
	if _, err := r.store.Get(context.Background(), subjectA, 1001); err != nil {
		t.Fatalf("A's instance: %v", err)
	}
}

func TestConnectLinkForTheSignedInAccount(t *testing.T) {
	r := newPageRig(t)
	r.signIn(subjectA)
	page := r.do(http.MethodGet, r.target, nil, nil)
	if page.Code != http.StatusOK || strings.Contains(page.Body.String(), "aaaa1111") {
		t.Fatalf("page: %d\n%s", page.Code, page.Body)
	}
	csrf := csrfField.FindStringSubmatch(page.Body.String())[1]
	rec := r.do(http.MethodPost, "/instances/attach", r.form(csrf, url.Values{"instance_id": {"1001"}, "api_token": {goodToken}}), nil)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != r.target {
		t.Fatalf("attach: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	if _, err := r.store.Get(context.Background(), subjectA, 1001); err != nil {
		t.Fatal(err)
	}

	r.page.now = func() time.Time { return time.Now().Add(bindingLifetime + time.Minute) }
	page = r.do(http.MethodGet, r.target, nil, nil)
	if page.Code != http.StatusBadRequest || !strings.Contains(page.Body.String(), msgLinkRejected) ||
		strings.Contains(page.Body.String(), "<form") || !strings.Contains(page.Body.String(), signOutLink) {
		t.Fatalf("expired link: %d %s", page.Code, page.Body)
	}
	rec = r.do(http.MethodPost, "/instances/detach", r.form(csrf, url.Values{"instance_id": {"1001"}}), nil)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), msgLinkRejected) || strings.Contains(rec.Body.String(), ">Retry<") {
		t.Fatalf("detach with an expired link: %d", rec.Code)
	}
	if _, err := r.store.Get(context.Background(), subjectA, 1001); err != nil {
		t.Fatalf("detached through an expired link: %v", err)
	}
}

func TestLinkExpiringDuringSignIn(t *testing.T) {
	r := newPageRig(t)
	start := time.Now()
	r.page.now = func() time.Time { return start }
	target, _ := linkTarget(t, r.connectURL(subjectA))
	r.page.now = func() time.Time { return start.Add(bindingLifetime - time.Minute) }
	rec := r.do(http.MethodGet, target, nil, nil)
	if rec.Code != http.StatusFound {
		t.Fatalf("link before expiry: %d", rec.Code)
	}
	auth, _ := url.Parse(rec.Header().Get("Location"))
	q := auth.Query()
	r.realm.expectCode("code-a", subjectA, q.Get("nonce"), q.Get("code_challenge"))
	r.page.now = func() time.Time { return start.Add(bindingLifetime + time.Minute) }
	rec = r.do(http.MethodGet, "/instances/callback?code=code-a&state="+url.QueryEscape(q.Get("state")), nil, nil)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), msgLinkRejected) || r.cookies[sessionCookie] != nil {
		t.Fatalf("callback with an expired link: %d %s", rec.Code, rec.Body)
	}
}

func TestSignInErrorShowsNoKeycloakText(t *testing.T) {
	r := newPageRig(t)
	target, forValue := linkTarget(t, r.connectURL(subjectA))
	rec := r.do(http.MethodGet, target, nil, nil)
	auth, _ := url.Parse(rec.Header().Get("Location"))
	state := auth.Query().Get("state")
	rec = r.do(http.MethodGet, "/instances/callback?error=access_denied&error_description=user+someone%40example.com&state="+url.QueryEscape(state), nil, nil)
	body := rec.Body.String()
	if rec.Code != http.StatusUnauthorized || !strings.Contains(body, msgSignInFailed) ||
		strings.Contains(body, "access_denied") || strings.Contains(body, "example.com") ||
		!strings.Contains(body, `action="/instances"`) || !strings.Contains(body, `name="for" value="`+forValue+`"`) {
		t.Fatalf("sign-in error: %d %s", rec.Code, body)
	}
	if rec := r.do(http.MethodGet, target, nil, nil); rec.Code != http.StatusFound {
		t.Fatalf("another attempt: %d", rec.Code)
	}
}

func TestForgedConnectLink(t *testing.T) {
	r := newPageRig(t)
	page := r.do(http.MethodGet, "/instances?for=AAAAforged", nil, nil)
	if page.Code != http.StatusBadRequest || !strings.Contains(page.Body.String(), msgLinkRejected) || strings.Contains(page.Body.String(), `name="api_token"`) {
		t.Fatalf("forged link: %d %s", page.Code, page.Body)
	}
	r.signIn(subjectB)
	csrf := r.csrf()
	if rec := r.do(http.MethodPost, "/instances/attach", url.Values{"csrf": {csrf}, "for": {"AAAAforged"}, "instance_id": {"1001"}, "api_token": {goodToken}}, nil); rec.Code != http.StatusSeeOther ||
		len(r.validated) != 0 {
		t.Fatalf("attach with a forged link: %d", rec.Code)
	}
	if rec := r.do(http.MethodGet, "/instances?for="+url.QueryEscape(r.cookies[sessionCookie].Value), nil, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("session cookie accepted as a link: %d", rec.Code)
	}
}

func TestRefusedPostKeepsTheLink(t *testing.T) {
	r := newPageRig(t)
	r.signIn(subjectA)
	target, forValue := r.target, r.forValue
	csrf := r.csrf()
	attach := url.Values{"csrf": {csrf}, "for": {forValue}, "instance_id": {"1001"}, "api_token": {goodToken}}

	rec := r.do(http.MethodPost, "/instances/attach", url.Values{"csrf": {"x"}, "for": {forValue}, "instance_id": {"1001"}, "api_token": {goodToken}}, nil)
	body := rec.Body.String()
	if rec.Code != http.StatusForbidden || !strings.Contains(body, `name="for" value="`+forValue+`"`) || !strings.Contains(body, `action="/instances"`) ||
		strings.Contains(body, `name="api_token"`) || strings.Contains(body, `name="csrf"`) {
		t.Fatalf("CSRF failure: %d\n%s", rec.Code, body)
	}
	if rec := r.do(http.MethodPost, "/instances/attach", url.Values{"csrf": {"x"}, "instance_id": {"1001"}, "api_token": {goodToken}}, nil); rec.Code != http.StatusForbidden ||
		strings.Contains(rec.Body.String(), `name="for"`) || strings.Contains(rec.Body.String(), `name="api_token"`) {
		t.Fatalf("CSRF failure without a link: %d\n%s", rec.Code, rec.Body)
	}

	r.page.now = func() time.Time { return time.Now().Add(r.page.cfg.SessionLifetime + time.Minute) }
	rec = r.do(http.MethodPost, "/instances/attach", attach, nil)
	if body := rec.Body.String(); rec.Code != http.StatusForbidden || !strings.Contains(body, msgFormExpired) ||
		!strings.Contains(body, ">Retry<") || !strings.Contains(body, `name="for" value="`+forValue+`"`) {
		t.Fatalf("expired session: %d %s", rec.Code, body)
	}
	if loc := r.signInVia(target, subjectA); loc != target {
		t.Fatalf("after signing in again the browser goes to %q", loc)
	}
	page := r.do(http.MethodGet, target, nil, nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), `name="for" value="`+forValue+`"`) {
		t.Fatalf("page after signing in again: %d", page.Code)
	}
	if len(r.validated) != 0 {
		t.Fatalf("refused posts were validated: %d", len(r.validated))
	}
	if list, _ := r.store.List(context.Background(), subjectA); len(list) != 0 {
		t.Fatalf("stored %+v", list)
	}
}

func TestValidateWithGetState(t *testing.T) {
	for name, tc := range map[string]struct {
		status             int
		body               string
		accepted, rejected bool
	}{
		"answered":           {http.StatusOK, `{"stateInstance":"authorized"}`, true, false},
		"answered, no state": {http.StatusOK, `{}`, true, false},
		"answered, no JSON":  {http.StatusOK, `<html>`, false, false},
		"invalid token":      {http.StatusUnauthorized, `{}`, false, true},
		"wrong instance":     {http.StatusForbidden, `{}`, false, true},
		"starting":           {http.StatusBadRequest, `{}`, false, false},
		"rate-limited":       {http.StatusTooManyRequests, `{}`, false, false},
		"GREEN-API failed":   {http.StatusServiceUnavailable, `{}`, false, false},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(tc.status)
			_, _ = w.Write([]byte(tc.body))
		}))
		client := greenapi.NewClient(infrastructure.NewCredentialManager(), monitoring.NoopMetricsProvider{}, nil)
		client.RequireSignedInUser()
		creds := &domain.InstanceCredentials{InstanceID: 1001, APIToken: "dummy-token-1", APIURL: srv.URL}
		err := ValidateWithGetState(client)(context.Background(), creds)
		srv.Close()
		if (err == nil) != tc.accepted || credentialsRejected(err) != tc.rejected {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestValidateInstanceType(t *testing.T) {
	for name, tc := range map[string]struct {
		status             int
		body               string
		accepted, rejected bool
		wrong              bool
	}{
		"Telegram instance": {http.StatusOK, `{"typeInstance":"telegram","wid":"1@c.us"}`, true, false, false},
		"no typeInstance":   {http.StatusOK, `{"webhookUrl":""}`, true, false, false},
		"WhatsApp instance": {http.StatusOK, `{"typeInstance":"whatsapp"}`, false, false, true},
		"MAX instance":      {http.StatusOK, `{"typeInstance":"v3"}`, false, false, true},
		"answered, no JSON": {http.StatusOK, `<html>`, false, false, false},
		"invalid token":     {http.StatusUnauthorized, `{}`, false, true, false},
		"wrong instance":    {http.StatusForbidden, `{}`, false, true, false},
		"rate-limited":      {http.StatusTooManyRequests, `{}`, false, false, false},
	} {
		var path string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			path = r.Method + " " + r.URL.Path
			w.WriteHeader(tc.status)
			_, _ = w.Write([]byte(tc.body))
		}))
		client := greenapi.NewClient(infrastructure.NewCredentialManager(), monitoring.NoopMetricsProvider{}, nil)
		client.RequireSignedInUser()
		creds := &domain.InstanceCredentials{InstanceID: 1001, APIToken: "dummy-token-1", APIURL: srv.URL}
		err := ValidateInstanceType(client, "telegram", "Telegram")(context.Background(), creds)
		srv.Close()
		var wrong WrongMessengerError
		if (err == nil) != tc.accepted || credentialsRejected(err) != tc.rejected || errors.As(err, &wrong) != tc.wrong {
			t.Errorf("%s: err = %v", name, err)
		}
		if tc.wrong && err.Error() != "This is not a Telegram instance." {
			t.Errorf("%s: message %q", name, err)
		}
		if path != "GET /waInstance1001/getSettings/dummy-token-1" {
			t.Errorf("%s: request %q", name, path)
		}
	}
}

func TestMessengerPage(t *testing.T) {
	r := newPageRig(t, func(c *PageConfig) { c.Messenger = "Telegram" })
	r.signIn(subjectA)
	rec := r.do(http.MethodPost, "/instances/attach", r.form(r.csrf(), url.Values{"instance_id": {"1001"}, "api_token": {otherMessengerToken}}), nil)
	body := rec.Body.String()
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(body, "This is not a Telegram instance.") || strings.Contains(body, "Check the instance ID") {
		t.Fatalf("other messenger's instance: %d %s", rec.Code, body)
	}
	if list, _ := r.store.List(context.Background(), subjectA); len(list) != 0 {
		t.Fatalf("stored: %+v", list)
	}
	for _, want := range []string{"<title>Telegram Instances — GREEN-API</title>", "<h1>Telegram instance management</h1>", "<h2>Attach Telegram instance</h2>"} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %q", want)
		}
	}

	whatsapp := newPageRig(t)
	whatsapp.signIn(subjectA)
	body = whatsapp.do(http.MethodGet, whatsapp.target, nil, nil).Body.String()
	for _, want := range []string{"<title>Instances — GREEN-API</title>", "<h1>Instance management</h1>", "<h2>Attach instance</h2>"} {
		if !strings.Contains(body, want) {
			t.Errorf("WhatsApp page lacks %q: %s", want, body)
		}
	}
}

func TestCookiesAreHostCookies(t *testing.T) {
	r := newPageRig(t)
	r.signIn("user-a")
	c := r.cookies[sessionCookie]
	if c == nil || c.Name != "__Host-"+sessionCookie || !c.Secure || c.Path != "/" || c.Domain != "" || !c.HttpOnly {
		t.Fatalf("session cookie %+v", c)
	}
}

func TestPageSessionLifetime(t *testing.T) {
	r := newPageRig(t)
	if r.page.cfg.SessionLifetime != 30*time.Minute {
		t.Fatalf("default %v", r.page.cfg.SessionLifetime)
	}
	cfg := r.page.cfg
	cfg.SessionLifetime = 5 * time.Minute
	page, err := NewPage(cfg)
	if err != nil {
		t.Fatal(err)
	}
	r.page, r.mux = page, http.NewServeMux()
	page.Register(r.mux)
	r.signIn("user-a")
	if c := r.cookies[sessionCookie]; c == nil || c.MaxAge != 300 {
		t.Fatalf("session cookie %+v", c)
	}
}

func TestDefaultAPIURL(t *testing.T) {
	r := newPageRig(t)
	if r.page.cfg.DefaultAPIURL != "https://api.green-api.com" {
		t.Fatalf("default %q", r.page.cfg.DefaultAPIURL)
	}
	cfg := r.page.cfg
	cfg.DefaultAPIURL = "https://evil.example"
	if _, err := NewPage(cfg); err == nil {
		t.Fatal("a default API URL outside the allowed hosts was accepted")
	}
	cfg.DefaultAPIURL = "https://7103.api.greenapi.com/"
	page, err := NewPage(cfg)
	if err != nil {
		t.Fatal(err)
	}
	r.page, r.mux = page, http.NewServeMux()
	page.Register(r.mux)
	r.signIn("user-a")
	if rec := r.do(http.MethodPost, "/instances/attach", r.form(r.csrf(), url.Values{"instance_id": {"1001"}, "api_token": {goodToken}, "api_url": {" "}}), nil); rec.Code != http.StatusSeeOther {
		t.Fatalf("attach: %d", rec.Code)
	}
	if got, _ := r.store.Get(context.Background(), "user-a", 1001); got == nil || got.APIURL != "https://7103.api.greenapi.com" {
		t.Fatalf("stored %+v", got)
	}
}
