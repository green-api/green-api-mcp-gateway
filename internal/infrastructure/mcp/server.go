// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

// Package mcp implements the MCPTransport port using the mcp-go SDK.
package mcp

import (
	"context"
	"crypto/tls"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/green-api/green-api-mcp-gateway/internal/application"
	"github.com/green-api/green-api-mcp-gateway/internal/domain"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure/callvoice"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure/config"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure/ratelimit"
	"github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

// Server wraps the mcp-go MCP server with Green API tooling.
type Server struct {
	mcp               *mcpgo.MCPServer
	credentials       application.CredentialStore
	client            application.WhatsAppClient
	metrics           application.MetricsProvider
	rateLimiter       *ratelimit.Limiter
	logger            *slog.Logger
	tlsCfg            config.TLSConfig
	toolIcon          *mcp.Icon
	announcer         *callvoice.Announcer
	files             *http.Client
	messenger         *Messenger
	api               application.MessengerClient
	defaultInstanceID uint64
	userInstances     application.UserInstanceStore
	connectURL        ConnectURLFunc
	stateless         bool
}

type ConnectURLFunc func(subject string) (string, error)

type ServerOption func(*Server)

func WithUserInstances(store application.UserInstanceStore, connectURL ConnectURLFunc) ServerOption {
	return func(s *Server) {
		s.userInstances = store
		s.connectURL = connectURL
		s.stateless = true
	}
}

// NewServer creates a new MCP server with all Green API tools registered.
func NewServer(credentials application.CredentialStore, client application.WhatsAppClient, metrics application.MetricsProvider, rateLimiter *ratelimit.Limiter, version string, opts ...ServerOption) *Server {
	jsonHandler := slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})
	logger := slog.New(jsonHandler)

	s := &Server{
		mcp: mcpgo.NewMCPServer("green-api-mcp-gateway", version,
			mcpgo.WithHooks(&mcpgo.Hooks{
				OnAfterInitialize: []mcpgo.OnAfterInitializeFunc{
					func(_ context.Context, _ any, _ *mcp.InitializeRequest, result *mcp.InitializeResult) {
						// Advertise MCP Apps (SEP-1865) extension so hosts like Claude.ai
						// know they can load ui:// resources linked from tool _meta.
						if result.Capabilities.Extensions == nil {
							result.Capabilities.Extensions = make(map[string]any)
						}
						result.Capabilities.Extensions["io.modelcontextprotocol/ui"] = map[string]any{}
					},
				},
			}),
		),
		credentials: credentials,
		client:      client,
		metrics:     metrics,
		rateLimiter: rateLimiter,
		logger:      logger,
		toolIcon:    resolveToolIcon(),
		announcer:   callvoice.NewAnnouncer(client, logger),
		files:       callvoice.NewFetchClient(),
	}
	for _, opt := range opts {
		opt(s)
	}
	if s.messenger != nil {
		s.registerMessenger(version)
		return s
	}
	registerTools(s)
	registerResources(s)
	registerPrompts(s)
	return s
}

// resolveToolIcon returns an Icon pointing at the /favicon.png endpoint when a public
// base URL is known. Returning nil (no GREEN_API_BASE_URL set, e.g. stdio dev runs)
// causes addTool to skip the icon entirely, keeping the inline data URL out of
// tools/list responses — embedding it on every tool inflates the payload past the
// silent ~1MB limit some clients enforce, which makes them drop the whole tool list.
func resolveToolIcon() *mcp.Icon {
	base := strings.TrimRight(os.Getenv("GREEN_API_BASE_URL"), "/")
	if base == "" {
		return nil
	}
	return &mcp.Icon{
		Src:      base + "/favicon.ico",
		MIMEType: "image/png",
	}
}

// addTool registers a tool and wraps its handler with rate limiting + metrics instrumentation.
// It automatically injects the GREEN-API icon into the tool metadata when configured.
func (s *Server) addTool(tool mcp.Tool, handler mcpgo.ToolHandlerFunc, opts ...func(*mcp.Tool)) {
	if s.messenger == nil {
		applySubmissionReviewHints(&tool)
		if s.userInstances != nil && tool.Name == "whatsapp_disconnect" {
			destructive := true
			tool.Annotations.DestructiveHint = &destructive
		}
		applyToolTitle(&tool)
		applyWidgetToolMeta(&tool)
	}
	for _, opt := range opts {
		opt(&tool)
	}
	if s.toolIcon != nil {
		tool.Icons = append(tool.Icons, *s.toolIcon)
	}
	toolName := tool.Name
	_, takesInstance := tool.InputSchema.Properties["instance_id"]
	s.mcp.AddTool(tool, mcpgo.ToolHandlerFunc(func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		// Generate unique request ID
		requestID := generateRequestID()
		args := req.GetArguments()
		instanceID := getInstanceID(args)

		// Log the request
		logToolRequest(s.logger, toolName, instanceID, args, requestID)

		if limitID := s.rateLimitInstance(ctx, req, instanceID, takesInstance); limitID > 0 {
			if err := s.rateLimiter.Allow(limitID); err != nil {
				logRateLimit(s.logger, toolName, limitID)
				s.metrics.RecordRateLimit(limitID)
				return mcp.NewToolResultError(fmt.Sprintf("Rate limit exceeded for instance %d. %s", limitID, err.Error())), nil
			}
		}

		start := time.Now()
		result, err := handler(ctx, req)
		duration := time.Since(start)

		// Log the result or error
		if err != nil {
			logToolError(s.logger, toolName, instanceID, err, duration, requestID)
		} else {
			logToolResult(s.logger, toolName, instanceID, result, duration, requestID)
		}

		s.metrics.RecordToolCall(toolName, start, err)
		return result, err
	}))
}

func (s *Server) rateLimitInstance(ctx context.Context, req mcp.CallToolRequest, named uint64, takesInstance bool) uint64 {
	if s.rateLimiter == nil {
		return 0
	}
	user, store, ok := infrastructure.UserFromContext(ctx)
	if !ok {
		return named
	}
	if !takesInstance {
		return 0
	}
	named = 0
	if _, given := req.GetArguments()["instance_id"]; given {
		f, err := req.RequireFloat("instance_id")
		if err != nil {
			return 0
		}
		if named, err = instanceIDFromNumber(f); err != nil {
			return 0
		}
	}
	attached, err := store.List(ctx, user.Subject)
	if err != nil {
		return 0
	}
	if named == 0 && len(attached) == 1 {
		return attached[0].InstanceID
	}
	if slices.ContainsFunc(attached, func(a domain.AttachedInstance) bool { return a.InstanceID == named }) {
		return named
	}
	return 0
}

func applySubmissionReviewHints(tool *mcp.Tool) {
	readOnlyTools := map[string]bool{
		"whatsapp_check_whatsapp":         true,
		"whatsapp_download_file":          true,
		"whatsapp_get_authorization_code": true,
		"whatsapp_get_call_recording":     true,
		"whatsapp_get_call_state":         true,
		"whatsapp_get_chat_history":       true,
		"whatsapp_get_contact_avatar":     true,
		"whatsapp_get_contact_info":       true,
		"whatsapp_get_contacts":           true,
		"whatsapp_get_group_data":         true,
		"whatsapp_get_instances":          true,
		"whatsapp_list_instances":         true,
		"whatsapp_get_message":            true,
		"whatsapp_get_qr":                 true,
		"whatsapp_get_settings":           true,
		"whatsapp_get_state":              true,
		"whatsapp_get_wa_settings":        true,
		"whatsapp_last_incoming_calls":    true,
		"whatsapp_last_incoming_messages": true,
		"whatsapp_last_outgoing_calls":    true,
		"whatsapp_last_outgoing_messages": true,
		"whatsapp_receive_notification":   true,
	}
	localOnlyTools := map[string]bool{
		"whatsapp_connect":    true,
		"whatsapp_disconnect": true,
	}
	destructiveTools := map[string]bool{
		"whatsapp_delete_instance":          true,
		"whatsapp_delete_message":           true,
		"whatsapp_delete_notification":      true,
		"whatsapp_edit_message":             true,
		"whatsapp_end_call":                 true,
		"whatsapp_forward_messages":         true,
		"whatsapp_leave_group":              true,
		"whatsapp_logout":                   true,
		"whatsapp_make_call":                true,
		"whatsapp_reject_call":              true,
		"whatsapp_remove_group_admin":       true,
		"whatsapp_remove_group_participant": true,
		"whatsapp_send_contact":             true,
		"whatsapp_send_file":                true,
		"whatsapp_send_file_by_upload":      true,
		"whatsapp_send_location":            true,
		"whatsapp_send_message":             true,
		"whatsapp_send_poll":                true,
		"whatsapp_set_settings":             true,
	}

	readOnly := readOnlyTools[tool.Name]
	openWorld := !readOnly && !localOnlyTools[tool.Name]
	destructive := destructiveTools[tool.Name]

	tool.Annotations.ReadOnlyHint = &readOnly
	tool.Annotations.OpenWorldHint = &openWorld
	tool.Annotations.DestructiveHint = &destructive
	if readOnly {
		idempotent := true
		tool.Annotations.IdempotentHint = &idempotent
	}
}

var toolTitles = map[string]string{
	"whatsapp_connect":                  "Connect Instance",
	"whatsapp_disconnect":               "Disconnect Instance",
	"whatsapp_list_instances":           "List Attached Instances",
	"whatsapp_send_message":             "Send Message",
	"whatsapp_send_file":                "Send File by URL",
	"whatsapp_upload_file":              "Upload File",
	"whatsapp_send_file_by_upload":      "Send File",
	"whatsapp_send_location":            "Send Location",
	"whatsapp_send_contact":             "Send Contact",
	"whatsapp_send_poll":                "Send Poll",
	"whatsapp_forward_messages":         "Forward Messages",
	"whatsapp_edit_message":             "Edit Message",
	"whatsapp_delete_message":           "Delete Message",
	"whatsapp_get_state":                "Get Instance State",
	"whatsapp_get_settings":             "Get Instance Settings",
	"whatsapp_set_settings":             "Update Instance Settings",
	"whatsapp_get_qr":                   "Get QR Code",
	"whatsapp_check_whatsapp":           "Check WhatsApp Number",
	"whatsapp_get_contacts":             "Get Contacts",
	"whatsapp_get_contact_info":         "Get Contact Info",
	"whatsapp_receive_notification":     "Receive Notification",
	"whatsapp_create_group":             "Create Group",
	"whatsapp_get_group_data":           "Get Group Data",
	"whatsapp_add_group_participant":    "Add Group Participant",
	"whatsapp_remove_group_participant": "Remove Group Participant",
	"whatsapp_reboot":                   "Reboot Instance",
	"whatsapp_logout":                   "Logout Instance",
	"whatsapp_get_authorization_code":   "Get Authorization Code",
	"whatsapp_get_wa_settings":          "Get WhatsApp Account Settings",
	"whatsapp_get_chat_history":         "Get Chat History",
	"whatsapp_get_message":              "Get Message",
	"whatsapp_download_file":            "Download File",
	"whatsapp_last_incoming_messages":   "Get Recent Incoming Messages",
	"whatsapp_last_outgoing_messages":   "Get Recent Outgoing Messages",
	"whatsapp_read_chat":                "Mark Chat as Read",
	"whatsapp_delete_notification":      "Delete Notification",
	"whatsapp_set_group_admin":          "Promote Group Admin",
	"whatsapp_remove_group_admin":       "Demote Group Admin",
	"whatsapp_leave_group":              "Leave Group",
	"whatsapp_get_contact_avatar":       "Get Contact Avatar",
	"whatsapp_create_instance":          "Create Partner Instance",
	"whatsapp_delete_instance":          "Delete Partner Instance",
	"whatsapp_get_instances":            "List Partner Instances",
	"whatsapp_make_call":                "Make Call",
	"whatsapp_accept_call":              "Accept Call",
	"whatsapp_reject_call":              "Reject Call",
	"whatsapp_end_call":                 "End Call",
	"whatsapp_get_call_state":           "Get Call State",
	"whatsapp_last_incoming_calls":      "Get Recent Incoming Calls",
	"whatsapp_last_outgoing_calls":      "Get Recent Outgoing Calls",
	"whatsapp_get_call_recording":       "Get Call Recording",
}

func applyToolTitle(tool *mcp.Tool) {
	if title, ok := toolTitles[tool.Name]; ok && tool.Annotations.Title == "" {
		tool.Annotations.Title = title
	}
}

func applyWidgetToolMeta(tool *mcp.Tool) {
	resourceURIByTool := map[string]string{
		"whatsapp_get_contacts": "ui://contacts",
		"whatsapp_get_qr":       "ui://qr",
	}
	resourceURI, ok := resourceURIByTool[tool.Name]
	if !ok {
		return
	}

	fields := map[string]any{}
	if tool.Meta != nil {
		for key, value := range tool.Meta.AdditionalFields {
			fields[key] = value
		}
	}
	fields["ui"] = map[string]any{"resourceUri": resourceURI}
	fields["openai/outputTemplate"] = resourceURI
	tool.Meta = mcp.NewMetaFromMap(fields)
}

// ServeStdio runs the MCP server over stdio transport (blocking).
func (s *Server) ServeStdio(ctx context.Context) error {
	stdioSrv := mcpgo.NewStdioServer(s.mcp)
	return stdioSrv.Listen(ctx, os.Stdin, os.Stdout)
}

// healthHandler returns an http.HandlerFunc for health checks.
func healthHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}
}

// faviconHandler serves the GREEN-API logo as a favicon so MCP clients
// (e.g. Claude Desktop) can display the connector icon.
func faviconHandler() http.HandlerFunc {
	png := infrastructure.GreenapiLogoPNG
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(png)
	}
}

// mcpContextFunc returns a context function that propagates the authenticated
// instance ID and the public base URL of this request from the HTTP request
// context into the MCP tool/resource handler context.
func mcpContextFunc(ctx context.Context, r *http.Request) context.Context {
	ctx = context.WithValue(ctx, publicBaseURLKey{}, requestBaseURL(r))
	if id, ok := infrastructure.GetInstanceIDFromContext(r.Context()); ok {
		return context.WithValue(ctx, infrastructure.AuthInstanceIDKey, id)
	}
	return ctx
}

type publicBaseURLKey struct{}

func requestBaseURL(r *http.Request) string {
	scheme := r.Header.Get("X-Forwarded-Proto")
	if scheme == "" {
		if r.TLS != nil {
			scheme = "https"
		} else {
			scheme = "http"
		}
	}
	host := r.Header.Get("X-Forwarded-Host")
	if host == "" {
		host = r.Host
	}
	return scheme + "://" + host
}

func publicBaseURLFromContext(ctx context.Context) string {
	s, _ := ctx.Value(publicBaseURLKey{}).(string)
	return s
}

// corsMiddleware adds CORS headers so browser-based MCP clients (Inspector, web apps)
// can reach the server from a different origin.
func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, Mcp-Session-Id, Mcp-Protocol-Version, X-Instance-Id, X-Api-Token, X-Api-Url")
		w.Header().Set("Access-Control-Expose-Headers", "Mcp-Session-Id")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// rootRedirectHandler redirects bare "/" requests to /mcp.
func rootRedirectHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/mcp", http.StatusMovedPermanently)
			return
		}
		http.NotFound(w, r)
	}
}

// ServeSSE runs the MCP server over SSE (HTTP) transport (blocking).
// It listens on the given port and shuts down gracefully when ctx is cancelled.
func (s *Server) ServeSSE(ctx context.Context, port int) error {
	addr := fmt.Sprintf(":%d", port)
	baseURL := s.baseURL(addr)

	sseSrv := mcpgo.NewSSEServer(s.mcp,
		mcpgo.WithBaseURL(baseURL),
		mcpgo.WithSSEContextFunc(mcpContextFunc),
	)

	mux := http.NewServeMux()
	mux.HandleFunc("/health", healthHandler())
	mux.HandleFunc("/healthz", healthHandler())
	mux.HandleFunc("/favicon.ico", faviconHandler())
	mux.HandleFunc("/favicon.png", faviconHandler())
	mux.Handle("/", sseSrv)

	httpSrv := &http.Server{
		Addr:    addr,
		Handler: corsMiddleware(mux),
	}

	go func() {
		<-ctx.Done()
		_ = sseSrv.Shutdown(context.Background())
		_ = httpSrv.Shutdown(context.Background())
	}()

	return s.listenAndServe(httpSrv)
}

type HTTPAuth interface {
	Wrap(next http.Handler) http.Handler
	Register(mux *http.ServeMux)
	Start(ctx context.Context)
}

func (s *Server) ProxyHTTPAuth(m *infrastructure.ProxyAuthManager) HTTPAuth {
	return proxyAuth{s: s, m: m}
}

type proxyAuth struct {
	s *Server
	m *infrastructure.ProxyAuthManager
}

func (p proxyAuth) Wrap(next http.Handler) http.Handler {
	return p.m.ProxyAuthMiddleware()(p.s.injectCredentials(next))
}
func (p proxyAuth) Register(mux *http.ServeMux) { registerOAuthEndpoints(mux, p.m) }
func (p proxyAuth) Start(ctx context.Context)   { startCacheCleanup(ctx, p.m) }

// registerOAuthEndpoints adds the OAuth 2.0 discovery and flow endpoints to mux (no auth).
func registerOAuthEndpoints(mux *http.ServeMux, authManager *infrastructure.ProxyAuthManager) {
	if h := authManager.OAuthProtectedResourceHandler(); h != nil {
		mux.HandleFunc("/.well-known/oauth-protected-resource", h)
	}
	if h := authManager.OAuthMetadataHandler(); h != nil {
		mux.HandleFunc("/.well-known/oauth-authorization-server", h)
	}
	if h := authManager.OAuthAuthorizeHandler(); h != nil {
		mux.HandleFunc("/authorize", h)
	}
	if h := authManager.OAuthTokenHandler(); h != nil {
		mux.HandleFunc("/token", h)
	}
	if h := authManager.OAuthRegisterHandler(); h != nil {
		mux.HandleFunc("/register", h)
	}
}

// startCacheCleanup runs periodic OAuth/credential cache cleanup until ctx is cancelled.
func startCacheCleanup(ctx context.Context, authManager *infrastructure.ProxyAuthManager) {
	go func() {
		ticker := time.NewTicker(10 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				authManager.CleanExpiredCache()
			case <-ctx.Done():
				return
			}
		}
	}()
}

func (s *Server) ServeSSEWithAuth(ctx context.Context, port int, authManager HTTPAuth) error {
	addr := fmt.Sprintf(":%d", port)
	baseURL := os.Getenv("GREEN_API_BASE_URL")
	if baseURL == "" {
		baseURL = s.baseURL(addr)
	}

	sseSrv := mcpgo.NewSSEServer(s.mcp,
		mcpgo.WithBaseURL(baseURL),
		mcpgo.WithSSEContextFunc(mcpContextFunc),
	)

	mux := http.NewServeMux()
	mux.HandleFunc("/health", healthHandler())
	mux.HandleFunc("/healthz", healthHandler())
	mux.HandleFunc("/favicon.ico", faviconHandler())
	mux.HandleFunc("/favicon.png", faviconHandler())
	authManager.Register(mux)

	auth := authManager.Wrap
	mux.Handle("/", auth(sseSrv))

	httpSrv := &http.Server{Addr: addr, Handler: corsMiddleware(mux)}

	go func() {
		<-ctx.Done()
		_ = httpSrv.Shutdown(context.Background())
	}()
	authManager.Start(ctx)

	return s.listenAndServe(httpSrv)
}

func (s *Server) injectCredentials(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := infrastructure.GetCredentialsFromContext(r.Context()); !ok {
			http.Error(w, "No credentials in context", http.StatusInternalServerError)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ServeStreamableHTTP runs the MCP server over Streamable HTTP transport (new MCP spec).
// Endpoint: POST/GET /mcp — JSON-RPC with optional SSE upgrade for notifications.
// If config/localhost.crt and config/localhost.key exist, the server starts with TLS (HTTPS).
func (s *Server) ServeStreamableHTTP(ctx context.Context, port int) error {
	addr := fmt.Sprintf(":%d", port)

	streamSrv := mcpgo.NewStreamableHTTPServer(s.mcp,
		mcpgo.WithStateLess(false),
		mcpgo.WithHTTPContextFunc(mcpContextFunc),
	)

	mux := http.NewServeMux()
	mux.HandleFunc("/health", healthHandler())
	mux.HandleFunc("/healthz", healthHandler())
	mux.Handle("/mcp", streamSrv)

	httpSrv := &http.Server{
		Addr:    addr,
		Handler: corsMiddleware(mux),
	}

	go func() {
		<-ctx.Done()
		_ = streamSrv.Shutdown(context.Background())
		_ = httpSrv.Shutdown(context.Background())
	}()

	return s.listenAndServe(httpSrv)
}

// SetTLS configures TLS settings for all HTTP transports.
func (s *Server) SetTLS(cfg config.TLSConfig) {
	s.tlsCfg = cfg
}

// baseURL returns the local base URL respecting the TLS setting.
func (s *Server) baseURL(addr string) string {
	scheme := "http"
	if s.tlsCfg.Enabled {
		scheme = "https"
	}
	return fmt.Sprintf("%s://localhost%s", scheme, addr)
}

// listenAndServe starts the HTTP server, using TLS when configured.
func (s *Server) listenAndServe(srv *http.Server) error {
	if s.tlsCfg.Enabled {
		s.logger.Info("starting HTTPS server", "addr", srv.Addr, "cert", s.tlsCfg.CertFile)
		srv.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12}
		if err := srv.ListenAndServeTLS(s.tlsCfg.CertFile, s.tlsCfg.KeyFile); err != nil && err != http.ErrServerClosed {
			return err
		}
		return nil
	}
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

// ServeStreamableHTTPWithAuth runs the MCP server over Streamable HTTP transport with
// authentication middleware. Endpoint: POST/GET /mcp.
// Claude.ai connectors and other MCP 2025-03-26 clients use this transport.
func (s *Server) ServeStreamableHTTPWithAuth(ctx context.Context, port int, authManager HTTPAuth) error {
	addr := fmt.Sprintf(":%d", port)

	streamSrv := mcpgo.NewStreamableHTTPServer(s.mcp,
		mcpgo.WithStateLess(s.stateless),
		mcpgo.WithHTTPContextFunc(mcpContextFunc),
	)

	mux := http.NewServeMux()
	mux.HandleFunc("/health", healthHandler())
	mux.HandleFunc("/healthz", healthHandler())
	mux.HandleFunc("/favicon.ico", faviconHandler())
	mux.HandleFunc("/favicon.png", faviconHandler())
	mux.HandleFunc("/", rootRedirectHandler())
	authManager.Register(mux)

	auth := authManager.Wrap
	mux.Handle("/mcp", auth(streamSrv))

	httpSrv := &http.Server{Addr: addr, Handler: corsMiddleware(mux)}

	go func() {
		<-ctx.Done()
		_ = streamSrv.Shutdown(context.Background())
		_ = httpSrv.Shutdown(context.Background())
	}()
	authManager.Start(ctx)

	return s.listenAndServe(httpSrv)
}

// ServeHybridWithAuth runs both SSE (/sse, /message) and Streamable HTTP (/mcp) transports
// on the same port with authentication middleware.
// Use this when you need to support both legacy SSE clients and new MCP 2025-03-26 clients.
func (s *Server) ServeHybridWithAuth(ctx context.Context, port int, authManager HTTPAuth) error {
	addr := fmt.Sprintf(":%d", port)
	baseURL := os.Getenv("GREEN_API_BASE_URL")
	if baseURL == "" {
		baseURL = s.baseURL(addr)
	}

	sseSrv := mcpgo.NewSSEServer(s.mcp,
		mcpgo.WithBaseURL(baseURL),
		mcpgo.WithSSEContextFunc(mcpContextFunc),
	)
	streamSrv := mcpgo.NewStreamableHTTPServer(s.mcp,
		mcpgo.WithStateLess(false),
		mcpgo.WithHTTPContextFunc(mcpContextFunc),
	)

	mux := http.NewServeMux()
	mux.HandleFunc("/health", healthHandler())
	mux.HandleFunc("/healthz", healthHandler())
	mux.HandleFunc("/favicon.ico", faviconHandler())
	mux.HandleFunc("/favicon.png", faviconHandler())
	mux.HandleFunc("/", rootRedirectHandler())
	authManager.Register(mux)

	auth := authManager.Wrap

	// Legacy SSE transport: /sse (stream) + /message (tool calls)
	mux.Handle("/sse", auth(sseSrv))
	mux.Handle("/message", auth(sseSrv))

	// Streamable HTTP transport (MCP 2025-03-26): /mcp
	mux.Handle("/mcp", auth(streamSrv))

	httpSrv := &http.Server{Addr: addr, Handler: corsMiddleware(mux)}

	go func() {
		<-ctx.Done()
		_ = sseSrv.Shutdown(context.Background())
		_ = streamSrv.Shutdown(context.Background())
		_ = httpSrv.Shutdown(context.Background())
	}()
	authManager.Start(ctx)

	return s.listenAndServe(httpSrv)
}
