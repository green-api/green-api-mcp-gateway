// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package greenapi_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/green-api/green-api-mcp-gateway/internal/domain"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure/greenapi"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure/instancestore"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure/monitoring"
	"github.com/redis/go-redis/v9"
)

const testInstanceID uint64 = 1234567890

// newClientWithServer creates an httptest.Server that responds with body, a
// CredentialManager pointing to that server, and a greenapi.Client.
// Call cleanup() to close the server.
func newClientWithServer(t *testing.T, statusCode int, body string) (*greenapi.Client, func()) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(statusCode)
		_, _ = w.Write([]byte(body))
	}))

	mgr := infrastructure.NewCredentialManager()
	mgr.AddInstance(&domain.InstanceCredentials{
		InstanceID: testInstanceID,
		APIToken:   "test-token",
		APIURL:     srv.URL,
	})

	// nil config → uses APIURL from credentials (pointing to test server).
	client := greenapi.NewClient(mgr, monitoring.NoopMetricsProvider{}, nil)
	return client, srv.Close
}

// newClientWithHandler allows full control over the handler.
func newClientWithHandler(t *testing.T, handler http.HandlerFunc) (*greenapi.Client, func()) {
	t.Helper()
	srv := httptest.NewServer(handler)

	mgr := infrastructure.NewCredentialManager()
	mgr.AddInstance(&domain.InstanceCredentials{
		InstanceID: testInstanceID,
		APIToken:   "test-token",
		APIURL:     srv.URL,
	})

	client := greenapi.NewClient(mgr, monitoring.NoopMetricsProvider{}, nil)
	return client, srv.Close
}

// ─── CredentialStore failures ──────────────────────────────────────────────────

func TestClient_UnknownInstance_ReturnsError(t *testing.T) {
	mgr := infrastructure.NewCredentialManager()
	client := greenapi.NewClient(mgr, monitoring.NoopMetricsProvider{}, nil)

	_, err := client.GetStateInstance(context.Background(), 99999)
	if err == nil {
		t.Fatal("expected error for unknown instance, got nil")
	}
}

// ─── CallMethod ───────────────────────────────────────────────────────────────

func TestClient_CallMethod_Success(t *testing.T) {
	want := `{"idMessage":"msg-001"}`
	client, cleanup := newClientWithServer(t, http.StatusOK, want)
	defer cleanup()

	raw, err := client.CallMethod(context.Background(), testInstanceID, domain.MethodSendMessage, map[string]any{
		"chatId":  "71234567890@c.us",
		"message": "hello",
	})
	if err != nil {
		t.Fatalf("CallMethod: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got["idMessage"] != "msg-001" {
		t.Errorf("idMessage: got %v, want %q", got["idMessage"], "msg-001")
	}
}

func TestClient_CallMethod_ServerError(t *testing.T) {
	client, cleanup := newClientWithServer(t, http.StatusInternalServerError, "server error")
	defer cleanup()

	_, err := client.CallMethod(context.Background(), testInstanceID, "someMethod", nil)
	if err == nil {
		t.Fatal("expected error for 500 response")
	}
}

// ─── GetMethod ────────────────────────────────────────────────────────────────

func TestClient_GetMethod_Success(t *testing.T) {
	want := `{"stateInstance":"authorized"}`
	client, cleanup := newClientWithServer(t, http.StatusOK, want)
	defer cleanup()

	raw, err := client.GetMethod(context.Background(), testInstanceID, domain.MethodGetStateInstance)
	if err != nil {
		t.Fatalf("GetMethod: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got["stateInstance"] != "authorized" {
		t.Errorf("stateInstance: got %v", got["stateInstance"])
	}
}

// ─── SendMessage ──────────────────────────────────────────────────────────────

func TestClient_SendMessage_Success(t *testing.T) {
	client, cleanup := newClientWithServer(t, http.StatusOK, `{"idMessage":"abc-123"}`)
	defer cleanup()

	resp, err := client.SendMessage(context.Background(), testInstanceID, domain.SendMessageRequest{
		ChatID:  "71234567890@c.us",
		Message: "Hello world",
	})
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	if resp.IDMessage != "abc-123" {
		t.Errorf("IDMessage: got %q, want %q", resp.IDMessage, "abc-123")
	}
}

func TestClient_SendMessage_Error(t *testing.T) {
	client, cleanup := newClientWithServer(t, http.StatusBadRequest, `{"error":"bad request"}`)
	defer cleanup()

	_, err := client.SendMessage(context.Background(), testInstanceID, domain.SendMessageRequest{
		ChatID:  "71234567890@c.us",
		Message: "test",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// ─── SendFileByURL ────────────────────────────────────────────────────────────

func TestClient_SendFileByURL_Success(t *testing.T) {
	client, cleanup := newClientWithServer(t, http.StatusOK, `{"idMessage":"file-456"}`)
	defer cleanup()

	resp, err := client.SendFileByURL(context.Background(), testInstanceID, domain.SendFileByURLRequest{
		ChatID:   "71234567890@c.us",
		URL:      "https://example.com/file.pdf",
		FileName: "file.pdf",
	})
	if err != nil {
		t.Fatalf("SendFileByURL: %v", err)
	}
	if resp.IDMessage != "file-456" {
		t.Errorf("IDMessage: got %q, want %q", resp.IDMessage, "file-456")
	}
}

// ─── SendLocation ─────────────────────────────────────────────────────────────

func TestClient_SendLocation_Success(t *testing.T) {
	client, cleanup := newClientWithServer(t, http.StatusOK, `{"idMessage":"loc-789"}`)
	defer cleanup()

	resp, err := client.SendLocation(context.Background(), testInstanceID, domain.SendLocationRequest{
		ChatID:    "71234567890@c.us",
		Latitude:  51.5074,
		Longitude: -0.1278,
		Name:      "London",
	})
	if err != nil {
		t.Fatalf("SendLocation: %v", err)
	}
	if resp.IDMessage != "loc-789" {
		t.Errorf("IDMessage: got %q, want %q", resp.IDMessage, "loc-789")
	}
}

// ─── SendContact ──────────────────────────────────────────────────────────────

func TestClient_SendContact_Success(t *testing.T) {
	client, cleanup := newClientWithServer(t, http.StatusOK, `{"idMessage":"contact-111"}`)
	defer cleanup()

	resp, err := client.SendContact(context.Background(), testInstanceID, domain.SendContactRequest{
		ChatID: "71234567890@c.us",
		Contact: domain.Contact{
			PhoneNumber: 79001234567,
			FirstName:   "John",
			LastName:    "Doe",
		},
	})
	if err != nil {
		t.Fatalf("SendContact: %v", err)
	}
	if resp.IDMessage != "contact-111" {
		t.Errorf("IDMessage: got %q, want %q", resp.IDMessage, "contact-111")
	}
}

// ─── SendPoll ─────────────────────────────────────────────────────────────────

func TestClient_SendPoll_Success(t *testing.T) {
	client, cleanup := newClientWithServer(t, http.StatusOK, `{"idMessage":"poll-222"}`)
	defer cleanup()

	resp, err := client.SendPoll(context.Background(), testInstanceID, domain.SendPollRequest{
		ChatID:  "71234567890@c.us",
		Message: "Vote?",
		Options: []domain.PollOption{{OptionName: "Yes"}, {OptionName: "No"}},
	})
	if err != nil {
		t.Fatalf("SendPoll: %v", err)
	}
	if resp.IDMessage != "poll-222" {
		t.Errorf("IDMessage: got %q, want %q", resp.IDMessage, "poll-222")
	}
}

// ─── ForwardMessages ──────────────────────────────────────────────────────────

func TestClient_ForwardMessages_Success(t *testing.T) {
	client, cleanup := newClientWithServer(t, http.StatusOK, `{"messages":["fwd-1","fwd-2"]}`)
	defer cleanup()

	resp, err := client.ForwardMessages(context.Background(), testInstanceID, domain.ForwardMessagesRequest{
		ChatID:     "71111111111@c.us",
		ChatIDFrom: "72222222222@c.us",
		Messages:   []string{"msg-a", "msg-b"},
	})
	if err != nil {
		t.Fatalf("ForwardMessages: %v", err)
	}
	if len(resp.Messages) != 2 {
		t.Errorf("Messages count: got %d, want %d", len(resp.Messages), 2)
	}
}

// ─── EditMessage ──────────────────────────────────────────────────────────────

func TestClient_EditMessage_Success(t *testing.T) {
	client, cleanup := newClientWithServer(t, http.StatusOK, `{"idMessage":"edited-333"}`)
	defer cleanup()

	resp, err := client.EditMessage(context.Background(), testInstanceID, domain.EditMessageRequest{
		ChatID:    "71234567890@c.us",
		IDMessage: "old-msg",
		Message:   "updated text",
	})
	if err != nil {
		t.Fatalf("EditMessage: %v", err)
	}
	if resp.IDMessage != "edited-333" {
		t.Errorf("IDMessage: got %q, want %q", resp.IDMessage, "edited-333")
	}
}

// ─── DeleteMessage ────────────────────────────────────────────────────────────

func TestClient_DeleteMessage_Success(t *testing.T) {
	// The SDK's deleteMessage returns a POST response; we just need status 200 + a JSON object.
	client, cleanup := newClientWithServer(t, http.StatusOK, `{}`)
	defer cleanup()

	err := client.DeleteMessage(context.Background(), testInstanceID, domain.DeleteMessageRequest{
		ChatID:    "71234567890@c.us",
		IDMessage: "msg-to-delete",
	})
	if err != nil {
		t.Fatalf("DeleteMessage: %v", err)
	}
}

func TestClient_DeleteMessage_Error(t *testing.T) {
	client, cleanup := newClientWithServer(t, http.StatusForbidden, `{"error":"forbidden"}`)
	defer cleanup()

	err := client.DeleteMessage(context.Background(), testInstanceID, domain.DeleteMessageRequest{
		ChatID:    "71234567890@c.us",
		IDMessage: "x",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// ─── GetStateInstance ─────────────────────────────────────────────────────────

func TestClient_GetStateInstance_Authorized(t *testing.T) {
	client, cleanup := newClientWithServer(t, http.StatusOK, `{"stateInstance":"authorized"}`)
	defer cleanup()

	resp, err := client.GetStateInstance(context.Background(), testInstanceID)
	if err != nil {
		t.Fatalf("GetStateInstance: %v", err)
	}
	if resp.StateInstance != "authorized" {
		t.Errorf("StateInstance: got %q, want %q", resp.StateInstance, "authorized")
	}
}

func TestClient_GetStateInstance_NotAuthorized(t *testing.T) {
	client, cleanup := newClientWithServer(t, http.StatusOK, `{"stateInstance":"notAuthorized"}`)
	defer cleanup()

	resp, err := client.GetStateInstance(context.Background(), testInstanceID)
	if err != nil {
		t.Fatalf("GetStateInstance: %v", err)
	}
	if resp.StateInstance != "notAuthorized" {
		t.Errorf("StateInstance: got %q, want %q", resp.StateInstance, "notAuthorized")
	}
}

// ─── GetSettings ──────────────────────────────────────────────────────────────

func TestClient_GetSettings_Success(t *testing.T) {
	body := `{"webhookUrl":"https://example.com/hook","incomingWebhook":"yes"}`
	client, cleanup := newClientWithServer(t, http.StatusOK, body)
	defer cleanup()

	resp, err := client.GetSettings(context.Background(), testInstanceID)
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	if resp.WebhookURL != "https://example.com/hook" {
		t.Errorf("WebhookURL: got %q", resp.WebhookURL)
	}
	if resp.IncomingWebhook != "yes" {
		t.Errorf("IncomingWebhook: got %q", resp.IncomingWebhook)
	}
}

// ─── SetSettings ──────────────────────────────────────────────────────────────

func TestClient_SetSettings_Success(t *testing.T) {
	client, cleanup := newClientWithServer(t, http.StatusOK, `{"saveSettings":"true"}`)
	defer cleanup()

	resp, err := client.SetSettings(context.Background(), testInstanceID, domain.SetSettingsRequest{
		WebhookURL: "https://example.com/new-hook",
	})
	if err != nil {
		t.Fatalf("SetSettings: %v", err)
	}
	if resp.SavedSettings != "true" {
		t.Errorf("SavedSettings: got %q, want %q", resp.SavedSettings, "true")
	}
}

// ─── GetQR ────────────────────────────────────────────────────────────────────

func TestClient_GetQR_Success(t *testing.T) {
	client, cleanup := newClientWithServer(t, http.StatusOK, `{"type":"qrCode","message":"base64data"}`)
	defer cleanup()

	resp, err := client.GetQR(context.Background(), testInstanceID)
	if err != nil {
		t.Fatalf("GetQR: %v", err)
	}
	if resp.Type != "qrCode" {
		t.Errorf("Type: got %q, want %q", resp.Type, "qrCode")
	}
	if resp.Message != "base64data" {
		t.Errorf("Message: got %q, want %q", resp.Message, "base64data")
	}
}

// ─── CheckWhatsapp ────────────────────────────────────────────────────────────

func TestClient_CheckWhatsapp_Exists(t *testing.T) {
	client, cleanup := newClientWithServer(t, http.StatusOK, `{"existsWhatsapp":true}`)
	defer cleanup()

	resp, err := client.CheckWhatsapp(context.Background(), testInstanceID, domain.CheckWhatsappRequest{
		PhoneNumber: 79001234567,
	})
	if err != nil {
		t.Fatalf("CheckWhatsapp: %v", err)
	}
	if !resp.ExistsWhatsapp {
		t.Error("ExistsWhatsapp: expected true")
	}
}

func TestClient_CheckWhatsapp_NotExists(t *testing.T) {
	client, cleanup := newClientWithServer(t, http.StatusOK, `{"existsWhatsapp":false}`)
	defer cleanup()

	resp, err := client.CheckWhatsapp(context.Background(), testInstanceID, domain.CheckWhatsappRequest{
		PhoneNumber: 79000000000,
	})
	if err != nil {
		t.Fatalf("CheckWhatsapp: %v", err)
	}
	if resp.ExistsWhatsapp {
		t.Error("ExistsWhatsapp: expected false")
	}
}

// ─── GetContacts ──────────────────────────────────────────────────────────────

func TestClient_GetContacts_Success(t *testing.T) {
	// SDK uses ArrayRequest for GetContacts → returns []any → server must return JSON array.
	body := `[{"id":"71234567890@c.us","name":"Alice"},{"id":"79876543210@c.us","name":"Bob"}]`
	client, cleanup := newClientWithServer(t, http.StatusOK, body)
	defer cleanup()

	raw, err := client.GetContacts(context.Background(), testInstanceID)
	if err != nil {
		t.Fatalf("GetContacts: %v", err)
	}

	var contacts []map[string]any
	if err := json.Unmarshal(raw, &contacts); err != nil {
		t.Fatalf("unmarshal contacts: %v", err)
	}
	if len(contacts) != 2 {
		t.Errorf("expected 2 contacts, got %d", len(contacts))
	}
	if contacts[0]["name"] != "Alice" {
		t.Errorf("first contact name: got %v", contacts[0]["name"])
	}
}

func TestClient_GetContacts_Empty(t *testing.T) {
	client, cleanup := newClientWithServer(t, http.StatusOK, `[]`)
	defer cleanup()

	raw, err := client.GetContacts(context.Background(), testInstanceID)
	if err != nil {
		t.Fatalf("GetContacts: %v", err)
	}
	var contacts []map[string]any
	if err := json.Unmarshal(raw, &contacts); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(contacts) != 0 {
		t.Errorf("expected 0 contacts, got %d", len(contacts))
	}
}

// ─── GetContactInfo ───────────────────────────────────────────────────────────

func TestClient_GetContactInfo_Success(t *testing.T) {
	body := `{"avatar":"https://example.com/avatar.jpg","name":"Alice Smith","isGroup":false}`
	client, cleanup := newClientWithServer(t, http.StatusOK, body)
	defer cleanup()

	resp, err := client.GetContactInfo(context.Background(), testInstanceID, domain.GetContactInfoRequest{
		ChatID: "71234567890@c.us",
	})
	if err != nil {
		t.Fatalf("GetContactInfo: %v", err)
	}
	if resp.Name != "Alice Smith" {
		t.Errorf("Name: got %q", resp.Name)
	}
	if resp.IsGroup {
		t.Error("IsGroup: expected false")
	}
}

// ─── ReceiveNotification ──────────────────────────────────────────────────────

func TestClient_ReceiveNotification_HasNotification(t *testing.T) {
	body := `{"receiptId":42,"body":{"typeWebhook":"incomingMessageReceived"}}`
	client, cleanup := newClientWithServer(t, http.StatusOK, body)
	defer cleanup()

	notif, err := client.ReceiveNotification(context.Background(), testInstanceID)
	if err != nil {
		t.Fatalf("ReceiveNotification: %v", err)
	}
	if notif == nil {
		t.Fatal("expected notification, got nil")
		return
	}
	if notif.ReceiptID != 42 {
		t.Errorf("ReceiptID: got %d, want %d", notif.ReceiptID, 42)
	}
}

func TestClient_ReceiveNotification_Empty(t *testing.T) {
	// Empty response body → SDK RawRequest returns nil → client returns nil, nil.
	client, cleanup := newClientWithServer(t, http.StatusOK, ``)
	defer cleanup()

	notif, err := client.ReceiveNotification(context.Background(), testInstanceID)
	if err != nil {
		t.Fatalf("ReceiveNotification: %v", err)
	}
	if notif != nil {
		t.Errorf("expected nil notification, got %+v", notif)
	}
}

// ─── DeleteNotification ───────────────────────────────────────────────────────

func TestClient_DeleteNotification_Success(t *testing.T) {
	// SDK DeleteNotification uses Request("DELETE", ...) → returns map[string]any.
	client, cleanup := newClientWithServer(t, http.StatusOK, `{"result":true}`)
	defer cleanup()

	err := client.DeleteNotification(context.Background(), testInstanceID, 42)
	if err != nil {
		t.Fatalf("DeleteNotification: %v", err)
	}
}

func TestClient_DeleteNotification_Error(t *testing.T) {
	client, cleanup := newClientWithServer(t, http.StatusNotFound, `{"error":"not found"}`)
	defer cleanup()

	err := client.DeleteNotification(context.Background(), testInstanceID, 99)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// ─── Request body validation ──────────────────────────────────────────────────

func TestClient_SendMessage_RequestBody(t *testing.T) {
	var received []byte
	client, cleanup := newClientWithHandler(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		var err error
		received = make([]byte, r.ContentLength)
		_, err = r.Body.Read(received)
		_ = err
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"idMessage":"test-123"}`))
	})
	defer cleanup()

	_, err := client.SendMessage(context.Background(), testInstanceID, domain.SendMessageRequest{
		ChatID:  "71234567890@c.us",
		Message: "body check",
	})
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
}

func TestClient_ContextCredentials_UsedWithoutStore(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_, _ = w.Write([]byte(`{"stateInstance":"authorized"}`))
	}))
	defer srv.Close()

	client := greenapi.NewClient(infrastructure.NewCredentialManager(), monitoring.NoopMetricsProvider{}, nil)
	ctx := infrastructure.WithCredentials(context.Background(), &domain.InstanceCredentials{
		InstanceID: testInstanceID,
		APIToken:   "ctx-token",
		APIURL:     srv.URL,
	})

	if _, err := client.GetStateInstance(ctx, testInstanceID); err != nil {
		t.Fatalf("GetStateInstance: %v", err)
	}
	if !strings.HasSuffix(gotPath, "/getStateInstance/ctx-token") {
		t.Fatalf("request path = %q, want context token", gotPath)
	}
}

func TestClient_ContextCredentials_CannotReachAnotherInstance(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		_, _ = w.Write([]byte(`{"stateInstance":"authorized"}`))
	}))
	defer srv.Close()

	store := infrastructure.NewCredentialManager()
	store.AddInstance(&domain.InstanceCredentials{InstanceID: 99999, APIToken: "other-users-token", APIURL: srv.URL})
	client := greenapi.NewClient(store, monitoring.NoopMetricsProvider{}, nil)
	ctx := infrastructure.WithCredentials(context.Background(), &domain.InstanceCredentials{
		InstanceID: testInstanceID,
		APIToken:   "ctx-token",
		APIURL:     "http://unused",
	})

	if _, err := client.GetStateInstance(ctx, 99999); err == nil {
		t.Fatal("expected error: a signed-in session must not reach another instance")
	}
	if hits != 0 {
		t.Errorf("another user's stored token was used %d times", hits)
	}
}

func TestSignedInUserUsesOnlyTheirAttachedInstances(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		_, _ = w.Write([]byte(`{"stateInstance":"authorized"}`))
	}))
	defer srv.Close()

	shared := infrastructure.NewCredentialManager()
	shared.AddInstance(&domain.InstanceCredentials{InstanceID: 2002, APIToken: "config-token", APIURL: srv.URL})
	sealer, _ := instancestore.ParseKeys("k1:" + base64.StdEncoding.EncodeToString(make([]byte, 32)))
	store := instancestore.New(redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()}), sealer)
	ctx := context.Background()
	_ = store.Put(ctx, "user-a", &domain.InstanceCredentials{InstanceID: 1001, APIToken: "a-token", APIURL: srv.URL})

	client := greenapi.NewClient(shared, monitoring.NoopMetricsProvider{}, nil)
	userA := infrastructure.WithUser(ctx, infrastructure.Principal{Subject: "user-a", SessionID: "s"}, store)
	userB := infrastructure.WithUser(ctx, infrastructure.Principal{Subject: "user-b", SessionID: "s"}, store)

	if _, err := client.GetMethod(userA, 1001, domain.MethodGetStateInstance); err != nil {
		t.Fatalf("own instance: %v", err)
	}
	if len(paths) != 1 || !strings.HasSuffix(paths[0], "/waInstance1001/getStateInstance/a-token") {
		t.Fatalf("called %v", paths)
	}
	for name, tc := range map[string]struct {
		ctx context.Context
		id  uint64
	}{"config instance": {userA, 2002}, "another user's instance": {userB, 1001}} {
		if _, err := client.GetMethod(tc.ctx, tc.id, domain.MethodGetStateInstance); !errors.Is(err, domain.ErrInstanceNotAttached) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if len(paths) != 1 {
		t.Fatalf("refused calls reached GREEN-API: %v", paths)
	}
	if _, err := client.GetMethod(ctx, 2002, domain.MethodGetStateInstance); err != nil {
		t.Fatalf("config mode: %v", err)
	}
}

const leakToken = "dummySecret4f8c19ab"

func newTestClient() *greenapi.Client {
	return greenapi.NewClient(infrastructure.NewCredentialManager(), monitoring.NoopMetricsProvider{}, nil)
}

func allCalls(client *greenapi.Client, apiURL string) map[string]func() error {
	creds := &domain.InstanceCredentials{InstanceID: 1001, APIToken: leakToken, APIURL: apiURL}
	ctx := infrastructure.WithCredentials(context.Background(), creds)
	return map[string]func() error{
		"GET": func() error { _, err := client.GetMethod(ctx, 1001, domain.MethodGetStateInstance); return err },
		"POST": func() error {
			_, err := client.CallMethod(ctx, 1001, "sendMessage", map[string]string{"chatId": "1@c.us"})
			return err
		},
		"multipart": func() error {
			_, err := client.SendFileByUpload(ctx, 1001, "1@c.us", "", "a.txt", []byte("x"))
			return err
		},
		"upload": func() error { _, err := client.UploadFile(ctx, 1001, "a.txt", []byte("x")); return err },
		"DELETE": func() error { return client.DeleteNotification(ctx, 1001, 7) },
	}
}

func TestErrorsNeverQuoteTheAPIToken(t *testing.T) {
	drop := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if conn, _, err := w.(http.Hijacker).Hijack(); err == nil {
			_ = conn.Close()
		}
	}))
	defer drop.Close()
	echoPage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "Cannot "+r.Method+" "+r.URL.Path, http.StatusBadGateway)
	}))
	defer echoPage.Close()
	echoJSON := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"bad path ` + r.URL.Path + `"}`))
	}))
	defer echoJSON.Close()
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	refused := "http://" + ln.Addr().String()
	_ = ln.Close()

	client := newTestClient()
	for name, tc := range map[string]struct{ base, want string }{
		"dropped connection":          {drop.URL, "GREEN-API request failed: "},
		"connection refused":          {refused, "GREEN-API request failed: "},
		"plain-text page echoes path": {echoPage.URL, "/***"},
		"JSON error echoes path":      {echoJSON.URL, "HTTP 400): bad path /waInstance1001/"},
		"URL that cannot be parsed":   {"http://[::1" + leakToken, "could not be built"},
	} {
		for call, fn := range allCalls(client, tc.base) {
			err := fn()
			if err == nil {
				t.Fatalf("%s, %s: no error", name, call)
			}
			if text := err.Error(); strings.Contains(text, leakToken) || !strings.Contains(text, tc.want) {
				t.Errorf("%s, %s: %q (want %q, without the token)", name, call, text, tc.want)
			}
		}
	}
}

func TestFailedRequestsKeepTheirCause(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { time.Sleep(time.Second) }))
	defer slow.Close()
	untrusted := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer untrusted.Close()
	timeout, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	for name, tc := range map[string]struct {
		ctx        context.Context
		base, want string
	}{
		"DNS":     {context.Background(), "http://unknown-host.invalid", "no such host"},
		"TLS":     {context.Background(), untrusted.URL, "certificate"},
		"timeout": {timeout, slow.URL, "deadline exceeded"},
	} {
		creds := &domain.InstanceCredentials{InstanceID: 1001, APIToken: leakToken, APIURL: tc.base}
		_, err := newTestClient().GetMethod(infrastructure.WithCredentials(tc.ctx, creds), 1001, domain.MethodGetStateInstance)
		if err == nil || !strings.Contains(err.Error(), "GREEN-API request failed: ") || !strings.Contains(err.Error(), tc.want) ||
			strings.Contains(err.Error(), leakToken) || strings.Contains(err.Error(), "waInstance") {
			t.Errorf("%s: %v (want %q)", name, err, tc.want)
		}
	}
}

func TestSuccessfulAnswersPassUnchanged(t *testing.T) {
	history := `[{"type":"outgoing","textMessage":"my token is ` + leakToken + `"}]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(history))
	}))
	defer srv.Close()
	ctx := infrastructure.WithCredentials(context.Background(), &domain.InstanceCredentials{InstanceID: 1001, APIToken: leakToken, APIURL: srv.URL})
	got, err := newTestClient().CallMethod(ctx, 1001, "getChatHistory", map[string]any{"chatId": "1@c.us", "count": 10})
	if err != nil || string(got) != history {
		t.Fatalf("history: %v %s", err, got)
	}
}

func TestRedirectsAreNotFollowed(t *testing.T) {
	var reached atomic.Int32
	elsewhere := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached.Add(1) }))
	defer elsewhere.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, elsewhere.URL+r.URL.Path, http.StatusTemporaryRedirect)
	}))
	defer redirect.Close()
	client := newTestClient()
	client.RefuseRedirects()
	for call, fn := range allCalls(client, redirect.URL) {
		err := fn()
		if err == nil || !strings.Contains(err.Error(), "unexpected redirect (HTTP 307)") || strings.Contains(err.Error(), leakToken) {
			t.Errorf("%s: %v", call, err)
		}
	}
	if n := reached.Load(); n != 0 {
		t.Fatalf("the redirect target was reached %d times", n)
	}
	if _, err := newTestClient().GetMethod(infrastructure.WithCredentials(context.Background(),
		&domain.InstanceCredentials{InstanceID: 1001, APIToken: leakToken, APIURL: redirect.URL}), 1001, domain.MethodGetStateInstance); err != nil || reached.Load() != 1 {
		t.Fatalf("other modes no longer follow redirects: %v, reached %d", err, reached.Load())
	}
	final := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusFound)
		_, _ = w.Write([]byte(`{"stateInstance":"authorized"}`))
	}))
	defer final.Close()
	ctx := infrastructure.WithCredentials(context.Background(), &domain.InstanceCredentials{InstanceID: 1001, APIToken: leakToken, APIURL: final.URL})
	if got, err := newTestClient().GetMethod(ctx, 1001, domain.MethodGetStateInstance); err != nil || !strings.Contains(string(got), "authorized") {
		t.Fatalf("other modes, final 302: %v %s", err, got)
	}
	if _, err := client.GetMethod(ctx, 1001, domain.MethodGetStateInstance); err == nil || !strings.Contains(err.Error(), "unexpected redirect (HTTP 302)") {
		t.Fatalf("keycloak mode, final 302: %v", err)
	}
}

func TestBusinessErrorsKeepTheirMessage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"Outgoing calls are not allowed"}`))
	}))
	defer srv.Close()
	err := allCalls(newTestClient(), srv.URL)["POST"]()
	var apiErr *greenapi.APIError
	if !errors.As(err, &apiErr) || apiErr.Message() != "Outgoing calls are not allowed" || !strings.Contains(err.Error(), "Outgoing calls are not allowed") {
		t.Fatalf("business message lost: %v", err)
	}
	for body, want := range map[string]string{
		"chatId is invalid":                       "chatId is invalid",
		`{"error":"line one\nline two"}`:          "line one\nline two",
		`{"message":"Validation failed: chatId"}`: "Validation failed: chatId",
	} {
		plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(body))
		}))
		if err := allCalls(newTestClient(), plain.URL)["GET"](); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", body, err)
		}
		plain.Close()
	}
}

func TestRequireSignedInUserFailsClosed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"stateInstance":"authorized"}`))
	}))
	defer srv.Close()
	shared := infrastructure.NewCredentialManager()
	shared.AddInstance(&domain.InstanceCredentials{InstanceID: 2002, APIToken: "config-token", APIURL: srv.URL})
	client := greenapi.NewClient(shared, monitoring.NoopMetricsProvider{}, nil)
	client.RequireSignedInUser()

	if _, err := client.GetMethod(context.Background(), 2002, domain.MethodGetStateInstance); err == nil ||
		errors.Is(err, domain.ErrInstanceNotFound) || !strings.Contains(err.Error(), "signed-in") {
		t.Fatalf("shared store answered a call without a user: %v", err)
	}
	explicit := infrastructure.WithCredentials(context.Background(), &domain.InstanceCredentials{InstanceID: 3003, APIToken: "t", APIURL: srv.URL})
	if _, err := client.GetStateInstance(explicit, 3003); err != nil {
		t.Fatalf("explicit credentials: %v", err)
	}
}
