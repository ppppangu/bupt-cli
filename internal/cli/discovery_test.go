package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestProgressiveHelpExposesAdvancedFlagsOnDemand(t *testing.T) {
	opts, out, errout := testOptions(t, &fakeBackend{})
	for _, test := range []struct {
		args       []string
		want, omit string
	}{
		{nil, "打开交互工作台", "admin"},
		{nil, "login", "  up "},
		{[]string{"help", "access"}, "logout", ""},
		{[]string{"logout", "--help"}, "--force", ""},
		{[]string{"--help"}, "help COMMAND", "--controller"},
		{[]string{"help", "compute"}, "instance", "admin"},
		{[]string{"compute", "instance", "create", "--help"}, "--max-runtime", "--constraints"},
		{[]string{"help", "compute", "instance", "create", "--all"}, "--constraints", ""},
		{[]string{"help", "compute", "catalog", "--all"}, "--cached", ""},
		{[]string{"help", "--all"}, "compute instance delete", "compute run"},
	} {
		out.Reset()
		if code := executeTest(t, opts, test.args...); code != 0 || !strings.Contains(out.String(), test.want) || test.omit != "" && strings.Contains(out.String(), test.omit) {
			t.Fatal(test, code, out.String(), errout.String())
		}
	}
}
func TestBareObjectDispatchAndNonTTYContracts(t *testing.T) {
	b := &fakeBackend{}
	opts, out, errout := testOptions(t, b)
	for noun, method := range map[string]string{"compute instance": "instance.list", "compute catalog": "resources.overview", "compute storage": "data.config", "compute job": "job.list", "auth": "auth.status"} {
		args := append(strings.Fields(noun), "--json")
		if code := executeTest(t, opts, args...); code != 0 || b.calls[len(b.calls)-1].method != method {
			t.Fatal(noun, code, errout.String())
		}
	}
	out.Reset()
	before := len(b.calls)
	if code := executeTest(t, opts); code != 0 || len(b.calls) != before || !strings.Contains(out.String(), "按用途浏览") {
		t.Fatal(code, out.String())
	}
	if code := executeTest(t, opts, "tui", "--json"); code != 2 || len(b.calls) != before {
		t.Fatal("formatted TUI opened a connection")
	}
}

func TestHelpAgentCatalogCoversRealCommandsAndSafetyMetadata(t *testing.T) {
	opts, out, errout := testOptions(t, &fakeBackend{})
	if code := executeTest(t, opts, "help", "--agent"); code != 0 || errout.Len() != 0 {
		t.Fatalf("code=%d err=%s out=%s", code, errout.String(), out.String())
	}
	var catalog agentHelpCatalog
	if err := json.Unmarshal(out.Bytes(), &catalog); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out.String())
	}
	if catalog.SchemaVersion != 1 || len(catalog.Commands) != len(curatedAgentCommands) {
		t.Fatalf("catalog resolved %d/%d curated commands; every curated command must exist in root", len(catalog.Commands), len(curatedAgentCommands))
	}
	// Verify every curated command's keyFlags actually exist on the real Cobra command.
	root := NewRoot(opts)
	for _, spec := range curatedAgentCommands {
		args := strings.Fields(strings.TrimPrefix(spec.path, root.Name()+" "))
		cmd, remaining, err := root.Find(args)
		if err != nil || len(remaining) > 0 || cmd == root {
			t.Fatalf("curated path %q not found in root: err=%v remaining=%v", spec.path, err, remaining)
		}
		for _, flagName := range spec.keyFlags {
			if cmd.Flags().Lookup(flagName) == nil && root.PersistentFlags().Lookup(flagName) == nil {
				t.Fatalf("curated command %q lists unknown flag %q", spec.path, flagName)
			}
		}
	}
	// Verify curated catalog omits admin/remote/scheduler noise and marks cost-bearing commands accurately.
	seen := map[string]agentCommandEntry{}
	for _, c := range catalog.Commands {
		if strings.Contains(c.Path, " admin") || strings.Contains(c.Path, " remote") || strings.Contains(c.Path, " scheduler") {
			t.Fatalf("unexpected noise command in agent catalog: %s", c.Path)
		}
		seen[c.Path] = c
	}
	create := seen["bupt compute instance create"]
	if !create.Safety.Mutating || !create.Safety.CostBearing || !create.Safety.SupportsDryRun || !create.Safety.RequiresConfirm || create.Safety.Destructive {
		t.Fatalf("unexpected create safety: %+v", create.Safety)
	}
	del := seen["bupt compute instance delete"]
	if !del.Safety.Destructive || !del.Safety.RequiresConfirm {
		t.Fatalf("unexpected delete safety: %+v", del.Safety)
	}
	usageCmd := seen["bupt usage"]
	if usageCmd.Safety.Mutating || usageCmd.Safety.CostBearing {
		t.Fatalf("expected bupt usage to be read-only: %+v", usageCmd.Safety)
	}

	// Single command JSON help includes safety metadata while preserving backwards-compatible keys.
	out.Reset()
	errout.Reset()
	if code := executeTest(t, opts, "help", "compute", "instance", "create", "--json"); code != 0 || errout.Len() != 0 {
		t.Fatalf("single help json failed: code=%d err=%s", code, errout.String())
	}
	var detail struct {
		Path   string        `json:"path"`
		Safety commandSafety `json:"safety"`
		Flags  []any         `json:"flags"`
	}
	if err := json.Unmarshal(out.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	if detail.Path != "bupt compute instance create" || !detail.Safety.CostBearing || !detail.Safety.SupportsDryRun || len(detail.Flags) == 0 {
		t.Fatalf("unexpected single command help: %+v", detail)
	}

	// --output table works for human inspection.
	out.Reset()
	if code := executeTest(t, opts, "help", "--agent", "--output", "table"); code != 0 || !strings.Contains(out.String(), "bupt compute instance create") {
		t.Fatalf("table mode failed: code=%d out=%s", code, out.String())
	}

	// --agent and --all are mutually exclusive.
	out.Reset()
	errout.Reset()
	if code := executeTest(t, opts, "help", "--all", "--agent"); code != 2 {
		t.Fatalf("expected usage error for --all --agent, got %d %s", code, errout.String())
	}
}
