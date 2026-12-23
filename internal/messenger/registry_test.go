// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package messenger

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/green-api/green-api-mcp-gateway/internal/domain"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure/greenapi"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure/instancestore"
	gw "github.com/green-api/green-api-mcp-gateway/internal/infrastructure/mcp"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure/monitoring"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/redis/go-redis/v9"
)

func TestLookup(t *testing.T) {
	for _, id := range []string{"", "whatsapp", " WhatsApp "} {
		if m, err := Lookup(id); m != nil || err != nil {
			t.Errorf("Lookup(%q) = %v, %v; want the built-in WhatsApp tools", id, m, err)
		}
	}
	for _, id := range []string{"telegram", "max", " MAX "} {
		m, err := Lookup(id)
		if err != nil || m == nil || m.ID != strings.ToLower(strings.TrimSpace(id)) {
			t.Errorf("Lookup(%q) = %v, %v", id, m, err)
		}
	}
	if _, err := Lookup("viber"); err == nil || !strings.Contains(err.Error(), "whatsapp, telegram, max") {
		t.Errorf("unknown messenger: %v", err)
	}
}

func newServer(t *testing.T, m *gw.Messenger, opts ...gw.ServerOption) *gw.Server {
	t.Helper()
	client := greenapi.NewClient(infrastructure.NewCredentialManager(), monitoring.NoopMetricsProvider{}, nil)
	if m != nil {
		opts = append(opts, gw.WithMessenger(*m, client))
	}
	return gw.NewServer(infrastructure.NewCredentialManager(), client, monitoring.NoopMetricsProvider{}, nil, "test", opts...)
}

func TestInstanceTypes(t *testing.T) {
	for id, want := range map[string]string{"telegram": "telegram", "max": "v3", "instagram": "instagram"} {
		if m, _ := Lookup(id); m == nil || m.InstanceType != want {
			t.Errorf("%s: instance type %+v, want %q", id, m, want)
		}
	}
}

func TestEachMessengerListsOnlyItsTools(t *testing.T) {
	want := map[string]int{"telegram": 61, "max": 64, "instagram": 63}
	for _, id := range IDs()[1:] {
		m, _ := Lookup(id)
		s := newServer(t, m)
		tools := s.MCPServer().ListTools()
		if len(tools) != want[id] {
			t.Errorf("%s: %d tools, want %d", id, len(tools), want[id])
		}
		for name, entry := range tools {
			a := entry.Tool.Annotations
			if !strings.HasPrefix(name, m.ToolPrefix) {
				t.Errorf("%s lists %s", id, name)
			}
			if a.Title == "" || a.ReadOnlyHint == nil || a.DestructiveHint == nil || a.OpenWorldHint == nil {
				t.Errorf("%s: %s is missing a title or a hint", id, name)
			}
		}
	}
	if n := len(newServer(t, nil).MCPServer().ListTools()); n < 40 {
		t.Errorf("WhatsApp default lists %d tools", n)
	}
}

func userStore(t *testing.T) *instancestore.Store {
	t.Helper()
	sealer, _ := instancestore.ParseKeys("k1:" + base64.StdEncoding.EncodeToString(make([]byte, 32)))
	return instancestore.New(redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()}), sealer)
}

func TestKeycloakModeNamesTheConnectToolsAfterTheMessenger(t *testing.T) {
	m, _ := Lookup("telegram")
	store := userStore(t)
	s := newServer(t, m, gw.WithUserInstances(store, func(subject string) (string, error) {
		return "https://mcp.example/instances?for=" + subject, nil
	}))
	tools := s.MCPServer().ListTools()
	for _, name := range []string{"telegram_connect", "telegram_list_instances", "telegram_disconnect"} {
		entry, ok := tools[name]
		if !ok {
			t.Fatalf("%s is not registered", name)
		}
		if entry.Tool.Annotations.Title == "" || entry.Tool.Annotations.DestructiveHint == nil {
			t.Errorf("%s is not annotated", name)
		}
		if strings.Contains(entry.Tool.Description, "WhatsApp") {
			t.Errorf("%s talks about WhatsApp: %s", name, entry.Tool.Description)
		}
	}
	if *tools["telegram_disconnect"].Tool.Annotations.DestructiveHint != true {
		t.Error("telegram_disconnect detaches the instance: destructive")
	}
	if _, ok := tools["whatsapp_connect"]; ok {
		t.Error("the Telegram server must not list WhatsApp tools")
	}

	ctx := infrastructure.WithUser(context.Background(), infrastructure.Principal{Subject: "user-1"}, store)
	req := mcp.CallToolRequest{}
	req.Params.Arguments = map[string]any{}
	res, err := tools["telegram_get_state"].Handler(ctx, req)
	if err != nil || !res.IsError || !strings.Contains(res.Content[0].(mcp.TextContent).Text, "telegram_connect") {
		t.Errorf("unattached user: %+v, %v", res, err)
	}

	if err := store.Put(ctx, "user-1", &domain.InstanceCredentials{InstanceID: 4100000001, APIToken: "t", APIURL: "http://127.0.0.1:1"}); err != nil {
		t.Fatal(err)
	}
	id, err := s.ResolveInstanceID(ctx, req)
	if err != nil || id != 4100000001 {
		t.Errorf("ResolveInstanceID = %d, %v", id, err)
	}
}

func TestHints(t *testing.T) {
	m, _ := Lookup("max")
	h := Hints(*m)
	if h.Connect != "max_connect" || !strings.Contains(h.State, "max_get_state") || !strings.Contains(h.State, "max_get_qr") {
		t.Errorf("hints: %+v", h)
	}
	m, _ = Lookup("instagram")
	if h := Hints(*m); h.Connect != "instagram_connect" || !strings.Contains(h.State, "instagram_login") || strings.Contains(h.State, "get_qr") {
		t.Errorf("instagram hints: %+v", h)
	}
}
