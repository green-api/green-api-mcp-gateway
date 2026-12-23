// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package instagram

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
			mcp.WithPromptDescription("System prompt for a customer support agent answering Instagram Direct messages on an account connected to GREEN-API."),
			instanceArgument("Instance ID used for support"),
			languageArgument(),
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
			return promptResult(fmt.Sprintf("Instagram customer support prompt (%s)", language), text), nil
		}),
	)

	s.MCPServer().AddPrompt(
		mcp.NewPrompt(PromptCommentReplies,
			mcp.WithPromptDescription("System prompt for answering comments under the posts of an Instagram account connected to GREEN-API."),
			instanceArgument("Instance ID of the account"),
			languageArgument(),
		),
		mcpgo.PromptHandlerFunc(func(_ context.Context, req mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
			language := req.Params.Arguments["language"]
			if language == "" {
				return nil, fmt.Errorf("language is required")
			}
			text := fmt.Sprintf(commentRepliesPrompt,
				instanceLabel(req.Params.Arguments["instance_id"]), language,
				ToolGetAccountInfo, ToolGetUserPosts, ToolGetComments,
				ToolReceiveNotification, ToolDeleteNotification, ToolSendComment)
			return promptResult(fmt.Sprintf("Instagram comment replies prompt (%s)", language), text), nil
		}),
	)
}

func instanceArgument(desc string) mcp.PromptOption {
	return mcp.WithArgument("instance_id", mcp.ArgumentDescription(desc+"; leave empty when signed in through OAuth"))
}

func languageArgument() mcp.PromptOption {
	return mcp.WithArgument("language", mcp.RequiredArgument(), mcp.ArgumentDescription("Language to use (e.g. en, ru, es)"))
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
