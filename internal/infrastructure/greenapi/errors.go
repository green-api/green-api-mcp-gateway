// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package greenapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// APIError represents an HTTP error response from the Green API.
// Its Error() method returns a human-readable, actionable description
// suitable for AI agents (Claude, etc.) rather than a raw HTTP dump.
type APIError struct {
	StatusCode int
	Body       string
	hints      Hints
}

func (e *APIError) Error() string {
	msg := parseErrorMessage(e.Body)

	switch {
	case e.StatusCode == 401:
		hint := "verify your Instance ID and API Token, or use whatsapp_connect to re-authorize"
		if e.hints.Auth != "" {
			hint = e.hints.Auth
		}
		if msg != "" {
			return fmt.Sprintf("authentication error (HTTP 401): %s — %s", msg, hint)
		}
		return fmt.Sprintf("authentication error (HTTP 401): credentials are invalid or expired — %s", hint)

	case e.StatusCode == 403:
		hint := "check authorization status with whatsapp_get_state; if not authorized, scan the QR code with whatsapp_get_qr"
		if e.hints.State != "" {
			hint = e.hints.State
		}
		if msg != "" {
			return fmt.Sprintf("access denied (HTTP 403): %s — %s", msg, hint)
		}
		return fmt.Sprintf("access denied (HTTP 403): instance is not authorized — %s", hint)

	case e.StatusCode == 404:
		if msg != "" {
			return fmt.Sprintf("not found (HTTP 404): %s", msg)
		}
		return "not found (HTTP 404): resource does not exist — check the instance ID"

	case e.StatusCode == 429:
		return "rate limit exceeded (HTTP 429): too many requests — wait a few seconds before retrying"

	case e.StatusCode >= 500:
		if msg != "" {
			return fmt.Sprintf("Green API server error (HTTP %d): %s — the service may be temporarily unavailable, try again later", e.StatusCode, msg)
		}
		return fmt.Sprintf("Green API server error (HTTP %d) — the service may be temporarily unavailable, try again later", e.StatusCode)

	default:
		if msg != "" {
			return fmt.Sprintf("Green API error (HTTP %d): %s", e.StatusCode, msg)
		}
		return fmt.Sprintf("Green API error (HTTP %d): %s", e.StatusCode, e.Body)
	}
}

func (e *APIError) HTTPStatus() int {
	return e.StatusCode
}

func (e *APIError) Message() string {
	return parseErrorMessage(e.Body)
}

// parseErrorMessage extracts a human-readable message from a Green API JSON error body.
// Green API typically uses {"error": "..."}, {"message": "..."}, or similar.
func parseErrorMessage(body string) string {
	if body == "" {
		return ""
	}
	var v map[string]interface{}
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		// Not JSON — return trimmed raw body if it's short enough to be useful.
		trimmed := strings.TrimSpace(body)
		if len(trimmed) <= 200 {
			return trimmed
		}
		return ""
	}
	for _, key := range []string{"error", "message", "description", "detail", "msg"} {
		if s, ok := v[key].(string); ok && s != "" {
			return s
		}
	}
	for _, key := range []string{"correspondentsStatus", "invokeStatus"} {
		if nested, ok := v[key].(map[string]interface{}); ok {
			if s, ok := nested["description"].(string); ok && s != "" {
				return s
			}
		}
	}
	return ""
}

func newAPIError(status int, body []byte, token string) *APIError {
	return &APIError{StatusCode: status, Body: redact(string(body), token)}
}

var errRequestNotBuilt = errors.New("GREEN-API request could not be built (check the instance API URL)")

func requestFailed(err error, token string) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		err = urlErr.Err
	}
	return errors.New("GREEN-API request failed: " + redact(err.Error(), token))
}

func redact(text, token string) string {
	if token == "" {
		return text
	}
	return strings.ReplaceAll(text, token, "***")
}
