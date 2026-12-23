// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package max

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/green-api/green-api-mcp-gateway/internal/apimethod"
	"github.com/green-api/green-api-mcp-gateway/internal/domain"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure"
	gw "github.com/green-api/green-api-mcp-gateway/internal/infrastructure/mcp"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure/monitoring"
	"github.com/mark3labs/mcp-go/mcp"
)

type fakeClient struct {
	method   apimethod.Method
	instance uint64
	body     any
	query    url.Values
	fields   map[string]string
	filename string
	file     []byte
	answer   string
	notified *domain.NotificationBody
	timeout  int
	deleted  int
	partner  string
}

func (f *fakeClient) Call(_ context.Context, instanceID uint64, m apimethod.Method, body any, query url.Values) (json.RawMessage, error) {
	f.method, f.instance, f.body, f.query = m, instanceID, body, query
	if f.answer == "" {
		return nil, nil
	}
	return json.RawMessage(f.answer), nil
}

func (f *fakeClient) GetStateInstance(_ context.Context, _ uint64) (*domain.StateInstanceResponse, error) {
	return &domain.StateInstanceResponse{StateInstance: "authorized"}, nil
}

func (f *fakeClient) NextNotification(_ context.Context, instanceID uint64, timeout int) (*domain.NotificationBody, error) {
	f.instance, f.timeout = instanceID, timeout
	return f.notified, nil
}

func (f *fakeClient) AckNotification(_ context.Context, instanceID uint64, receiptID int) error {
	f.instance, f.deleted = instanceID, receiptID
	return nil
}

func (f *fakeClient) Upload(_ context.Context, instanceID uint64, m apimethod.Method, fields map[string]string, filename string, data []byte) (json.RawMessage, error) {
	f.method, f.instance, f.fields, f.filename, f.file = m, instanceID, fields, filename, data
	return json.RawMessage(`{"idMessage":"up-1"}`), nil
}

func (f *fakeClient) StoreFile(_ context.Context, instanceID uint64, filename string, data []byte) (json.RawMessage, error) {
	f.method, f.instance, f.filename, f.file = MethodUploadFile, instanceID, filename, data
	return json.RawMessage(`{"urlFile":"https://storage/x"}`), nil
}

func (f *fakeClient) Partner(_ context.Context, m apimethod.Method, partnerToken string, body any) (json.RawMessage, error) {
	f.method, f.partner, f.body = m, partnerToken, body
	if f.answer == "" {
		return nil, nil
	}
	return json.RawMessage(f.answer), nil
}

func newTestServer(client *fakeClient) *gw.Server {
	return gw.NewServer(infrastructure.NewCredentialManager(), nil, monitoring.NoopMetricsProvider{}, nil, "test", gw.WithMessenger(Messenger, client))
}

func call(t *testing.T, s *gw.Server, name string, args map[string]any) (string, bool) {
	t.Helper()
	return callCtx(t, context.Background(), s, name, args)
}

func callCtx(t *testing.T, ctx context.Context, s *gw.Server, name string, args map[string]any) (string, bool) {
	t.Helper()
	entry := s.MCPServer().GetTool(name)
	if entry == nil {
		t.Fatalf("tool %s is not registered", name)
	}
	req := mcp.CallToolRequest{}
	req.Params.Name = name
	req.Params.Arguments = args
	res, err := entry.Handler(ctx, req)
	if err != nil {
		t.Fatalf("%s: handler error %v", name, err)
	}
	text := ""
	for _, c := range res.Content {
		if tc, ok := c.(mcp.TextContent); ok {
			text += tc.Text
		}
	}
	return text, res.IsError
}

func bodyMap(t *testing.T, body any) map[string]any {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal body: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("body is not an object: %s", data)
	}
	return m
}

func TestToolsHaveTitlesHintsAndPrefix(t *testing.T) {
	tools := newTestServer(&fakeClient{}).MCPServer().ListTools()
	if len(tools) != 64 {
		t.Errorf("expected 64 tools, got %d", len(tools))
	}
	for name, entry := range tools {
		a := entry.Tool.Annotations
		if !strings.HasPrefix(name, ToolPrefix) {
			t.Errorf("%s does not use the %q prefix", name, ToolPrefix)
		}
		if a.Title == "" || entry.Tool.Description == "" {
			t.Errorf("%s needs a title and a description", name)
		}
		if a.ReadOnlyHint == nil || a.OpenWorldHint == nil || a.DestructiveHint == nil {
			t.Errorf("%s misses a review hint", name)
			continue
		}
		if *a.ReadOnlyHint && (*a.DestructiveHint || *a.OpenWorldHint) {
			t.Errorf("%s is read-only but destructive or open-world", name)
		}
	}
}

func TestReviewHintsOfKeyTools(t *testing.T) {
	tools := newTestServer(&fakeClient{}).MCPServer().ListTools()
	readOnly := []string{ToolGetState, ToolGetSettings, ToolGetChats, ToolGetChatHistory, ToolCheckAccount, ToolReceiveNotification, ToolGetGroupData}
	destructive := []string{ToolSendMessage, ToolSendPoll, ToolSetSettings, ToolLogout, ToolDeleteMessage, ToolLeaveGroup, ToolClearMessagesQueue, ToolDeleteNotification, ToolRemoveGroupParticipant, ToolSetAuthorizationPassword, ToolEditAuthorizationPassword, ToolDeleteAuthorizationPassword, ToolDeleteInstance}
	for _, name := range readOnly {
		if !*tools[name].Tool.Annotations.ReadOnlyHint {
			t.Errorf("%s should be read-only", name)
		}
	}
	for _, name := range destructive {
		a := tools[name].Tool.Annotations
		if *a.ReadOnlyHint || !*a.DestructiveHint {
			t.Errorf("%s should be destructive", name)
		}
	}
}

func TestInstanceIDIsNeverRequired(t *testing.T) {
	for name, entry := range newTestServer(&fakeClient{}).MCPServer().ListTools() {
		if slices.Contains(entry.Tool.InputSchema.Required, "instance_id") {
			t.Errorf("%s requires instance_id, but the signed-in instance must be enough", name)
		}
		_, hasInstance := entry.Tool.InputSchema.Properties["instance_id"]
		_, partner := entry.Tool.InputSchema.Properties["partner_token"]
		if hasInstance == partner {
			t.Errorf("%s: instance tools take instance_id, partner tools take partner_token instead", name)
		}
	}
}

func TestPasswordTools(t *testing.T) {
	client := &fakeClient{answer: `{"status":true,"data":{"status":"success"}}`}
	s := newTestServer(client)

	call(t, s, ToolSendAuthorizationPassword, map[string]any{"instance_id": float64(1), "password": "pw"})
	if body := bodyMap(t, client.body); client.method != MethodSendAuthorizationPassword || body["password"] != "pw" {
		t.Errorf("send_authorization_password: %s %v", client.method.Name, body)
	}
	call(t, s, ToolGetAuthorizationPasswordStatus, map[string]any{"instance_id": float64(1)})
	if client.method != MethodGetAuthorizationPasswordStatus || client.body != nil {
		t.Errorf("get status: %s %v", client.method.Name, client.body)
	}
	call(t, s, ToolSetAuthorizationPassword, map[string]any{"instance_id": float64(1), "password": "secret1", "hint": "cat"})
	if body := bodyMap(t, client.body); client.method != MethodSetAuthorizationPassword || body["password"] != "secret1" || body["hint"] != "cat" {
		t.Errorf("set password: %v", body)
	}
	call(t, s, ToolEditAuthorizationPassword, map[string]any{"instance_id": float64(1), "old_password": "a", "new_password": "b", "hint": ""})
	if body := bodyMap(t, client.body); body["oldPassword"] != "a" || body["newPassword"] != "b" || body["hint"] != "" {
		t.Errorf("edit password: %v", body)
	}
	call(t, s, ToolDeleteAuthorizationPassword, map[string]any{"instance_id": float64(1), "password": "b"})
	if body := bodyMap(t, client.body); client.method != MethodDeleteAuthorizationPassword || body["password"] != "b" {
		t.Errorf("delete password: %v", body)
	}
	if _, isErr := call(t, s, ToolEditAuthorizationPassword, map[string]any{"instance_id": float64(1), "old_password": "a"}); !isErr {
		t.Error("a missing new_password should be refused")
	}
}

func TestStateHistory(t *testing.T) {
	items := make([]string, 0, 30)
	for i := 0; i < 30; i++ {
		items = append(items, `{"stateInstance":"authorized","phoneNumber":"79876543210@c.us"}`)
	}
	client := &fakeClient{answer: "[" + strings.Join(items, ",") + "]"}
	text, _ := call(t, newTestServer(client), ToolGetStateHistory, map[string]any{"instance_id": float64(1), "count": float64(5)})
	var got []any
	if err := json.Unmarshal([]byte(text), &got); err != nil || len(got) != 5 || client.method != MethodGetStateHistory || client.body != nil || client.query != nil {
		t.Errorf("state history: %d records, %s, body %v, query %v", len(got), client.method.Name, client.body, client.query)
	}
	if !strings.Contains(text, "79876543210") {
		t.Errorf("phone numbers should be kept: %s", text)
	}
}

func TestQRIsAnImage(t *testing.T) {
	client := &fakeClient{answer: `{"type":"qrCode","message":"data:image/png;base64,iVBORw0KGgo="}`}
	s := newTestServer(client)
	entry := s.MCPServer().GetTool(ToolGetQR)
	req := mcp.CallToolRequest{}
	req.Params.Arguments = map[string]any{"instance_id": float64(1)}
	res, err := entry.Handler(context.Background(), req)
	if err != nil || res.IsError {
		t.Fatalf("get_qr failed: %v", err)
	}
	img, ok := res.Content[0].(mcp.ImageContent)
	if !ok || img.Data != "iVBORw0KGgo=" || img.MIMEType != "image/png" || client.method != MethodQR {
		t.Errorf("get_qr content: %+v", res.Content)
	}
}

func TestPartnerTools(t *testing.T) {
	client := &fakeClient{answer: `[{"idInstance":1,"apiTokenInstance":"tok"}]`}
	s := newTestServer(client)
	text, isErr := call(t, s, ToolGetInstances, map[string]any{"partner_token": "pt"})
	if isErr || client.partner != "pt" || client.method != MethodPartnerGetInstances || client.body != nil || !strings.Contains(text, "apiTokenInstance") {
		t.Errorf("get_instances: %s %q %v", text, client.partner, client.body)
	}

	client.answer = `{"idInstance":2}`
	call(t, s, ToolCreateInstance, map[string]any{"partner_token": "pt", "name": "shop", "poll_message_webhook": true})
	body := bodyMap(t, client.body)
	if client.method != MethodPartnerCreateInstance || body["name"] != "shop" || body["pollMessageWebhook"] != "yes" {
		t.Errorf("create_instance: %v", body)
	}
	if _, ok := body["partner_token"]; ok {
		t.Error("the partner token belongs in the URL, not the body")
	}

	call(t, s, ToolDeleteInstance, map[string]any{"partner_token": "pt", "id_instance": float64(3100000002)})
	if bodyMap(t, client.body)["idInstance"] != float64(3100000002) {
		t.Errorf("delete_instance: %v", client.body)
	}
}

func TestSignedInInstanceIsUsed(t *testing.T) {
	client := &fakeClient{answer: `{"idMessage":"1"}`}
	s := newTestServer(client)
	ctx := infrastructure.WithCredentials(context.Background(), &domain.InstanceCredentials{InstanceID: 3100000001, APIToken: "t", APIURL: "https://3100.api.green-api.com"})
	if text, isErr := callCtx(t, ctx, s, ToolSendMessage, map[string]any{"chat_id": "10000000", "message": "hi"}); isErr {
		t.Fatalf("send_message: %s", text)
	}
	if client.instance != 3100000001 {
		t.Errorf("instance = %d, want the signed-in one", client.instance)
	}

	if text, isErr := call(t, s, ToolSendMessage, map[string]any{"chat_id": "10000000", "message": "hi"}); !isErr || !strings.Contains(text, "instance_id") {
		t.Errorf("without a session or instance_id: %q, error %v", text, isErr)
	}

	s.SetDefaultInstance(77)
	if _, isErr := call(t, s, ToolSendMessage, map[string]any{"chat_id": "10000000", "message": "hi"}); isErr || client.instance != 77 {
		t.Errorf("the only configured instance should be used, got %d", client.instance)
	}
	if _, isErr := callCtx(t, ctx, s, ToolSendMessage, map[string]any{"chat_id": "10000000", "message": "hi"}); isErr || client.instance == 77 {
		t.Errorf("a signed-in session must win over the configured instance, got %d", client.instance)
	}
}

func TestSendMessageBody(t *testing.T) {
	client := &fakeClient{answer: `{"idMessage":"1"}`}
	s := newTestServer(client)
	text, isErr := call(t, s, ToolSendMessage, map[string]any{
		"instance_id": float64(3100000001), "chat_id": "-1001", "message": "hi", "quoted_message_id": "77", "typing_time": float64(2000),
	})
	if isErr {
		t.Fatalf("error: %s", text)
	}
	body := bodyMap(t, client.body)
	if client.method != MethodSendMessage || body["chatId"] != "-1001" || body["message"] != "hi" ||
		body["quotedMessageId"] != "77" || body["typingTime"] != float64(2000) {
		t.Errorf("request: %s %v", client.method.Name, body)
	}

	if _, isErr := call(t, s, ToolSendMessage, map[string]any{"instance_id": float64(1), "chat_id": "1", "message": "x", "typing_time": float64(50)}); !isErr {
		t.Error("typing_time below 1000 must be refused")
	}
	if _, isErr := call(t, s, ToolSendMessage, map[string]any{"instance_id": float64(1), "chat_id": "1"}); !isErr {
		t.Error("a missing message must be refused")
	}
}

func TestSendPollBody(t *testing.T) {
	client := &fakeClient{answer: `{"idMessage":"1"}`}
	s := newTestServer(client)
	_, isErr := call(t, s, ToolSendPoll, map[string]any{
		"instance_id": float64(1), "chat_id": "-100", "question": "Lunch?", "options": []any{"Pizza", "Soup"},
		"allow_to_change_answer": false,
	})
	if isErr {
		t.Fatal("send_poll failed")
	}
	body := bodyMap(t, client.body)
	options, _ := body["options"].([]any)
	if body["message"] != "Lunch?" || len(options) != 2 || options[1].(map[string]any)["optionName"] != "Soup" ||
		body["allowToChangeAnswer"] != false {
		t.Errorf("body: %v", body)
	}

	long := strings.Repeat("q", 201)
	cases := []map[string]any{
		{"question": "Q", "options": []any{}},
		{"question": "Q", "options": []any{"a", "a"}},
		{"question": long, "options": []any{"a", "b"}},
	}
	for _, args := range cases {
		args["instance_id"], args["chat_id"] = float64(1), "-100"
		if _, isErr := call(t, s, ToolSendPoll, args); !isErr {
			t.Errorf("poll %v should be refused", args["options"])
		}
	}
}

func TestSendContactBody(t *testing.T) {
	client := &fakeClient{answer: `{"idMessage":"1"}`}
	s := newTestServer(client)
	if _, isErr := call(t, s, ToolSendContact, map[string]any{
		"instance_id": float64(1), "chat_id": "100", "contact_chat_id": "200", "quoted_message_id": "9",
	}); isErr {
		t.Fatal("send_contact failed")
	}
	body := bodyMap(t, client.body)
	contact, _ := body["contact"].(map[string]any)
	if body["chatId"] != "100" || contact["chatId"] != "200" || body["quotedMessageId"] != "9" {
		t.Errorf("body: %v", body)
	}
}

func TestCheckAccount(t *testing.T) {
	client := &fakeClient{answer: `{"exist":true,"chatId":"100","fromCache":true}`}
	s := newTestServer(client)
	text, isErr := call(t, s, ToolCheckAccount, map[string]any{"instance_id": float64(1), "phone_number": "+7 987 654-32-10"})
	if isErr {
		t.Fatalf("check_account: %s", text)
	}
	if bodyMap(t, client.body)["phoneNumber"] != float64(79876543210) {
		t.Errorf("body: %v", client.body)
	}
	if !strings.Contains(text, `"chatId":"100"`) || !strings.Contains(text, "fromCache") {
		t.Errorf("answer: %s", text)
	}
	for _, args := range []map[string]any{
		{"instance_id": float64(1)},
		{"instance_id": float64(1), "phone_number": "call me"},
	} {
		if _, isErr := call(t, s, ToolCheckAccount, args); !isErr {
			t.Errorf("check_account %v should be refused", args)
		}
	}
}

func TestUpdateProfileAndReadChat(t *testing.T) {
	client := &fakeClient{answer: `{"setAccountSettings":true}`}
	s := newTestServer(client)
	if _, isErr := call(t, s, ToolUpdateProfile, map[string]any{"instance_id": float64(1), "description": ""}); isErr {
		t.Fatal("update_profile failed")
	}
	if body := bodyMap(t, client.body); client.method != MethodSetAccountSettings || body["description"] != "" || len(body) != 1 {
		t.Errorf("request: %s %v", client.method.Name, body)
	}
	if _, isErr := call(t, s, ToolUpdateProfile, map[string]any{"instance_id": float64(1)}); !isErr {
		t.Error("update_profile without a field should be refused")
	}

	call(t, s, ToolReadChat, map[string]any{"instance_id": float64(1), "chat_id": "5", "id_message": "77"})
	if body := bodyMap(t, client.body); body["chatId"] != "5" || body["idMessage"] != "77" {
		t.Errorf("read_chat body: %v", body)
	}
}

func TestSetSettings(t *testing.T) {
	client := &fakeClient{answer: `{"saveSettings":true}`}
	s := newTestServer(client)
	if _, isErr := call(t, s, ToolSetSettings, map[string]any{
		"instance_id": float64(1), "incoming_webhook": true, "incoming_call_webhook": false, "webhook_url": "",
	}); isErr {
		t.Fatal("set_settings failed")
	}
	body := bodyMap(t, client.body)
	if body["incomingWebhook"] != "yes" || body["incomingCallWebhook"] != "no" || body["webhookUrl"] != "" {
		t.Errorf("body: %v", body)
	}
	call(t, s, ToolSetSettings, map[string]any{"instance_id": float64(1), "webhook_url_token": "Bearer x"})
	if bodyMap(t, client.body)["webhookUrlToken"] != "Bearer x" {
		t.Errorf("webhook_url_token not sent: %v", client.body)
	}
	if _, isErr := call(t, s, ToolSetSettings, map[string]any{"instance_id": float64(1)}); !isErr {
		t.Error("set_settings without a setting should be refused")
	}
}

func TestResponsesAreComplete(t *testing.T) {
	tests := []struct {
		tool   string
		args   map[string]any
		answer string
		kept   []string
	}{
		{ToolGetSettings, nil, `{"wid":"79876543210@c.us","webhookUrlToken":"secret"}`, []string{"wid", "secret"}},
		{ToolGetAccountInfo, nil, `{"avatar":"https://i.oneme.ru/x","phone":"79876543210"}`, []string{"avatar", "phone"}},
		{ToolGetChats, nil, `[{"chatId":"1","phoneNumber":79876543210}]`, []string{"phoneNumber"}},
		{ToolGetContactInfo, map[string]any{"chat_id": "1"}, `{"avatar":"https://x","lastSeen":1700000000,"phoneNumberTimestamp":1}`, []string{"avatar", "lastSeen", "phoneNumberTimestamp"}},
		{ToolGetGroupData, map[string]any{"chat_id": "-1"}, `{"chatId":"-1","urlAvatar":"https://a","participants":[{"chatId":"1","isAdmin":true}]}`, []string{"participants", "urlAvatar"}},
		{ToolGetMessage, map[string]any{"chat_id": "1", "id_message": "2"}, `{"idMessage":"2","contact":{"urlAvatar":"https://a"}}`, []string{"urlAvatar"}},
	}
	for _, tt := range tests {
		args := map[string]any{"instance_id": float64(1)}
		for k, v := range tt.args {
			args[k] = v
		}
		text, isErr := call(t, newTestServer(&fakeClient{answer: tt.answer}), tt.tool, args)
		for _, k := range tt.kept {
			if isErr || !strings.Contains(text, k) {
				t.Errorf("%s lost %q: %s", tt.tool, k, text)
			}
		}
	}

	text, _ := call(t, newTestServer(&fakeClient{answer: `[{"idMessage":"1","jpegThumbnail":"AAAA","downloadUrl":"https://x"}]`}), ToolGetChatHistory, map[string]any{"instance_id": float64(1), "chat_id": "1"})
	if strings.Contains(text, "jpegThumbnail") || !strings.Contains(text, "downloadUrl") {
		t.Errorf("history should drop only thumbnails: %s", text)
	}
}

func TestListsAreCut(t *testing.T) {
	items := make([]string, 0, 80)
	for i := 0; i < 80; i++ {
		items = append(items, `{"chatId":"1"}`)
	}
	client := &fakeClient{answer: "[" + strings.Join(items, ",") + "]"}
	s := newTestServer(client)
	text, _ := call(t, s, ToolGetChats, map[string]any{"instance_id": float64(1)})
	var got []any
	if err := json.Unmarshal([]byte(text), &got); err != nil || len(got) != 50 {
		t.Errorf("get_chats returned %d chats, want the default 50", len(got))
	}
	if client.query.Get("count") != "50" || client.body != nil {
		t.Errorf("get_chats: query %v body %v", client.query, client.body)
	}

	call(t, s, ToolGetContacts, map[string]any{"instance_id": float64(1), "count": float64(10)})
	if client.query.Get("count") != "10" || client.body != nil {
		t.Errorf("get_contacts: query %v body %v", client.query, client.body)
	}
}

func TestJournalWindowDefaults(t *testing.T) {
	client := &fakeClient{answer: `[]`}
	s := newTestServer(client)
	call(t, s, ToolLastIncomingMessages, map[string]any{"instance_id": float64(1)})
	if client.method != MethodLastIncomingMessages || client.query.Get("minutes") != "60" || client.body != nil {
		t.Errorf("request: %s ?%v body %v", client.method.Name, client.query, client.body)
	}
	if _, isErr := call(t, s, ToolLastOutgoingMessages, map[string]any{"instance_id": float64(1), "minutes": float64(5000)}); !isErr {
		t.Error("minutes above 1440 should be refused")
	}
	call(t, s, ToolLastIncomingCalls, map[string]any{"instance_id": float64(1), "minutes": float64(10)})
	if client.method != MethodLastIncomingCalls || client.query.Get("minutes") != "10" {
		t.Errorf("calls: %s ?%v", client.method.Name, client.query)
	}
	call(t, s, ToolGetChatHistory, map[string]any{"instance_id": float64(1), "chat_id": "1"})
	if bodyMap(t, client.body)["count"] != float64(50) {
		t.Errorf("history count: %v", client.body)
	}
}

func TestNotifications(t *testing.T) {
	client := &fakeClient{notified: &domain.NotificationBody{
		ReceiptID: 7,
		Body: json.RawMessage(`{"typeWebhook":"incomingMessageReceived","instanceData":{"wid":"79876543210@c.us"},` +
			`"senderData":{"chatId":"100","senderName":"Ann","senderPhoneNumber":79001112233},` +
			`"messageData":{"typeMessage":"imageMessage","fileMessageData":{"downloadUrl":"https://x","jpegThumbnail":"AAAA"}}}`),
	}}
	s := newTestServer(client)
	text, isErr := call(t, s, ToolReceiveNotification, map[string]any{"instance_id": float64(1), "receive_timeout": float64(20)})
	if isErr {
		t.Fatalf("receive: %s", text)
	}
	if strings.Contains(text, "jpegThumbnail") || !strings.Contains(text, "79001112233") || !strings.Contains(text, "instanceData") {
		t.Errorf("notification should drop only thumbnails: %s", text)
	}
	if !strings.Contains(text, `"receiptId":7`) || !strings.Contains(text, "downloadUrl") || client.timeout != 20 {
		t.Errorf("notification: %s (timeout %d)", text, client.timeout)
	}

	client.notified = nil
	if text, _ := call(t, s, ToolReceiveNotification, map[string]any{"instance_id": float64(1)}); text != `{"notification": null}` {
		t.Errorf("empty queue: %s", text)
	}

	if _, isErr := call(t, s, ToolDeleteNotification, map[string]any{"instance_id": float64(1), "receipt_id": float64(7)}); isErr || client.deleted != 7 {
		t.Errorf("delete_notification: deleted %d", client.deleted)
	}
}

func TestUploads(t *testing.T) {
	client := &fakeClient{}
	s := newTestServer(client)
	text, isErr := call(t, s, ToolSendFileByUpload, map[string]any{
		"instance_id": float64(1), "chat_id": "100", "file_base64": "aGVsbG8=", "file_name": "a.txt", "caption": "c",
	})
	if isErr {
		t.Fatalf("upload: %s", text)
	}
	if client.method != MethodSendFileByUpload || string(client.file) != "hello" || client.filename != "a.txt" ||
		client.fields["chatId"] != "100" || client.fields["fileName"] != "a.txt" || client.fields["caption"] != "c" {
		t.Errorf("upload: %s %q %q %v", client.method.Name, client.file, client.filename, client.fields)
	}
	if _, ok := client.fields["file_base64"]; ok {
		t.Error("the base64 contents must not be sent as a form field")
	}

	call(t, s, ToolSetGroupPicture, map[string]any{"instance_id": float64(1), "chat_id": "-5", "file_base64": "data:image/jpeg;base64,aGVsbG8="})
	if client.method != MethodSetGroupPicture || client.fields["chatId"] != "-5" || client.filename != "group.jpg" || string(client.file) != "hello" {
		t.Errorf("group picture: %s %v %q", client.method.Name, client.fields, client.filename)
	}

	if _, isErr := call(t, s, ToolSendFileByUpload, map[string]any{"instance_id": float64(1), "chat_id": "1", "file_base64": "%%%", "file_name": "a"}); !isErr {
		t.Error("invalid base64 should be refused")
	}
}

func TestEmptyAnswers(t *testing.T) {
	client := &fakeClient{}
	s := newTestServer(client)
	if text, _ := call(t, s, ToolDeleteMessage, map[string]any{"instance_id": float64(1), "chat_id": "1", "id_message": "2"}); text != `{"deleted": true}` {
		t.Errorf("delete_message: %s", text)
	}
	if text, _ := call(t, s, ToolSendTyping, map[string]any{"instance_id": float64(1), "chat_id": "1", "typing_time": float64(3000)}); text != doneResult {
		t.Errorf("send_typing: %s", text)
	}
}

func TestGetMethodsSendNoBody(t *testing.T) {
	client := &fakeClient{answer: `{}`}
	s := newTestServer(client)
	for name, entry := range s.MCPServer().ListTools() {
		if !*entry.Tool.Annotations.ReadOnlyHint {
			continue
		}
		args := map[string]any{"instance_id": float64(1), "chat_id": "1", "id_message": "2", "phone_number": "79876543210", "partner_token": "pt"}
		client.body = nil
		call(t, s, name, args)
		if client.method.Verb == apimethod.VerbGet && client.body != nil {
			t.Errorf("%s sends a body with GET", name)
		}
	}
}

func TestChatsDropThumbnailsOfLastMessage(t *testing.T) {
	client := &fakeClient{answer: `[{"chatId":"1","lastMessage":{"idMessage":"2","jpegThumbnail":"AAAA","textMessage":"hi"}}]`}
	text, _ := call(t, newTestServer(client), ToolGetChats, map[string]any{"instance_id": float64(1)})
	if strings.Contains(text, "jpegThumbnail") || !strings.Contains(text, "lastMessage") {
		t.Errorf("get_chats: %s", text)
	}
}

func TestMethodVerbs(t *testing.T) {
	for m, verb := range map[apimethod.Method]string{
		MethodGetChats:                       apimethod.VerbGet,
		MethodGetStateHistory:                apimethod.VerbGet,
		MethodGetAuthorizationPasswordStatus: apimethod.VerbGet,
		MethodClearWebhooksQueue:             apimethod.VerbDelete,
	} {
		if m.Verb != verb {
			t.Errorf("%s: %s, want %s", m.Name, m.Verb, verb)
		}
	}
}
