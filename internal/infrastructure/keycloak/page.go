// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package keycloak

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/green-api/green-api-mcp-gateway/internal/application"
	"github.com/green-api/green-api-mcp-gateway/internal/domain"
)

//go:embed instances.html
var instancesHTML string

var instancesTemplate = template.Must(template.New("instances").Parse(instancesHTML))

const (
	pagePath          = "/instances"
	signOutPath       = pagePath + "/sign-out"
	resumePath        = pagePath + "/resume"
	validationTimeout = 15 * time.Second
)

const (
	msgNoLink       = "An instance management link is required."
	msgLinkRejected = "The instance management link is invalid or has expired."
	msgSignInFailed = "Sign-in could not be completed."
	msgFormExpired  = "The form is no longer valid. The change was not saved."
	msgListFailed   = "Unable to load instances."
)

type PageConfig struct {
	PublicBaseURL   string
	Issuer          string
	TokenURL        string
	ClientID        string
	ClientSecret    string
	SessionKey      []byte
	SessionLifetime time.Duration
	AllowedAPIHosts []string
	DefaultAPIURL   string
	MaxPerUser      int
	Keys            oidc.KeySet
	Store           application.UserInstanceStore
	Validate        CredentialValidator
	Messenger       string
	Logger          *slog.Logger
}

type Page struct {
	cfg         PageConfig
	browser     *browserAuth
	sealer      *sealer
	crossOrigin *http.CrossOriginProtection
	origin      string
	csp         string
	logger      *slog.Logger
	now         func() time.Time
}

func NewPage(cfg PageConfig) (*Page, error) {
	base, err := url.Parse(strings.TrimRight(cfg.PublicBaseURL, "/"))
	if err != nil || base.Host == "" || (base.Scheme != "https" && base.Scheme != "http") || base.Path != "" {
		return nil, fmt.Errorf("public base URL %q must be an origin like https://mcp.example.com", cfg.PublicBaseURL)
	}
	if cfg.ClientID == "" || cfg.ClientSecret == "" || cfg.Issuer == "" ||
		cfg.Store == nil || cfg.Validate == nil || cfg.Keys == nil {
		return nil, errors.New("instances page: issuer, client ID, client secret, keys, store and validator are required")
	}
	if len(cfg.SessionKey) != 32 {
		return nil, errors.New("instances page: session key must be 32 bytes")
	}
	if len(cfg.AllowedAPIHosts) == 0 {
		return nil, errors.New("instances page: no allowed API hosts")
	}
	if cfg.DefaultAPIURL == "" {
		cfg.DefaultAPIURL = defaultAPIURL
	}
	if cfg.DefaultAPIURL, err = normalizeAPIURL(cfg.DefaultAPIURL, cfg.AllowedAPIHosts); err != nil {
		return nil, fmt.Errorf("instances page: default API URL: %w", err)
	}
	if cfg.MaxPerUser <= 0 {
		cfg.MaxPerUser = 50
	}
	switch {
	case cfg.SessionLifetime < 0:
		return nil, errors.New("instances page: session lifetime must be positive")
	case cfg.SessionLifetime == 0:
		cfg.SessionLifetime = 30 * time.Minute
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	s, err := newSealer(cfg.SessionKey)
	if err != nil {
		return nil, err
	}
	issuer := strings.TrimRight(cfg.Issuer, "/")
	issuerURL, err := url.Parse(issuer)
	if err != nil || issuerURL.Host == "" {
		return nil, fmt.Errorf("issuer %q is not an absolute URL", cfg.Issuer)
	}
	tokenURL := cfg.TokenURL
	if tokenURL == "" {
		tokenURL = issuer + "/protocol/openid-connect/token"
	}
	origin := base.Scheme + "://" + base.Host
	jar := cookieJar{sealer: s, path: pagePath, secure: base.Scheme == "https"}
	if jar.secure {
		jar.prefix, jar.path = "__Host-", "/"
	}
	p := &Page{
		cfg:         cfg,
		sealer:      s,
		crossOrigin: http.NewCrossOriginProtection(),
		origin:      origin,
		csp: "default-src 'none'; style-src 'unsafe-inline'; img-src 'self'; form-action 'self' " +
			issuerURL.Scheme + "://" + issuerURL.Host + "; frame-ancestors 'none'; base-uri 'none'",
		logger: cfg.Logger,
		now:    time.Now,
	}
	p.browser = &browserAuth{
		oauth: oauth2.Config{
			ClientID:     cfg.ClientID,
			ClientSecret: cfg.ClientSecret,
			Endpoint: oauth2.Endpoint{
				AuthURL:   issuer + "/protocol/openid-connect/auth",
				TokenURL:  tokenURL,
				AuthStyle: oauth2.AuthStyleInHeader,
			},
			RedirectURL: origin + pagePath + "/callback",
			Scopes:      []string{oidc.ScopeOpenID},
		},
		idTokens: oidc.NewVerifier(issuer, cfg.Keys, &oidc.Config{
			ClientID:             cfg.ClientID,
			SupportedSigningAlgs: []string{oidc.RS256},
		}),
		cookies:     jar,
		realmLogout: issuer + "/protocol/openid-connect/logout?" + url.Values{"client_id": {cfg.ClientID}}.Encode(),
		resumeURL:   p.ResumeURL(),
		sessionTTL:  cfg.SessionLifetime,
		logger:      cfg.Logger,
		now:         func() time.Time { return p.now() },
	}
	return p, nil
}

func (p *Page) URL() string { return p.origin + pagePath }

func (p *Page) ResumeURL() string { return p.origin + resumePath }

func (p *Page) SignOutURL() string { return p.origin + signOutPath }

func (p *Page) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET "+pagePath, p.managedPage(p.show))
	mux.HandleFunc("POST "+pagePath+"/attach", p.managedPost(p.attach))
	mux.HandleFunc("POST "+pagePath+"/detach", p.managedPost(p.detach))
	mux.HandleFunc("GET "+pagePath+"/callback", p.callback)
	mux.HandleFunc("POST "+signOutPath, p.recoverSignIn)
	mux.HandleFunc("GET "+resumePath, p.resume)
	mux.HandleFunc("GET "+signOutPath, func(w http.ResponseWriter, r *http.Request) {
		p.securityHeaders(w)
		p.browser.signOut(w, r)
	})
}

func (p *Page) show(w http.ResponseWriter, r *http.Request, a access) {
	v, err := p.manageView(r.Context(), a)
	if err != nil {
		p.render(w, http.StatusInternalServerError, v)
		return
	}
	p.render(w, http.StatusOK, v)
}

func (p *Page) attach(w http.ResponseWriter, r *http.Request, a access) {
	creds, msg := credentialsFromForm(r, p.cfg.AllowedAPIHosts, p.cfg.DefaultAPIURL)
	if creds == nil {
		p.fail(w, r, a, http.StatusUnprocessableEntity, msg)
		return
	}
	list, err := p.cfg.Store.List(r.Context(), a.Subject)
	if err != nil {
		p.logger.Error("instances page: list", "error", err)
		p.render(w, http.StatusInternalServerError, notice(msgListFailed, a.Link))
		return
	}
	replacing := slices.ContainsFunc(list, func(i domain.AttachedInstance) bool { return i.InstanceID == creds.InstanceID })
	if !replacing && len(list) >= p.cfg.MaxPerUser {
		p.fail(w, r, a, http.StatusUnprocessableEntity, fmt.Sprintf("At most %d instances can be attached.", p.cfg.MaxPerUser))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), validationTimeout)
	defer cancel()
	if err := p.cfg.Validate(ctx, creds); err != nil {
		var wrong WrongMessengerError
		if errors.As(err, &wrong) {
			p.logger.Info("instances page: another messenger's instance", "instance_id", creds.InstanceID)
			p.fail(w, r, a, http.StatusUnprocessableEntity, wrong.Error())
			return
		}
		if credentialsRejected(err) {
			p.logger.Info("instances page: credentials rejected", "instance_id", creds.InstanceID)
			p.fail(w, r, a, http.StatusUnprocessableEntity, "Check the instance ID, API URL, and API token.")
			return
		}
		p.logger.Warn("instances page: credentials not checked", "instance_id", creds.InstanceID, "error", err)
		p.fail(w, r, a, http.StatusServiceUnavailable, "Unable to verify instance credentials.")
		return
	}
	if err := p.cfg.Store.Put(r.Context(), a.Subject, creds); err != nil {
		p.logger.Error("instances page: store", "error", err, "instance_id", creds.InstanceID)
		p.fail(w, r, a, http.StatusInternalServerError, "The instance could not be saved.")
		return
	}
	p.logger.Info("instances page: attached", "instance_id", creds.InstanceID, "replaced", replacing)
	http.Redirect(w, r, pageLink(a.Link), http.StatusSeeOther)
}

func (p *Page) detach(w http.ResponseWriter, r *http.Request, a access) {
	instanceID, err := strconv.ParseUint(r.PostFormValue("instance_id"), 10, 64)
	if err != nil {
		http.Redirect(w, r, pageLink(a.Link), http.StatusSeeOther)
		return
	}
	if err := p.cfg.Store.Delete(r.Context(), a.Subject, instanceID); err != nil {
		p.logger.Error("instances page: detach", "error", err, "instance_id", instanceID)
		p.fail(w, r, a, http.StatusInternalServerError, "The instance could not be detached.")
		return
	}
	p.logger.Info("instances page: detached", "instance_id", instanceID)
	http.Redirect(w, r, pageLink(a.Link), http.StatusSeeOther)
}

func (p *Page) fail(w http.ResponseWriter, r *http.Request, a access, status int, msg string) {
	v, _ := p.manageView(r.Context(), a)
	v.Error = msg
	p.render(w, status, v)
}

const (
	viewNotice   = "notice"
	viewMismatch = "mismatch"
	viewManage   = "manage"
)

type view struct {
	Kind      string
	Messenger string
	Error     string
	For       string
	CSRF      string
	Instances []domain.AttachedInstance
}

func notice(msg, link string) view { return view{Kind: viewNotice, Error: msg, For: link} }

func mismatch(link string) view { return view{Kind: viewMismatch, For: link} }

func (p *Page) manageView(ctx context.Context, a access) (view, error) {
	list, err := p.cfg.Store.List(ctx, a.Subject)
	if err != nil {
		p.logger.Error("instances page: list", "error", err)
		return notice(msgListFailed, a.Link), err
	}
	return view{Kind: viewManage, CSRF: a.CSRF, For: a.Link, Instances: list}, nil
}

func (p *Page) render(w http.ResponseWriter, status int, v view) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	v.Messenger = p.cfg.Messenger
	if err := instancesTemplate.Execute(w, v); err != nil {
		p.logger.Error("instances page: render", "error", err)
	}
}

func (p *Page) securityHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "same-origin")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", p.csp)
}
