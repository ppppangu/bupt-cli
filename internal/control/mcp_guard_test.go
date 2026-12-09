package control_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"

	"bupt.local/cli/internal/config"
	"bupt.local/cli/internal/control"
	"bupt.local/cli/internal/domain"
	"bupt.local/cli/internal/mcp"
	"bupt.local/cli/internal/state"
)

type controllerMCPBackend struct {
	ctrl    *control.Controller
	profile string
}

func (b *controllerMCPBackend) Call(ctx context.Context, method string, params any, out any) error {
	raw, err := json.Marshal(params)
	if err != nil {
		return err
	}
	p, err := control.Decode(raw)
	if err != nil {
		return err
	}
	res, err := b.ctrl.Handle(ctx, domain.RPCRequest{Profile: b.profile, Method: method, Params: raw}, p)
	if err != nil {
		return err
	}
	if out != nil && res != nil {
		enc, err := json.Marshal(res)
		if err != nil {
			return err
		}
		return json.Unmarshal(enc, out)
	}
	return nil
}

func (b *controllerMCPBackend) Stream(_ context.Context, _ string, _ any, _ io.Reader, _ io.Writer) (map[string]any, error) {
	return map[string]any{}, nil
}

type memVault struct{ data map[string][]byte }

func (v *memVault) Get(name string, out any) error {
	b, ok := v.data[name]
	if !ok {
		return domain.E("NOT_FOUND", name)
	}
	return json.Unmarshal(b, out)
}
func (v *memVault) Put(name string, value any) error {
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	v.data[name] = b
	return nil
}
func (v *memVault) Delete(name string) error { delete(v.data, name); return nil }

type stubPlatform struct {
	domain.PlatformAPI
	price string
}

func (s *stubPlatform) Sync(context.Context) (domain.Snapshot, error) {
	return domain.Snapshot{Identity: domain.Identity{UID: "7", Username: "student", Email: "student@example.edu"}}, nil
}
func (s *stubPlatform) Spec(context.Context, domain.ID) (domain.Spec, error) {
	return domain.Spec{ID: "9", Options: map[string]any{"resourceConstraints": `{"900":{"role":"workStation","constraints":[{"type":"CPU","value":"2","options":"2,4"}]}}`}}, nil
}
func (s *stubPlatform) Estimate(context.Context, domain.ID, map[string]any) (map[string]any, error) {
	return map[string]any{"points_per_day": s.price}, nil
}
func (s *stubPlatform) Close() error { return nil }

func TestMCPEndToEndEnforcesControllerAgentGuard(t *testing.T) {
	dir := t.TempDir()
	_ = os.Chmod(dir, 0o700)
	store, err := state.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	allowAutoRenew := false
	cfg := &config.Config{
		Selected: "bupt",
		Profiles: map[string]domain.Profile{"bupt": {Name: "bupt", PlatformURL: "https://example.invalid"}},
		Policy:   domain.RunPolicy{Cleanup: "release", StopGrace: "60s"},
		AgentGuard: domain.AgentGuard{
			MaxPointsPerDay: "20",
			MaxRuntime:      "2h",
			AllowAutoRenew:  &allowAutoRenew,
		},
	}
	ctrl, err := control.New(control.Options{
		Config: cfg,
		Store:  store,
		Vault:  &memVault{data: map[string][]byte{}},
		Factory: func(domain.Profile, domain.SecretStore) (domain.PlatformAPI, error) {
			return &stubPlatform{price: "35.0"}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer ctrl.Close()

	backend := &controllerMCPBackend{ctrl: ctrl, profile: "bupt"}
	srv := mcp.NewServer(mcp.Options{
		Version: "test",
		Backend: func() (mcp.Backend, error) { return backend, nil },
	})

	requests := strings.Join([]string{
		// 1. Default dry-run quote succeeds and surfaces guard.allowed=false + violations
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"bupt_create_instance","arguments":{"name":"gpu-a","spec":"9","max_runtime":"4h"}}}`,
		// 2. Non-dry-run submission over cost guard is hard-rejected by controller even with huge max_points_per_day
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"bupt_create_instance","arguments":{"name":"gpu-a","spec":"9","max_runtime":"1h","dry_run":false,"max_points_per_day":"999"}}}`,
		// 3. Non-dry-run submission over runtime guard is hard-rejected by controller
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"bupt_create_instance","arguments":{"name":"gpu-a","spec":"9","max_runtime":"3h","dry_run":false,"max_points_per_day":"999"}}}`,
	}, "\n") + "\n"

	var out bytes.Buffer
	if err := srv.Serve(context.Background(), strings.NewReader(requests), &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 JSON-RPC responses, got %d:\n%s", len(lines), out.String())
	}
	if strings.Contains(lines[0], `"isError":true`) || !strings.Contains(lines[0], `GUARD_COST_LIMIT_EXCEEDED`) || !strings.Contains(lines[0], `GUARD_RUNTIME_LIMIT_EXCEEDED`) {
		t.Fatalf("expected dry-run quote with both guard violations, got:\n%s", lines[0])
	}
	if !strings.Contains(lines[1], `"isError":true`) || !strings.Contains(lines[1], `GUARD_COST_LIMIT_EXCEEDED`) {
		t.Fatalf("expected controller cost guard block, got:\n%s", lines[1])
	}
	if !strings.Contains(lines[2], `"isError":true`) || !strings.Contains(lines[2], `GUARD_RUNTIME_LIMIT_EXCEEDED`) {
		t.Fatalf("expected controller runtime guard block, got:\n%s", lines[2])
	}
}
