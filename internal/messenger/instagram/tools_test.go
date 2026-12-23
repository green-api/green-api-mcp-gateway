// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package instagram

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/url"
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
	calls    int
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
	f.calls++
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
	f.calls++
	f.method, f.instance, f.fields, f.filename, f.file = m, instanceID, fields, filename, data
	return json.RawMessage(`{"idMessage":"up-1"}`), nil
}

func (f *fakeClient) StoreFile(_ context.Context, _ uint64, _ string, _ []byte) (json.RawMessage, error) {
	f.calls++
	return nil, nil
}

func (f *fakeClient) Partner(_ context.Context, m apimethod.Method, partnerToken string, body any) (json.RawMessage, error) {
	f.calls++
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
	entry := s.MCPServer().GetTool(name)
	if entry == nil {
		t.Fatalf("tool %s is not registered", name)
	}
	if args == nil {
		args = map[string]any{}
	}
	if _, ok := args["instance_id"]; !ok && !strings.Contains(name, "_instance") {
		args["instance_id"] = float64(5100000001)
	}
	req := mcp.CallToolRequest{}
	req.Params.Name = name
	req.Params.Arguments = args
	res, err := entry.Handler(context.Background(), req)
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

func sameJSON(t *testing.T, got any, want string) {
	t.Helper()
	g, _ := json.Marshal(got)
	var a, b any
	_ = json.Unmarshal(g, &a)
	if err := json.Unmarshal([]byte(want), &b); err != nil {
		t.Fatalf("bad want %s", want)
	}
	ga, _ := json.Marshal(a)
	gb, _ := json.Marshal(b)
	if string(ga) != string(gb) {
		t.Errorf("body %s, want %s", ga, gb)
	}
}

func TestToolsHaveTitlesHintsAndPrefix(t *testing.T) {
	tools := newTestServer(&fakeClient{}).MCPServer().ListTools()
	if len(tools) != 63 {
		t.Errorf("expected 63 tools, got %d", len(tools))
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
		if strings.Contains(entry.Tool.Description, "%!") {
			t.Errorf("%s has a broken description", name)
		}
	}
}

func TestReviewHintsOfKeyTools(t *testing.T) {
	tools := newTestServer(&fakeClient{}).MCPServer().ListTools()
	hint := func(name string) (readOnly, destructive bool) {
		a := tools[name].Tool.Annotations
		return *a.ReadOnlyHint, *a.DestructiveHint
	}
	for _, name := range []string{ToolSendMessage, ToolSendPost, ToolSendAlbumPost, ToolSendReel, ToolSendComment, ToolDeletePost, ToolDeleteComment, ToolLogout, ToolSetProfilePicture} {
		if ro, d := hint(name); ro || !d {
			t.Errorf("%s should be destructive", name)
		}
	}
	for _, name := range []string{ToolGetState, ToolGetChats, ToolGetComments, ToolGetUserPosts, ToolGetPostInfo, ToolCheckAccount, ToolReceiveNotification} {
		if ro, _ := hint(name); !ro {
			t.Errorf("%s should be read-only", name)
		}
	}
	for _, name := range []string{ToolLogin, ToolSendAuthorizationCode, ToolLikeComment, ToolSendReaction} {
		if ro, d := hint(name); ro || d {
			t.Errorf("%s changes something but is not destructive", name)
		}
	}
}

func TestInstanceIDIsNeverRequired(t *testing.T) {
	for name, entry := range newTestServer(&fakeClient{}).MCPServer().ListTools() {
		for _, r := range entry.Tool.InputSchema.Required {
			if r == "instance_id" {
				t.Errorf("%s requires instance_id", name)
			}
		}
	}
}

func TestLogin(t *testing.T) {
	client := &fakeClient{answer: `{"type":"twoFactorRequired","message":"Enter the code from SMS"}`}
	s := newTestServer(client)
	text, isErr := call(t, s, ToolLogin, map[string]any{"login": "@green_api", "password": "secret", "verification_type": "phone_number"})
	if isErr || !strings.Contains(text, "twoFactorRequired") {
		t.Fatalf("login: %s", text)
	}
	if client.method != MethodLogin || client.instance != 5100000001 {
		t.Errorf("call %+v", client.method)
	}
	sameJSON(t, client.body, `{"login":"@green_api","password":"secret","verificationType":"phone_number"}`)

	calls := client.calls
	if _, isErr := call(t, s, ToolLogin, map[string]any{"login": "x", "password": "y", "verification_type": "carrier_pigeon"}); !isErr || client.calls != calls {
		t.Error("an unknown verification type reached the API")
	}
	if _, isErr := call(t, s, ToolLogin, map[string]any{"login": "x"}); !isErr || client.calls != calls {
		t.Error("a login without a password reached the API")
	}

	call(t, s, ToolSendAuthorizationCode, map[string]any{"code": "123456"})
	if client.method != MethodSendAuthorizationCode {
		t.Errorf("code sent with %+v", client.method)
	}
	sameJSON(t, client.body, `{"code":"123456"}`)
}

func TestSendBodies(t *testing.T) {
	client := &fakeClient{answer: `{"idMessage":"1"}`}
	s := newTestServer(client)
	call(t, s, ToolSendMessage, map[string]any{"chat_id": "@green_api", "message": "hi", "quoted_message_id": "77", "link_preview": false})
	sameJSON(t, client.body, `{"chatId":"@green_api","message":"hi","quotedMessageId":"77","linkPreview":false}`)

	call(t, s, ToolSendFile, map[string]any{"chat_id": "49547665464", "url": "https://example.com/a.m4a", "send_as_voice": true})
	if client.method != MethodSendFileByURL {
		t.Errorf("method %+v", client.method)
	}
	sameJSON(t, client.body, `{"chatId":"49547665464","urlFile":"https://example.com/a.m4a","sendAsVoice":true}`)

	call(t, s, ToolForwardMessages, map[string]any{"chat_id": "1", "from_chat_id": "2", "message_ids": []any{"10", "11"}})
	sameJSON(t, client.body, `{"chatId":"1","chatIdFrom":"2","messages":["10","11"]}`)
}

func TestUploads(t *testing.T) {
	client := &fakeClient{}
	s := newTestServer(client)
	data := base64.StdEncoding.EncodeToString([]byte("ftypM4A audio"))
	if _, isErr := call(t, s, ToolSendFileByUpload, map[string]any{"chat_id": "49547665464", "file_base64": data, "file_name": "voice.m4a", "quoted_message_id": "9"}); isErr {
		t.Fatal("upload failed")
	}
	if client.method != MethodSendFileByUpload || client.filename != "voice.m4a" || string(client.file) != "ftypM4A audio" {
		t.Errorf("upload %+v %s", client.method, client.filename)
	}
	if client.fields["chatId"] != "49547665464" || client.fields["quotedMessageId"] != "9" || len(client.fields) != 2 {
		t.Errorf("fields %v", client.fields)
	}
}

func TestProfilePicture(t *testing.T) {
	client := &fakeClient{}
	s := newTestServer(client)
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 32)...)
	if _, isErr := call(t, s, ToolSetProfilePicture, map[string]any{"file_base64": base64.StdEncoding.EncodeToString(png)}); isErr {
		t.Fatal("set failed")
	}
	if client.method != MethodSetProfilePicture || client.filename != "avatar.png" || len(client.file) != len(png) {
		t.Errorf("set: %+v %s %d", client.method, client.filename, len(client.file))
	}
	if _, isErr := call(t, s, ToolSetProfilePicture, map[string]any{"file_base64": base64.StdEncoding.EncodeToString([]byte("\xff\xd8\xff\xe0jpeg"))}); isErr || client.filename != "avatar.jpg" {
		t.Errorf("JPEG named %s", client.filename)
	}
	if _, isErr := call(t, s, ToolSetProfilePicture, map[string]any{"remove": true}); isErr || len(client.file) != 0 || client.method != MethodSetProfilePicture {
		t.Errorf("remove sent %d bytes", len(client.file))
	}
	calls := client.calls
	for _, args := range []map[string]any{{}, {"remove": false}, {"remove": true, "file_base64": "aGk="}} {
		if _, isErr := call(t, s, ToolSetProfilePicture, args); !isErr {
			t.Errorf("%v accepted", args)
		}
	}
	if client.calls != calls {
		t.Error("a refused call reached the API")
	}
}

func TestCheckAccount(t *testing.T) {
	client := &fakeClient{answer: `{"exist":true,"chatId":"49547665464","username":"@green_api"}`}
	s := newTestServer(client)
	call(t, s, ToolCheckAccount, map[string]any{"username": "green_api"})
	sameJSON(t, client.body, `{"username":"green_api"}`)
	call(t, s, ToolCheckAccount, map[string]any{"chat_id": "49547665464"})
	sameJSON(t, client.body, `{"chatId":"49547665464"}`)
	calls := client.calls
	for _, args := range []map[string]any{{}, {"chat_id": "1", "username": "x"}, {"username": "  "}} {
		if _, isErr := call(t, s, ToolCheckAccount, args); !isErr {
			t.Errorf("%v accepted", args)
		}
	}
	if client.calls != calls {
		t.Error("a refused check reached the API")
	}
}

func TestSendReaction(t *testing.T) {
	client := &fakeClient{answer: `{"idMessage":"r1"}`}
	s := newTestServer(client)
	call(t, s, ToolSendReaction, map[string]any{"chat_id": "1", "id_message": "2", "reaction": "👍"})
	sameJSON(t, client.body, `{"chatId":"1","idMessage":"2","reaction":"👍"}`)
	call(t, s, ToolSendReaction, map[string]any{"chat_id": "1", "id_message": "2", "reaction": ""})
	sameJSON(t, client.body, `{"chatId":"1","idMessage":"2","reaction":""}`)
	calls := client.calls
	if text, isErr := call(t, s, ToolSendReaction, map[string]any{"chat_id": "1", "id_message": "2"}); !isErr || !strings.Contains(text, "reaction is required") || client.calls != calls {
		t.Errorf("a missing reaction: %s", text)
	}
}

func TestPostsAndComments(t *testing.T) {
	client := &fakeClient{answer: `{"postId":"2907515653209522683"}`}
	s := newTestServer(client)
	call(t, s, ToolSendPost, map[string]any{"url": "https://example.com/p.jpg", "caption": "Hello", "disable_comments": true})
	if client.method != MethodSendPostByURL {
		t.Errorf("method %+v", client.method)
	}
	sameJSON(t, client.body, `{"urlFile":"https://example.com/p.jpg","caption":"Hello","disableComments":true}`)

	call(t, s, ToolSendAlbumPost, map[string]any{"urls": []any{"https://e.com/1.jpg", "https://e.com/2.mp4"}})
	sameJSON(t, client.body, `{"urlFiles":["https://e.com/1.jpg","https://e.com/2.mp4"]}`)

	call(t, s, ToolSendReel, map[string]any{"url": "https://e.com/r.mp4"})
	if client.method != MethodSendReelByURL {
		t.Errorf("method %+v", client.method)
	}

	calls := client.calls
	if _, isErr := call(t, s, ToolEditPost, map[string]any{"post_id": "ChZkhT4cQH7"}); !isErr || client.calls != calls {
		t.Error("an edit without changes reached the API")
	}
	call(t, s, ToolEditReel, map[string]any{"post_id": "ChZkhT4cQH7", "disable_comments": false})
	sameJSON(t, client.body, `{"postId":"ChZkhT4cQH7","disableComments":false}`)

	call(t, s, ToolGetUserPosts, map[string]any{"chat_id": "@green_api", "count": float64(5), "cursor": "c1"})
	sameJSON(t, client.body, `{"chatId":"@green_api","count":5,"cursor":"c1"}`)

	call(t, s, ToolGetComments, map[string]any{"post_id": "1", "parent_comment_id": "2", "count": float64(30)})
	sameJSON(t, client.body, `{"postId":"1","parentCommentId":"2","count":30}`)
	call(t, s, ToolSendComment, map[string]any{"post_id": "1", "message": "Thanks!", "parent_comment_id": "2"})
	sameJSON(t, client.body, `{"postId":"1","message":"Thanks!","parentCommentId":"2"}`)
	call(t, s, ToolLikeComment, map[string]any{"post_id": "1", "comment_id": "3", "like": false})
	if client.method != MethodSendLikeToComment {
		t.Errorf("method %+v", client.method)
	}
	sameJSON(t, client.body, `{"postId":"1","commentId":"3","like":false}`)
	call(t, s, ToolDeleteComment, map[string]any{"post_id": "1", "comment_id": "3"})
	sameJSON(t, client.body, `{"postId":"1","commentId":"3"}`)

	if _, isErr := call(t, s, ToolGetComments, map[string]any{"post_id": "1", "count": float64(500)}); !isErr {
		t.Error("count 500 accepted")
	}
}

func TestListsAreCut(t *testing.T) {
	var items []string
	for i := 0; i < 120; i++ {
		items = append(items, `{"idMessage":"`+string(rune('a'+i%26))+`","jpegThumbnail":"AAAA"}`)
	}
	client := &fakeClient{answer: "[" + strings.Join(items, ",") + "]"}
	s := newTestServer(client)

	text, _ := call(t, s, ToolLastIncomingMessages, nil)
	var got []map[string]any
	if err := json.Unmarshal([]byte(text), &got); err != nil || len(got) != 50 {
		t.Fatalf("default cut: %d %v", len(got), err)
	}
	if strings.Contains(text, "jpegThumbnail") || client.body != nil || client.query != nil {
		t.Errorf("thumbnails kept or count sent: %v %v", client.body, client.query)
	}

	text, _ = call(t, s, ToolGetChatHistory, map[string]any{"chat_id": "1", "count": float64(3)})
	_ = json.Unmarshal([]byte(text), &got)
	if len(got) != 3 {
		t.Errorf("history: %d", len(got))
	}
	sameJSON(t, client.body, `{"chatId":"1"}`)

	text, _ = call(t, s, ToolGetChats, map[string]any{"count": float64(7)})
	_ = json.Unmarshal([]byte(text), &got)
	if len(got) != 7 || client.body != nil {
		t.Errorf("chats: %d, body %v", len(got), client.body)
	}
}

func TestNotifications(t *testing.T) {
	client := &fakeClient{notified: &domain.NotificationBody{ReceiptID: 7, Body: json.RawMessage(`{"typeWebhook":"incomingCommentReceived","messageData":{"jpegThumbnail":"AAAA","text":"hi"}}`)}}
	s := newTestServer(client)
	text, _ := call(t, s, ToolReceiveNotification, map[string]any{"receive_timeout": float64(20)})
	if !strings.Contains(text, `"receiptId":7`) || strings.Contains(text, "jpegThumbnail") || client.timeout != 20 {
		t.Errorf("receive: %s (timeout %d)", text, client.timeout)
	}
	call(t, s, ToolDeleteNotification, map[string]any{"receipt_id": float64(7)})
	if client.deleted != 7 {
		t.Errorf("acknowledged %d", client.deleted)
	}
	client.notified = nil
	if text, _ := call(t, s, ToolReceiveNotification, nil); text != `{"notification": null}` {
		t.Errorf("empty queue: %s", text)
	}
}

func TestEmptyAnswers(t *testing.T) {
	s := newTestServer(&fakeClient{})
	if text, isErr := call(t, s, ToolSendTyping, map[string]any{"chat_id": "1"}); isErr || text != doneResult {
		t.Errorf("typing: %s", text)
	}
}

func TestGetMethodsSendNoBody(t *testing.T) {
	client := &fakeClient{answer: `{}`}
	s := newTestServer(client)
	for _, name := range []string{ToolGetState, ToolGetStateHistory, ToolGetSettings, ToolGetAccountInfo, ToolLogout, ToolReboot, ToolGetMessagesCount, ToolShowMessagesQueue, ToolClearWebhooksQueue} {
		client.body = "unset"
		call(t, s, name, nil)
		if client.body != nil {
			t.Errorf("%s sent a body", name)
		}
	}
}

func TestPartnerTools(t *testing.T) {
	client := &fakeClient{answer: `{"idInstance":5100000002,"typeInstance":"instagram"}`}
	s := newTestServer(client)
	call(t, s, ToolCreateInstance, map[string]any{"partner_token": "p-1", "name": "Shop", "incoming_webhook": true})
	if client.method != MethodPartnerCreateInstance || client.partner != "p-1" {
		t.Errorf("partner call %+v %s", client.method, client.partner)
	}
	sameJSON(t, client.body, `{"name":"Shop","incomingWebhook":"yes"}`)

	props := s.MCPServer().GetTool(ToolCreateInstance).Tool.InputSchema.Properties
	if _, ok := props["incoming_comment_webhook"]; ok {
		t.Error("create_instance offers a setting createInstance does not take")
	}
	if _, ok := props["state_webhook"]; !ok {
		t.Error("create_instance lacks state_webhook")
	}

	call(t, s, ToolDeleteInstance, map[string]any{"partner_token": "p-1", "id_instance": float64(5100000002)})
	sameJSON(t, client.body, `{"idInstance":5100000002}`)
}

func TestSetSettings(t *testing.T) {
	client := &fakeClient{answer: `{"saveSettings":true}`}
	s := newTestServer(client)
	if _, isErr := call(t, s, ToolSetSettings, nil); !isErr {
		t.Error("empty settings accepted")
	}
	call(t, s, ToolSetSettings, map[string]any{"incoming_comment_webhook": true, "delay_send_messages_milliseconds": float64(1000)})
	sameJSON(t, client.body, `{"incomingCommentWebhook":"yes","delaySendMessagesMilliseconds":1000}`)
	if _, isErr := call(t, s, ToolSetSettings, map[string]any{"delay_send_messages_milliseconds": float64(600000)}); !isErr {
		t.Error("a delay over 60000 accepted")
	}
}

func TestMethodVerbs(t *testing.T) {
	for m, verb := range map[apimethod.Method]string{
		MethodGetChats:             apimethod.VerbGet,
		MethodGetContacts:          apimethod.VerbGet,
		MethodLogout:               apimethod.VerbGet,
		MethodLastIncomingMessages: apimethod.VerbGet,
		MethodDownloadFile:         apimethod.VerbPost,
		MethodGetUserPosts:         apimethod.VerbPost,
		MethodGetComments:          apimethod.VerbPost,
		MethodClearWebhooksQueue:   apimethod.VerbDelete,
		MethodDeleteNotification:   apimethod.VerbDelete,
	} {
		if m.Verb != verb {
			t.Errorf("%s: %s, want %s", m.Name, m.Verb, verb)
		}
	}
}

func TestPrompts(t *testing.T) {
	s := newTestServer(&fakeClient{})
	for _, name := range []string{PromptCustomerSupport, PromptCommentReplies} {
		req, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "prompts/get",
			"params": map[string]any{"name": name, "arguments": map[string]string{"language": "en"}}})
		out, _ := json.Marshal(s.MCPServer().HandleMessage(context.Background(), req))
		text := string(out)
		if !strings.Contains(text, `"messages"`) || strings.Contains(text, "%!") || !strings.Contains(text, ToolPrefix) {
			t.Errorf("%s renders badly: %s", name, text)
		}
	}
}
