// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package instagram

import gw "github.com/green-api/green-api-mcp-gateway/internal/infrastructure/mcp"

var Messenger = gw.Messenger{
	ID:            "instagram",
	DisplayName:   "Instagram",
	ServerName:    ServerName,
	ToolPrefix:    ToolPrefix,
	Instructions:  serverInstructions,
	ExampleAPIURL: "https://5100.api.green-api.com",
	InstanceType:  "instagram",
	SignInTool:    ToolLogin,
	Register: func(s *gw.Server) {
		registerTools(s)
		registerPrompts(s)
	},
}
