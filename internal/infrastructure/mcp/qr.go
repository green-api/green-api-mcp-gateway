// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package mcp

import (
	"encoding/json"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
)

func QRResult(raw json.RawMessage, howToScan string) *mcp.CallToolResult {
	var qr struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(raw, &qr); err != nil || qr.Type != "qrCode" {
		return mcp.NewToolResultText(string(raw))
	}
	png := qr.Message
	if i := strings.Index(png, ";base64,"); strings.HasPrefix(png, "data:") && i > 0 {
		png = png[i+len(";base64,"):]
	}
	return &mcp.CallToolResult{
		Content: []mcp.Content{
			mcp.ImageContent{Type: "image", Data: png, MIMEType: "image/png"},
			mcp.TextContent{Type: "text", Text: howToScan + " The code expires within seconds: call the tool again for a fresh one if the scan fails."},
		},
	}
}
