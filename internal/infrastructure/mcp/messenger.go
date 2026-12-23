// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package mcp

import (
	"context"
	"errors"
	"fmt"

	"github.com/green-api/green-api-mcp-gateway/internal/apimethod"
	"github.com/green-api/green-api-mcp-gateway/internal/application"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure"
	"github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

type Messenger struct {
	ID            string
	DisplayName   string
	ServerName    string
	ToolPrefix    string
	Instructions  string
	ExampleAPIURL string
	InstanceType  string
	SignInTool    string
	Register      func(s *Server)
}

func WithMessenger(m Messenger, client application.MessengerClient) ServerOption {
	return func(s *Server) {
		s.messenger = &m
		s.api = client
	}
}

func (s *Server) registerMessenger(version string) {
	m := s.messenger
	s.mcp = mcpgo.NewMCPServer(m.ServerName, version, mcpgo.WithInstructions(m.Instructions))
	m.Register(s)
	if s.userInstances != nil {
		registerUserInstanceTools(s)
	}
	s.addMessengerResource(m.ID+"://instance/{id}/state", "Instance State",
		"Current instance state (authorized, notAuthorized, pendingPassword, starting, blocked, suspended)",
		apimethod.GetStateInstance, m.ToolPrefix+"get_state")
	s.addMessengerResource(m.ID+"://instance/{id}/settings", "Instance Settings",
		"Instance settings: account ID, webhook URL and token, send interval and enabled notification types",
		apimethod.GetSettings, m.ToolPrefix+"get_settings")
}

func (s *Server) addMessengerResource(uri, name, description string, method apimethod.Method, toolName string) {
	s.mcp.AddResourceTemplate(
		mcp.NewResourceTemplate(uri, name,
			mcp.WithTemplateDescription(description),
			mcp.WithTemplateMIMEType("application/json"),
		),
		mcpgo.ResourceTemplateHandlerFunc(func(ctx context.Context, req mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
			instanceID, err := extractInstanceID(req)
			if err != nil {
				return nil, err
			}
			raw, err := s.api.Call(ctx, instanceID, method, nil, nil)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", toolName, err)
			}
			return []mcp.ResourceContents{
				mcp.TextResourceContents{URI: req.Params.URI, MIMEType: "application/json", Text: string(raw)},
			}, nil
		}),
	)
}

func (s *Server) Client() application.MessengerClient { return s.api }

func (s *Server) MCPServer() *mcpgo.MCPServer { return s.mcp }

func (s *Server) SetDefaultInstance(instanceID uint64) { s.defaultInstanceID = instanceID }

func (s *Server) toolPrefix() string {
	if s.messenger != nil {
		return s.messenger.ToolPrefix
	}
	return "whatsapp_"
}

func (s *Server) messengerName() string {
	if s.messenger != nil {
		return s.messenger.DisplayName
	}
	return "WhatsApp"
}

func (s *Server) ResolveInstanceID(ctx context.Context, req mcp.CallToolRequest) (uint64, error) {
	if raw, ok := req.GetArguments()["instance_id"]; ok && raw != nil {
		f, isNumber := raw.(float64)
		if !isNumber {
			return 0, errors.New("instance_id must be a positive whole number")
		}
		return instanceIDFromNumber(f)
	}
	if user, store, ok := infrastructure.UserFromContext(ctx); ok {
		attached, err := store.List(ctx, user.Subject)
		if err != nil {
			return 0, err
		}
		switch len(attached) {
		case 0:
			return 0, fmt.Errorf("no instance is attached to this account yet: call %sconnect for the link", s.toolPrefix())
		case 1:
			return attached[0].InstanceID, nil
		default:
			return 0, fmt.Errorf("instance_id is required: attached instances are %s", attachedIDs(attached))
		}
	}
	if id, ok := infrastructure.GetInstanceIDFromContext(ctx); ok && id > 0 {
		return id, nil
	}
	if s.defaultInstanceID > 0 {
		return s.defaultInstanceID, nil
	}
	return 0, errors.New("instance_id is required")
}
