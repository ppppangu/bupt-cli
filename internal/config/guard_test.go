package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAgentGuardLoadsFromGlobalConfigAndRejectsProjectOverride(t *testing.T) {
	dir := t.TempDir()
	globalPath := filepath.Join(dir, "config.toml")
	projectDir := filepath.Join(dir, "proj")
	if err := os.MkdirAll(projectDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(globalPath, []byte("version = 1\n\n[agent_guard]\nmax_points_per_day = 25.5\nmax_runtime = \"4h\"\nallow_auto_renew = false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(Options{ConfigFile: globalPath, HomeDir: dir, WorkDir: projectDir, Env: map[string]string{}})
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.AgentGuard.Configured() || cfg.AgentGuard.MaxPointsPerDay != "25.5" || cfg.AgentGuard.MaxRuntime != "4h" || cfg.AgentGuard.AllowAutoRenew == nil || *cfg.AgentGuard.AllowAutoRenew {
		t.Fatalf("unexpected guard: %+v", cfg.AgentGuard)
	}

	// Untrusted project file must never be allowed to set or relax agent_guard.
	projectFile := filepath.Join(projectDir, ".bupt.toml")
	if err := os.WriteFile(projectFile, []byte("[agent_guard]\nmax_points_per_day = \"9999\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(Options{ConfigFile: globalPath, HomeDir: dir, WorkDir: projectDir, Env: map[string]string{}}); code(err) != "UNTRUSTED_PROJECT_OVERRIDE" {
		t.Fatalf("expected UNTRUSTED_PROJECT_OVERRIDE, got %v", err)
	}
}

func TestAgentGuardValidationAndSetFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "config.toml")
	if err := SetFile(p, "agent_guard.max_points_per_day", "15.25"); err != nil {
		t.Fatal(err)
	}
	if err := SetFile(p, "agent_guard.max_runtime", "2h"); err != nil {
		t.Fatal(err)
	}
	if err := SetFile(p, "agent_guard.allow_auto_renew", false); err != nil {
		t.Fatal(err)
	}
	if err := SetFile(p, "agent_guard.max_points_per_day", "-5"); code(err) != "INVALID_GUARD" {
		t.Fatalf("expected INVALID_GUARD for negative rate, got %v", err)
	}
	if err := SetFile(p, "agent_guard.max_runtime", "0s"); code(err) != "INVALID_GUARD" {
		t.Fatalf("expected INVALID_GUARD for zero runtime, got %v", err)
	}
	cfg, err := Load(Options{ConfigFile: p, HomeDir: dir, NoProject: true, Env: map[string]string{}})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AgentGuard.MaxPointsPerDay != "15.25" || cfg.AgentGuard.MaxRuntime != "2h" || cfg.AgentGuard.AllowAutoRenew == nil || *cfg.AgentGuard.AllowAutoRenew {
		t.Fatalf("unexpected reloaded guard: %+v", cfg.AgentGuard)
	}
}
