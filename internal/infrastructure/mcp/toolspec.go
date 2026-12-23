// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package mcp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"

	"github.com/green-api/green-api-mcp-gateway/internal/apimethod"
	"github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

type ToolSpec struct {
	Name        string
	Title       string
	Description string
	Method      apimethod.Method
	Args        []Arg

	ReadOnly    bool
	Destructive bool

	Build       func(args map[string]any) (any, error)
	Filter      func(raw json.RawMessage, args map[string]any) (json.RawMessage, error)
	Empty       string
	AtLeastOne  bool
	AttachImage bool
	partner     bool
}

type argKind int

const (
	kindString argKind = iota
	kindInteger
	kindNumber
	kindBool
	kindYesNo
	kindStrings
	kindObject
	kindPhone
	kindBase64
)

type Arg struct {
	name     string
	field    string
	kind     argKind
	desc     string
	required bool
	query    bool
	enum     []string
	def      any
	min, max *float64
	items    map[string]any
	props    map[string]any
}

func Str(name, field, desc string) Arg {
	return Arg{name: name, field: field, kind: kindString, desc: desc}
}
func Int(name, field, desc string) Arg {
	return Arg{name: name, field: field, kind: kindInteger, desc: desc}
}
func Num(name, field, desc string) Arg {
	return Arg{name: name, field: field, kind: kindNumber, desc: desc}
}
func Bool(name, field, desc string) Arg {
	return Arg{name: name, field: field, kind: kindBool, desc: desc}
}
func YesNo(name, field, desc string) Arg {
	return Arg{name: name, field: field, kind: kindYesNo, desc: desc}
}
func Phone(name, field, desc string) Arg {
	return Arg{name: name, field: field, kind: kindPhone, desc: desc}
}
func Base64(name, desc string) Arg { return Arg{name: name, kind: kindBase64, desc: desc} }
func Strings(name, field, desc string) Arg {
	return Arg{name: name, field: field, kind: kindStrings, desc: desc}
}
func Object(name, field, desc string, props map[string]any) Arg {
	return Arg{name: name, field: field, kind: kindObject, desc: desc, props: props}
}

func (a Arg) Required() Arg { a.required = true; return a }

func (a Arg) InQuery() Arg { a.query = true; return a }

func (a Arg) OneOf(values ...string) Arg { a.enum = values; return a }

func (a Arg) Between(lo, hi float64) Arg { a.min, a.max = &lo, &hi; return a }

func (a Arg) Items(schema map[string]any) Arg { a.items = schema; return a }

func (a Arg) Default(v any) Arg { a.def = v; return a }

func (a Arg) option() mcp.ToolOption {
	opts := []mcp.PropertyOption{mcp.Description(a.desc)}
	if a.required {
		opts = append(opts, mcp.Required())
	}
	if len(a.enum) > 0 {
		opts = append(opts, mcp.Enum(a.enum...))
	}
	if a.min != nil {
		opts = append(opts, mcp.Min(*a.min))
	}
	if a.max != nil {
		opts = append(opts, mcp.Max(*a.max))
	}
	switch a.kind {
	case kindInteger:
		return mcp.WithNumber(a.name, append(opts, IntegerType)...)
	case kindNumber:
		return mcp.WithNumber(a.name, opts...)
	case kindBool, kindYesNo:
		return mcp.WithBoolean(a.name, opts...)
	case kindStrings:
		items := a.items
		if items == nil {
			items = map[string]any{"type": "string"}
		}
		return mcp.WithArray(a.name, append(opts, mcp.Items(items))...)
	case kindObject:
		if a.props != nil {
			opts = append(opts, mcp.Properties(a.props), mcp.AdditionalProperties(false))
		}
		return mcp.WithObject(a.name, opts...)
	default:
		return mcp.WithString(a.name, opts...)
	}
}

func IntegerType(schema map[string]any) { schema["type"] = "integer" }

func (a Arg) value(args map[string]any) (v any, ok bool, err error) {
	raw, present := args[a.name]
	if !present || raw == nil {
		if a.required {
			return nil, false, fmt.Errorf("%s is required", a.name)
		}
		return nil, false, nil
	}
	switch a.kind {
	case kindString, kindBase64:
		s, isString := raw.(string)
		if !isString {
			return nil, false, fmt.Errorf("%s must be a string", a.name)
		}
		if a.required && strings.TrimSpace(s) == "" {
			return nil, false, fmt.Errorf("%s must not be empty", a.name)
		}
		if len(a.enum) > 0 && !contains(a.enum, s) {
			return nil, false, fmt.Errorf("%s must be one of %s", a.name, strings.Join(a.enum, ", "))
		}
		return s, true, nil
	case kindInteger:
		n, err := ToInt(raw)
		if err != nil {
			return nil, false, fmt.Errorf("%s must be an integer", a.name)
		}
		if err := a.inRange(float64(n)); err != nil {
			return nil, false, err
		}
		return n, true, nil
	case kindNumber:
		f, isNumber := raw.(float64)
		if !isNumber {
			return nil, false, fmt.Errorf("%s must be a number", a.name)
		}
		if err := a.inRange(f); err != nil {
			return nil, false, err
		}
		return f, true, nil
	case kindBool:
		b, isBool := raw.(bool)
		if !isBool {
			return nil, false, fmt.Errorf("%s must be true or false", a.name)
		}
		return b, true, nil
	case kindYesNo:
		b, isBool := raw.(bool)
		if !isBool {
			return nil, false, fmt.Errorf("%s must be true or false", a.name)
		}
		return yesNo(b), true, nil
	case kindStrings:
		list, isList := raw.([]any)
		if !isList {
			return nil, false, fmt.Errorf("%s must be an array of strings", a.name)
		}
		out := make([]string, 0, len(list))
		for _, item := range list {
			s, isString := item.(string)
			if !isString {
				return nil, false, fmt.Errorf("%s must be an array of strings", a.name)
			}
			out = append(out, s)
		}
		if a.required && len(out) == 0 {
			return nil, false, fmt.Errorf("%s must not be empty", a.name)
		}
		return out, true, nil
	case kindObject:
		obj, isObject := raw.(map[string]any)
		if !isObject {
			return nil, false, fmt.Errorf("%s must be an object", a.name)
		}
		return obj, true, nil
	case kindPhone:
		n, err := PhoneNumber(raw)
		if err != nil {
			return nil, false, fmt.Errorf("%s: %w", a.name, err)
		}
		return n, true, nil
	}
	return nil, false, fmt.Errorf("%s: unsupported argument", a.name)
}

func (a Arg) inRange(f float64) error {
	if a.min != nil && f < *a.min {
		return fmt.Errorf("%s must be at least %v", a.name, *a.min)
	}
	if a.max != nil && f > *a.max {
		return fmt.Errorf("%s must be at most %v", a.name, *a.max)
	}
	return nil
}

func ToInt(raw any) (int64, error) {
	switch v := raw.(type) {
	case float64:
		if v != math.Trunc(v) || math.Abs(v) > 1<<53 {
			return 0, errors.New("not an integer")
		}
		return int64(v), nil
	case string:
		return strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	}
	return 0, errors.New("not an integer")
}

func PhoneNumber(raw any) (int64, error) {
	var digits string
	switch v := raw.(type) {
	case float64:
		n, err := ToInt(v)
		if err != nil || n <= 0 {
			return 0, errors.New("phone number must be digits in international format, for example 79876543210")
		}
		return n, nil
	case string:
		for _, r := range v {
			switch {
			case r >= '0' && r <= '9':
				digits += string(r)
			case r == '+' || r == ' ' || r == '-' || r == '(' || r == ')':
			default:
				return 0, errors.New("phone number must be digits in international format, for example 79876543210")
			}
		}
	default:
		return 0, errors.New("phone number must be digits in international format, for example 79876543210")
	}
	if len(digits) < 7 || len(digits) > 15 {
		return 0, errors.New("phone number must have 7 to 15 digits in international format, for example 79876543210")
	}
	return strconv.ParseInt(digits, 10, 64)
}

func (t ToolSpec) request(args map[string]any) (body map[string]any, query url.Values, err error) {
	body = map[string]any{}
	given := 0
	for _, a := range t.Args {
		v, ok, err := a.value(args)
		if err != nil {
			return nil, nil, err
		}
		if !ok {
			if a.def == nil {
				continue
			}
			v = a.def
		} else if !a.required {
			given++
		}
		if a.field == "" {
			continue
		}
		if a.query {
			if query == nil {
				query = url.Values{}
			}
			query.Set(a.field, fmt.Sprint(v))
			continue
		}
		body[a.field] = v
	}
	if t.AtLeastOne && given == 0 {
		return nil, nil, errors.New("at least one setting must be provided")
	}
	return body, query, nil
}

func (s *Server) Register(t ToolSpec) {
	s.addTool(s.tool(t), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		instanceID, err := s.ResolveInstanceID(ctx, req)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		args := req.GetArguments()
		body, query, err := t.request(args)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		var payload any
		if t.Method.Verb == apimethod.VerbPost {
			payload = body
		}
		if t.Build != nil {
			if payload, err = t.Build(args); err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
		}
		raw, err := s.api.Call(ctx, instanceID, t.Method, payload, query)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		if t.AttachImage {
			return downloadResult(ctx, s.files, raw), nil
		}
		return s.result(t, raw, args)
	})
}

func (s *Server) RegisterUpload(t ToolSpec, fileArg, filenameArg, defaultFilename string) {
	s.addTool(s.tool(t), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		instanceID, err := s.ResolveInstanceID(ctx, req)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		args := req.GetArguments()
		body, _, err := t.request(args)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		encoded, _ := args[fileArg].(string)
		data, err := DecodeBase64(encoded)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("%s: %s", fileArg, err.Error())), nil
		}
		filename := defaultFilename
		if filenameArg != "" {
			if name, _ := args[filenameArg].(string); name != "" {
				filename = name
			}
		}
		fields := make(map[string]string, len(body))
		for key, value := range body {
			fields[key] = fmt.Sprint(value)
		}
		raw, err := s.api.Upload(ctx, instanceID, t.Method, fields, filename, data)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return s.result(t, raw, args)
	})
}

func (s *Server) RegisterPartner(t ToolSpec) {
	t.partner = true
	s.addTool(s.tool(t), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := req.GetArguments()
		body, _, err := t.request(args)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		var payload any
		if t.Method.Verb == apimethod.VerbPost {
			payload = body
		}
		token, _ := args["partner_token"].(string)
		raw, err := s.api.Partner(ctx, t.Method, token, payload)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return s.result(t, raw, args)
	})
}

func PartnerTokenArg() Arg {
	return Str("partner_token", "", "Partner token (partnerToken) from GREEN-API").Required()
}

func (s *Server) tool(t ToolSpec) mcp.Tool {
	opts := []mcp.ToolOption{mcp.WithDescription(t.Description)}
	if !t.partner {
		opts = append(opts, s.InstanceArg())
	}
	for _, a := range t.Args {
		opts = append(opts, a.option())
	}
	tool := mcp.NewTool(t.Name, opts...)
	annotate(&tool, t.Title, t.ReadOnly, t.Destructive)
	return tool
}

func annotate(tool *mcp.Tool, title string, readOnly, destructive bool) {
	openWorld := !readOnly
	tool.Annotations.Title = title
	tool.Annotations.ReadOnlyHint = &readOnly
	tool.Annotations.OpenWorldHint = &openWorld
	tool.Annotations.DestructiveHint = &destructive
	if readOnly {
		idempotent := true
		tool.Annotations.IdempotentHint = &idempotent
	}
}

func ReadOnlyTool(title string) func(*mcp.Tool) {
	return func(tool *mcp.Tool) { annotate(tool, title, true, false) }
}

func ChangingTool(title string, destructive bool) func(*mcp.Tool) {
	return func(tool *mcp.Tool) { annotate(tool, title, false, destructive) }
}

func (s *Server) result(t ToolSpec, raw json.RawMessage, args map[string]any) (*mcp.CallToolResult, error) {
	if len(raw) == 0 {
		empty := t.Empty
		if empty == "" {
			empty = `{}`
		}
		return mcp.NewToolResultText(empty), nil
	}
	if t.Filter != nil {
		filtered, err := t.Filter(raw, args)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		raw = filtered
	}
	return mcp.NewToolResultText(string(raw)), nil
}

func DecodeBase64(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, ";base64,"); strings.HasPrefix(s, "data:") && i > 0 {
		s = s[i+len(";base64,"):]
	}
	data, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		if data, err = base64.RawStdEncoding.DecodeString(s); err != nil {
			return nil, errors.New("invalid base64")
		}
	}
	if len(data) == 0 {
		return nil, errors.New("the file is empty")
	}
	return data, nil
}

func (s *Server) AddTool(tool mcp.Tool, handler mcpgo.ToolHandlerFunc, opts ...func(*mcp.Tool)) {
	s.addTool(tool, handler, opts...)
}

func (s *Server) InstanceArg() mcp.ToolOption {
	hint := s.messenger.DisplayName + " instance ID from console.green-api.com. Omit it when signed in through OAuth: the signed-in instance is used"
	return mcp.WithNumber("instance_id", mcp.Description(hint), IntegerType)
}

func yesNo(v bool) string {
	if v {
		return apimethod.SettingEnabled
	}
	return apimethod.SettingDisabled
}

func contains(values []string, v string) bool {
	for _, x := range values {
		if x == v {
			return true
		}
	}
	return false
}
