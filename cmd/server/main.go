// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/green-api/green-api-mcp-gateway/internal/application"
	"github.com/green-api/green-api-mcp-gateway/internal/domain"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure/config"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure/greenapi"
	mcpserver "github.com/green-api/green-api-mcp-gateway/internal/infrastructure/mcp"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure/monitoring"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure/ratelimit"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure/webhook"
	"github.com/green-api/green-api-mcp-gateway/internal/messenger"
)

// version is injected at build time via -ldflags "-X main.version=<tag>".
// Falls back to "dev" when building without tags.
var version = "dev"

var configFile = flag.String("config", "", "path to YAML config file (optional; env vars are always applied on top)")

func main() {
	flag.Parse()

	log.SetOutput(os.Stderr)
	log.Printf("green-api-mcp-gateway starting... version=%s", version)

	// --- Load configuration ---
	// Auto-detect config/config.yaml when --config flag is not provided.
	cfgPath := *configFile
	if cfgPath == "" {
		if _, err := os.Stat("config/config.yaml"); err == nil {
			cfgPath = "config/config.yaml"
			log.Printf("using default config: %s", cfgPath)
		}
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	selected, err := messenger.Lookup(cfg.Messenger)
	if err != nil {
		log.Fatalf("%v", err)
	}
	if selected != nil {
		log.Printf("messenger: %s (%s* tools)", selected.DisplayName, selected.ToolPrefix)
	}

	// --- Configure logger ---
	if cfg.Logging.Format == "json" {
		log.SetFlags(0)
	}

	// --- Credential store (application port, infrastructure adapter) ---
	credentialStore := infrastructure.NewCredentialManager()
	if cfg.Auth.Mode == "keycloak" && len(cfg.GreenAPI.Instances) > 0 {
		log.Printf("keycloak mode: ignoring %d configured green_api.instances (users attach their own)", len(cfg.GreenAPI.Instances))
		cfg.GreenAPI.Instances = nil
	}
	for _, inst := range cfg.GreenAPI.Instances {
		credentialStore.AddInstance(&domain.InstanceCredentials{
			InstanceID: inst.ID,
			APIToken:   inst.APIToken,
			APIURL:     inst.APIURL,
		})
		log.Printf("loaded instance %d → %s", inst.ID, inst.APIURL)
	}

	if len(cfg.GreenAPI.Instances) == 0 && cfg.Auth.Mode != "keycloak" {
		log.Println("warning: no Green API instances configured — running without instances")
		log.Println("  set GREEN_API_INSTANCE_ID + GREEN_API_TOKEN env vars, or use --config flag")
	}

	// --- Signal context ---
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// --- Metrics (Prometheus) ---
	var metricsProvider application.MetricsProvider
	if cfg.Metrics.Enabled {
		metricsPort := cfg.Metrics.Port
		if metricsPort == 0 {
			metricsPort = 9090
		}
		promMetrics := monitoring.NewMetrics(nil)
		promMetrics.ActiveInstances.Set(float64(len(cfg.GreenAPI.Instances)))
		metricsProvider = promMetrics
		metricsServer := monitoring.NewMetricsServer(metricsPort, nil)
		metricsServer.Start(ctx)
		log.Printf("metrics enabled — Prometheus /metrics on port %d", metricsPort)
	} else {
		metricsProvider = monitoring.NoopMetricsProvider{}
		log.Println("metrics disabled (set metrics.enabled=true in config to enable)")
	}

	// --- WhatsApp client (HTTP-based adapter implementing application.WhatsAppClient) ---
	apiClient := greenapi.NewClient(credentialStore, metricsProvider, cfg)
	if selected != nil {
		apiClient.SetHints(messenger.Hints(*selected))
	}

	// --- MCP server (infrastructure adapter implementing application.MCPTransport) ---
	// --- Rate Limiter ---
	var rateLimiter *ratelimit.Limiter
	if cfg.RateLimit.RequestsPerSecond > 0 {
		rateLimiter = ratelimit.NewLimiter(ratelimit.Config{
			RequestsPerSecond: cfg.RateLimit.RequestsPerSecond,
			Burst:             cfg.RateLimit.Burst,
			Enabled:           true,
		})
	}

	var serverOpts []mcpserver.ServerOption
	var kc *keycloakMode
	if cfg.Auth.Mode == "keycloak" {
		switch cfg.Server.Transport {
		case "http":
		case "hybrid":
			log.Printf("keycloak mode: transport hybrid serves Streamable HTTP (/mcp) only, without legacy SSE")
			cfg.Server.Transport = "http"
		default:
			log.Fatalf("auth mode keycloak serves Streamable HTTP only: set transport http (or hybrid)")
		}
		var err error
		if kc, err = setupKeycloak(ctx, cfg, apiClient, selected); err != nil {
			log.Fatalf("keycloak mode: %v", err)
		}
		defer kc.shutdown()
		apiClient.RequireSignedInUser()
		apiClient.RefuseRedirects()
		serverOpts = append(serverOpts, mcpserver.WithUserInstances(kc.store, kc.connectURL))
		log.Printf("keycloak mode — issuer %s, resource %s, instances page %s",
			cfg.Auth.Keycloak.Issuer, cfg.Auth.Keycloak.Resource, kc.pageURL)
	}

	if selected != nil {
		serverOpts = append(serverOpts, mcpserver.WithMessenger(*selected, apiClient))
	}
	server := mcpserver.NewServer(credentialStore, apiClient, metricsProvider, rateLimiter, version, serverOpts...)
	server.SetTLS(cfg.Server.TLS)
	if selected != nil && len(cfg.GreenAPI.Instances) == 1 && cfg.Auth.Mode == "config" {
		server.SetDefaultInstance(cfg.GreenAPI.Instances[0].ID)
	}

	// --- Webhook Bridge (optional, polling mode) ---

	// notificationHandler is shared between polling bridge and HTTP receiver.
	notificationHandler := func(instanceID uint64, n *domain.NotificationBody) {
		// TODO: forward to MCP server notifications when SSE transport is added.
		log.Printf("[webhook] instance %d received notification receiptId=%d",
			instanceID, n.ReceiptID)
	}

	webhookMode := cfg.Webhook.Mode
	if selected != nil && webhookMode != "" && webhookMode != config.WebhookModeDisabled {
		log.Printf("%s: webhook bridge off, %sreceive_notification reads the queue", selected.DisplayName, selected.ToolPrefix)
		webhookMode = config.WebhookModeDisabled
	}
	switch webhookMode {
	case config.WebhookModePolling:
		if len(cfg.GreenAPI.Instances) == 0 {
			log.Println("webhook polling mode: no instances configured — bridge idle")
			break
		}
		bridge := webhook.NewBridge(
			credentialStore,
			apiClient,
			notificationHandler,
			metricsProvider,
			0, // use default retry delay (5 s)
		)
		if err := bridge.Start(ctx); err != nil {
			log.Printf("warning: webhook bridge failed to start: %v", err)
		} else {
			defer bridge.Stop()
			log.Println("webhook bridge started (polling mode): it deletes every notification from the instance queue after logging it")
		}
	case config.WebhookModeReceiver:
		receiverPort := cfg.Webhook.ReceiverPort
		if receiverPort == 0 {
			receiverPort = 8091
		}
		receiver := webhook.NewReceiver(receiverPort, notificationHandler)
		if err := receiver.Start(ctx); err != nil {
			log.Printf("warning: webhook receiver failed to start: %v", err)
		} else {
			defer receiver.Stop()
			log.Printf("webhook receiver started on port %d (receiver mode)", receiverPort)
		}
	default:
		log.Printf("webhook bridge disabled (mode=%q, instances=%d)",
			cfg.Webhook.Mode, len(cfg.GreenAPI.Instances))
	}

	// --- Serve ---
	log.Printf("transport: %s", cfg.Server.Transport)

	// Resolve public base URL for OAuth metadata and redirect URIs.
	// Respects GREEN_API_BASE_URL env, otherwise derives from port + TLS config.
	issuerURL := os.Getenv("GREEN_API_BASE_URL")
	if issuerURL == "" {
		scheme := "http"
		if cfg.Server.TLS.Enabled {
			scheme = "https"
		}
		issuerURL = fmt.Sprintf("%s://localhost:%d", scheme, cfg.Server.Port)
	}

	var httpAuth mcpserver.HTTPAuth
	switch cfg.Auth.Mode {
	case "keycloak":
		httpAuth = kc.auth
	case "proxy":
		proxyAuth := infrastructure.NewProxyAuthManager(apiClient, cfg.Auth.CacheTTL)
		oauthSrv := infrastructure.NewOAuthServer(issuerURL, apiClient, credentialStore)
		if err := oauthSrv.SetRedirectAllowlist(cfg.Auth.OAuthRedirectAllowlist); err != nil {
			log.Fatalf("OAuth config error: %v", err)
		}
		proxyAuth.SetOAuthServer(oauthSrv)
		log.Printf("OAuth 2.0 enabled — issuer: %s", issuerURL)
		httpAuth = server.ProxyHTTPAuth(proxyAuth)
	}

	switch cfg.Server.Transport {
	case "stdio", "":
		if err := server.ServeStdio(ctx); err != nil {
			log.Fatalf("server error: %v", err)
		}
	case "sse":
		log.Printf("starting SSE server on port %d (auth mode: %s)", cfg.Server.Port, cfg.Auth.Mode)
		if httpAuth != nil {
			if err := server.ServeSSEWithAuth(ctx, cfg.Server.Port, httpAuth); err != nil {
				log.Fatalf("SSE server with %s auth error: %v", cfg.Auth.Mode, err)
			}
		} else if err := server.ServeSSE(ctx, cfg.Server.Port); err != nil {
			log.Fatalf("SSE server error: %v", err)
		}
	case "http":
		log.Printf("starting Streamable HTTP server on port %d (auth mode: %s)", cfg.Server.Port, cfg.Auth.Mode)
		if httpAuth != nil {
			if err := server.ServeStreamableHTTPWithAuth(ctx, cfg.Server.Port, httpAuth); err != nil {
				log.Fatalf("Streamable HTTP server with %s auth error: %v", cfg.Auth.Mode, err)
			}
		} else if err := server.ServeStreamableHTTP(ctx, cfg.Server.Port); err != nil {
			log.Fatalf("Streamable HTTP server error: %v", err)
		}
	case "hybrid":
		log.Printf("starting hybrid SSE+HTTP server on port %d (auth mode: %s)", cfg.Server.Port, cfg.Auth.Mode)
		if httpAuth != nil {
			if err := server.ServeHybridWithAuth(ctx, cfg.Server.Port, httpAuth); err != nil {
				log.Fatalf("hybrid server with %s auth error: %v", cfg.Auth.Mode, err)
			}
		} else {
			// Hybrid without auth: same port, both transports, no credential injection.
			log.Println("warning: hybrid mode without auth — using config-based instances only")
			if err := server.ServeSSE(ctx, cfg.Server.Port); err != nil {
				log.Fatalf("hybrid server error: %v", err)
			}
		}
	default:
		log.Printf("transport %q is not implemented; falling back to stdio", cfg.Server.Transport)
		if err := server.ServeStdio(ctx); err != nil {
			log.Fatalf("server error: %v", err)
		}
	}
}
