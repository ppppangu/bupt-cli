package tui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"bupt.local/cli/internal/domain"
	"github.com/gdamore/tcell/v2"
)

func f64ptr(v float64) *float64 { return &v }

func sampleCampusCapacity(appUsed, appLimit float64) []domain.Capacity {
	return []domain.Capacity{
		{Scope: "账号", Resource: "实例", Used: f64ptr(appUsed), Limit: f64ptr(appLimit)},
		{Scope: "账号", Resource: "GPU", Used: f64ptr(0), Limit: f64ptr(1)},
		{Scope: "账号", Resource: "CPU", Used: f64ptr(0), Limit: f64ptr(16), Unit: "核"},
		{Scope: "账号", Resource: "内存", Used: f64ptr(0), Limit: f64ptr(60), Unit: "GiB"},
	}
}

func sampleARMSpec() domain.Spec {
	return domain.Spec{
		ID:      "1276808498515968",
		Name:    "OpenEuler_ARM",
		Version: "24.03",
		Options: map[string]any{
			"scope": "user",
			"resourceConstraints": `{"1276808498515970":{"role":"master","nodeName":"openeuler_arm","constraints":[` +
				`{"type":"CPU","value":"4","options":"4,8,16,32"},` +
				`{"type":"Memory","value":"25600","options":"25600,51200,102400,204800"},` +
				`{"type":"BindCPU","value":"true","options":""},` +
				`{"type":"CPUArch","value":"aarch64","options":""}` +
				`]}}`,
			"resourceSummary": map[string]any{
				"osList": []any{"openeuler_24.03sp4_model"},
			},
		},
	}
}

func sampleGPUSpecWithDisk() domain.Spec {
	return domain.Spec{
		ID:      "1226046514925568",
		Name:    "PyTorch",
		Version: "2.1.1",
		Options: map[string]any{
			"scope": "user",
			"resourceConstraints": `{"1226046514925570":{"role":"master","nodeName":"pytorch","constraints":[` +
				`{"type":"GPU","value":"0.1","options":"0.1,0.5,1,2"},` +
				`{"type":"CPU","value":"2","options":"2,8,16,32"},` +
				`{"type":"Memory","value":"6144","options":"6144,30720,61440,122880"},` +
				`{"type":"AccelDisk","value":"51200","options":"51200,102400"},` +
				`{"type":"BindCPU","value":"true","options":""}` +
				`]}}`,
			"resourceSummary": map[string]any{
				"osList": []any{"pytorch_2.1"},
			},
		},
	}
}

func TestSpecSchemaARMAndGPUChoicePickers(t *testing.T) {
	arm := sampleARMSpec()
	gpu := sampleGPUSpecWithDisk()
	var lastEst map[string]any
	b := &fixtureBackend{reply: func(_ context.Context, method string, params map[string]any) (any, error) {
		switch method {
		case "spec.estimate":
			lastEst = params
			return map[string]any{"points_per_day": "24"}, nil
		case "spec.show":
			if params["target"] == arm.ID {
				return arm, nil
			}
			return gpu, nil
		default:
			return nil, errors.New("unexpected RPC " + method)
		}
	}}

	// 1) ARM template: choice-based CPU+Memory bundles, NO GPU/disk rows, GiB formatting, quota warning on 32c/200GiB.
	w := fixtureWorkspace(t, b)
	w.report.Capacity = sampleCampusCapacity(0, 2)
	w.createForm(arm, nil)
	v := w.view(w.current())
	keys := computeKeys(v.rows)
	if !slices.Contains(keys, "spec-bundle") {
		t.Fatalf("ARM form should expose spec-bundle choice row, got %v", keys)
	}
	for _, forbidden := range []string{"gpu", "disk", "spec-choice/disk"} {
		if slices.Contains(keys, forbidden) {
			t.Fatalf("ARM form must not expose nonexistent field %q: %v", forbidden, keys)
		}
	}
	if row, ok := objectRow(t, w, "spec-bundle"); !ok || !strings.Contains(row.detail, "4 核 CPU · 25 GiB 内存") {
		t.Fatalf("expected GiB-formatted default ARM bundle, got %+v", row)
	}
	click(t, w, "spec-bundle")
	if w.current().title != "选择规格档位" {
		t.Fatalf("expected bundle picker, got %q", w.current().title)
	}
	pv := w.view(w.current())
	if len(pv.rows) != 4 {
		t.Fatalf("expected 4 ARM bundles, got %d", len(pv.rows))
	}
	if !strings.Contains(pv.rows[3].title, "32 核 CPU · 200 GiB 内存") || !strings.Contains(pv.rows[3].detail, "超出配额") {
		t.Fatalf("expected 4th ARM bundle to show GiB and quota ceiling warning, got %+v", pv.rows[3])
	}
	click(t, w, "bundle/1") // 8 核 / 50 GiB
	if w.current().title != "新建服务器" {
		t.Fatalf("picker should return to create form, got %q", w.current().title)
	}
	if row, ok := objectRow(t, w, "spec-bundle"); !ok || !strings.Contains(row.detail, "8 核 CPU · 50 GiB 内存") {
		t.Fatalf("expected selected ARM bundle 8c/50GiB, got %+v", row)
	}
	waitFor(t, w, func() bool {
		res, _ := lastEst["resources"].(map[string]any)
		return res["cpu"] == "8" && res["memory"] == "51200"
	})

	// 2) GPU template with independent AccelDisk choice and osList image summary.
	if imgs := templateImages(gpu.Options); !slices.Equal(imgs, []string{"pytorch_2.1"}) {
		t.Fatalf("expected osList image pytorch_2.1, got %v", imgs)
	}
	w2 := fixtureWorkspace(t, b)
	w2.report.Capacity = sampleCampusCapacity(0, 2)
	w2.createForm(gpu, nil)
	v2 := w2.view(w2.current())
	keys2 := computeKeys(v2.rows)
	if !slices.Contains(keys2, "spec-bundle") || !slices.Contains(keys2, "spec-choice/disk") {
		t.Fatalf("GPU+disk form should show bundle and independent disk choice, got %v", keys2)
	}
	click(t, w2, "spec-bundle")
	click(t, w2, "bundle/1") // 0.5 卡 GPU · 8 核 · 30 GiB
	click(t, w2, "spec-choice/disk")
	if w2.current().title != "选择加速磁盘" {
		t.Fatalf("expected AccelDisk choice picker, got %q", w2.current().title)
	}
	click(t, w2, "102400")
	if row, ok := objectRow(t, w2, "spec-choice/disk"); !ok || !strings.Contains(row.detail, "100 GiB") {
		t.Fatalf("expected 100 GiB AccelDisk detail, got %+v", row)
	}
	waitFor(t, w2, func() bool {
		res, _ := lastEst["resources"].(map[string]any)
		return res["gpu"] == "0.5" && res["cpu"] == "8" && res["memory"] == "30720" && res["disk"] == "102400"
	})
}

func TestRuntimeAndCleanupPickers(t *testing.T) {
	b := &fixtureBackend{reply: func(_ context.Context, method string, _ map[string]any) (any, error) {
		if method == "spec.estimate" {
			return map[string]any{"points_per_day": "12"}, nil
		}
		return nil, errors.New("unexpected " + method)
	}}
	w := fixtureWorkspace(t, b)
	w.createForm(sampleARMSpec(), nil)

	// Select preset 2h directly via picker without typing.
	click(t, w, "limit")
	if w.current().title != "运行上限" {
		t.Fatalf("expected runtime picker, got %q", w.current().title)
	}
	click(t, w, "2h")
	if row, ok := objectRow(t, w, "limit"); !ok || row.detail != "2h" {
		t.Fatalf("expected limit 2h after preset pick, got %+v", row)
	}

	// Select custom duration via picker.
	click(t, w, "limit")
	click(t, w, "__custom__")
	if w.input == nil {
		t.Fatal("expected inline input after selecting custom runtime")
	}
	if err := w.input.done("45m"); err != nil {
		t.Fatal(err)
	}
	w.input = nil
	if row, ok := objectRow(t, w, "limit"); !ok || row.detail != "45m" {
		t.Fatalf("expected limit 45m after custom input, got %+v", row)
	}

	// Cleanup mode opens choice picker instead of opaque cycling.
	click(t, w, "cleanup")
	if w.current().title != "到期处理" {
		t.Fatalf("expected cleanup picker, got %q", w.current().title)
	}
	click(t, w, "stop")
	if row, ok := objectRow(t, w, "cleanup"); !ok || !strings.Contains(row.detail, "仅停机") {
		t.Fatalf("expected stop cleanup mode, got %+v", row)
	}
}

func TestQuotaFullBannerAndTask1100Diagnostics(t *testing.T) {
	arm := sampleARMSpec()
	b := &fixtureBackend{reply: func(_ context.Context, method string, _ map[string]any) (any, error) {
		switch method {
		case "pools.list":
			return domain.ComputePoolsReport{ObservedAt: time.Now()}, nil
		case "resources.overview":
			return domain.ResourceOverview{
				CatalogSource: "live",
				Capacity:      sampleCampusCapacity(1, 1),
				Pools: []domain.ResourcePool{{
					ID:   "arm",
					Name: "ARM资源池",
					Templates: []domain.TemplateSummary{{
						ID:        arm.ID,
						Name:      arm.Name,
						Version:   arm.Version,
						Resources: map[string]any{"cpu": 4, "memory": 25600},
					}},
				}},
			}, nil
		case "spec.show":
			return arm, nil
		case "spec.estimate":
			return map[string]any{"points_per_day": "12"}, nil
		default:
			return nil, errors.New("unexpected " + method)
		}
	}}
	w := fixtureWorkspace(t, b)
	w.templateList(true)
	waitFor(t, w, func() bool { return !w.current().loading })
	tv := w.view(w.current())
	if !strings.Contains(strings.Join(tv.facts, "\n"), "名额已满") {
		t.Fatalf("templateList should warn when instance quota is full, got facts: %v", tv.facts)
	}
	if _, ok := objectRow(t, w, "quota-request-up"); !ok {
		t.Fatal("templateList should offer quota-request-up recovery action when quota is full")
	}

	// Open create form and verify full quota banner + actions appear.
	click(t, w, "spec/"+string(arm.ID))
	waitFor(t, w, func() bool { return !w.current().loading })
	fv := w.view(w.current())
	if !strings.Contains(strings.Join(fv.facts, "\n"), "名额已满") {
		t.Fatalf("createForm should warn when instance quota is full, got facts: %v", fv.facts)
	}
	if _, ok := objectRow(t, w, "quota-req"); !ok {
		t.Fatal("createForm should offer quota-req action")
	}

	// Failed create run with TASK_1100 shows clear explanation instead of "当前快照中没有此实例。".
	w.report.Runs = []domain.Run{{
		ID:         "run-1100",
		Name:       "test-srv",
		State:      "failed",
		LastTaskID: "999",
		LastError:  "TASK_1100",
	}}
	p := &page{title: "test-srv", tracking: &instanceOperation{method: "instance.create", label: "新建服务器", id: "run-1100"}}
	iv := w.instanceContent(p)
	joined := strings.Join(iv.facts, "\n")
	if strings.Contains(joined, "当前快照中没有此实例") {
		t.Fatalf("failed create run should not show misleading missing-instance message: %s", joined)
	}
	if !strings.Contains(joined, "算力配额已满") {
		t.Fatalf("failed create TASK_1100 should explain quota cause: %s", joined)
	}
	if !slices.Contains(computeKeys(iv.rows), "task-detail") || !slices.Contains(computeKeys(iv.rows), "check-quota") {
		t.Fatalf("failed create TASK_1100 should expose task-detail and check-quota recovery actions: %v", computeKeys(iv.rows))
	}
}

func TestComputeLiveRefreshEstimateAndResizePickers(t *testing.T) {
	gpu := sampleGPUSpecWithDisk()
	var overviewCalls atomic.Int32
	var estimateCalls atomic.Int32
	var resizePreview map[string]any
	b := &fixtureBackend{reply: func(_ context.Context, method string, params map[string]any) (any, error) {
		switch method {
		case "status.get":
			return domain.StatusReport{
				Source:    "live",
				CheckedAt: time.Now(),
				Capacity:  sampleCampusCapacity(0, 2),
			}, nil
		case "pools.list":
			return domain.ComputePoolsReport{ObservedAt: time.Now()}, nil
		case "resources.overview":
			n := overviewCalls.Add(1)
			return domain.ResourceOverview{
				CatalogSource: "live",
				Capacity:      sampleCampusCapacity(0, 2),
				Pools: []domain.ResourcePool{{
					ID:   "gpu",
					Name: "普惠1号资源池",
					Templates: []domain.TemplateSummary{{
						ID:        gpu.ID,
						Name:      gpu.Name,
						Version:   gpu.Version,
						Resources: map[string]any{"gpu": 10, "cpu": 2, "memory": 6144},
					}},
				}},
			}, func() error {
				if n > 1 && params["refresh"] != true {
					t.Errorf("manual refresh must pass refresh=true, got %v", params)
				}
				return nil
			}()
		case "spec.show":
			return gpu, nil
		case "spec.estimate":
			n := estimateCalls.Add(1)
			if n == 1 {
				return map[string]any{"points_per_day": "12"}, nil
			}
			return map[string]any{"points_per_day": "48"}, nil
		case "instance.resize":
			resizePreview = params
			return map[string]any{"dry_run": true, "task": map[string]any{"id": "1"}}, nil
		default:
			return nil, errors.New("unexpected " + method)
		}
	}}

	// 1) Tab 2 机型与报价 refreshes live and pressing 'r' forces fresh reload.
	w := fixtureWorkspace(t, b)
	navType(w, "2")
	navPress(w, tcell.KeyRight) // → 算力池
	navPress(w, tcell.KeyRight) // → 机型与报价
	waitFor(t, w, func() bool { return overviewCalls.Load() >= 1 })
	firstCalls := overviewCalls.Load()
	navType(w, "r")
	waitFor(t, w, func() bool { return overviewCalls.Load() > firstCalls })

	// 2) specPage -> 按档位查询日价 -> choose bundle -> carries into create form.
	w.specPage(gpu)
	waitFor(t, w, func() bool { return !w.current().loading })
	if _, ok := objectRow(t, w, "estimate-pick"); !ok {
		t.Fatal("specPage should expose choice-based estimate-pick row")
	}
	click(t, w, "estimate-pick")
	click(t, w, "bundle")
	click(t, w, "bundle/1") // 0.5 卡 GPU · 8 核 · 30 GiB
	click(t, w, "create")
	if w.current().title != "新建服务器" {
		t.Fatalf("estimate picker should carry selection into create form, got %q", w.current().title)
	}
	if row, ok := objectRow(t, w, "spec-bundle"); !ok || !strings.Contains(row.detail, "0.5 卡 GPU · 8 核 CPU · 30 GiB 内存") {
		t.Fatalf("expected carried bundle in create form, got %+v", row)
	}

	// 3) nodePage -> 调整节点规格 uses choice picker and preserves template default bundle for down-sizing.
	inst := domain.Instance{
		ID:       "501",
		Name:     "gpu-srv",
		SpecID:   gpu.ID,
		State:    "stopped",
		Reserved: false,
		Nodes: []domain.Node{{
			ID:        "901",
			Name:      "master",
			Type:      "container",
			Resources: map[string]any{"gpu": 50, "cpu": 8, "memory": 30720},
		}},
	}
	w.report.Instances = []domain.Instance{inst}
	w.resizeNodeForm(inst, inst.Nodes[0])
	waitFor(t, w, func() bool { return !w.current().loading })
	click(t, w, "bundle")
	click(t, w, "bundle/0") // resize back down to template default 0.1 GPU / 2 CPU / 6 GiB
	click(t, w, "apply-resize")
	waitFor(t, w, func() bool { return resizePreview != nil })
	res, _ := resizePreview["resources"].(map[string]any)
	if res["gpu"] != "0.1" || res["cpu"] != "2" || res["memory"] != "6144" {
		t.Fatalf("resize to default bundle must keep explicit values, got %v", res)
	}
}

func TestModelFilterCanResetBackToAllTasks(t *testing.T) {
	b := &fixtureBackend{reply: func(_ context.Context, method string, p map[string]any) (any, error) {
		if method == "portal.read" && p["section"] == "model" {
			return domain.PortalPage{
				Section: "model",
				Models: []domain.PortalModel{
					{ID: "deepseek-v4-flash", Kind: "chat"},
					{ID: "bge-m3", Kind: "embedding"},
					{ID: "jina-reranker-m0", Kind: "rerank"},
				},
			}, nil
		}
		return domain.PortalPage{}, nil
	}}
	w := fixtureWorkspace(t, b)
	w.current().setSubView("models")
	waitFor(t, w, func() bool { return !w.current().loading })
	if _, ok := objectRow(t, w, "bge-m3"); !ok {
		t.Fatal("initial all-models list should include bge-m3")
	}
	// Filter to chat only.
	click(t, w, "filter-task")
	click(t, w, "chat")
	if _, ok := objectRow(t, w, "bge-m3"); ok {
		t.Fatal("chat filter should hide embedding models")
	}
	if _, ok := objectRow(t, w, "deepseek-v4-flash"); !ok {
		t.Fatal("chat filter should keep chat models")
	}
	// Reset back to "全部任务" via Enter (previously silently failed due to empty key!).
	click(t, w, "filter-task")
	if _, ok := objectRow(t, w, "__all__"); !ok {
		t.Fatal("filter picker must assign non-empty key __all__ to 全部任务")
	}
	click(t, w, "__all__")
	if _, ok := objectRow(t, w, "bge-m3"); !ok {
		t.Fatal("resetting filter back to 全部任务 did not restore all models")
	}
}

func TestLeaderboardSimplifiedFirstRowAndDualPointsAccountDetail(t *testing.T) {
	apiBal, freeQuota := 999.99, 1000.0
	b := &fixtureBackend{reply: func(_ context.Context, method string, p map[string]any) (any, error) {
		switch method {
		case "portal.read":
			switch p["section"] {
			case "leaderboard":
				return map[string]any{"data": map[string]any{
					"windowDays":       7,
					"modelLeaderboard": []map[string]any{{"rank": 1, "model": "deepseek-v4-flash", "sharePercent": 60.0}},
					"userLeaderboard":  []map[string]any{},
				}}, nil
			case "account":
				return domain.PortalPage{
					Section: "account",
					Account: &domain.PortalAccount{
						SID:       "cas_2026010502",
						Name:      "王宇",
						Balance:   &apiBal,
						FreeQuota: &freeQuota,
					},
				}, nil
			}
		case "compute.read":
			if p["section"] == "billing.history" {
				return map[string]any{
					"items": []map[string]any{{"balance": 999.22, "createdAt": "2026-11-20 11:25:48"}},
				}, nil
			}
		}
		return domain.PortalPage{}, nil
	}}
	w := fixtureWorkspace(t, b)
	// Leaderboard embedded mode uses concise switch row.
	w.current().setSubView("leaderboard")
	waitFor(t, w, func() bool { return !w.current().loading })
	lv := w.view(w.current())
	row, ok := findPortalRow(lv, "board-mode")
	if !ok || row.title != "模型热度榜" || row.detail != "切到用户榜" {
		t.Fatalf("expected concise leaderboard row (problem=%q rows=%+v), got %+v", w.current().problem, lv.rows, row)
	}

	// Campus account detail displays BOTH API points and compute server points distinctly.
	w.accountDetailPage()
	waitFor(t, w, func() bool { return !w.current().loading })
	v := w.view(w.current())
	apiRow, ok1 := findPortalRow(v, "大模型 API 积分")
	compRow, ok2 := findPortalRow(v, "算力服务器积分")
	if !ok1 || !strings.Contains(apiRow.detail, "999.99") || !strings.Contains(apiRow.detail, "1000") {
		t.Fatalf("missing API points row in account detail: %+v", apiRow)
	}
	if !ok2 || !strings.Contains(compRow.detail, "999.22") || !strings.Contains(compRow.detail, "2026-11-20") {
		t.Fatalf("missing compute points row in account detail: %+v", compRow)
	}
}

func TestComputeTreeStatesAndNonChatDirectTrial(t *testing.T) {
	embed := domain.PortalModel{ID: "bge-large-zh-v1.5", Kind: "embedding"}
	b := &fixtureBackend{reply: func(_ context.Context, method string, p map[string]any) (any, error) {
		if method == "portal.read" && p["section"] == "key" {
			return domain.PortalPage{Section: "key", Keys: []domain.PortalKey{{ID: "k1", Name: "23", Status: "active", Stored: true, Models: []string{embed.ID}}}}, nil
		}
		return domain.PortalPage{}, nil
	}}
	w := fixtureWorkspace(t, b)

	// 1) Non-chat embedding trial page is purely direct invocation (no "code" generator row, task-specific title).
	tmpl, _ := domain.TrialFor(embed)
	w.modelPlayground(embed, tmpl)
	waitFor(t, w, func() bool { return !w.current().loading })
	tv := w.view(w.current())
	if w.current().title != "文本向量直调" {
		t.Fatalf("expected task-specific title 文本向量直调, got %q", w.current().title)
	}
	if _, hasCode := findPortalRow(tv, "code"); hasCode {
		t.Fatal("direct embedding trial page should not mix code generation button")
	}
	w.back()

	// 2) Compute server states: no contradictory labels, no duplicate release buttons, direct resize in recycle bin.
	compBal := 999.22
	w.report.ComputeBalance = &compBal
	w.report.Capacity = sampleCampusCapacity(1, 1)
	w.report.Instances = []domain.Instance{
		{ID: "1", Name: "queuing-srv", State: "reserve_queuing", Reserved: false, Managed: true},
		{ID: "2", Name: "recycle-srv", State: "stopped", Reserved: false, Managed: true, SpecID: "1226046514925568", Nodes: []domain.Node{{ID: "n1", Name: "n1"}}},
		{ID: "3", Name: "stopped-res", State: "stopped", Reserved: true, Managed: true},
	}
	iv := w.instances()
	if !strings.Contains(strings.Join(iv.facts, "\n"), "算力积分 999.22") || !strings.Contains(strings.Join(iv.facts, "\n"), "名额已满") {
		t.Fatalf("instances home should display compute balance and full quota warning: %v", iv.facts)
	}
	qRow, _ := findPortalRow(iv, "1")
	if strings.Contains(qRow.detail, "回收站") || strings.Contains(qRow.detail, "SSH 已停止") {
		t.Fatalf("queuing instance must not show contradictory recycle/SSH labels: %+v", qRow)
	}

	// Recycle bin instance: has restore + resize-direct + delete, and NO bogus "down" button.
	w.instancePage("2")
	rv := w.view(w.current())
	rKeys := computeKeys(rv.rows)
	if !slices.Contains(rKeys, "restore") || !slices.Contains(rKeys, "resize-direct") || !slices.Contains(rKeys, "delete") {
		t.Fatalf("recycle bin instance missing expected actions: %v", rKeys)
	}
	if slices.Contains(rKeys, "down") || slices.Contains(rKeys, "release") {
		t.Fatalf("recycle bin instance must not show stop/release buttons: %v", rKeys)
	}
	w.back()

	// Stopped + reserved instance: has ONLY ONE release button (down), NOT duplicate release + down.
	w.instancePage("3")
	sv := w.view(w.current())
	sKeys := computeKeys(sv.rows)
	if slices.Contains(sKeys, "down") && slices.Contains(sKeys, "release") {
		t.Fatalf("stopped reserved instance duplicated down and release buttons: %v", sKeys)
	}
}
