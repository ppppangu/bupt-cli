// Package mcp implements a zero-dependency stdio MCP (JSON-RPC 2.0) server
// backed by the bupt controller RPC protocol.
package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"bupt.local/cli/internal/domain"
)

const (
	defaultProtocolVersion = "2024-11-05"
	maxMessageBytes        = 4 << 20
)

// Backend is the minimal controller transport interface needed by MCP tools.
type Backend interface {
	Call(ctx context.Context, method string, params any, out any) error
	Stream(ctx context.Context, method string, params any, in io.Reader, out io.Writer) (map[string]any, error)
}

type Options struct {
	Version     string
	ReadOnly    bool
	CallTimeout time.Duration
	Backend     func() (Backend, error)
}

type ToolAnnotations struct {
	Title           string `json:"title,omitempty"`
	ReadOnlyHint    bool   `json:"readOnlyHint"`
	DestructiveHint bool   `json:"destructiveHint"`
	IdempotentHint  bool   `json:"idempotentHint"`
	OpenWorldHint   bool   `json:"openWorldHint"`
}

type Tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema map[string]any  `json:"inputSchema"`
	Annotations ToolAnnotations `json:"annotations"`
	mutating    bool
	handler     func(ctx context.Context, args map[string]any) (any, error)
}

type Server struct {
	opts      Options
	tools     []Tool
	toolByKey map[string]Tool
	writeMu   sync.Mutex
}

func NewServer(opts Options) *Server {
	if opts.Version == "" {
		opts.Version = "dev"
	}
	if opts.CallTimeout <= 0 {
		opts.CallTimeout = 2 * time.Minute
	}
	s := &Server{opts: opts, toolByKey: map[string]Tool{}}
	all := s.defineTools()
	for _, t := range all {
		if opts.ReadOnly && t.mutating {
			continue
		}
		s.tools = append(s.tools, t)
		s.toolByKey[t.Name] = t
	}
	return s
}

// Tools returns the metadata of all tools exposed by this server instance.
func (s *Server) Tools() []Tool {
	out := make([]Tool, len(s.tools))
	copy(out, s.tools)
	return out
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Serve runs the stdio JSON-RPC 2.0 loop until EOF or context cancellation.
func (s *Server) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	reader := bufio.NewReaderSize(in, 64*1024)
	for {
		if err := ctx.Err(); err != nil {
			return nil
		}
		line, err := readLineLimited(reader, maxMessageBytes)
		if err != nil {
			if errors.Is(err, io.EOF) && len(bytes.TrimSpace(line)) == 0 {
				return nil
			}
			if !errors.Is(err, io.EOF) {
				if writeErr := s.writeResponse(out, rpcResponse{
					JSONRPC: "2.0",
					ID:      json.RawMessage("null"),
					Error:   &rpcError{Code: -32700, Message: err.Error()},
				}); writeErr != nil {
					return writeErr
				}
				continue
			}
		}
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) > 0 {
			resp, hasResp := s.handleMessage(ctx, trimmed)
			if hasResp {
				if writeErr := s.writeResponse(out, resp); writeErr != nil {
					return writeErr
				}
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
	}
}

func readLineLimited(r *bufio.Reader, limit int) ([]byte, error) {
	var buf []byte
	for {
		frag, isPrefix, err := r.ReadLine()
		if len(buf)+len(frag) > limit {
			// Drain remainder of oversized line so the stream stays synchronized.
			for isPrefix && err == nil {
				_, isPrefix, err = r.ReadLine()
			}
			return nil, fmt.Errorf("request exceeds %d bytes", limit)
		}
		buf = append(buf, frag...)
		if !isPrefix || err != nil {
			return buf, err
		}
	}
}

func (s *Server) writeResponse(w io.Writer, resp rpcResponse) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(resp)
}

func (s *Server) handleMessage(ctx context.Context, raw []byte) (rpcResponse, bool) {
	var req rpcRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      json.RawMessage("null"),
			Error:   &rpcError{Code: -32700, Message: "parse error: " + err.Error()},
		}, true
	}
	isNotification := len(bytes.TrimSpace(req.ID)) == 0
	if req.JSONRPC != "" && req.JSONRPC != "2.0" {
		if isNotification {
			return rpcResponse{}, false
		}
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32600, Message: "unsupported jsonrpc version"}}, true
	}
	if req.Method == "" {
		if isNotification {
			return rpcResponse{}, false
		}
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32600, Message: "missing method"}}, true
	}

	switch req.Method {
	case "notifications/initialized", "notifications/cancelled":
		return rpcResponse{}, false
	case "initialize":
		if isNotification {
			return rpcResponse{}, false
		}
		var params struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &params)
		proto := negotiateProtocol(params.ProtocolVersion)
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": proto,
				"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
				"serverInfo":      map[string]any{"name": "bupt", "version": s.opts.Version},
				"instructions":    "北邮算力平台（bupt）MCP 工具集。计费操作（bupt_create_instance、bupt_run_job）默认 dry_run=true，请先向用户展示估价、时限、清理策略与硬护栏校验结果，征得同意后再设 dry_run=false 并提供 max_points_per_day 提交。",
			},
		}, true
	case "ping":
		if isNotification {
			return rpcResponse{}, false
		}
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}, true
	case "tools/list":
		if isNotification {
			return rpcResponse{}, false
		}
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"tools": s.tools}}, true
	case "tools/call":
		if isNotification {
			return rpcResponse{}, false
		}
		return s.handleToolCall(ctx, req), true
	default:
		if isNotification {
			return rpcResponse{}, false
		}
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32601, Message: "method not found: " + req.Method}}, true
	}
}

func negotiateProtocol(clientVersion string) string {
	switch strings.TrimSpace(clientVersion) {
	case "2024-11-05", "2025-03-26", "2025-06-18":
		return strings.TrimSpace(clientVersion)
	default:
		return defaultProtocolVersion
	}
}

func (s *Server) handleToolCall(ctx context.Context, req rpcRequest) rpcResponse {
	var params struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	}
	if len(req.Params) > 0 {
		dec := json.NewDecoder(bytes.NewReader(req.Params))
		dec.UseNumber()
		if err := dec.Decode(&params); err != nil {
			return rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32602, Message: "invalid params: " + err.Error()}}
		}
	}
	tool, ok := s.toolByKey[params.Name]
	if !ok {
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32602, Message: "unknown tool: " + params.Name}}
	}
	if params.Arguments == nil {
		params.Arguments = map[string]any{}
	}
	callCtx, cancel := context.WithTimeout(ctx, s.opts.CallTimeout)
	defer cancel()

	res, err := tool.handler(callCtx, params.Arguments)
	if err != nil {
		var de *domain.Error
		if !errors.As(err, &de) {
			de = &domain.Error{Code: "ERROR", Message: err.Error()}
		}
		text := marshalJSON(map[string]any{"error": de})
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"content": []map[string]any{{"type": "text", "text": text}},
				"isError": true,
			},
		}
	}
	text := marshalJSON(redactValue(res))
	return rpcResponse{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result: map[string]any{
			"content": []map[string]any{{"type": "text", "text": text}},
			"isError": false,
		},
	}
}

func marshalJSON(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return `{"error":{"code":"ENCODE_ERROR","message":"failed to encode tool response"}}`
	}
	return strings.TrimRight(buf.String(), "\n")
}

func sensitiveKey(k string) bool {
	k = strings.ToLower(strings.ReplaceAll(k, "-", "_"))
	for _, part := range []string{"password", "passphrase", "cookie", "token", "authorization", "private_key", "privatekey", "secret", "master_key"} {
		if strings.Contains(k, part) {
			return true
		}
	}
	return false
}

func publicTokenMetric(k string, v any) bool {
	switch k {
	case "periodTokens", "inputTokens", "outputTokens", "totalTokens", "promptTokens", "completionTokens", "max_tokens":
		switch v.(type) {
		case json.Number, float64, int, int64:
			return true
		}
	}
	return false
}

func redactValue(v any) any {
	b, err := json.Marshal(v)
	if err != nil {
		return map[string]any{"error": "output cannot be encoded"}
	}
	var parsed any
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if err := dec.Decode(&parsed); err != nil {
		return nil
	}
	var walk func(any) any
	walk = func(x any) any {
		switch m := x.(type) {
		case map[string]any:
			for k, val := range m {
				if sensitiveKey(k) && !publicTokenMetric(k, val) {
					m[k] = "[redacted]"
				} else {
					m[k] = walk(val)
				}
			}
		case []any:
			for i := range m {
				m[i] = walk(m[i])
			}
		}
		return x
	}
	return walk(parsed)
}
