// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

// Package config handles YAML configuration loading with env-var fallback.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// TLSConfig holds TLS/HTTPS settings for HTTP transports.
type TLSConfig struct {
	Enabled  bool   `yaml:"enabled"`   // enable HTTPS
	CertFile string `yaml:"cert_file"` // path to PEM certificate
	KeyFile  string `yaml:"key_file"`  // path to PEM private key
}

// ServerConfig holds MCP server transport settings.
type ServerConfig struct {
	Transport string    `yaml:"transport"` // stdio | sse | http
	Port      int       `yaml:"port"`      // used for SSE/HTTP transports
	TLS       TLSConfig `yaml:"tls"`
}

// InstanceConfig holds credentials for a single Green API instance.
type InstanceConfig struct {
	ID       uint64 `yaml:"id"`
	APIToken string `yaml:"api_token"`
	APIURL   string `yaml:"api_url"`
}

// GreenAPIConfig holds all Green API instance configs.
type GreenAPIConfig struct {
	Instances     []InstanceConfig `yaml:"instances"`
	PartnerAPIURL string           `yaml:"partner_api_url"`
}

const DefaultPartnerAPIURL = "https://api.green-api.com"

// AuthConfig controls authentication mode for the MCP server.
type AuthConfig struct {
	Mode                   string         `yaml:"mode"`
	CacheTTL               int            `yaml:"cache_ttl"` // seconds for credential cache (proxy mode only)
	OAuthRedirectAllowlist []string       `yaml:"oauth_redirect_allowlist"`
	Keycloak               KeycloakConfig `yaml:"keycloak"`
}

type KeycloakConfig struct {
	Issuer              string        `yaml:"issuer"`
	JWKSURL             string        `yaml:"jwks_url"`
	TokenURL            string        `yaml:"token_url"`
	Resource            string        `yaml:"resource"`
	ConnectClientID     string        `yaml:"connect_client_id"`
	ConnectClientSecret string        `yaml:"connect_client_secret"`
	SessionKey          string        `yaml:"session_key"`
	PageSessionLifetime time.Duration `yaml:"page_session_lifetime"`
	Scopes              []string      `yaml:"scopes"`
}

type InstancesConfig struct {
	RedisURL        string   `yaml:"redis_url"`
	RedisCluster    bool     `yaml:"redis_cluster"`
	EncryptionKeys  string   `yaml:"encryption_keys"`
	AllowedAPIHosts []string `yaml:"allowed_api_hosts"`
	DefaultAPIURL   string   `yaml:"default_api_url"`
	MaxPerUser      int      `yaml:"max_per_user"`
}

// WebhookConfig controls how notifications are received.
type WebhookConfig struct {
	Mode           string `yaml:"mode"`
	PollingTimeout int    `yaml:"polling_timeout"` // seconds for long-poll
	ReceiverPort   int    `yaml:"receiver_port"`   // HTTP port when mode=receiver
}

// LoggingConfig controls log output.
type LoggingConfig struct {
	Level  string `yaml:"level"`  // debug | info | warn | error
	Format string `yaml:"format"` // text | json
}

// MetricsConfig controls Prometheus metrics.
type MetricsConfig struct {
	Enabled bool `yaml:"enabled"`
	Port    int  `yaml:"port"`
}

// RateLimitConfig controls per-instance rate limiting.
type RateLimitConfig struct {
	RequestsPerSecond float64 `yaml:"requests_per_second"`
	Burst             int     `yaml:"burst"`
	Enabled           bool    `yaml:"enabled"`
}

// Config is the root configuration structure.
type Config struct {
	Messenger string          `yaml:"messenger"`
	Server    ServerConfig    `yaml:"server"`
	Auth      AuthConfig      `yaml:"auth"`
	GreenAPI  GreenAPIConfig  `yaml:"green_api"`
	Webhook   WebhookConfig   `yaml:"webhook"`
	Logging   LoggingConfig   `yaml:"logging"`
	Metrics   MetricsConfig   `yaml:"metrics"`
	RateLimit RateLimitConfig `yaml:"rate_limit"`
	Instances InstancesConfig `yaml:"instances"`
}

// Default returns a Config with sensible defaults.
func Default() *Config {
	return &Config{
		Server: ServerConfig{
			Transport: "stdio",
			Port:      8090,
		},
		Auth: AuthConfig{
			Mode:     "config",
			CacheTTL: 300, // 5 minutes
			Keycloak: KeycloakConfig{PageSessionLifetime: 30 * time.Minute},
		},
		Webhook: WebhookConfig{
			Mode:           WebhookModeDisabled,
			PollingTimeout: 20,
			ReceiverPort:   8091,
		},
		Logging: LoggingConfig{
			Level:  "info",
			Format: "text",
		},
		Metrics: MetricsConfig{
			Enabled: false,
			Port:    9090,
		},
		RateLimit: RateLimitConfig{
			RequestsPerSecond: 10,
			Burst:             20,
			Enabled:           true,
		},
		Instances: InstancesConfig{
			AllowedAPIHosts: []string{"api.green-api.com", "*.api.green-api.com", "*.api.greenapi.com"},
			MaxPerUser:      50,
		},
	}
}

// Load loads configuration from a YAML file (if path is non-empty) and then
// applies env-var overrides. Missing file path → use only defaults + env vars.
func Load(filePath string) (*Config, error) {
	cfg := Default()

	if filePath != "" {
		data, err := os.ReadFile(filePath)
		if err != nil {
			return nil, fmt.Errorf("reading config file %q: %w", filePath, err)
		}
		if err := yaml.Unmarshal(data, cfg); err != nil {
			return nil, fmt.Errorf("parsing config file %q: %w", filePath, err)
		}
	}

	// Apply env-var overrides (single-instance shortcut for simple deployments).
	applyEnvOverrides(cfg)
	if v := os.Getenv("MCP_PAGE_SESSION_LIFETIME"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d <= 0 {
			return nil, fmt.Errorf("MCP_PAGE_SESSION_LIFETIME %q: must be a positive duration such as 30m", v)
		}
		cfg.Auth.Keycloak.PageSessionLifetime = d
	}
	if v := os.Getenv("INSTANCE_REDIS_CLUSTER"); v != "" {
		cluster, err := strconv.ParseBool(v)
		if err != nil {
			return nil, fmt.Errorf("INSTANCE_REDIS_CLUSTER %q: must be true or false", v)
		}
		cfg.Instances.RedisCluster = cluster
	}

	return cfg, nil
}

// applyEnvOverrides overlays environment variables on top of the loaded config.
func applyEnvOverrides(cfg *Config) {
	if v := os.Getenv("GREEN_API_TRANSPORT"); v != "" {
		cfg.Server.Transport = v
	}
	if v := os.Getenv("GREEN_API_PORT"); v != "" {
		if port, err := strconv.Atoi(v); err == nil {
			cfg.Server.Port = port
		}
	}

	// Single-instance env shortcut (backward-compatible).
	instanceIDStr := os.Getenv("GREEN_API_INSTANCE_ID")
	apiToken := os.Getenv("GREEN_API_TOKEN")
	apiURL := os.Getenv("GREEN_API_URL")

	if instanceIDStr != "" && apiToken != "" {
		instanceID, err := strconv.ParseUint(instanceIDStr, 10, 64)
		if err == nil {
			if apiURL == "" {
				apiURL = "https://api.green-api.com"
			}
			found := false
			for i, inst := range cfg.GreenAPI.Instances {
				if inst.ID == instanceID {
					cfg.GreenAPI.Instances[i].APIToken = apiToken
					cfg.GreenAPI.Instances[i].APIURL = apiURL
					found = true
					break
				}
			}
			if !found {
				cfg.GreenAPI.Instances = append(cfg.GreenAPI.Instances, InstanceConfig{
					ID:       instanceID,
					APIToken: apiToken,
					APIURL:   apiURL,
				})
			}
		}
	}

	if v := os.Getenv("GREEN_API_AUTH_MODE"); v != "" {
		cfg.Auth.Mode = v
	}
	if v := os.Getenv("GREEN_API_AUTH_CACHE_TTL"); v != "" {
		if ttl, err := strconv.Atoi(v); err == nil {
			cfg.Auth.CacheTTL = ttl
		}
	}
	if v := os.Getenv("GREEN_API_OAUTH_REDIRECT_ALLOWLIST"); v != "" {
		cfg.Auth.OAuthRedirectAllowlist = strings.Split(v, ",")
	}
	setString := func(target *string, name string) {
		if v := os.Getenv(name); v != "" {
			*target = v
		}
	}
	setString(&cfg.Auth.Keycloak.Issuer, "KEYCLOAK_ISSUER")
	setString(&cfg.Auth.Keycloak.JWKSURL, "KEYCLOAK_JWKS_URL")
	setString(&cfg.Auth.Keycloak.TokenURL, "KEYCLOAK_TOKEN_URL")
	setString(&cfg.Auth.Keycloak.Resource, "MCP_RESOURCE_URL")
	setString(&cfg.Auth.Keycloak.ConnectClientID, "MCP_CONNECT_CLIENT_ID")
	setString(&cfg.Auth.Keycloak.ConnectClientSecret, "MCP_CONNECT_CLIENT_SECRET")
	setString(&cfg.Auth.Keycloak.SessionKey, "MCP_SESSION_KEY")
	if v := os.Getenv("MCP_SCOPES"); v != "" {
		cfg.Auth.Keycloak.Scopes = nil
		for _, scope := range strings.Split(v, ",") {
			if scope = strings.TrimSpace(scope); scope != "" {
				cfg.Auth.Keycloak.Scopes = append(cfg.Auth.Keycloak.Scopes, scope)
			}
		}
	}
	setString(&cfg.Instances.RedisURL, "INSTANCE_REDIS_URL")
	setString(&cfg.Instances.EncryptionKeys, "INSTANCE_ENCRYPTION_KEYS")
	setString(&cfg.Instances.DefaultAPIURL, "INSTANCE_DEFAULT_API_URL")
	setString(&cfg.Messenger, "GREEN_API_MESSENGER")
	setString(&cfg.GreenAPI.PartnerAPIURL, "GREEN_API_PARTNER_URL")
	if v := os.Getenv("INSTANCE_ALLOWED_API_HOSTS"); v != "" {
		cfg.Instances.AllowedAPIHosts = strings.Split(v, ",")
	}
	if v := os.Getenv("GREEN_API_WEBHOOK_MODE"); v != "" {
		cfg.Webhook.Mode = v
	}
	if v := os.Getenv("LOG_LEVEL"); v != "" {
		cfg.Logging.Level = v
	}
	if v := os.Getenv("LOG_FORMAT"); v != "" {
		cfg.Logging.Format = v
	}
}

func (c *Config) ValidateKeycloak() error {
	k, i := c.Auth.Keycloak, c.Instances
	if k.PageSessionLifetime <= 0 {
		return errors.New("auth.keycloak.page_session_lifetime must be positive")
	}
	required := []struct{ name, value string }{
		{"auth.keycloak.issuer (KEYCLOAK_ISSUER)", k.Issuer},
		{"auth.keycloak.resource (MCP_RESOURCE_URL)", k.Resource},
		{"auth.keycloak.connect_client_id (MCP_CONNECT_CLIENT_ID)", k.ConnectClientID},
		{"MCP_CONNECT_CLIENT_SECRET", k.ConnectClientSecret},
		{"MCP_SESSION_KEY", k.SessionKey},
		{"INSTANCE_ENCRYPTION_KEYS", i.EncryptionKeys},
		{"instances.redis_url (INSTANCE_REDIS_URL)", i.RedisURL},
	}
	var missing []string
	for _, r := range required {
		if r.value == "" {
			missing = append(missing, r.name)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("keycloak mode needs %s", strings.Join(missing, ", "))
	}
	return nil
}
