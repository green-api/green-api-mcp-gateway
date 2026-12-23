// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/green-api/green-api-mcp-gateway/internal/domain"
	"github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

type httpStatusError interface {
	error
	HTTPStatus() int
	Message() string
}

type callJournalFunc func(ctx context.Context, instanceID uint64, minutes int) (json.RawMessage, error)

func registerCallTools(s *Server) {
	s.addTool(
		mcp.NewTool("whatsapp_make_call",
			mcp.WithDescription(makeCallDescription),
			mcp.WithNumber("instance_id", mcp.Description(instanceIDHint)),
			mcp.WithString("chat_id", mcp.Required(), mcp.Description(callChatIDHint)),
			mcp.WithString("audio_url", mcp.Description(callAudioURLHint)),
		),
		mcpgo.ToolHandlerFunc(func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			instanceID, err := resolveInstanceID(ctx, req)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			chatID, err := req.RequireString("chat_id")
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			audioURL := strings.TrimSpace(req.GetString("audio_url", ""))
			if audioURL == "" {
				result, err := s.client.CallMethod(ctx, instanceID, domain.MethodCallsDial, map[string]string{"chatId": chatID})
				if err != nil {
					return callErrorResult(err), nil
				}
				return mcp.NewToolResultText(string(result)), nil
			}
			audio, err := s.announcer.Load(ctx, audioURL)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			result, err := s.announcer.Call(ctx, instanceID, chatID, audio)
			if err != nil {
				return callErrorResult(err), nil
			}
			return mcp.NewToolResultText(withAudioNote(result, audio.Duration)), nil
		}),
	)

	s.addCallCommandTool("whatsapp_accept_call", acceptCallDescription, domain.MethodCallsAccept)
	s.addCallCommandTool("whatsapp_reject_call", rejectCallDescription, domain.MethodCallsReject)
	s.addCallCommandTool("whatsapp_end_call", endCallDescription, domain.MethodCallsHangUp)

	s.addTool(
		mcp.NewTool("whatsapp_get_call_state",
			mcp.WithDescription(callStateDescription),
			mcp.WithNumber("instance_id", mcp.Description(instanceIDHint)),
		),
		mcpgo.ToolHandlerFunc(func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			instanceID, err := resolveInstanceID(ctx, req)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			result, err := s.client.GetMethod(ctx, instanceID, domain.MethodCallsState)
			if err != nil {
				return callErrorResult(err), nil
			}
			return mcp.NewToolResultText(withEndReason(result)), nil
		}),
	)

	s.addCallJournalTool("whatsapp_last_incoming_calls", lastIncomingCallsDescription, func(ctx context.Context, instanceID uint64, minutes int) (json.RawMessage, error) {
		return s.client.LastIncomingCalls(ctx, instanceID, minutes)
	})
	s.addCallJournalTool("whatsapp_last_outgoing_calls", lastOutgoingCallsDescription, func(ctx context.Context, instanceID uint64, minutes int) (json.RawMessage, error) {
		return s.client.LastOutgoingCalls(ctx, instanceID, minutes)
	})

	s.addTool(
		mcp.NewTool("whatsapp_get_call_recording",
			mcp.WithDescription(callRecordingDescription),
			mcp.WithNumber("instance_id", mcp.Description(instanceIDHint)),
			mcp.WithString("id_message", mcp.Required(), mcp.Description(callIDHint)),
		),
		mcpgo.ToolHandlerFunc(func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			instanceID, err := resolveInstanceID(ctx, req)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			idMessage, err := req.RequireString("id_message")
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			result, err := s.client.CallMethod(ctx, instanceID, domain.MethodGetCallRecording, map[string]string{"idMessage": idMessage})
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			return mcp.NewToolResultText(string(result)), nil
		}),
	)
}

func (s *Server) addCallCommandTool(name, description, method string) {
	s.addTool(
		mcp.NewTool(name,
			mcp.WithDescription(description),
			mcp.WithNumber("instance_id", mcp.Description(instanceIDHint)),
		),
		mcpgo.ToolHandlerFunc(func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			instanceID, err := resolveInstanceID(ctx, req)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			result, err := s.client.CallMethod(ctx, instanceID, method, nil)
			if err != nil {
				return callErrorResult(err), nil
			}
			return mcp.NewToolResultText(string(result)), nil
		}),
	)
}

func (s *Server) addCallJournalTool(name, description string, fetch callJournalFunc) {
	s.addTool(
		mcp.NewTool(name,
			mcp.WithDescription(description),
			mcp.WithNumber("instance_id", mcp.Description(instanceIDHint)),
			mcp.WithNumber("minutes", mcp.Description(callMinutesHint)),
		),
		mcpgo.ToolHandlerFunc(func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			instanceID, err := resolveInstanceID(ctx, req)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			minutes := int(req.GetFloat("minutes", callJournalDefaultMinutes))
			if minutes < 1 {
				minutes = callJournalDefaultMinutes
			}
			result, err := fetch(ctx, instanceID, minutes)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			return mcp.NewToolResultText(string(result)), nil
		}),
	)
}

func callErrorResult(err error) *mcp.CallToolResult {
	var statusErr httpStatusError
	if !errors.As(err, &statusErr) {
		return mcp.NewToolResultError(err.Error())
	}
	serverMessage := statusErr.Message()
	code, ok := callErrorCode(statusErr.HTTPStatus(), serverMessage)
	if !ok {
		return mcp.NewToolResultError(err.Error())
	}
	text := fmt.Sprintf("%s (%s)", callErrorMessages[code], code)
	if serverMessage != "" {
		text = fmt.Sprintf("%s. Server: %s", text, serverMessage)
	}
	return mcp.NewToolResultError(text)
}

func callErrorCode(status int, message string) (string, bool) {
	text := strings.ToLower(message)
	switch status {
	case http.StatusBadRequest:
		return callErrInvalidChatID, true
	case http.StatusForbidden:
		switch {
		case strings.Contains(text, callMatchNoRecentContact):
			return callErrNoRecentContact, true
		case strings.Contains(text, callMatchNotInTariff):
			return callErrNotInTariff, true
		}
		return callErrCallsNotEnabled, true
	case http.StatusConflict:
		switch {
		case strings.Contains(text, callMatchAlreadyInCall):
			return callErrAlreadyInCall, true
		case strings.Contains(text, callMatchNoIncomingCall):
			return callErrNoIncomingCall, true
		case strings.Contains(text, callMatchNoActiveCall):
			return callErrNoActiveCall, true
		case strings.Contains(text, callMatchNotInitialized):
			return callErrInstanceNotReady, true
		}
		return callErrCallEnded, true
	case http.StatusServiceUnavailable:
		return callErrCallRefused, true
	case http.StatusGatewayTimeout:
		return callErrTimeout, true
	}
	return "", false
}

func describeCallEndReason(reason string) string {
	kind, detail, _ := strings.Cut(reason, ":")
	description, ok := callEndReasonDescriptions[reason]
	if !ok {
		description, ok = callEndReasonDescriptions[kind]
	}
	if !ok {
		return reason
	}
	if detail != "" {
		return fmt.Sprintf("%s: %s", description, detail)
	}
	return description
}

func withAudioNote(raw json.RawMessage, duration time.Duration) string {
	var result map[string]any
	if err := json.Unmarshal(raw, &result); err != nil {
		return string(raw)
	}
	result["audio"] = fmt.Sprintf(callAudioNote, duration.Round(time.Second))
	out, err := json.Marshal(result)
	if err != nil {
		return string(raw)
	}
	return string(out)
}

func withEndReason(raw json.RawMessage) string {
	var state map[string]any
	if err := json.Unmarshal(raw, &state); err != nil {
		return string(raw)
	}
	reason, _ := state["reason"].(string)
	if reason == "" {
		return string(raw)
	}
	state["reasonDescription"] = describeCallEndReason(reason)
	out, err := json.Marshal(state)
	if err != nil {
		return string(raw)
	}
	return string(out)
}
