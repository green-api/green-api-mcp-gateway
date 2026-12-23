// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package telegram

import gw "github.com/green-api/green-api-mcp-gateway/internal/infrastructure/mcp"

var Messenger = gw.Messenger{
	ID:            "telegram",
	DisplayName:   "Telegram",
	ServerName:    ServerName,
	ToolPrefix:    ToolPrefix,
	Instructions:  serverInstructions,
	ExampleAPIURL: "https://4100.api.green-api.com",
	InstanceType:  "telegram",
	Register: func(s *gw.Server) {
		registerTools(s)
		registerPrompts(s)
	},
}
