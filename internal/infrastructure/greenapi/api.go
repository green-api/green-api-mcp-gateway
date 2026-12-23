// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package greenapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/green-api/green-api-mcp-gateway/internal/apimethod"
	"github.com/green-api/green-api-mcp-gateway/internal/domain"
	"github.com/green-api/green-api-mcp-gateway/internal/infrastructure/config"
)

type Hints struct {
	Connect string
	Auth    string
	State   string
}

func (c *Client) SetHints(h Hints) { c.hints = h }

func (c *Client) methodURL(ctx context.Context, instanceID uint64, m apimethod.Method, query url.Values, segments ...string) (string, error) {
	creds, err := c.credentialsFor(ctx, instanceID)
	if err != nil {
		return "", err
	}
	base := strings.TrimRight(creds.APIURL, "/")
	u := fmt.Sprintf("%s/waInstance%d/%s/%s", base, instanceID, m.Name, creds.APIToken)
	for _, s := range segments {
		u += "/" + s
	}
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	return u, nil
}

func (c *Client) Call(ctx context.Context, instanceID uint64, m apimethod.Method, body any, query url.Values) (json.RawMessage, error) {
	if body != nil && m.Verb != http.MethodPost {
		err := fmt.Errorf("green api %s: a body is only sent with POST, the method uses %s", m.Name, m.Verb)
		c.metrics.RecordAPIRequest(m.Name, time.Now(), err)
		return nil, err
	}
	u, err := c.methodURL(ctx, instanceID, m, query)
	if err != nil {
		c.metrics.RecordAPIRequest(m.Name, time.Now(), err)
		return nil, err
	}
	start := time.Now()
	raw, err := c.httpRequest(ctx, m.Verb, u, body)
	if err != nil {
		wrapped := fmt.Errorf("green api %s: %w", m.Name, err)
		c.metrics.RecordAPIRequest(m.Name, start, wrapped)
		return nil, wrapped
	}
	c.metrics.RecordAPIRequest(m.Name, start, nil)
	return raw, nil
}

func (c *Client) Upload(ctx context.Context, instanceID uint64, m apimethod.Method, fields map[string]string, filename string, data []byte) (json.RawMessage, error) {
	u, err := c.methodURL(ctx, instanceID, m, nil)
	if err != nil {
		c.metrics.RecordAPIRequest(m.Name, time.Now(), err)
		return nil, err
	}
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for key, value := range fields {
		if err := w.WriteField(key, value); err != nil {
			return nil, fmt.Errorf("write field %s: %w", key, err)
		}
	}
	part := textproto.MIMEHeader{}
	part.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename=%q`, filename))
	partType := mime.TypeByExtension(filepath.Ext(filename))
	if partType == "" {
		partType = "application/octet-stream"
	}
	part.Set("Content-Type", partType)
	fw, err := w.CreatePart(part)
	if err != nil {
		return nil, fmt.Errorf("create form file: %w", err)
	}
	if _, err := fw.Write(data); err != nil {
		return nil, fmt.Errorf("write file data: %w", err)
	}
	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("close multipart writer: %w", err)
	}
	req, err := newRequest(ctx, http.MethodPost, u, &buf)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	start := time.Now()
	raw, err := c.do(req)
	if err != nil {
		wrapped := fmt.Errorf("green api %s: %w", m.Name, err)
		c.metrics.RecordAPIRequest(m.Name, start, wrapped)
		return nil, wrapped
	}
	c.metrics.RecordAPIRequest(m.Name, start, nil)
	return raw, nil
}

func (c *Client) StoreFile(ctx context.Context, instanceID uint64, filename string, data []byte) (json.RawMessage, error) {
	m := apimethod.UploadFile
	u, err := c.methodURL(ctx, instanceID, m, nil)
	if err != nil {
		c.metrics.RecordAPIRequest(m.Name, time.Now(), err)
		return nil, err
	}
	req, err := newRequest(ctx, http.MethodPost, u, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if contentType := mime.TypeByExtension(filepath.Ext(filename)); contentType != "" {
		req.Header.Set("Content-Type", contentType)
	} else {
		req.Header.Set("Content-Type", "application/octet-stream")
		req.Header.Set(uploadFilenameHeader, filename)
	}
	start := time.Now()
	raw, err := c.do(req)
	if err != nil {
		wrapped := fmt.Errorf("green api %s: %w", m.Name, err)
		c.metrics.RecordAPIRequest(m.Name, start, wrapped)
		return nil, wrapped
	}
	c.metrics.RecordAPIRequest(m.Name, start, nil)
	return raw, nil
}

func (c *Client) NextNotification(ctx context.Context, instanceID uint64, timeoutSeconds int) (*domain.NotificationBody, error) {
	var query url.Values
	if timeoutSeconds > 0 {
		query = url.Values{"receiveTimeout": {strconv.Itoa(timeoutSeconds)}}
	}
	raw, err := c.Call(ctx, instanceID, apimethod.ReceiveNotification, nil, query)
	if err != nil {
		return nil, err
	}
	if raw == nil || string(raw) == "null" {
		return nil, nil //nolint:nilnil
	}
	var n domain.NotificationBody
	if err := json.Unmarshal(raw, &n); err != nil {
		return nil, fmt.Errorf("green api %s: unreadable response", apimethod.ReceiveNotification.Name)
	}
	return &n, nil
}

func (c *Client) AckNotification(ctx context.Context, instanceID uint64, receiptID int) error {
	m := apimethod.DeleteNotification
	u, err := c.methodURL(ctx, instanceID, m, nil, strconv.Itoa(receiptID))
	if err != nil {
		c.metrics.RecordAPIRequest(m.Name, time.Now(), err)
		return err
	}
	start := time.Now()
	_, err = c.httpRequest(ctx, m.Verb, u, nil)
	if err != nil {
		err = fmt.Errorf("green api %s: %w", m.Name, err)
	}
	c.metrics.RecordAPIRequest(m.Name, start, err)
	return err
}

func (c *Client) Partner(ctx context.Context, m apimethod.Method, partnerToken string, body any) (json.RawMessage, error) {
	if strings.TrimSpace(partnerToken) == "" || strings.ContainsAny(partnerToken, "/?#") {
		return nil, fmt.Errorf("partner_token is missing or malformed")
	}
	base := config.DefaultPartnerAPIURL
	if c.config != nil && c.config.GreenAPI.PartnerAPIURL != "" {
		base = c.config.GreenAPI.PartnerAPIURL
	}
	u := fmt.Sprintf("%s/partner/%s/%s", strings.TrimRight(base, "/"), m.Name, partnerToken)

	var reqBody io.Reader
	if body != nil && m.Verb == http.MethodPost {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("marshal request body: %w", err)
		}
		reqBody = bytes.NewReader(data)
	}
	req, err := newRequest(ctx, m.Verb, u, reqBody)
	if err != nil {
		return nil, err
	}
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	start := time.Now()
	resp, err := c.httpClient.Do(req)
	if err != nil {
		err = fmt.Errorf("partner %s: %w", m.Name, requestFailed(err, partnerToken))
		c.metrics.RecordAPIRequest("partner/"+m.Name, start, err)
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("partner %s: %w", m.Name, requestFailed(err, partnerToken))
	}
	if resp.StatusCode >= 400 {
		err := fmt.Errorf("partner %s: %w", m.Name, newAPIError(resp.StatusCode, data, partnerToken))
		c.metrics.RecordAPIRequest("partner/"+m.Name, start, err)
		return nil, err
	}
	c.metrics.RecordAPIRequest("partner/"+m.Name, start, nil)
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, nil
	}
	return json.RawMessage(data), nil
}
