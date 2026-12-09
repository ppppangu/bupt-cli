package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSkillPrintFormatsAndJSON(t *testing.T) {
	opts, out, diag := testOptions(t, &fakeBackend{})
	opts.Version = "1.2.3"
	if code := executeTest(t, opts, "skill", "print"); code != 0 || diag.Len() != 0 {
		t.Fatalf("skill print failed: %d %s", code, diag.String())
	}
	if !strings.HasPrefix(out.String(), "---\nname: bupt\n") || !strings.Contains(out.String(), "bupt 1.2.3") || !strings.Contains(out.String(), "bupt help --agent") || !strings.Contains(out.String(), "--wait-change 15s") {
		t.Fatalf("unexpected skill markdown:\n%s", out.String())
	}

	out.Reset()
	if code := executeTest(t, opts, "skill", "print", "--format", "agents"); code != 0 || diag.Len() != 0 {
		t.Fatalf("skill print agents failed: %d %s", code, diag.String())
	}
	if !strings.HasPrefix(out.String(), skillBlockStart+"\n") || !strings.HasSuffix(out.String(), skillBlockEnd+"\n") {
		t.Fatalf("unexpected agents block:\n%s", out.String())
	}

	out.Reset()
	if code := executeTest(t, opts, "skill", "print", "--format", "skill", "--json"); code != 0 || diag.Len() != 0 {
		t.Fatalf("skill print json failed: %d %s", code, diag.String())
	}
	var payload struct {
		Format  string `json:"format"`
		Version string `json:"version"`
		Content string `json:"content"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Format != "skill" || payload.Version != "1.2.3" || !strings.Contains(payload.Content, "name: bupt") {
		t.Fatalf("unexpected json payload: %+v", payload)
	}

	diag.Reset()
	if code := executeTest(t, opts, "skill", "print", "--format", "unknown"); code != 2 {
		t.Fatalf("expected usage error for invalid format, got %d %s", code, diag.String())
	}
}

func TestSkillInstallProjectGlobalIdempotentAndSafe(t *testing.T) {
	projectDir := t.TempDir()
	homeDir := t.TempDir()

	opts, out, diag := testOptions(t, &fakeBackend{})
	opts.Version = "1.0.0"
	opts.ConfigOptions.WorkDir = projectDir
	opts.ConfigOptions.HomeDir = homeDir

	// Dry-run does not write any files.
	if code := executeTest(t, opts, "skill", "install", "--all", "--dry-run", "--json"); code != 0 || diag.Len() != 0 {
		t.Fatalf("dry-run failed: %d %s", code, diag.String())
	}
	if _, err := os.Stat(filepath.Join(projectDir, "AGENTS.md")); !os.IsNotExist(err) {
		t.Fatalf("dry-run should not create AGENTS.md, got err=%v", err)
	}

	// Pre-populate AGENTS.md with user notes before installing.
	agentsPath := filepath.Join(projectDir, "AGENTS.md")
	if err := os.WriteFile(agentsPath, []byte("# My Project Rules\n\nKeep tests green.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Default install targets project directory only.
	out.Reset()
	if code := executeTest(t, opts, "skill", "install", "--all", "--json"); code != 0 || diag.Len() != 0 {
		t.Fatalf("project install failed: %d %s", code, diag.String())
	}
	for _, p := range []string{
		filepath.Join(projectDir, ".claude", "skills", "bupt", "SKILL.md"),
		filepath.Join(projectDir, ".agents", "skills", "bupt", "SKILL.md"),
		agentsPath,
	} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("expected %s to exist: %v", p, err)
		}
	}
	// Home directory must remain untouched in default project mode.
	if _, err := os.Stat(filepath.Join(homeDir, ".claude", "skills", "bupt", "SKILL.md")); !os.IsNotExist(err) {
		t.Fatalf("project install should not write home dir")
	}
	agentsBytes, err := os.ReadFile(agentsPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(agentsBytes), "# My Project Rules") || !strings.Contains(string(agentsBytes), "bupt 1.0.0") {
		t.Fatalf("AGENTS.md lost user content or missing bupt block:\n%s", string(agentsBytes))
	}

	// Re-running with same version is unchanged.
	out.Reset()
	if code := executeTest(t, opts, "skill", "install", "--all", "--json"); code != 0 || diag.Len() != 0 {
		t.Fatalf("idempotent install failed: %d %s", code, diag.String())
	}
	var resp struct {
		Scope     string               `json:"scope"`
		Installed []skillInstallResult `json:"installed"`
	}
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Scope != "project" || len(resp.Installed) != 3 {
		t.Fatalf("unexpected response: %+v", resp)
	}
	for _, r := range resp.Installed {
		if r.Action != "unchanged" {
			t.Fatalf("expected unchanged on second run, got %+v", r)
		}
	}

	// Upgrading version updates managed block cleanly while preserving trailing user text.
	if err := os.WriteFile(agentsPath, append(agentsBytes, []byte("\n## Footer\nKeep me.\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	opts.Version = "2.0.0"
	out.Reset()
	if code := executeTest(t, opts, "skill", "install", "--claude", "--codex", "--json"); code != 0 || diag.Len() != 0 {
		t.Fatalf("upgrade install failed: %d %s", code, diag.String())
	}
	updatedAgents, err := os.ReadFile(agentsPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(updatedAgents)
	if !strings.Contains(text, "# My Project Rules") || !strings.Contains(text, "bupt 2.0.0") || strings.Contains(text, "bupt 1.0.0") || !strings.Contains(text, "## Footer\nKeep me.") {
		t.Fatalf("upgrade did not cleanly replace only managed block:\n%s", text)
	}

	// --global installs into home directory.
	out.Reset()
	if code := executeTest(t, opts, "skill", "install", "--all", "--global", "--json"); code != 0 || diag.Len() != 0 {
		t.Fatalf("global install failed: %d %s", code, diag.String())
	}
	for _, p := range []string{
		filepath.Join(homeDir, ".claude", "skills", "bupt", "SKILL.md"),
		filepath.Join(homeDir, ".codex", "AGENTS.md"),
		filepath.Join(homeDir, ".agents", "skills", "bupt", "SKILL.md"),
	} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("expected global file %s to exist: %v", p, err)
		}
	}
}

func TestSkillInstallSafetyAndValidation(t *testing.T) {
	dir := t.TempDir()
	opts, _, diag := testOptions(t, &fakeBackend{})
	opts.ConfigOptions.WorkDir = dir

	// Missing target flag -> usage error.
	if code := executeTest(t, opts, "skill", "install"); code != 2 {
		t.Fatalf("expected exit 2 without target flags, got %d %s", code, diag.String())
	}
	// Mutually exclusive --global and --project / --dir -> usage error.
	diag.Reset()
	if code := executeTest(t, opts, "skill", "install", "--claude", "--global", "--project"); code != 2 {
		t.Fatalf("expected exit 2 for --global --project, got %d", code)
	}
	diag.Reset()
	if code := executeTest(t, opts, "skill", "install", "--claude", "--global", "--dir", dir); code != 2 {
		t.Fatalf("expected exit 2 for --global --dir, got %d", code)
	}

	// Existing unmanaged SKILL.md is protected unless --force is passed.
	customDir := t.TempDir()
	claudeSkill := filepath.Join(customDir, ".claude", "skills", "bupt", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(claudeSkill), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(claudeSkill, []byte("# Hand-written skill\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	diag.Reset()
	if code := executeTest(t, opts, "skill", "install", "--claude", "--dir", customDir, "--json"); code != 1 || !strings.Contains(diag.String(), "SKILL_FILE_EXISTS") {
		t.Fatalf("expected SKILL_FILE_EXISTS, got code=%d diag=%s", code, diag.String())
	}
	diag.Reset()
	if code := executeTest(t, opts, "skill", "install", "--claude", "--dir", customDir, "--force", "--json"); code != 0 || diag.Len() != 0 {
		t.Fatalf("expected --force overwrite to succeed, got code=%d diag=%s", code, diag.String())
	}

	// Corrupt AGENTS.md markers are rejected safely.
	agentsPath := filepath.Join(customDir, "AGENTS.md")
	if err := os.WriteFile(agentsPath, []byte(skillBlockStart+"\nmissing end\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	diag.Reset()
	if code := executeTest(t, opts, "skill", "install", "--codex", "--dir", customDir, "--json"); code != 1 || !strings.Contains(diag.String(), "SKILL_MARKER_CORRUPT") {
		t.Fatalf("expected SKILL_MARKER_CORRUPT, got code=%d diag=%s", code, diag.String())
	}

	// Symlink target is rejected safely.
	symDir := t.TempDir()
	targetFile := filepath.Join(symDir, "real.md")
	_ = os.WriteFile(targetFile, []byte("secret"), 0o600)
	_ = os.Symlink(targetFile, filepath.Join(symDir, "AGENTS.md"))
	diag.Reset()
	if code := executeTest(t, opts, "skill", "install", "--codex", "--dir", symDir, "--json"); code != 1 || !strings.Contains(diag.String(), "UNSAFE_PATH") {
		t.Fatalf("expected UNSAFE_PATH for symlink, got code=%d diag=%s", code, diag.String())
	}
}
