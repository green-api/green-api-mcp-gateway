// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package greenapi

import (
	"bytes"
	"context"
	"encoding/json"
	"mime"
	"net/http"
	"path/filepath"
)

const uploadFilenameHeader = "GA-Filename"

func (c *Client) rawUpload(ctx context.Context, endpoint, filename string, data []byte) (json.RawMessage, error) {
	req, err := newRequest(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if contentType := mime.TypeByExtension(filepath.Ext(filename)); contentType != "" {
		req.Header.Set("Content-Type", contentType)
	} else {
		req.Header.Set(uploadFilenameHeader, filename)
	}

	return c.do(req)
}
