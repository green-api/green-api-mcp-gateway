// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package mcp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/green-api/green-api-mcp-gateway/internal/domain"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure/greenapi"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure/instancestore"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure/monitoring"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure/ratelimit"
	"github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
	"github.com/redis/go-redis/v9"
)

func newUserServer(t *testing.T) (*Server, *instancestore.Store) {
	t.Helper()
	sealer, _ := instancestore.ParseKeys("k1:" + base64.StdEncoding.EncodeToString(make([]byte, 32)))
	store := instancestore.New(redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()}), sealer)
	return NewServer(infrastructure.NewCredentialManager(), nil, monitoring.NoopMetricsProvider{}, nil, "test",
		WithUserInstances(store, func(subject string) (string, error) { return "https://mcp.example/instances?for=" + subject, nil })), store
}

func callTool(t *testing.T, s *Server, ctx context.Context, name string, args map[string]any) *mcp.CallToolResult {
	t.Helper()
	tool := s.mcp.GetTool(name)
	if tool == nil {
		t.Fatalf("no tool %s", name)
	}
	req := mcp.CallToolRequest{}
	req.Params.Name = name
	req.Params.Arguments = args
	res, err := tool.Handler(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func text(r *mcp.CallToolResult) string {
	var b strings.Builder
	for _, c := range r.Content {
		if tc, ok := c.(mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String()
}

func TestKeycloakModeConnectToolsTakeNoToken(t *testing.T) {
	s, _ := newUserServer(t)
	for name, entry := range s.mcp.ListTools() {
		if _, ok := entry.Tool.InputSchema.Properties["api_token"]; ok {
			t.Errorf("%s takes api_token", name)
		}
	}
	if s.mcp.GetTool("whatsapp_list_instances") == nil {
		t.Fatal("no whatsapp_list_instances")
	}
	plain := NewServer(infrastructure.NewCredentialManager(), nil, nil, nil, "test")
	if _, ok := plain.mcp.GetTool("whatsapp_connect").Tool.InputSchema.Properties["api_token"]; !ok || plain.mcp.GetTool("whatsapp_list_instances") != nil {
		t.Fatal("proxy/config tools changed")
	}
}

func TestKeycloakModeConnectListDisconnect(t *testing.T) {
	s, store := newUserServer(t)
	ctx := infrastructure.WithUser(context.Background(), infrastructure.Principal{Subject: "user-a", SessionID: "s"}, store)

	res := callTool(t, s, ctx, "whatsapp_connect", nil)
	if res.IsError || !strings.Contains(text(res), "https://mcp.example/instances?for=user-a") {
		t.Fatalf("connect: %s", text(res))
	}
	_ = store.Put(ctx, "user-a", &domain.InstanceCredentials{InstanceID: 1001, APIToken: "secret-token", APIURL: "https://api.green-api.com"})
	res = callTool(t, s, ctx, "whatsapp_list_instances", nil)
	if !strings.Contains(text(res), `"instance_id":1001`) || strings.Contains(text(res), "secret-token") ||
		!strings.Contains(text(res), `"manage_url":"https://mcp.example/instances?for=user-a"`) || strings.Contains(text(res), `"account"`) {
		t.Fatalf("list: %s", text(res))
	}
	if res = callTool(t, s, ctx, "whatsapp_disconnect", map[string]any{"instance_id": float64(2002)}); !res.IsError {
		t.Fatal("detached an instance that is not attached")
	}
	if res = callTool(t, s, ctx, "whatsapp_disconnect", map[string]any{"instance_id": float64(1001)}); res.IsError {
		t.Fatalf("disconnect: %s", text(res))
	}
	if list, _ := store.List(ctx, "user-a"); len(list) != 0 {
		t.Fatalf("still attached: %+v", list)
	}
	if res = callTool(t, s, context.Background(), "whatsapp_connect", nil); !res.IsError {
		t.Fatal("connect without a signed-in user")
	}
}

func TestInstanceIDDefaultsToTheOnlyAttachedInstance(t *testing.T) {
	_, store := newUserServer(t)
	ctx := infrastructure.WithUser(context.Background(), infrastructure.Principal{Subject: "user-a", SessionID: "s"}, store)
	req := mcp.CallToolRequest{}
	if _, err := resolveInstanceID(ctx, req); err == nil || !strings.Contains(err.Error(), "whatsapp_connect") {
		t.Fatalf("none attached: %v", err)
	}
	_ = store.Put(ctx, "user-a", &domain.InstanceCredentials{InstanceID: 1001, APIToken: "t", APIURL: "https://api.green-api.com"})
	if id, err := resolveInstanceID(ctx, req); err != nil || id != 1001 {
		t.Fatalf("one attached: %d %v", id, err)
	}
	_ = store.Put(ctx, "user-a", &domain.InstanceCredentials{InstanceID: 1002, APIToken: "t", APIURL: "https://api.green-api.com"})
	if _, err := resolveInstanceID(ctx, req); err == nil || !strings.Contains(err.Error(), "1001, 1002") {
		t.Fatalf("two attached: %v", err)
	}
}

func TestKeycloakModeKeepsPartnerTools(t *testing.T) {
	s, _ := newUserServer(t)
	partnerTools := map[string]bool{"whatsapp_create_instance": true, "whatsapp_delete_instance": true, "whatsapp_get_instances": true}
	for name := range partnerTools {
		tool := s.mcp.GetTool(name)
		if tool == nil {
			t.Fatalf("keycloak mode lost %s", name)
		}
		if _, ok := tool.Tool.InputSchema.Properties["partner_token"]; !ok {
			t.Errorf("%s lost partner_token", name)
		}
	}
	for name, entry := range s.mcp.ListTools() {
		if _, ok := entry.Tool.InputSchema.Properties["partner_token"]; ok && !partnerTools[name] {
			t.Errorf("%s takes partner_token", name)
		}
	}
}

func TestInstanceIDMustBeAWholeNumber(t *testing.T) {
	s, store := newUserServer(t)
	ctx := infrastructure.WithUser(context.Background(), infrastructure.Principal{Subject: "user-a", SessionID: "s"}, store)
	_ = store.Put(ctx, "user-a", &domain.InstanceCredentials{InstanceID: 1001, APIToken: "t", APIURL: "https://api.green-api.com"})
	for _, bad := range []float64{1001.5, -1001, 0, 1 << 60} {
		req := mcp.CallToolRequest{}
		req.Params.Arguments = map[string]any{"instance_id": bad}
		if _, err := resolveInstanceID(ctx, req); err == nil {
			t.Errorf("resolveInstanceID accepted %v", bad)
		}
		if res := callTool(t, s, ctx, "whatsapp_disconnect", map[string]any{"instance_id": bad}); !res.IsError {
			t.Errorf("whatsapp_disconnect accepted %v", bad)
		}
	}
	if list, _ := store.List(ctx, "user-a"); len(list) != 1 {
		t.Fatalf("instance detached by a bad ID: %+v", list)
	}
	req := mcp.CallToolRequest{}
	req.Params.Arguments = map[string]any{"instance_id": 1001.5}
	if id, err := resolveInstanceID(context.Background(), req); err != nil || id != 1001 {
		t.Fatalf("config mode: %d %v", id, err)
	}
}

func TestKeycloakModeDisconnectIsDestructive(t *testing.T) {
	s, _ := newUserServer(t)
	assertToolHints(t, s.mcp.ListTools(), "whatsapp_disconnect", false, false, true)
}

func TestKeycloakModeIsStatelessAndPerRequest(t *testing.T) {
	s, store := newUserServer(t)
	ctx := context.Background()
	_ = store.Put(ctx, "user-a", &domain.InstanceCredentials{InstanceID: 1001, APIToken: "a-token", APIURL: "https://api.green-api.com"})
	_ = store.Put(ctx, "user-b", &domain.InstanceCredentials{InstanceID: 2002, APIToken: "b-token", APIURL: "https://api.green-api.com"})

	auth := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sub := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
			next.ServeHTTP(w, r.WithContext(infrastructure.WithUser(r.Context(), infrastructure.Principal{Subject: sub, SessionID: "sid"}, store)))
		})
	}
	stream := mcpgo.NewStreamableHTTPServer(s.mcp, mcpgo.WithHTTPContextFunc(mcpContextFunc), mcpgo.WithStateLess(s.stateless))
	srv := httptest.NewServer(auth(stream))
	defer srv.Close()

	rpc := func(user, session, method string, params any) (string, string) {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
		req, _ := http.NewRequest(http.MethodPost, srv.URL, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Authorization", "Bearer "+user)
		if session != "" {
			req.Header.Set("Mcp-Session-Id", session)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		out, _ := io.ReadAll(resp.Body)
		return string(out), resp.Header.Get("Mcp-Session-Id")
	}
	if !s.stateless {
		t.Fatal("keycloak mode must be stateless")
	}
	initialize := map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "t", "version": "1"}}
	if out, session := rpc("user-a", "", "initialize", initialize); session != "" || !strings.Contains(out, "protocolVersion") {
		t.Fatalf("initialize: session %q, %s", session, out)
	}
	list := map[string]any{"name": "whatsapp_list_instances", "arguments": map[string]any{}}
	for _, session := range []string{"", "mcp-session-of-someone-else"} {
		if out, _ := rpc("user-a", session, "tools/call", list); !strings.Contains(out, `instance_id\":1001`) || strings.Contains(out, "2002") {
			t.Fatalf("user A (session %q): %s", session, out)
		}
		if out, _ := rpc("user-b", session, "tools/call", list); !strings.Contains(out, `instance_id\":2002`) || strings.Contains(out, "1001") {
			t.Fatalf("user B (session %q): %s", session, out)
		}
	}
	if NewServer(infrastructure.NewCredentialManager(), nil, nil, nil, "test").stateless {
		t.Fatal("config/proxy mode became stateless")
	}
}

func TestRateLimitAppliesToTheInstanceTheCallUses(t *testing.T) {
	s, store := newUserServer(t)
	s.rateLimiter = ratelimit.NewLimiter(ratelimit.Config{RequestsPerSecond: 0.001, Burst: 1, Enabled: true})
	ctxA := infrastructure.WithUser(context.Background(), infrastructure.Principal{Subject: "user-a", SessionID: "a"}, store)
	ctxB := infrastructure.WithUser(context.Background(), infrastructure.Principal{Subject: "user-b", SessionID: "b"}, store)
	_ = store.Put(ctxA, "user-a", &domain.InstanceCredentials{InstanceID: 1001, APIToken: "t", APIURL: "https://api.green-api.com"})
	_ = store.Put(ctxB, "user-b", &domain.InstanceCredentials{InstanceID: 2002, APIToken: "t", APIURL: "https://api.green-api.com"})

	for range 3 {
		res := callTool(t, s, ctxA, "whatsapp_disconnect", map[string]any{"instance_id": float64(2002)})
		if !res.IsError || strings.Contains(text(res), "Rate limit") {
			t.Fatalf("A on B's instance: %s", text(res))
		}
	}
	if res := callTool(t, s, ctxB, "whatsapp_disconnect", map[string]any{"instance_id": float64(2002)}); res.IsError {
		t.Fatalf("B was limited by A's calls: %s", text(res))
	}

	cases := []struct {
		name          string
		ctx           context.Context
		named         any
		takesInstance bool
		want          uint64
	}{
		{"keycloak, left out, one attached", ctxA, nil, true, 1001},
		{"keycloak, attached", ctxA, float64(1001), true, 1001},
		{"keycloak, attached, as a string", ctxA, "1001", true, 1001},
		{"keycloak, not attached", ctxA, float64(2002), true, 0},
		{"keycloak, not a number", ctxA, "x", true, 0},
		{"keycloak, tool without instance_id", ctxA, nil, false, 0},
		{"proxy, left out", context.WithValue(context.Background(), infrastructure.AuthInstanceIDKey, uint64(3003)), nil, true, 0},
		{"proxy, as named", context.WithValue(context.Background(), infrastructure.AuthInstanceIDKey, uint64(3003)), float64(4004), true, 4004},
		{"config, as named", context.Background(), float64(5005), true, 5005},
		{"config, a string, as before", context.Background(), "5005", true, 0},
		{"config, tool without instance_id", context.Background(), float64(5005), false, 5005},
	}
	for _, c := range cases {
		req := mcp.CallToolRequest{}
		req.Params.Arguments = map[string]any{}
		if c.named != nil {
			req.Params.Arguments = map[string]any{"instance_id": c.named}
		}
		if got := s.rateLimitInstance(c.ctx, req, getInstanceID(req.GetArguments()), c.takesInstance); got != c.want {
			t.Errorf("%s: limited under %d, want %d", c.name, got, c.want)
		}
	}
}

func TestRateLimitIgnoresHowTheInstanceIsWritten(t *testing.T) {
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(`{"stateInstance":"authorized"}`))
	}))
	defer upstream.Close()
	sealer, _ := instancestore.ParseKeys("k1:" + base64.StdEncoding.EncodeToString(make([]byte, 32)))
	store := instancestore.New(redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()}), sealer)
	client := greenapi.NewClient(infrastructure.NewCredentialManager(), monitoring.NoopMetricsProvider{}, nil)
	s := NewServer(infrastructure.NewCredentialManager(), client, monitoring.NoopMetricsProvider{},
		ratelimit.NewLimiter(ratelimit.Config{RequestsPerSecond: 0.001, Burst: 1, Enabled: true}), "test",
		WithUserInstances(store, func(string) (string, error) { return "https://mcp.example/instances", nil }))
	ctx := infrastructure.WithUser(context.Background(), infrastructure.Principal{Subject: "user-a", SessionID: "a"}, store)
	for _, id := range []uint64{1001, 1002} {
		_ = store.Put(ctx, "user-a", &domain.InstanceCredentials{InstanceID: id, APIToken: "t", APIURL: upstream.URL})
	}

	if res := callTool(t, s, ctx, "whatsapp_get_state", map[string]any{"instance_id": float64(1001)}); res.IsError {
		t.Fatalf("first call: %s", text(res))
	}
	if res := callTool(t, s, ctx, "whatsapp_get_state", map[string]any{"instance_id": "1001"}); !res.IsError || !strings.Contains(text(res), "Rate limit") {
		t.Fatalf("the same instance as a string was not limited: %s", text(res))
	}
	if n := calls.Load(); n != 1 {
		t.Fatalf("%d calls reached GREEN-API, want 1", n)
	}
}
