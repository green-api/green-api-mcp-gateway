// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package mcp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"

	"github.com/green-api/green-api-mcp-gateway/internal/domain"
	"github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

type downloadedFile struct {
	DownloadURL string `json:"downloadUrl"`
	Note        string `json:"note,omitempty"`
}

func registerDownloadTool(s *Server) {
	s.addTool(
		mcp.NewTool("whatsapp_download_file",
			mcp.WithDescription(fmt.Sprintf(downloadFileDescription, maxInlineImageBytes>>20)),
			mcp.WithNumber("instance_id", mcp.Description(instanceIDHint)),
			mcp.WithString("chat_id", mcp.Required(), mcp.Description(downloadChatIDHint)),
			mcp.WithString("id_message", mcp.Required(), mcp.Description(downloadMessageIDHint)),
		),
		mcpgo.ToolHandlerFunc(func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			instanceID, err := resolveInstanceID(ctx, req)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			chatID, err := req.RequireString("chat_id")
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			idMessage, err := req.RequireString("id_message")
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			raw, err := s.client.CallMethod(ctx, instanceID, domain.MethodDownloadFile, map[string]string{"chatId": chatID, "idMessage": idMessage})
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			return downloadResult(ctx, s.files, raw), nil
		}),
	)
}

func downloadResult(ctx context.Context, client *http.Client, raw json.RawMessage) *mcp.CallToolResult {
	var file downloadedFile
	if err := json.Unmarshal(raw, &file); err != nil || file.DownloadURL == "" {
		return mcp.NewToolResultText(string(raw))
	}
	data, mimeType, note := fetchInlineImage(ctx, client, file.DownloadURL)
	file.Note = note
	text, err := json.Marshal(file)
	if err != nil {
		return mcp.NewToolResultText(string(raw))
	}
	if data == nil {
		return mcp.NewToolResultText(string(text))
	}
	return mcp.NewToolResultImage(string(text), base64.StdEncoding.EncodeToString(data), mimeType)
}

func fetchInlineImage(ctx context.Context, client *http.Client, url string) ([]byte, string, string) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, "", downloadPreviewFailedNote
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", downloadPreviewFailedNote
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, "", downloadPreviewFailedNote
	}

	mimeType := mediaType(resp.Header.Get("Content-Type"))
	known := inlineImageTypes[mimeType]
	if !known && mimeType != "" && mimeType != octetStreamType {
		return nil, "", ""
	}
	if resp.ContentLength > maxInlineImageBytes {
		if known {
			return nil, "", tooLargeNote()
		}
		return nil, "", ""
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxInlineImageBytes+1))
	if err != nil {
		return nil, "", downloadPreviewFailedNote
	}
	if !known {
		mimeType = mediaType(http.DetectContentType(data))
		if !inlineImageTypes[mimeType] {
			return nil, "", ""
		}
	}
	if len(data) > maxInlineImageBytes {
		return nil, "", tooLargeNote()
	}
	return data, mimeType, downloadImageAttachedNote
}

func tooLargeNote() string {
	return fmt.Sprintf(downloadImageTooLargeNote, maxInlineImageBytes>>20)
}

func mediaType(contentType string) string {
	parsed, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return ""
	}
	return parsed
}
