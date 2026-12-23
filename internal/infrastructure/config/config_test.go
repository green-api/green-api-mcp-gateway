// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure/config"
)

// writeTemp writes content to a temp file and returns its path.
// The file is removed when the test ends.
func writeTemp(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatalf("writeTemp: %v", err)
	}
	return path
}

// ─── Default ──────────────────────────────────────────────────────────────────

func TestDefault(t *testing.T) {
	cfg := config.Default()

	if cfg.Server.Transport != "stdio" {
		t.Errorf("Server.Transport: got %q, want %q", cfg.Server.Transport, "stdio")
	}
	if cfg.Server.Port != 8090 {
		t.Errorf("Server.Port: got %d, want %d", cfg.Server.Port, 8090)
	}
	if cfg.Webhook.Mode != config.WebhookModeDisabled {
		t.Errorf("Webhook.Mode: got %q, want %q", cfg.Webhook.Mode, config.WebhookModeDisabled)
	}
	if cfg.Webhook.PollingTimeout != 20 {
		t.Errorf("Webhook.PollingTimeout: got %d, want %d", cfg.Webhook.PollingTimeout, 20)
	}
	if cfg.Logging.Level != "info" {
		t.Errorf("Logging.Level: got %q, want %q", cfg.Logging.Level, "info")
	}
	if cfg.Logging.Format != "text" {
		t.Errorf("Logging.Format: got %q, want %q", cfg.Logging.Format, "text")
	}
	if cfg.Metrics.Enabled {
		t.Error("Metrics.Enabled: expected false by default")
	}
	if cfg.Metrics.Port != 9090 {
		t.Errorf("Metrics.Port: got %d, want %d", cfg.Metrics.Port, 9090)
	}
}

// ─── Load: empty path ─────────────────────────────────────────────────────────

func TestLoad_EmptyPath_ReturnsDefaults(t *testing.T) {
	// Clear env vars that could interfere.
	clearEnvVars(t)

	cfg, err := config.Load("")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Server.Transport != "stdio" {
		t.Errorf("Server.Transport: got %q, want %q", cfg.Server.Transport, "stdio")
	}
}

// ─── Load: valid YAML ─────────────────────────────────────────────────────────

func TestLoad_ValidYAML(t *testing.T) {
	clearEnvVars(t)

	yaml := `
server:
  transport: sse
  port: 9000
green_api:
  instances:
    - id: 111
      api_token: "tok111"
      api_url: "https://api.green-api.com"
logging:
  level: debug
  format: json
metrics:
  enabled: true
  port: 9091
`
	path := writeTemp(t, yaml)

	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.Server.Transport != "sse" {
		t.Errorf("Server.Transport: got %q, want %q", cfg.Server.Transport, "sse")
	}
	if cfg.Server.Port != 9000 {
		t.Errorf("Server.Port: got %d, want %d", cfg.Server.Port, 9000)
	}
	if len(cfg.GreenAPI.Instances) != 1 {
		t.Fatalf("expected 1 instance, got %d", len(cfg.GreenAPI.Instances))
	}
	inst := cfg.GreenAPI.Instances[0]
	if inst.ID != 111 {
		t.Errorf("Instance.ID: got %d, want %d", inst.ID, 111)
	}
	if inst.APIToken != "tok111" {
		t.Errorf("Instance.APIToken: got %q, want %q", inst.APIToken, "tok111")
	}
	if cfg.Logging.Level != "debug" {
		t.Errorf("Logging.Level: got %q, want %q", cfg.Logging.Level, "debug")
	}
	if cfg.Logging.Format != "json" {
		t.Errorf("Logging.Format: got %q, want %q", cfg.Logging.Format, "json")
	}
	if !cfg.Metrics.Enabled {
		t.Error("Metrics.Enabled: expected true")
	}
	if cfg.Metrics.Port != 9091 {
		t.Errorf("Metrics.Port: got %d, want %d", cfg.Metrics.Port, 9091)
	}
}

// ─── Load: file not found ────────────────────────────────────────────────────

func TestLoad_FileNotFound(t *testing.T) {
	_, err := config.Load("/tmp/non-existent-config-xyz.yaml")
	if err == nil {
		t.Fatal("expected error for non-existent file, got nil")
	}
}

// ─── Load: invalid YAML ───────────────────────────────────────────────────────

func TestLoad_InvalidYAML(t *testing.T) {
	path := writeTemp(t, ":::: not valid yaml ::::")

	_, err := config.Load(path)
	if err == nil {
		t.Fatal("expected error for invalid YAML, got nil")
	}
}

// ─── Env-var overrides ────────────────────────────────────────────────────────

func TestLoad_MessengerAndPartnerURL(t *testing.T) {
	clearEnvVars(t)
	cfg, err := config.Load("")
	if err != nil || cfg.Messenger != "" || cfg.GreenAPI.PartnerAPIURL != "" {
		t.Fatalf("defaults: messenger %q, partner %q, %v (empty messenger means WhatsApp)", cfg.Messenger, cfg.GreenAPI.PartnerAPIURL, err)
	}
	t.Setenv("GREEN_API_MESSENGER", "max")
	t.Setenv("GREEN_API_PARTNER_URL", "https://partner.example")
	cfg, err = config.Load("")
	if err != nil || cfg.Messenger != "max" || cfg.GreenAPI.PartnerAPIURL != "https://partner.example" {
		t.Errorf("from env: messenger %q, partner %q, %v", cfg.Messenger, cfg.GreenAPI.PartnerAPIURL, err)
	}
}

func TestLoad_EnvOverride_Transport(t *testing.T) {
	clearEnvVars(t)
	t.Setenv("GREEN_API_TRANSPORT", "http")

	cfg, err := config.Load("")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Server.Transport != "http" {
		t.Errorf("Server.Transport: got %q, want %q", cfg.Server.Transport, "http")
	}
}

func TestLoad_EnvOverride_Port(t *testing.T) {
	clearEnvVars(t)
	t.Setenv("GREEN_API_PORT", "7777")

	cfg, err := config.Load("")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Server.Port != 7777 {
		t.Errorf("Server.Port: got %d, want %d", cfg.Server.Port, 7777)
	}
}

func TestLoad_EnvOverride_SingleInstance_New(t *testing.T) {
	clearEnvVars(t)
	t.Setenv("GREEN_API_INSTANCE_ID", "999")
	t.Setenv("GREEN_API_TOKEN", "secret-token")
	t.Setenv("GREEN_API_URL", "https://custom.green-api.com")

	cfg, err := config.Load("")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(cfg.GreenAPI.Instances) != 1 {
		t.Fatalf("expected 1 instance, got %d", len(cfg.GreenAPI.Instances))
	}
	inst := cfg.GreenAPI.Instances[0]
	if inst.ID != 999 {
		t.Errorf("Instance.ID: got %d, want %d", inst.ID, 999)
	}
	if inst.APIToken != "secret-token" {
		t.Errorf("Instance.APIToken: got %q, want %q", inst.APIToken, "secret-token")
	}
	if inst.APIURL != "https://custom.green-api.com" {
		t.Errorf("Instance.APIURL: got %q, want %q", inst.APIURL, "https://custom.green-api.com")
	}
}

func TestLoad_EnvOverride_SingleInstance_DefaultURL(t *testing.T) {
	clearEnvVars(t)
	t.Setenv("GREEN_API_INSTANCE_ID", "111")
	t.Setenv("GREEN_API_TOKEN", "tok")
	// GREEN_API_URL not set → should default to https://api.green-api.com

	cfg, err := config.Load("")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(cfg.GreenAPI.Instances) != 1 {
		t.Fatalf("expected 1 instance, got %d", len(cfg.GreenAPI.Instances))
	}
	if cfg.GreenAPI.Instances[0].APIURL != "https://api.green-api.com" {
		t.Errorf("APIURL: got %q, want default", cfg.GreenAPI.Instances[0].APIURL)
	}
}

func TestLoad_EnvOverride_ExistingInstanceUpdated(t *testing.T) {
	clearEnvVars(t)

	yaml := `
green_api:
  instances:
    - id: 555
      api_token: "original"
      api_url: "https://api.green-api.com"
`
	path := writeTemp(t, yaml)

	t.Setenv("GREEN_API_INSTANCE_ID", "555")
	t.Setenv("GREEN_API_TOKEN", "updated-token")

	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(cfg.GreenAPI.Instances) != 1 {
		t.Fatalf("expected 1 instance, got %d", len(cfg.GreenAPI.Instances))
	}
	if cfg.GreenAPI.Instances[0].APIToken != "updated-token" {
		t.Errorf("APIToken: got %q, want %q", cfg.GreenAPI.Instances[0].APIToken, "updated-token")
	}
}

func TestLoad_EnvOverride_WebhookMode(t *testing.T) {
	clearEnvVars(t)
	t.Setenv("GREEN_API_WEBHOOK_MODE", "receiver")

	cfg, err := config.Load("")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Webhook.Mode != "receiver" {
		t.Errorf("Webhook.Mode: got %q, want %q", cfg.Webhook.Mode, "receiver")
	}
}

func TestLoad_EnvOverride_LogLevel(t *testing.T) {
	clearEnvVars(t)
	t.Setenv("LOG_LEVEL", "warn")
	t.Setenv("LOG_FORMAT", "json")

	cfg, err := config.Load("")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Logging.Level != "warn" {
		t.Errorf("Logging.Level: got %q, want %q", cfg.Logging.Level, "warn")
	}
	if cfg.Logging.Format != "json" {
		t.Errorf("Logging.Format: got %q, want %q", cfg.Logging.Format, "json")
	}
}

func TestLoad_EnvPort_InvalidValue_KeepsDefault(t *testing.T) {
	clearEnvVars(t)
	t.Setenv("GREEN_API_PORT", "not-a-number")

	cfg, err := config.Load("")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Server.Port != 8090 {
		t.Errorf("Server.Port: got %d, want default 8090", cfg.Server.Port)
	}
}

// ─── helpers ──────────────────────────────────────────────────────────────────

// clearEnvVars unsets all env vars used by applyEnvOverrides for the duration
// of the test, restoring them afterwards via t.Cleanup.
func clearEnvVars(t *testing.T) {
	t.Helper()
	vars := []string{
		"GREEN_API_MESSENGER",
		"GREEN_API_PARTNER_URL",
		"GREEN_API_TRANSPORT",
		"GREEN_API_PORT",
		"GREEN_API_INSTANCE_ID",
		"GREEN_API_TOKEN",
		"GREEN_API_URL",
		"GREEN_API_WEBHOOK_MODE",
		"LOG_LEVEL",
		"LOG_FORMAT",
		"INSTANCE_REDIS_CLUSTER",
	}
	for _, v := range vars {
		t.Setenv(v, "") // t.Setenv restores the original value on cleanup
		_ = os.Unsetenv(v)
	}
}

func TestValidateKeycloak(t *testing.T) {
	cfg := config.Default()
	if err := cfg.ValidateKeycloak(); err == nil {
		t.Fatal("empty keycloak config accepted")
	}

	k := &cfg.Auth.Keycloak
	k.Issuer, k.Resource, k.ConnectClientID = "https://kc.example/realms/mcp", "https://mcp.example/mcp", "mcp-connect"
	k.ConnectClientSecret, k.SessionKey = "secret", "key"
	cfg.Instances.EncryptionKeys, cfg.Instances.RedisURL = "k1:key", "redis://redis:6379/0"
	if err := cfg.ValidateKeycloak(); err != nil {
		t.Fatalf("complete config refused: %v", err)
	}
}

func TestScopesFromEnvAreTrimmed(t *testing.T) {
	clearEnvVars(t)
	t.Setenv("MCP_SCOPES", "mcp-gateway, offline_access,")
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Auth.Keycloak.Scopes; len(got) != 2 || got[0] != "mcp-gateway" || got[1] != "offline_access" {
		t.Fatalf("scopes %q", got)
	}
}

func TestPageSessionLifetimeFromEnv(t *testing.T) {
	clearEnvVars(t)
	t.Setenv("MCP_PAGE_SESSION_LIFETIME", "15m")
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Auth.Keycloak.PageSessionLifetime != 15*time.Minute {
		t.Fatalf("lifetime %v", cfg.Auth.Keycloak.PageSessionLifetime)
	}
}

func TestDefaultAPIURLFromEnv(t *testing.T) {
	clearEnvVars(t)
	t.Setenv("INSTANCE_DEFAULT_API_URL", "https://7103.api.greenapi.com")
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Instances.DefaultAPIURL != "https://7103.api.greenapi.com" {
		t.Fatalf("default API URL %q", cfg.Instances.DefaultAPIURL)
	}
}

func TestInvalidPageSessionLifetimeIsRefused(t *testing.T) {
	for _, v := range []string{"5min", "-5m", "0s"} {
		clearEnvVars(t)
		t.Setenv("MCP_PAGE_SESSION_LIFETIME", v)
		if _, err := config.Load(""); err == nil {
			t.Errorf("%q accepted", v)
		}
	}
	cfg := config.Default()
	cfg.Auth.Keycloak.PageSessionLifetime = -time.Minute
	if err := cfg.ValidateKeycloak(); err == nil || !strings.Contains(err.Error(), "page_session_lifetime") {
		t.Fatalf("negative lifetime: %v", err)
	}
}

func TestPageSessionLifetimeDefaultAndExplicitZero(t *testing.T) {
	clearEnvVars(t)
	cfg, err := config.Load("")
	if err != nil || cfg.Auth.Keycloak.PageSessionLifetime != 30*time.Minute {
		t.Fatalf("default: %v %v", cfg.Auth.Keycloak.PageSessionLifetime, err)
	}
	cfg, err = config.Load(writeTemp(t, "auth:\n  keycloak:\n    page_session_lifetime: 0s\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.ValidateKeycloak(); err == nil || !strings.Contains(err.Error(), "page_session_lifetime") {
		t.Fatalf("explicit 0s: %v", err)
	}
}

func TestRedisClusterFromEnv(t *testing.T) {
	clearEnvVars(t)
	cfg, err := config.Load("")
	if err != nil || cfg.Instances.RedisCluster {
		t.Fatalf("default: %v %v", cfg.Instances.RedisCluster, err)
	}
	t.Setenv("INSTANCE_REDIS_CLUSTER", "true")
	if cfg, err = config.Load(""); err != nil || !cfg.Instances.RedisCluster {
		t.Fatalf("true: %v %v", cfg.Instances.RedisCluster, err)
	}
	t.Setenv("INSTANCE_REDIS_CLUSTER", "yes please")
	if _, err := config.Load(""); err == nil {
		t.Fatal("invalid INSTANCE_REDIS_CLUSTER accepted")
	}
}

func TestExampleConfigLeavesNotificationsInTheQueue(t *testing.T) {
	clearEnvVars(t)
	cfg, err := config.Load("../../../config/config.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Webhook.Mode != config.WebhookModeDisabled {
		t.Errorf("example Webhook.Mode: got %q, want %q", cfg.Webhook.Mode, config.WebhookModeDisabled)
	}
}
