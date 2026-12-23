// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package mcp

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure/greenapi"
	"github.com/mark3labs/mcp-go/mcp"
)

func TestCallErrorCodeMatchesTheServerTexts(t *testing.T) {
	cases := []struct {
		status  int
		message string
		want    string
	}{
		{400, "group calls are not supported", callErrInvalidChatID},
		{403, "Outgoing calls are not allowed. No incoming messages or calls detected in the last 72 hours.", callErrNoRecentContact},
		{403, "Method is not allowed. Upgrade your tariff plan and try again.", callErrNotInTariff},
		{403, "Method is not allowed.", callErrCallsNotEnabled},
		{409, "already in a call", callErrAlreadyInCall},
		{409, "no incoming call", callErrNoIncomingCall},
		{409, "no active call", callErrNoActiveCall},
		{409, "instance is not initialized", callErrInstanceNotReady},
		{409, "call is gone", callErrCallEnded},
		{503, "call refused: busy", callErrCallRefused},
		{504, "call node did not answer in time, poll callsState", callErrTimeout},
	}
	for _, c := range cases {
		got, ok := callErrorCode(c.status, c.message)
		if !ok || got != c.want {
			t.Errorf("callErrorCode(%d, %q) = %q, %v; want %q", c.status, c.message, got, ok, c.want)
		}
	}
	for _, status := range []int{401, 404, 429, 500, 502} {
		if code, ok := callErrorCode(status, ""); ok {
			t.Errorf("callErrorCode(%d) = %q, want the generic error kept", status, code)
		}
	}
}

func TestCallErrorResultExplainsTheRefusal(t *testing.T) {
	err := fmt.Errorf("green api callsDial: %w", &greenapi.APIError{
		StatusCode: 403,
		Body:       `{"message":"Outgoing calls are not allowed. No incoming messages or calls detected in the last 72 hours."}`,
	})
	result := callErrorResult(err)
	if !result.IsError {
		t.Fatal("expected an error result")
	}
	text := result.Content[0].(mcp.TextContent).Text
	if !strings.Contains(text, callErrorMessages[callErrNoRecentContact]) || !strings.Contains(text, "("+callErrNoRecentContact+")") {
		t.Errorf("unexpected error text: %s", text)
	}
}

func TestDescribeCallEndReason(t *testing.T) {
	cases := map[string]string{
		"timeout":          "No answer",
		"rejected:busy":    "Call declined: busy",
		"no-media":         "No audio was transmitted",
		"something-new":    "something-new",
		"something-new:42": "something-new:42",
	}
	for reason, want := range cases {
		if got := describeCallEndReason(reason); got != want {
			t.Errorf("describeCallEndReason(%q) = %q, want %q", reason, got, want)
		}
	}
}

func TestWithEndReasonAddsADescription(t *testing.T) {
	got := withEndReason([]byte(`{"state":"idle","reason":"timeout"}`))
	if !strings.Contains(got, `"reasonDescription":"No answer"`) {
		t.Errorf("withEndReason = %s", got)
	}
	plain := `{"state":"on-call"}`
	if got := withEndReason([]byte(plain)); got != plain {
		t.Errorf("withEndReason changed a state without a reason: %s", got)
	}
}

func TestCallToolsAreRegistered(t *testing.T) {
	server := NewServer(infrastructure.NewCredentialManager(), nil, nil, nil, "test")
	tools := server.mcp.ListTools()
	readOnly := map[string]bool{
		"whatsapp_get_call_state":      true,
		"whatsapp_last_incoming_calls": true,
		"whatsapp_last_outgoing_calls": true,
		"whatsapp_get_call_recording":  true,
		"whatsapp_make_call":           false,
		"whatsapp_accept_call":         false,
		"whatsapp_reject_call":         false,
		"whatsapp_end_call":            false,
	}
	for name, wantReadOnly := range readOnly {
		entry, ok := tools[name]
		if !ok {
			t.Errorf("%s is not registered", name)
			continue
		}
		if got := *entry.Tool.Annotations.ReadOnlyHint; got != wantReadOnly {
			t.Errorf("%s readOnlyHint = %v, want %v", name, got, wantReadOnly)
		}
		if entry.Tool.Annotations.Title == "" {
			t.Errorf("%s has no title", name)
		}
	}
	makeCall := tools["whatsapp_make_call"].Tool.InputSchema
	if !slices.Contains(makeCall.Required, "chat_id") {
		t.Error("whatsapp_make_call must require chat_id")
	}
	if _, ok := makeCall.Properties["audio_url"]; !ok || slices.Contains(makeCall.Required, "audio_url") {
		t.Error("whatsapp_make_call must take an optional audio_url")
	}
}

func TestWithAudioNoteKeepsTheCallID(t *testing.T) {
	got := withAudioNote([]byte(`{"callId":"ABC"}`), 12400*time.Millisecond)
	if !strings.Contains(got, `"callId":"ABC"`) || !strings.Contains(got, "12s of audio") {
		t.Errorf("withAudioNote = %s", got)
	}
}
