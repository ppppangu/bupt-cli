package cli

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestMCPCommandListToolsAndStdioRoundTrip(t *testing.T) {
	b := &fakeBackend{call: func(_ context.Context, method string, _ map[string]any) (any, error) {
		if method == "auth.status" {
			return map[string]any{"gateway": "authenticated", "platform": "authenticated"}, nil
		}
		return map[string]any{}, nil
	}}
	opts, out, diag := testOptions(t, b)
	opts.Version = "1.5.0"

	// --list-tools --json
	if code := executeTest(t, opts, "mcp", "--list-tools", "--json"); code != 0 || diag.Len() != 0 {
		t.Fatalf("list-tools failed: code=%d diag=%s", code, diag.String())
	}
	var listed struct {
		ReadOnly bool  `json:"read_only"`
		Tools    []any `json:"tools"`
	}
	if err := json.Unmarshal(out.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if listed.ReadOnly || len(listed.Tools) != 10 {
		t.Fatalf("unexpected listed tools: %+v", listed)
	}

	// --read-only --list-tools --json
	out.Reset()
	if code := executeTest(t, opts, "mcp", "--read-only", "--list-tools", "--json"); code != 0 || diag.Len() != 0 {
		t.Fatalf("read-only list-tools failed: code=%d diag=%s", code, diag.String())
	}
	listed = struct {
		ReadOnly bool  `json:"read_only"`
		Tools    []any `json:"tools"`
	}{}
	if err := json.Unmarshal(out.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if !listed.ReadOnly || len(listed.Tools) != 7 {
		t.Fatalf("unexpected read-only listed tools: %+v", listed)
	}

	// stdio mode rejects --json and --dry-run
	diag.Reset()
	if code := executeTest(t, opts, "mcp", "--json"); code != 2 {
		t.Fatalf("expected usage error for mcp --json, got %d %s", code, diag.String())
	}
	diag.Reset()
	if code := executeTest(t, opts, "mcp", "--dry-run"); code != 2 {
		t.Fatalf("expected usage error for mcp --dry-run, got %d %s", code, diag.String())
	}

	// Full stdio JSON-RPC round-trip through bupt mcp
	out.Reset()
	diag.Reset()
	opts.In = strings.NewReader(
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}` + "\n" +
			`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"bupt_auth_status","arguments":{}}}` + "\n",
	)
	if code := executeTest(t, opts, "mcp"); code != 0 || diag.Len() != 0 {
		t.Fatalf("mcp stdio failed: code=%d diag=%s out=%s", code, diag.String(), out.String())
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], `"version":"1.5.0"`) || !strings.Contains(lines[1], "authenticated") {
		t.Fatalf("unexpected stdio output:\n%s", out.String())
	}
}
