// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package main

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/green-api/green-api-mcp-gateway/internal/application"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure/config"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure/greenapi"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure/instancestore"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure/keycloak"
	mcpserver "github.com/green-api/green-api-mcp-gateway/internal/infrastructure/mcp"
)

type keycloakMode struct {
	auth       *keycloak.Auth
	store      application.UserInstanceStore
	pageURL    string
	connectURL func(subject string) (string, error)
	shutdown   func()
}

var defaultScopes = []string{"mcp-gateway"}

func setupKeycloak(ctx context.Context, cfg *config.Config, client *greenapi.Client, selected *mcpserver.Messenger) (*keycloakMode, error) {
	if err := cfg.ValidateKeycloak(); err != nil {
		return nil, err
	}
	k := cfg.Auth.Keycloak
	issuer := strings.TrimRight(k.Issuer, "/")
	resource, err := url.Parse(k.Resource)
	if err != nil || resource.Host == "" {
		return nil, fmt.Errorf("MCP_RESOURCE_URL %q is not an absolute URL", k.Resource)
	}

	sealer, err := instancestore.ParseKeys(cfg.Instances.EncryptionKeys)
	if err != nil {
		return nil, err
	}
	store, err := instancestore.Connect(ctx, cfg.Instances.RedisURL, cfg.Instances.RedisCluster, sealer)
	if err != nil {
		return nil, err
	}
	shutdown := store.Close
	validate := keycloak.ValidateWithGetState(client)
	pageMessenger := ""
	if selected != nil {
		store = store.ForMessenger(selected.ID)
		validate = keycloak.ValidateInstanceType(client, selected.InstanceType, selected.DisplayName)
		pageMessenger = selected.DisplayName
	}

	jwksURL := k.JWKSURL
	if jwksURL == "" {
		jwksURL = issuer + "/protocol/openid-connect/certs"
	}
	keys := keycloak.NewKeySet(jwksURL)

	sessionKey, err := instancestore.DecodeKey(k.SessionKey)
	if err != nil {
		shutdown()
		return nil, fmt.Errorf("MCP_SESSION_KEY: %w", err)
	}
	page, err := keycloak.NewPage(keycloak.PageConfig{
		PublicBaseURL:   resource.Scheme + "://" + resource.Host,
		Issuer:          issuer,
		TokenURL:        k.TokenURL,
		ClientID:        k.ConnectClientID,
		ClientSecret:    k.ConnectClientSecret,
		SessionKey:      sessionKey,
		SessionLifetime: k.PageSessionLifetime,
		AllowedAPIHosts: cfg.Instances.AllowedAPIHosts,
		DefaultAPIURL:   cfg.Instances.DefaultAPIURL,
		MaxPerUser:      cfg.Instances.MaxPerUser,
		Keys:            keys,
		Store:           store,
		Validate:        validate,
		Messenger:       pageMessenger,
	})
	if err != nil {
		shutdown()
		return nil, err
	}
	scopes := k.Scopes
	if len(scopes) == 0 {
		scopes = defaultScopes
	}
	auth, err := keycloak.NewAuth(keycloak.NewTokenVerifier(keys, issuer, k.Resource), store, issuer, k.Resource, scopes, page)
	if err != nil {
		shutdown()
		return nil, err
	}
	return &keycloakMode{
		auth:       auth,
		store:      store,
		pageURL:    page.URL(),
		connectURL: page.ConnectURL,
		shutdown:   shutdown,
	}, nil
}
