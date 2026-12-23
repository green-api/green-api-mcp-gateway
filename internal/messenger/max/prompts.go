// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package max

import (
	"context"
	"fmt"

	gw "github.com/green-api/green-api-mcp-gateway/internal/infrastructure/mcp"
	"github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

func registerPrompts(s *gw.Server) {
	s.MCPServer().AddPrompt(
		mcp.NewPrompt(PromptCustomerSupport,
			mcp.WithPromptDescription("System prompt for a customer support agent answering on a MAX messenger account connected to GREEN-API."),
			mcp.WithArgument("instance_id",
				mcp.ArgumentDescription("Instance ID used for support; leave empty when signed in through OAuth"),
			),
			mcp.WithArgument("language",
				mcp.RequiredArgument(),
				mcp.ArgumentDescription("Language to use with customers (e.g. en, ru, es)"),
			),
		),
		mcpgo.PromptHandlerFunc(func(_ context.Context, req mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
			language := req.Params.Arguments["language"]
			if language == "" {
				return nil, fmt.Errorf("language is required")
			}
			text := fmt.Sprintf(customerSupportPrompt,
				instanceLabel(req.Params.Arguments["instance_id"]), language,
				ToolLastIncomingMessages, ToolReceiveNotification, ToolDeleteNotification,
				ToolGetChatHistory, ToolSendMessage, ToolSendFile, ToolReadChat, ToolDownloadFile)
			return promptResult(fmt.Sprintf("MAX customer support prompt (%s)", language), text), nil
		}),
	)

	s.MCPServer().AddPrompt(
		mcp.NewPrompt(PromptBroadcast,
			mcp.WithPromptDescription("Plan and send one message to a list of MAX chats, people or groups, at a safe pace."),
			mcp.WithArgument("instance_id",
				mcp.ArgumentDescription("Instance ID used for the broadcast; leave empty when signed in through OAuth"),
			),
		),
		mcpgo.PromptHandlerFunc(func(_ context.Context, req mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
			text := fmt.Sprintf(broadcastPrompt,
				instanceLabel(req.Params.Arguments["instance_id"]),
				ToolGetState, ToolCheckAccount, ToolGetContacts, ToolGetChats, ToolSendMessage, ToolSendFile, ToolLastOutgoingMessages)
			return promptResult("MAX broadcast prompt", text), nil
		}),
	)
}

func instanceLabel(instanceID string) string {
	if instanceID == "" {
		return "the signed-in instance"
	}
	return "instance " + instanceID
}

func promptResult(description, text string) *mcp.GetPromptResult {
	return &mcp.GetPromptResult{
		Description: description,
		Messages: []mcp.PromptMessage{
			{Role: mcp.RoleUser, Content: mcp.TextContent{Type: "text", Text: text}},
		},
	}
}
