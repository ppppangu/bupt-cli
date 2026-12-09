package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"bupt.local/cli/internal/domain"
)

type fakeBackend struct {
	calls  []recordedCall
	onCall func(ctx context.Context, method string, params any) (any, error)
	logs   string
}

type recordedCall struct {
	method string
	params map[string]any
}

func (f *fakeBackend) Call(ctx context.Context, method string, params any, out any) error {
	var m map[string]any
	if params != nil {
		b, _ := json.Marshal(params)
		_ = json.Unmarshal(b, &m)
	}
	f.calls = append(f.calls, recordedCall{method: method, params: m})
	if f.onCall == nil {
		return nil
	}
	res, err := f.onCall(ctx, method, params)
	if err != nil {
		return err
	}
	if out != nil && res != nil {
		b, err := json.Marshal(res)
		if err != nil {
			return err
		}
		return json.Unmarshal(b, out)
	}
	return nil
}

func (f *fakeBackend) Stream(_ context.Context, _ string, _ any, _ io.Reader, out io.Writer) (map[string]any, error) {
	if f.logs != "" && out != nil {
		_, _ = io.WriteString(out, f.logs)
	}
	return map[string]any{}, nil
}

func decodeLines(t *testing.T, raw string) []rpcResponse {
	t.Helper()
	var out []rpcResponse
	for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var r rpcResponse
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatalf("invalid response line %q: %v", line, err)
		}
		out = append(out, r)
	}
	return out
}

func TestMCPHandshakeToolsListAndReadOnlyMode(t *testing.T) {
	fb := &fakeBackend{}
	srv := NewServer(Options{Version: "1.2.3", Backend: func() (Backend, error) { return fb, nil }})
	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":4,"method":"unknown/method"}`,
	}, "\n") + "\n"
	var out bytes.Buffer
	if err := srv.Serve(context.Background(), strings.NewReader(input), &out); err != nil {
		t.Fatal(err)
	}
	resps := decodeLines(t, out.String())
	if len(resps) != 4 {
		t.Fatalf("expected 4 responses (notification produces none), got %d: %s", len(resps), out.String())
	}
	initResult := resps[0].Result.(map[string]any)
	if initResult["protocolVersion"] != "2025-03-26" {
		t.Fatalf("unexpected protocolVersion: %+v", initResult)
	}
	toolsResult := resps[2].Result.(map[string]any)
	tools := toolsResult["tools"].([]any)
	if len(tools) != 10 {
		t.Fatalf("expected 10 core tools, got %d", len(tools))
	}
	if resps[3].Error == nil || resps[3].Error.Code != -32601 {
		t.Fatalf("expected -32601 for unknown method, got %+v", resps[3])
	}

	roSrv := NewServer(Options{Version: "1.2.3", ReadOnly: true, Backend: func() (Backend, error) { return fb, nil }})
	for _, tool := range roSrv.Tools() {
		if !tool.Annotations.ReadOnlyHint {
			t.Fatalf("read-only mode exposed mutating tool: %s", tool.Name)
		}
	}
	if len(roSrv.Tools()) != 7 {
		t.Fatalf("expected 7 read-only tools, got %d", len(roSrv.Tools()))
	}
}

func TestMCPToolCallsSafetyGuardRedactionAndLogTail(t *testing.T) {
	fb := &fakeBackend{
		logs: strings.Repeat("A", 100) + "TAIL_MARKER_END",
		onCall: func(_ context.Context, method string, params any) (any, error) {
			b, _ := json.Marshal(params)
			var m map[string]any
			_ = json.Unmarshal(b, &m)
			switch method {
			case "auth.status":
				return map[string]any{"gateway": "authenticated", "platform": "authenticated", "cookie": "super-secret"}, nil
			case "instance.create":
				if dry, _ := m["dry_run"].(bool); dry {
					return map[string]any{"dry_run": true, "points_per_day": "25.0"}, nil
				}
				return nil, domain.E("GUARD_COST_LIMIT_EXCEEDED", "超过全局硬护栏")
			case "job.get":
				return map[string]any{"id": "job-1", "state": "running"}, nil
			default:
				return map[string]any{"ok": true}, nil
			}
		},
	}
	srv := NewServer(Options{Version: "test", Backend: func() (Backend, error) { return fb, nil }})

	input := strings.Join([]string{
		// 1. Secret redaction in auth status
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"bupt_auth_status","arguments":{}}}`,
		// 2. Create instance defaults to dry_run=true even if omitted
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"bupt_create_instance","arguments":{"name":"gpu1","spec":"9","max_runtime":"2h"}}}`,
		// 3. Create instance with dry_run=false without max_points_per_day is rejected immediately
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"bupt_create_instance","arguments":{"name":"gpu1","spec":"9","max_runtime":"2h","dry_run":false}}}`,
		// 4. Create instance with dry_run=false surfaces controller guard error as isError=true
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"bupt_create_instance","arguments":{"name":"gpu1","spec":"9","max_runtime":"2h","dry_run":false,"max_points_per_day":"100"}}}`,
		// 5. Job logs keep bounded tail
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"bupt_job_status_and_logs","arguments":{"job_id":"job-1","max_bytes":32}}}`,
	}, "\n") + "\n"

	var out bytes.Buffer
	if err := srv.Serve(context.Background(), strings.NewReader(input), &out); err != nil {
		t.Fatal(err)
	}
	resps := decodeLines(t, out.String())
	if len(resps) != 5 {
		t.Fatalf("expected 5 responses, got %d", len(resps))
	}

	extractText := func(r rpcResponse) (string, bool) {
		m := r.Result.(map[string]any)
		isErr, _ := m["isError"].(bool)
		content := m["content"].([]any)
		first := content[0].(map[string]any)
		return first["text"].(string), isErr
	}

	// 1. cookie redacted
	t1, err1 := extractText(resps[0])
	if err1 || strings.Contains(t1, "super-secret") || !strings.Contains(t1, "[redacted]") {
		t.Fatalf("expected redacted cookie, got isError=%v text=%s", err1, t1)
	}

	// 2. dry_run defaults to true
	t2, err2 := extractText(resps[1])
	if err2 || !strings.Contains(t2, `"dry_run":true`) || !strings.Contains(t2, `"points_per_day":"25.0"`) {
		t.Fatalf("expected default dry-run quote, got isError=%v text=%s", err2, t2)
	}

	// 3. missing max_points_per_day rejected locally before RPC
	t3, err3 := extractText(resps[2])
	if !err3 || !strings.Contains(t3, "COST_AUTH_REQUIRED") {
		t.Fatalf("expected COST_AUTH_REQUIRED, got isError=%v text=%s", err3, t3)
	}

	// 4. controller guard error propagated as structured JSON error
	t4, err4 := extractText(resps[3])
	if !err4 || !strings.Contains(t4, "GUARD_COST_LIMIT_EXCEEDED") {
		t.Fatalf("expected GUARD_COST_LIMIT_EXCEEDED, got isError=%v text=%s", err4, t4)
	}

	// 5. bounded tail buffer preserves end of logs
	t5, err5 := extractText(resps[4])
	if err5 || !strings.Contains(t5, "TAIL_MARKER_END") || !strings.Contains(t5, `"logs_truncated":true`) {
		t.Fatalf("expected truncated tail with marker, got isError=%v text=%s", err5, t5)
	}
}
