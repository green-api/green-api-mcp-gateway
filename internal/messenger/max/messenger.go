// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package max

import gw "github.com/green-api/green-api-mcp-gateway/internal/infrastructure/mcp"

var Messenger = gw.Messenger{
	ID:            "max",
	DisplayName:   "MAX",
	ServerName:    ServerName,
	ToolPrefix:    ToolPrefix,
	Instructions:  serverInstructions,
	ExampleAPIURL: "https://3100.api.green-api.com",
	InstanceType:  "v3",
	Register: func(s *gw.Server) {
		registerTools(s)
		registerPrompts(s)
	},
}
