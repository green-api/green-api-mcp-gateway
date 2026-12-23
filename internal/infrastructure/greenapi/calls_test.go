// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package greenapi_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func TestClient_CallJournalsUseGETWithMinutes(t *testing.T) {
	for method, fetch := range map[string]func(*testing.T) (string, string, string){
		"lastIncomingCalls": func(t *testing.T) (string, string, string) {
			var verb, path, minutes string
			client, cleanup := newClientWithHandler(t, func(w http.ResponseWriter, r *http.Request) {
				verb, path, minutes = r.Method, r.URL.Path, r.URL.Query().Get("minutes")
				_, _ = w.Write([]byte(`[]`))
			})
			defer cleanup()
			if _, err := client.LastIncomingCalls(context.Background(), testInstanceID, 30); err != nil {
				t.Fatalf("LastIncomingCalls: %v", err)
			}
			return verb, path, minutes
		},
		"lastOutgoingCalls": func(t *testing.T) (string, string, string) {
			var verb, path, minutes string
			client, cleanup := newClientWithHandler(t, func(w http.ResponseWriter, r *http.Request) {
				verb, path, minutes = r.Method, r.URL.Path, r.URL.Query().Get("minutes")
				_, _ = w.Write([]byte(`[]`))
			})
			defer cleanup()
			if _, err := client.LastOutgoingCalls(context.Background(), testInstanceID, 30); err != nil {
				t.Fatalf("LastOutgoingCalls: %v", err)
			}
			return verb, path, minutes
		},
	} {
		verb, path, minutes := fetch(t)
		if verb != http.MethodGet || !strings.Contains(path, "/"+method+"/") || minutes != "30" {
			t.Errorf("%s: got %s %s minutes=%q", method, verb, path, minutes)
		}
	}
}
