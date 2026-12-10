package tui

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"bupt.local/cli/internal/domain"
	"github.com/gdamore/tcell/v2"
)

func TestShortDeleteConfirmationAcceptsLast4DigitsAndSendsFullID(t *testing.T) {
	var sentConfirm string
	fullID := "1274648553603077"
	b := &fixtureBackend{reply: func(_ context.Context, method string, p map[string]any) (any, error) {
		switch method {
		case "instance.delete":
			if p["dry_run"] == true {
				return domain.InstanceCreatePreview{DryRun: true}, nil
			}
			sentConfirm, _ = p["confirm"].(string)
			return map[string]any{"id": "task-del-1"}, nil
		case "task.get":
			return domain.TaskRecord{ID: "task-del-1", State: "complete"}, nil
		case "status.get":
			return domain.StatusReport{Source: "live", CheckedAt: time.Now()}, nil
		default:
			return nil, errors.New("unexpected " + method)
		}
	}}
	w := fixtureWorkspace(t, b)
	inst := domain.Instance{ID: domain.ID(fullID), Name: "old-gpu", State: "stopped", Reserved: false}
	w.report.Instances = []domain.Instance{inst}
	w.instancePage(inst.ID)

	click(t, w, "delete")
	waitFor(t, w, func() bool { return !w.current().loading })
	click(t, w, "submit")
	if w.input == nil || !strings.Contains(w.input.title, "3077") || strings.Contains(w.input.title, fullID) {
		t.Fatalf("delete prompt should ask for short 4-digit code 3077, got %+v", w.input)
	}
	// Wrong 4-digit code is rejected.
	if err := w.input.done("0000"); err == nil {
		t.Fatal("wrong delete code should fail")
	}
	// Correct last-4-digit code submits FULL 16-digit ID to backend!
	if err := w.input.done("3077"); err != nil {
		t.Fatalf("last-4-digit code should succeed: %v", err)
	}
	w.input = nil
	waitFor(t, w, func() bool { return sentConfirm != "" })
	if sentConfirm != fullID {
		t.Fatalf("expected full ID %q sent to instance.delete, got %q", fullID, sentConfirm)
	}
}

func TestRepeatedManualRefreshOnInstancePageGivesFeedbackEveryTime(t *testing.T) {
	var calls atomic.Int32
	b := &fixtureBackend{reply: func(_ context.Context, method string, _ map[string]any) (any, error) {
		if method == "status.get" {
			calls.Add(1)
			return domain.StatusReport{
				Source:    "live",
				CheckedAt: time.Now(),
				Instances: []domain.Instance{{
					ID:            "1282997953249284",
					Name:          "frrsf",
					State:         "reserve_queuing",
					OperateTaskID: "task-create-99",
				}},
				Runs: []domain.Run{{
					ID:         "run-create-99",
					Name:       "frrsf",
					State:      "preparing",
					LastTaskID: "task-create-99",
				}},
			}, nil
		}
		return nil, errors.New("unexpected " + method)
	}}
	w := fixtureWorkspace(t, b)
	p := w.instanceWorkspace("", "frrsf", &instanceOperation{id: "run-create-99", label: "新建服务器", method: "instance.create"})

	// Refresh 3 consecutive times: every single refresh must call status.get and display "已刷新 · HH:MM:SS".
	for i := int32(1); i <= 3; i++ {
		w.notice = ""
		w.refresh()
		waitFor(t, w, func() bool { return !w.refreshing })
		if got := calls.Load(); got < i {
			t.Fatalf("refresh #%d did not call status.get: calls=%d", i, got)
		}
		if !strings.HasPrefix(w.notice, "已刷新 · ") {
			t.Fatalf("refresh #%d did not set confirmation notice, got %q", i, w.notice)
		}
		v := w.view(p)
		if p.instanceID != "1282997953249284" {
			t.Fatalf("OperateTaskID fallback did not bind instance ID on refresh #%d: %q", i, p.instanceID)
		}
		if _, ok := findPortalRow(v, "refresh-state"); !ok {
			t.Fatalf("queuing instance page missing refresh-state button on refresh #%d", i)
		}
		if _, ok := findPortalRow(v, "pool-queue"); !ok {
			t.Fatalf("queuing instance page missing pool-queue quick jump on refresh #%d", i)
		}
	}
}

func TestComputePoolsSubTabAndDetailHighlightMyQueuePosition(t *testing.T) {
	now := time.Now()
	report := domain.ComputePoolsReport{
		ObservedAt: now,
		Pools: []domain.ComputePool{
			{
				ID:          "1216630361178131",
				Name:        "instance",
				DisplayName: "普惠1号资源池",
				HostNodes: []domain.ComputePoolHost{
					{ID: "1", Hostname: "n1", State: "online", CPU: 128, CPUIdle: 0, MemoryMiB: 515752, MemoryIdleMiB: 24232, ReservedMemMiB: 10240, GPUForContainer: 800, GPUForContainerIdle: 0},
					{ID: "2", Hostname: "n8", State: "online", Drained: true, CPU: 128, CPUIdle: 16, MemoryMiB: 515752, MemoryIdleMiB: 85672, ReservedMemMiB: 10240, GPUForContainer: 800, GPUForContainerIdle: 100},
				},
				AllocatedNodes: []domain.ComputePoolAlloc{
					{ID: "a1", AppID: "555", AppName: "llm-run", Hostname: "n1", CPU: 16, GPU: 100, MemoryMiB: 61440, ExpStopAt: now.Add(15 * time.Minute).Unix()},
				},
				QueuingApps: []domain.ComputePoolQueue{
					{ID: "900", Name: "other-app", CPU: 8, GPU: 50, MemoryMiB: 30720},
					{ID: "1282997953249284", Name: "frrsf", CPU: 8, GPU: 50, MemoryMiB: 30720},
				},
				Summary: domain.ComputePoolSummary{
					TotalHosts: 2, OnlineHosts: 2, DrainedHosts: 1,
					TotalGPU: 1600, SchedulableGPU: 800, IdleGPU: 0,
					TotalCPU: 256, SchedulableCPU: 128, IdleCPU: 0,
					SchedulableMemMiB: 505512, IdleMemMiB: 13992,
					AllocatedCount: 1, QueuingCount: 2,
					NextReleaseAt: now.Add(15 * time.Minute).Unix(),
				},
			},
			{
				ID:          "1273220095295488",
				Name:        "arm-instance",
				DisplayName: "ARM资源池",
				Summary: domain.ComputePoolSummary{
					TotalHosts: 2, OnlineHosts: 2,
					TotalCPU: 128, SchedulableCPU: 128, IdleCPU: 128,
					SchedulableMemMiB: 881910, IdleMemMiB: 881910,
				},
			},
		},
	}
	b := &fixtureBackend{reply: func(_ context.Context, method string, _ map[string]any) (any, error) {
		switch method {
		case "pools.list":
			return report, nil
		case "status.get":
			return domain.StatusReport{Source: "live", CheckedAt: now}, nil
		default:
			return nil, errors.New("unexpected " + method)
		}
	}}
	w := fixtureWorkspace(t, b)
	w.report.Instances = []domain.Instance{{ID: "1282997953249284", Name: "frrsf", State: "reserve_queuing"}}
	navType(w, "2")
	navPress(w, tcell.KeyRight) // → 算力池
	waitFor(t, w, func() bool { _, ok := objectRow(t, w, "pool/instance"); return ok })

	v := w.view(w.current())
	facts := strings.Join(v.facts, "\n")
	if !strings.Contains(facts, "★ 我的排队：frrsf") || !strings.Contains(facts, "#2 / 2") {
		t.Fatalf("pools overview should highlight my queue rank, got facts: %s", facts)
	}
	gpuPool, ok := findPortalRow(v, "pool/instance")
	if !ok || !strings.Contains(gpuPool.detail, "GPU 已满（8/8 卡）") || !strings.Contains(gpuPool.detail, "排队 2") {
		t.Fatalf("unexpected GPU pool row: %+v", gpuPool)
	}

	// Open pool detail and verify hosts show used/total with clear full/maintenance tags, queue highlight, and release ETA.
	click(t, w, "pool/instance")
	waitFor(t, w, func() bool { return !w.current().loading })
	dv := w.view(w.current())
	var lines []string
	lines = append(lines, dv.facts...)
	for _, r := range dv.rows {
		lines = append(lines, r.title+" "+r.detail)
	}
	joined := strings.Join(lines, "\n")
	for _, want := range []string{"GPU 已用 8/8 卡（剩 0）", "n1 已满 · GPU 8/8 卡", "n8（维护） 暂停分配 · GPU 7/8 卡", "★ #2  frrsf（我的）", "llm-run · n1", "15 分钟后到期"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("pool detail missing %q:\n%s", want, joined)
		}
	}
}
