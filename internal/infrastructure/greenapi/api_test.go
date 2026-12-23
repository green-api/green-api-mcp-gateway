// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package greenapi_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/green-api/green-api-mcp-gateway/internal/apimethod"
	"github.com/green-api/green-api-mcp-gateway/internal/domain"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure/config"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure/greenapi"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure/monitoring"
)

type recordedRequest struct {
	verb, path, query, contentType string
	body                           map[string]any
}

func recordingClient(t *testing.T, answer string, rec *recordedRequest) (*greenapi.Client, func()) {
	t.Helper()
	return newClientWithHandler(t, func(w http.ResponseWriter, r *http.Request) {
		rec.verb, rec.path, rec.query, rec.contentType = r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Get("Content-Type")
		rec.body = nil
		if data, _ := io.ReadAll(r.Body); len(data) > 0 {
			_ = json.Unmarshal(data, &rec.body)
		}
		_, _ = w.Write([]byte(answer))
	})
}

func pathOf(m apimethod.Method) string {
	return "/waInstance1234567890/" + m.Name + "/test-token"
}

func TestCall_SendsTheMethodsVerbBodyAndQuery(t *testing.T) {
	rec := &recordedRequest{}
	client, cleanup := recordingClient(t, `{"idMessage":"1"}`, rec)
	defer cleanup()

	send := apimethod.Post("sendMessage")
	raw, err := client.Call(context.Background(), testInstanceID, send, map[string]any{"chatId": "100", "message": "hi"}, nil)
	if err != nil || !strings.Contains(string(raw), "idMessage") {
		t.Fatalf("Call = %s, %v", raw, err)
	}
	if rec.verb != http.MethodPost || rec.path != pathOf(send) || rec.body["chatId"] != "100" {
		t.Errorf("request: %s %s %v", rec.verb, rec.path, rec.body)
	}

	journal := apimethod.Get("lastIncomingMessages")
	if _, err := client.Call(context.Background(), testInstanceID, journal, nil, url.Values{"minutes": {"60"}}); err != nil {
		t.Fatal(err)
	}
	if rec.verb != http.MethodGet || rec.query != "minutes=60" || rec.body != nil {
		t.Errorf("request: %s ?%s %v", rec.verb, rec.query, rec.body)
	}

	clear := apimethod.Method{Name: "clearWebhooksQueue", Verb: apimethod.VerbDelete}
	if _, err := client.Call(context.Background(), testInstanceID, clear, nil, nil); err != nil || rec.verb != http.MethodDelete {
		t.Errorf("DELETE method: %s, %v", rec.verb, err)
	}
}

func TestCall_RefusesABodyWithoutPOST(t *testing.T) {
	hits := 0
	client, cleanup := newClientWithHandler(t, func(http.ResponseWriter, *http.Request) { hits++ })
	defer cleanup()
	if _, err := client.Call(context.Background(), testInstanceID, apimethod.GetSettings, map[string]any{"x": 1}, nil); err == nil || hits != 0 {
		t.Errorf("a body on a GET method must be refused before sending (err %v, hits %d)", err, hits)
	}
}

func TestUpload_FilePartCarriesItsType(t *testing.T) {
	var gotPath, gotType, gotChat, gotFile string
	client, cleanup := newClientWithHandler(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("multipart: %v", err)
		}
		gotChat = r.FormValue("chatId")
		if f, fh, err := r.FormFile("file"); err == nil {
			gotType = fh.Header.Get("Content-Type")
			data, _ := io.ReadAll(f)
			gotFile = string(data)
		}
		_, _ = w.Write([]byte(`{"setGroupPicture":true}`))
	})
	defer cleanup()

	picture := apimethod.Post("setGroupPicture")
	if _, err := client.Upload(context.Background(), testInstanceID, picture, map[string]string{"chatId": "-1"}, "group.jpg", []byte("jpeg")); err != nil {
		t.Fatal(err)
	}
	if gotPath != pathOf(picture) || gotType != "image/jpeg" || gotChat != "-1" || gotFile != "jpeg" {
		t.Errorf("upload: %s type=%q chat=%q file=%q", gotPath, gotType, gotChat, gotFile)
	}
}

func TestStoreFile_RawBody(t *testing.T) {
	var gotType, gotName, gotBody string
	client, cleanup := newClientWithHandler(t, func(w http.ResponseWriter, r *http.Request) {
		gotType, gotName = r.Header.Get("Content-Type"), r.Header.Get("GA-Filename")
		data, _ := io.ReadAll(r.Body)
		gotBody = string(data)
		_, _ = w.Write([]byte(`{"urlFile":"https://storage/x"}`))
	})
	defer cleanup()

	if _, err := client.StoreFile(context.Background(), testInstanceID, "price.pdf", []byte("%PDF")); err != nil {
		t.Fatal(err)
	}
	if gotType != "application/pdf" || gotName != "" || gotBody != "%PDF" {
		t.Errorf("type=%q name=%q body=%q", gotType, gotName, gotBody)
	}
	if _, err := client.StoreFile(context.Background(), testInstanceID, "main.unknownext", []byte("x")); err != nil || gotName != "main.unknownext" {
		t.Errorf("unknown types must be named with GA-Filename: %q, %v", gotName, err)
	}
}

func TestNextNotificationAndAck(t *testing.T) {
	rec := &recordedRequest{}
	client, cleanup := recordingClient(t, `{"receiptId":42,"body":{"typeWebhook":"incomingMessageReceived"}}`, rec)
	defer cleanup()

	n, err := client.NextNotification(context.Background(), testInstanceID, 20)
	if err != nil || n == nil || n.ReceiptID != 42 || rec.query != "receiveTimeout=20" {
		t.Fatalf("NextNotification = %+v, %v (query %q)", n, err, rec.query)
	}
	if err := client.AckNotification(context.Background(), testInstanceID, 42); err != nil {
		t.Fatal(err)
	}
	if rec.verb != http.MethodDelete || rec.path != "/waInstance1234567890/deleteNotification/test-token/42" {
		t.Errorf("ack: %s %s", rec.verb, rec.path)
	}

	empty, cleanupEmpty := newClientWithServer(t, http.StatusOK, "")
	defer cleanupEmpty()
	if n, err := empty.NextNotification(context.Background(), testInstanceID, 0); n != nil || err != nil {
		t.Errorf("empty queue: %+v, %v", n, err)
	}
}

func TestPartner(t *testing.T) {
	const partnerToken = "partner-secret-123"
	var gotVerb, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotVerb, gotPath = r.Method, r.URL.Path
		if strings.Contains(r.URL.Path, "createInstance") {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"message":"bad ` + r.URL.Path + `"}`))
			return
		}
		_, _ = w.Write([]byte(`[{"idInstance":1}]`))
	}))
	defer srv.Close()

	cfg := config.Default()
	cfg.GreenAPI.PartnerAPIURL = srv.URL
	client := greenapi.NewClient(infrastructure.NewCredentialManager(), monitoring.NoopMetricsProvider{}, cfg)

	raw, err := client.Partner(context.Background(), apimethod.Get("getInstances"), partnerToken, nil)
	if err != nil || !strings.Contains(string(raw), "idInstance") || gotVerb != http.MethodGet || gotPath != "/partner/getInstances/"+partnerToken {
		t.Fatalf("Partner = %s, %v (%s %s)", raw, err, gotVerb, gotPath)
	}
	if _, err := client.Partner(context.Background(), apimethod.Post("createInstance"), partnerToken, map[string]any{}); err == nil || strings.Contains(err.Error(), partnerToken) {
		t.Errorf("partner errors must not quote the partner token: %v", err)
	}
	if _, err := client.Partner(context.Background(), apimethod.Get("getInstances"), "../x", nil); err == nil {
		t.Error("a partner token with path characters must be refused")
	}
}

func TestErrors_QuotaExplanationAndMessengerHints(t *testing.T) {
	quota := `{"correspondentsStatus":{"status":"CORRESPONDENTS_QUOTE_EXCEEDED","description":"Monthly quota has been exceeded. You can only send or receive messages from these numbers: 16976233"}}`
	client, cleanup := newClientWithServer(t, 466, quota)
	defer cleanup()
	_, err := client.Call(context.Background(), testInstanceID, apimethod.Post("sendMessage"), map[string]any{}, nil)
	if err == nil || !strings.Contains(err.Error(), "16976233") {
		t.Errorf("quota error = %v, want GREEN-API's explanation", err)
	}

	forbidden, cleanup2 := newClientWithServer(t, http.StatusForbidden, `{"message":"Forbidden"}`)
	defer cleanup2()
	_, err = forbidden.Call(context.Background(), testInstanceID, apimethod.GetSettings, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "whatsapp_get_state") {
		t.Errorf("WhatsApp keeps its hint by default: %v", err)
	}
	forbidden.SetHints(greenapi.Hints{State: "check the instance state with max_get_state"})
	_, err = forbidden.Call(context.Background(), testInstanceID, apimethod.GetSettings, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "max_get_state") || strings.Contains(err.Error(), "whatsapp") {
		t.Errorf("messenger hint: %v", err)
	}
}

func TestErrors_TokenRedactedInBothDeleteNotificationOrders(t *testing.T) {
	const token = "0123456789abcdef0123456789abcdef0123456789abcdef01"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"bad path ` + r.URL.Path + `"}`))
	}))
	defer srv.Close()
	mgr := infrastructure.NewCredentialManager()
	mgr.AddInstance(&domain.InstanceCredentials{InstanceID: testInstanceID, APIToken: token, APIURL: srv.URL})
	client := greenapi.NewClient(mgr, monitoring.NoopMetricsProvider{}, nil)

	if err := client.AckNotification(context.Background(), testInstanceID, 42); err == nil || strings.Contains(err.Error(), token) {
		t.Errorf("documented order leaks the token: %v", err)
	}
	if err := client.DeleteNotification(context.Background(), testInstanceID, 42); err == nil || strings.Contains(err.Error(), token) {
		t.Errorf("WhatsApp order leaks the token: %v", err)
	}
}
