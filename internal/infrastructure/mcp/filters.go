// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package mcp

import (
	"encoding/json"
	"errors"

	"github.com/mark3labs/mcp-go/mcp"
)

var errUnreadableResponse = errors.New("could not read the answer returned by GREEN-API")

func RemoveKeys(raw json.RawMessage, keys ...string) (json.RawMessage, error) {
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, errUnreadableResponse
	}
	drop := make(map[string]bool, len(keys))
	for _, k := range keys {
		drop[k] = true
	}
	return json.Marshal(prune(doc, drop))
}

func prune(v any, drop map[string]bool) any {
	switch node := v.(type) {
	case map[string]any:
		for k, child := range node {
			if drop[k] {
				delete(node, k)
				continue
			}
			node[k] = prune(child, drop)
		}
	case []any:
		for i, child := range node {
			node[i] = prune(child, drop)
		}
	}
	return v
}

func firstItems(raw json.RawMessage, n int) (json.RawMessage, error) {
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return raw, nil //nolint:nilerr
	}
	if len(items) <= n {
		return raw, nil
	}
	return json.Marshal(items[:n])
}

func CountArg(args map[string]any, name string, fallback, upper int) int {
	n, err := ToInt(args[name])
	if err != nil || n < 1 {
		return fallback
	}
	if n > int64(upper) {
		return upper
	}
	return int(n)
}

func Dropping(keys ...string) func(json.RawMessage, map[string]any) (json.RawMessage, error) {
	return func(raw json.RawMessage, _ map[string]any) (json.RawMessage, error) {
		return RemoveKeys(raw, keys...)
	}
}

func LimitedBy(name string, fallback, upper int) func(json.RawMessage, map[string]any) (json.RawMessage, error) {
	return func(raw json.RawMessage, args map[string]any) (json.RawMessage, error) {
		return firstItems(raw, CountArg(args, name, fallback, upper))
	}
}

func ListWithoutThumbnails(name string, fallback, upper int) func(json.RawMessage, map[string]any) (json.RawMessage, error) {
	return func(raw json.RawMessage, args map[string]any) (json.RawMessage, error) {
		raw, err := firstItems(raw, CountArg(args, name, fallback, upper))
		if err != nil {
			return nil, err
		}
		return RemoveKeys(raw, ThumbnailKeys...)
	}
}

var ThumbnailKeys = []string{"jpegThumbnail"}

func JSONResult(v any) (*mcp.CallToolResult, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return mcp.NewToolResultText(string(data)), nil
}
