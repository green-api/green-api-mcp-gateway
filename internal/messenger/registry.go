// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package messenger

import (
	"fmt"
	"strings"

	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure/greenapi"
	gw "github.com/green-api/green-api-mcp-gateway/internal/infrastructure/mcp"
	"github.com/green-api/green-api-mcp-gateway/internal/messenger/instagram"
	maxmessenger "github.com/green-api/green-api-mcp-gateway/internal/messenger/max"
	"github.com/green-api/green-api-mcp-gateway/internal/messenger/telegram"
)

const WhatsApp = "whatsapp"

var others = []gw.Messenger{telegram.Messenger, maxmessenger.Messenger, instagram.Messenger}

func Lookup(id string) (*gw.Messenger, error) {
	id = strings.ToLower(strings.TrimSpace(id))
	if id == "" || id == WhatsApp {
		return nil, nil //nolint:nilnil
	}
	for _, m := range others {
		if m.ID == id {
			m := m
			return &m, nil
		}
	}
	return nil, fmt.Errorf("messenger %q is not known: set messenger (GREEN_API_MESSENGER) to one of %s", id, strings.Join(IDs(), ", "))
}

func IDs() []string {
	ids := []string{WhatsApp}
	for _, m := range others {
		ids = append(ids, m.ID)
	}
	return ids
}

func Hints(m gw.Messenger) greenapi.Hints {
	signIn := m.SignInTool
	if signIn == "" {
		signIn = m.ToolPrefix + "get_qr"
	}
	return greenapi.Hints{
		Connect: m.ToolPrefix + "connect",
		Auth:    "verify the instance ID and API token, then sign in again",
		State: fmt.Sprintf("check the instance state with %sget_state; if the %s account is not linked, link it with %s",
			m.ToolPrefix, m.DisplayName, signIn),
	}
}
