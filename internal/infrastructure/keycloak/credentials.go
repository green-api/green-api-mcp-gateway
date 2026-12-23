// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package keycloak

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/green-api/green-api-mcp-gateway/internal/apimethod"
	"github.com/green-api/green-api-mcp-gateway/internal/application"
	"github.com/green-api/green-api-mcp-gateway/internal/domain"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure"
)

const defaultAPIURL = "https://api.green-api.com"

type CredentialValidator func(ctx context.Context, creds *domain.InstanceCredentials) error

func ValidateWithGetState(client application.WhatsAppClient) CredentialValidator {
	return func(ctx context.Context, creds *domain.InstanceCredentials) error {
		_, err := client.GetStateInstance(infrastructure.WithCredentials(ctx, creds), creds.InstanceID)
		return err
	}
}

type WrongMessengerError struct {
	Messenger string
}

func (e WrongMessengerError) Error() string {
	return fmt.Sprintf("This is not a %s instance.", e.Messenger)
}

func ValidateInstanceType(client application.MessengerClient, typeInstance, messenger string) CredentialValidator {
	return func(ctx context.Context, creds *domain.InstanceCredentials) error {
		raw, err := client.Call(infrastructure.WithCredentials(ctx, creds), creds.InstanceID, apimethod.GetSettings, nil, nil)
		if err != nil {
			return err
		}
		var settings struct {
			TypeInstance string `json:"typeInstance"`
		}
		if err := json.Unmarshal(raw, &settings); err != nil {
			return fmt.Errorf("getSettings answer is not JSON: %w", err)
		}
		if settings.TypeInstance != "" && settings.TypeInstance != typeInstance {
			return WrongMessengerError{Messenger: messenger}
		}
		return nil
	}
}

func credentialsRejected(err error) bool {
	var answer interface{ HTTPStatus() int }
	return errors.As(err, &answer) && (answer.HTTPStatus() == http.StatusUnauthorized || answer.HTTPStatus() == http.StatusForbidden)
}

func credentialsFromForm(r *http.Request, allowedHosts []string, defaultURL string) (*domain.InstanceCredentials, string) {
	instanceID, err := strconv.ParseUint(strings.TrimSpace(r.PostFormValue("instance_id")), 10, 64)
	if err != nil || instanceID == 0 || instanceID > domain.MaxInstanceID {
		return nil, "Enter a valid instance ID."
	}
	token := strings.TrimSpace(r.PostFormValue("api_token"))
	if token == "" {
		return nil, "Enter the API token."
	}
	if url.PathEscape(token) != token || token == "." || token == ".." {
		return nil, "Enter a valid API token."
	}
	rawURL := r.PostFormValue("api_url")
	if strings.TrimSpace(rawURL) == "" {
		rawURL = defaultURL
	}
	apiURL, err := normalizeAPIURL(rawURL, allowedHosts)
	if err != nil {
		return nil, err.Error()
	}
	return &domain.InstanceCredentials{InstanceID: instanceID, APIToken: token, APIURL: apiURL}, ""
}

func normalizeAPIURL(raw string, allowed []string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return "", errors.New("API URL must look like https://api.green-api.com")
	}
	host := strings.ToLower(u.Hostname())
	if !hostAllowed(host, allowed) {
		return "", fmt.Errorf("API host %q is not a GREEN-API host", host)
	}
	devHTTP := u.Scheme == "http" && hostAllowed(host, httpHosts(allowed))
	if u.Scheme != "https" && !devHTTP {
		return "", errors.New("API URL must use https")
	}
	if port := u.Port(); port != "" && port != "443" && !devHTTP {
		return "", errors.New("API URL must not name a port")
	}
	if devHTTP {
		return u.Scheme + "://" + strings.ToLower(u.Host), nil
	}
	return "https://" + host, nil
}

func hostAllowed(host string, allowed []string) bool {
	for _, entry := range allowed {
		entry = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(entry), "http://"))
		if suffix, ok := strings.CutPrefix(entry, "*."); ok {
			if strings.HasSuffix(host, "."+suffix) {
				return true
			}
		} else if host == entry {
			return true
		}
	}
	return false
}

func httpHosts(allowed []string) []string {
	var out []string
	for _, entry := range allowed {
		if h, ok := strings.CutPrefix(strings.TrimSpace(entry), "http://"); ok {
			out = append(out, h)
		}
	}
	return out
}
