// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package mcp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/green-api/green-api-mcp-gateway/internal/apimethod"
	"github.com/green-api/green-api-mcp-gateway/internal/domain"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure/monitoring"
	"github.com/mark3labs/mcp-go/mcp"
)

var pngSignature = []byte("\x89PNG\r\n\x1a\n")

func serveFile(t *testing.T, status int, contentType string, body []byte) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if contentType != "" {
			w.Header().Set("Content-Type", contentType)
		}
		w.WriteHeader(status)
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func downloadURLResponse(url string) json.RawMessage {
	raw, _ := json.Marshal(map[string]string{"downloadUrl": url})
	return raw
}

func resultText(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	text, ok := res.Content[0].(mcp.TextContent)
	if !ok {
		t.Fatalf("first content is %T, want text", res.Content[0])
	}
	return text.Text
}

func TestDownloadToolIsReadOnlyAndNeedsTheMessage(t *testing.T) {
	server := NewServer(infrastructure.NewCredentialManager(), nil, nil, nil, "test")
	entry, ok := server.mcp.ListTools()["whatsapp_download_file"]
	if !ok {
		t.Fatal("whatsapp_download_file is not registered")
	}
	if entry.Tool.Annotations.ReadOnlyHint == nil || !*entry.Tool.Annotations.ReadOnlyHint {
		t.Error("whatsapp_download_file must be read-only")
	}
	required := entry.Tool.InputSchema.Required
	if !slices.Contains(required, "chat_id") || !slices.Contains(required, "id_message") || slices.Contains(required, "instance_id") {
		t.Errorf("required = %v, want chat_id and id_message only", required)
	}
}

func TestDownloadResultAttachesSmallImage(t *testing.T) {
	body := append(append([]byte{}, pngSignature...), bytes.Repeat([]byte{1}, 100)...)
	srv := serveFile(t, http.StatusOK, "image/png", body)
	res := downloadResult(context.Background(), srv.Client(), downloadURLResponse(srv.URL+"/photo.png"))

	if len(res.Content) != 2 {
		t.Fatalf("got %d contents, want text and image", len(res.Content))
	}
	if text := resultText(t, res); !strings.Contains(text, srv.URL+"/photo.png") || !strings.Contains(text, downloadImageAttachedNote) {
		t.Errorf("text = %s", text)
	}
	image, ok := res.Content[1].(mcp.ImageContent)
	if !ok {
		t.Fatalf("second content is %T, want image", res.Content[1])
	}
	data, err := base64.StdEncoding.DecodeString(image.Data)
	if err != nil || !bytes.Equal(data, body) || image.MIMEType != "image/png" {
		t.Errorf("image = %s, %d bytes, want the original png", image.MIMEType, len(data))
	}
}

func TestDownloadResultRecognisesImageServedAsOctetStream(t *testing.T) {
	body := append(append([]byte{}, pngSignature...), bytes.Repeat([]byte{1}, 100)...)
	srv := serveFile(t, http.StatusOK, octetStreamType, body)
	res := downloadResult(context.Background(), srv.Client(), downloadURLResponse(srv.URL+"/file"))

	if len(res.Content) != 2 {
		t.Fatalf("got %d contents, want text and image", len(res.Content))
	}
	if image := res.Content[1].(mcp.ImageContent); image.MIMEType != "image/png" {
		t.Errorf("mime type = %s, want image/png", image.MIMEType)
	}
}

func TestDownloadResultOnlyLinksLargeImage(t *testing.T) {
	body := bytes.Repeat([]byte{1}, maxInlineImageBytes+10)
	srv := serveFile(t, http.StatusOK, "image/jpeg", body)
	res := downloadResult(context.Background(), srv.Client(), downloadURLResponse(srv.URL+"/big.jpg"))

	if len(res.Content) != 1 {
		t.Fatalf("got %d contents, want the link only", len(res.Content))
	}
	if text := resultText(t, res); !strings.Contains(text, tooLargeNote()) {
		t.Errorf("text = %s, want the size note", text)
	}
}

func TestDownloadResultOnlyLinksOtherFiles(t *testing.T) {
	srv := serveFile(t, http.StatusOK, "application/pdf", []byte("%PDF-1.7"))
	res := downloadResult(context.Background(), srv.Client(), downloadURLResponse(srv.URL+"/doc.pdf"))

	if len(res.Content) != 1 {
		t.Fatalf("got %d contents, want the link only", len(res.Content))
	}
	var file downloadedFile
	if err := json.Unmarshal([]byte(resultText(t, res)), &file); err != nil || file.DownloadURL != srv.URL+"/doc.pdf" || file.Note != "" {
		t.Errorf("result = %+v, want the link without a note", file)
	}
}

func TestDownloadResultKeepsLinkWhenFileCannotBeLoaded(t *testing.T) {
	srv := serveFile(t, http.StatusNotFound, "text/plain", []byte("gone"))
	res := downloadResult(context.Background(), srv.Client(), downloadURLResponse(srv.URL+"/photo.jpg"))

	if len(res.Content) != 1 {
		t.Fatalf("got %d contents, want the link only", len(res.Content))
	}
	if text := resultText(t, res); !strings.Contains(text, srv.URL+"/photo.jpg") || !strings.Contains(text, downloadPreviewFailedNote) {
		t.Errorf("text = %s", text)
	}
}

func TestDownloadRefusesPrivateAddresses(t *testing.T) {
	body := append(append([]byte{}, pngSignature...), bytes.Repeat([]byte{1}, 100)...)
	srv := serveFile(t, http.StatusOK, "image/png", body)
	server := NewServer(infrastructure.NewCredentialManager(), nil, nil, nil, "test")
	res := downloadResult(context.Background(), server.files, downloadURLResponse(srv.URL+"/photo.png"))

	if len(res.Content) != 1 {
		t.Fatalf("got %d contents, want the link only", len(res.Content))
	}
	if text := resultText(t, res); !strings.Contains(text, srv.URL+"/photo.png") || !strings.Contains(text, downloadPreviewFailedNote) {
		t.Errorf("text = %s", text)
	}
}

func TestDownloadResultPassesUnexpectedResponsesThrough(t *testing.T) {
	raw := json.RawMessage(`{"message":"file not found"}`)
	res := downloadResult(context.Background(), http.DefaultClient, raw)
	if len(res.Content) != 1 || resultText(t, res) != string(raw) {
		t.Errorf("result = %v, want the API response unchanged", res.Content)
	}
}

type fakeMessengerAPI struct{ answer string }

func (f fakeMessengerAPI) Call(context.Context, uint64, apimethod.Method, any, url.Values) (json.RawMessage, error) {
	return json.RawMessage(f.answer), nil
}

func (fakeMessengerAPI) Upload(context.Context, uint64, apimethod.Method, map[string]string, string, []byte) (json.RawMessage, error) {
	return nil, nil
}

func (fakeMessengerAPI) StoreFile(context.Context, uint64, string, []byte) (json.RawMessage, error) {
	return nil, nil
}

func (fakeMessengerAPI) Partner(context.Context, apimethod.Method, string, any) (json.RawMessage, error) {
	return nil, nil
}

func (fakeMessengerAPI) NextNotification(context.Context, uint64, int) (*domain.NotificationBody, error) {
	return nil, nil
}

func (fakeMessengerAPI) AckNotification(context.Context, uint64, int) error { return nil }

func (fakeMessengerAPI) GetStateInstance(context.Context, uint64) (*domain.StateInstanceResponse, error) {
	return nil, nil
}

func TestAttachImageOnMessengerTools(t *testing.T) {
	body := append(append([]byte{}, pngSignature...), bytes.Repeat([]byte{1}, 100)...)
	srv := serveFile(t, http.StatusOK, "image/png", body)
	m := Messenger{ID: "test", DisplayName: "Test", ServerName: "test", ToolPrefix: "test_", Register: func(s *Server) {
		for name, attach := range map[string]bool{"test_download_file": true, "test_get_link": false} {
			s.Register(ToolSpec{Name: name, Title: name, Description: name, Method: apimethod.Post("downloadFile"), ReadOnly: true, AttachImage: attach})
		}
	}}
	answer := string(downloadURLResponse(srv.URL + "/photo.png"))
	server := NewServer(infrastructure.NewCredentialManager(), nil, monitoring.NoopMetricsProvider{}, nil, "test", WithMessenger(m, fakeMessengerAPI{answer: answer}))
	server.files = srv.Client()
	call := func(name string) *mcp.CallToolResult {
		t.Helper()
		req := mcp.CallToolRequest{}
		req.Params.Name = name
		req.Params.Arguments = map[string]any{"instance_id": float64(1101000001)}
		res, err := server.mcp.GetTool(name).Handler(context.Background(), req)
		if err != nil || res.IsError {
			t.Fatalf("%s: %v %+v", name, err, res)
		}
		return res
	}

	res := call("test_download_file")
	if len(res.Content) != 2 {
		t.Fatalf("got %d contents, want text and image", len(res.Content))
	}
	if image, ok := res.Content[1].(mcp.ImageContent); !ok || image.MIMEType != "image/png" {
		t.Errorf("second content is %+v, want the png", res.Content[1])
	}
	if res := call("test_get_link"); len(res.Content) != 1 || resultText(t, res) != answer {
		t.Errorf("a tool without AttachImage changed the answer: %+v", res.Content)
	}
}
