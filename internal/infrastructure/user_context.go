// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package infrastructure

import (
	"context"
	"strings"

	"github.com/green-api/green-api-mcp-gateway/internal/application"
)

type Principal struct {
	Subject   string
	SessionID string
	ClientID  string
}

func AccountLabel(subject string) string {
	if i := strings.IndexByte(subject, '-'); i > 0 {
		return subject[:i]
	}
	if len(subject) > 12 {
		return subject[:12]
	}
	return subject
}

type userScopeKey struct{}

type userScope struct {
	principal Principal
	store     application.UserInstanceStore
}

func WithUser(ctx context.Context, principal Principal, store application.UserInstanceStore) context.Context {
	return context.WithValue(ctx, userScopeKey{}, userScope{principal: principal, store: store})
}

func UserFromContext(ctx context.Context) (Principal, application.UserInstanceStore, bool) {
	scope, ok := ctx.Value(userScopeKey{}).(userScope)
	if !ok || scope.store == nil || scope.principal.Subject == "" {
		return Principal{}, nil, false
	}
	return scope.principal, scope.store, true
}
