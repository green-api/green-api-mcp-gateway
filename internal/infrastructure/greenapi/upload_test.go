// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package greenapi_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestClient_UploadFileSendsTheRawFile(t *testing.T) {
	data := []byte("\x89PNG\r\n\x1a\nnot really a png")
	for _, c := range []struct {
		filename        string
		wantContentType string
		wantGAFilename  string
	}{
		{"photo.png", "image/png", ""},
		{"voice.unknownext", "", "voice.unknownext"},
	} {
		var verb, path, contentType, gaFilename string
		var body []byte
		client, cleanup := newClientWithHandler(t, func(w http.ResponseWriter, r *http.Request) {
			verb, path = r.Method, r.URL.Path
			contentType, gaFilename = r.Header.Get("Content-Type"), r.Header.Get("GA-Filename")
			body, _ = io.ReadAll(r.Body)
			_, _ = w.Write([]byte(`{"urlFile":"https://storage.example/file"}`))
		})
		if _, err := client.UploadFile(context.Background(), testInstanceID, c.filename, data); err != nil {
			t.Fatalf("%s: UploadFile: %v", c.filename, err)
		}
		cleanup()
		if verb != http.MethodPost || !strings.Contains(path, "/uploadFile/") {
			t.Errorf("%s: request = %s %s", c.filename, verb, path)
		}
		if !bytes.Equal(body, data) {
			t.Errorf("%s: body is not the raw file (%d bytes, starts %q)", c.filename, len(body), body[:min(len(body), 16)])
		}
		if strings.HasPrefix(contentType, "multipart/") || contentType != c.wantContentType || gaFilename != c.wantGAFilename {
			t.Errorf("%s: Content-Type %q, GA-Filename %q; want %q, %q", c.filename, contentType, gaFilename, c.wantContentType, c.wantGAFilename)
		}
	}
}
