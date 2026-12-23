// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/green-api/green-api-mcp-gateway/internal/domain"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure"
	"github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

func registerUserInstanceTools(s *Server) {
	prefix, name := s.toolPrefix(), s.messengerName()
	s.addTool(
		mcp.NewTool(prefix+"connect",
			mcp.WithDescription("Attach a "+name+" instance to the signed-in GREEN-API account. Returns a link for the user to open in their browser, where they enter the instance ID and API token themselves. Never ask the user for an API token in chat."),
		),
		mcpgo.ToolHandlerFunc(func(ctx context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			user, store, ok := infrastructure.UserFromContext(ctx)
			if !ok {
				return mcp.NewToolResultError("not signed in"), nil
			}
			attached, err := store.List(ctx, user.Subject)
			if err != nil {
				return mcp.NewToolResultError("attached instances could not be read: " + err.Error()), nil
			}
			link, err := s.connectURL(user.Subject)
			if err != nil {
				return mcp.NewToolResultError("the instance management link could not be created"), nil
			}
			text := fmt.Sprintf("Ask the user to open %s in their browser, attach the instance there with its ID and API token "+
				"(from console.green-api.com), then return here and retry.", link)
			if len(attached) > 0 {
				text += " Already attached: " + attachedIDs(attached) + "."
			}
			return mcp.NewToolResultText(text), nil
		}),
		messengerAnnotation(s, "Connect Instance", false, false),
	)

	s.addTool(
		mcp.NewTool(prefix+"list_instances",
			mcp.WithDescription("List the "+name+" instances attached to the signed-in GREEN-API account (IDs only, never tokens), with the link where the user manages them."),
		),
		mcpgo.ToolHandlerFunc(func(ctx context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			user, store, ok := infrastructure.UserFromContext(ctx)
			if !ok {
				return mcp.NewToolResultError("not signed in"), nil
			}
			attached, err := store.List(ctx, user.Subject)
			if err != nil {
				return mcp.NewToolResultError("attached instances could not be read: " + err.Error()), nil
			}
			type item struct {
				InstanceID uint64 `json:"instance_id"`
				APIURL     string `json:"api_url"`
			}
			items := make([]item, 0, len(attached))
			for _, a := range attached {
				items = append(items, item{InstanceID: a.InstanceID, APIURL: a.APIURL})
			}
			link, err := s.connectURL(user.Subject)
			if err != nil {
				return mcp.NewToolResultError("the instance management link could not be created"), nil
			}
			out, _ := json.Marshal(map[string]any{
				"instances":  items,
				"manage_url": link,
			})
			return mcp.NewToolResultText(string(out)), nil
		}),
		messengerAnnotation(s, "List Attached Instances", true, false),
	)

	s.addTool(
		mcp.NewTool(prefix+"disconnect",
			mcp.WithDescription("Detach a "+name+" instance from the signed-in GREEN-API account. AI clients of this account can no longer use it until it is attached again."),
			mcp.WithNumber("instance_id", mcp.Required(), mcp.Description(name+" instance ID")),
		),
		mcpgo.ToolHandlerFunc(func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			user, store, ok := infrastructure.UserFromContext(ctx)
			if !ok {
				return mcp.NewToolResultError("not signed in"), nil
			}
			f, err := req.RequireFloat("instance_id")
			if err != nil {
				return mcp.NewToolResultError("instance_id is required"), nil
			}
			instanceID, err := instanceIDFromNumber(f)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			attached, err := store.List(ctx, user.Subject)
			if err != nil {
				return mcp.NewToolResultError("attached instances could not be read: " + err.Error()), nil
			}
			if !slices.ContainsFunc(attached, func(a domain.AttachedInstance) bool { return a.InstanceID == instanceID }) {
				return mcp.NewToolResultError(fmt.Sprintf("instance %d is not attached to this account", instanceID)), nil
			}
			if err := store.Delete(ctx, user.Subject, instanceID); err != nil {
				return mcp.NewToolResultError("detach failed: " + err.Error()), nil
			}
			return mcp.NewToolResultText(fmt.Sprintf(`{"disconnected": true, "instance_id": %d}`, instanceID)), nil
		}),
		messengerAnnotation(s, "Disconnect Instance", false, true),
	)
}

func messengerAnnotation(s *Server, title string, readOnly, destructive bool) func(*mcp.Tool) {
	if s.messenger == nil {
		return func(*mcp.Tool) {}
	}
	return func(tool *mcp.Tool) { annotate(tool, title, readOnly, destructive) }
}

func attachedIDs(attached []domain.AttachedInstance) string {
	ids := make([]string, 0, len(attached))
	for _, a := range attached {
		ids = append(ids, strconv.FormatUint(a.InstanceID, 10))
	}
	return strings.Join(ids, ", ")
}
