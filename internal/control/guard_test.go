package control

import (
	"context"
	"testing"
	"time"

	"bupt.local/cli/internal/domain"
	"github.com/google/uuid"
)

func boolPtr(v bool) *bool { return &v }

func TestAgentGuardBlocksExcessCostRuntimeAndAutoRenew(t *testing.T) {
	c, p, _ := lifecycleController(t)
	p.price = "30.0"
	cfg := c.Configuration()
	cfg.AgentGuard = domain.AgentGuard{
		MaxPointsPerDay: "20",
		MaxRuntime:      "2h",
		AllowAutoRenew:  boolPtr(false),
	}

	// Dry-run succeeds and reports all guard violations cleanly.
	previewRaw, err := c.ManagedOperation(context.Background(), "test", "create", lifecycleParams(map[string]any{
		"name":        "guarded",
		"spec_id":     "9",
		"max_runtime": "4h",
		"auto_renew":  true,
		"dry_run":     true,
		"no_ssh":      true,
		"no_wait":     true,
	}))
	if err != nil {
		t.Fatalf("dry-run should succeed with guard report, got %v", err)
	}
	preview := previewRaw.(map[string]any)
	eval, ok := preview["guard"].(*domain.GuardEvaluation)
	if !ok || eval == nil || !eval.Configured || eval.Allowed || len(eval.Violations) != 3 {
		t.Fatalf("expected 3 guard violations in preview, got %+v", preview["guard"])
	}

	// Non-dry-run exceeding max_runtime is hard-rejected before creating any platform task.
	_, err = c.ManagedOperation(context.Background(), "test", "create", lifecycleParams(map[string]any{
		"name":               "too-long",
		"spec_id":            "9",
		"max_runtime":        "3h",
		"max_points_per_day": "50",
		"no_ssh":             true,
		"no_wait":            true,
	}))
	if managedCode(err) != "GUARD_RUNTIME_LIMIT_EXCEEDED" {
		t.Fatalf("expected GUARD_RUNTIME_LIMIT_EXCEEDED, got %v", err)
	}

	// Non-dry-run with auto_renew=true is rejected when allow_auto_renew=false.
	_, err = c.ManagedOperation(context.Background(), "test", "create", lifecycleParams(map[string]any{
		"name":               "no-renew-allowed",
		"spec_id":            "9",
		"max_runtime":        "1h",
		"auto_renew":         true,
		"max_points_per_day": "50",
		"no_ssh":             true,
		"no_wait":            true,
	}))
	if managedCode(err) != "GUARD_AUTO_RENEW_FORBIDDEN" {
		t.Fatalf("expected GUARD_AUTO_RENEW_FORBIDDEN, got %v", err)
	}

	// Non-dry-run with school price > agent_guard.max_points_per_day is rejected even if caller passes a higher --max-points-per-day.
	_, err = c.ManagedOperation(context.Background(), "test", "create", lifecycleParams(map[string]any{
		"name":               "too-expensive",
		"spec_id":            "9",
		"max_runtime":        "1h",
		"max_points_per_day": "999",
		"no_ssh":             true,
		"no_wait":            true,
	}))
	if managedCode(err) != "GUARD_COST_LIMIT_EXCEEDED" {
		t.Fatalf("expected GUARD_COST_LIMIT_EXCEEDED, got %v", err)
	}

	// Within all limits succeeds.
	p.price = "15.0"
	_, err = c.ManagedOperation(context.Background(), "test", "create", lifecycleParams(map[string]any{
		"name":               "within-budget",
		"spec_id":            "9",
		"max_runtime":        "2h",
		"max_points_per_day": "20",
		"no_ssh":             true,
		"no_wait":            true,
	}))
	if err != nil {
		t.Fatalf("expected request within guard limits to succeed, got %v", err)
	}
}

func TestAgentGuardBlocksLeaseExtensionAndAutoRenewUpdate(t *testing.T) {
	c, p, _ := lifecycleController(t)
	now := time.Now().UTC()
	i := domain.Instance{ID: "20", Name: "lease-guard", OwnerID: "7", UserID: "7", GroupID: "0", SpecID: "9", Index: "10", State: "running", Reserved: true, ExpiresAt: now.Add(30 * time.Minute)}
	p.snap.Instances = []domain.Instance{i}
	r := domain.Run{
		ID: uuid.NewString(), Profile: "test", Name: i.Name, InstanceID: i.ID, NodeID: "40",
		Kind: "session", Phase: "active", State: "ready", CreatedAt: now, UpdatedAt: now,
		Deadline: now.Add(time.Hour), Policy: domain.RunPolicy{MaxRuntime: "1h", Cleanup: "release", StopGrace: "60s"}, PolicyRevision: 1,
	}
	if err := c.Store.PutRun(r); err != nil {
		t.Fatal(err)
	}
	cfg := c.Configuration()
	cfg.AgentGuard = domain.AgentGuard{MaxRuntime: "2h", AllowAutoRenew: boolPtr(false)}

	// Extending max_runtime beyond guard fails.
	_, err := c.UpdateRunPolicy(context.Background(), "test", lifecycleParams(map[string]any{
		"target": r.ID, "max_runtime": "3h",
	}))
	if managedCode(err) != "GUARD_RUNTIME_LIMIT_EXCEEDED" {
		t.Fatalf("expected GUARD_RUNTIME_LIMIT_EXCEEDED, got %v", err)
	}

	// Enabling auto_renew fails.
	_, err = c.UpdateRunPolicy(context.Background(), "test", lifecycleParams(map[string]any{
		"target": r.ID, "auto_renew": true,
	}))
	if managedCode(err) != "GUARD_AUTO_RENEW_FORBIDDEN" {
		t.Fatalf("expected GUARD_AUTO_RENEW_FORBIDDEN, got %v", err)
	}

	// Extending within guard succeeds.
	if _, err := c.UpdateRunPolicy(context.Background(), "test", lifecycleParams(map[string]any{
		"target": r.ID, "max_runtime": "2h",
	})); err != nil {
		t.Fatalf("expected update within guard to succeed, got %v", err)
	}

	// Shortening an already-longer deadline is always allowed.
	if err := c.Store.UpdateRun(r.ID, func(cur *domain.Run) error {
		cur.Deadline = now.Add(4 * time.Hour)
		cur.Policy.MaxRuntime = "4h"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.UpdateRunPolicy(context.Background(), "test", lifecycleParams(map[string]any{
		"target": r.ID, "max_runtime": "3h",
	})); err != nil {
		t.Fatalf("expected shortening deadline to succeed, got %v", err)
	}
}

func TestAgentGuardBlocksRestoreAndBackgroundRenew(t *testing.T) {
	c, p, _ := lifecycleController(t)
	now := time.Now().UTC()
	i := domain.Instance{
		ID: "21", Name: "stopped-gpu", OwnerID: "7", UserID: "7", GroupID: "0", SpecID: "9", Index: "10",
		State: "stopped", Reserved: false, ReserveType: "manual",
		Nodes: []domain.Node{{ID: "40", Role: "workStation", Resources: map[string]any{"cpu": "2"}}},
	}
	p.snap.Instances = []domain.Instance{i}
	p.price = "40"
	cfg := c.Configuration()
	cfg.AgentGuard = domain.AgentGuard{MaxPointsPerDay: "25", MaxRuntime: "2h", AllowAutoRenew: boolPtr(false)}

	// Restore exceeding guard cost is blocked even with higher per-call max_points_per_day.
	_, err := c.ManagedOperation(context.Background(), "test", "restore", lifecycleParams(map[string]any{
		"target": "stopped-gpu", "max_runtime": "1h", "max_points_per_day": "100", "no_ssh": true, "no_wait": true,
	}))
	if managedCode(err) != "GUARD_COST_LIMIT_EXCEEDED" {
		t.Fatalf("expected GUARD_COST_LIMIT_EXCEEDED on restore, got %v", err)
	}

	// Background auto-renew respects dynamically configured allow_auto_renew=false.
	running := domain.Instance{ID: "22", Name: "running-gpu", OwnerID: "7", UserID: "7", GroupID: "0", SpecID: "9", State: "running", Reserved: true, ExpiresAt: now.Add(5 * time.Minute)}
	r := domain.Run{
		ID: uuid.NewString(), Profile: "test", Name: running.Name, InstanceID: running.ID,
		Kind: "session", Phase: "active", State: "ready", CreatedAt: now, UpdatedAt: now,
		Deadline: now.Add(2 * time.Hour), Policy: domain.RunPolicy{MaxRuntime: "2h", Cleanup: "release", StopGrace: "60s", AutoRenew: true}, PolicyRevision: 1,
	}
	if err := c.Store.PutRun(r); err != nil {
		t.Fatal(err)
	}
	if err := c.renewRun(context.Background(), r, running, p.snap); err != nil {
		t.Fatal(err)
	}
	updated, err := c.Store.GetRun(r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.RenewalState != "guard_blocked" || len(p.requests) != 0 {
		t.Fatalf("expected guard_blocked with zero submitted renewals, got state=%q requests=%d", updated.RenewalState, len(p.requests))
	}
}

func TestLeaseRenewExtendDeadlineAndGuard(t *testing.T) {
	c, p, _ := lifecycleController(t)
	now := time.Now().UTC().Truncate(time.Second)
	inst := domain.Instance{
		ID: "25", Name: "arm-box", OwnerID: "7", UserID: "7", GroupID: "0", SpecID: "9",
		State: "running", Reserved: true, ExpiresAt: now.Add(15 * time.Minute),
	}
	p.snap.Instances = []domain.Instance{inst}
	run := domain.Run{
		ID: uuid.NewString(), Profile: "test", Name: inst.Name, InstanceID: inst.ID,
		Kind: "session", Phase: "active", State: "ready", CreatedAt: now, UpdatedAt: now,
		Deadline: now.Add(15 * time.Minute), Policy: domain.RunPolicy{MaxRuntime: "15m", Cleanup: "release", StopGrace: "60s"}, PolicyRevision: 1,
	}
	if err := c.Store.PutRun(run); err != nil {
		t.Fatal(err)
	}
	rpc := domain.RPCRequest{Profile: "test", Method: "lease.renew"}

	// Without extend_deadline, exceeding managed run deadline still returns LIMIT_EXCEEDED.
	if _, err := c.Handle(context.Background(), rpc, lifecycleParams(map[string]any{
		"target": run.ID, "duration": "2h",
	})); managedCode(err) != "LIMIT_EXCEEDED" {
		t.Fatalf("expected LIMIT_EXCEEDED without extend_deadline, got %v", err)
	}

	// With global agent_guard max_runtime=1h, extend_deadline=true is still blocked by guard.
	cfg := c.Configuration()
	cfg.AgentGuard = domain.AgentGuard{MaxRuntime: "1h"}
	if _, err := c.Handle(context.Background(), rpc, lifecycleParams(map[string]any{
		"target": run.ID, "duration": "2h", "extend_deadline": true,
	})); managedCode(err) != "GUARD_RUNTIME_LIMIT_EXCEEDED" {
		t.Fatalf("expected GUARD_RUNTIME_LIMIT_EXCEEDED, got %v", err)
	}
	if len(p.requests) != 0 {
		t.Fatalf("guard-blocked renewal must not submit platform task, got %d", len(p.requests))
	}

	// Clear guard: extend_deadline=true submits platform renewal AND updates local deadline.
	cfg.AgentGuard = domain.AgentGuard{}
	if _, err := c.Handle(context.Background(), rpc, lifecycleParams(map[string]any{
		"target": run.ID, "duration": "2h", "extend_deadline": true,
	})); err != nil {
		t.Fatalf("expected extend_deadline renewal to succeed, got %v", err)
	}
	updated, err := c.Store.GetRun(run.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantDeadline := inst.ExpiresAt.Add(2 * time.Hour)
	if !updated.Deadline.Equal(wantDeadline) {
		t.Fatalf("expected updated deadline %s, got %s", wantDeadline, updated.Deadline)
	}
	if p.count("CreateUserOpRequestTask") != 1 {
		t.Fatalf("expected 1 platform renewal task, got %d", p.count("CreateUserOpRequestTask"))
	}
}
