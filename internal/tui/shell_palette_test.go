package tui

import (
	"context"
	"math/big"
	"strings"
	"testing"

	"bupt.local/cli/internal/domain"
	"github.com/gdamore/tcell/v2"
)

func TestMultiTabShellPreservesStacksMouseClicksAndCrossTabDirtyGuard(t *testing.T) {
	b := &fixtureBackend{reply: func(_ context.Context, method string, p map[string]any) (any, error) {
		switch method {
		case "portal.read":
			return domain.PortalPage{Section: p["section"].(string)}, nil
		case "spec.estimate":
			return map[string]any{"points_per_day": "1.0"}, nil
		default:
			return domain.StatusReport{Source: "live"}, nil
		}
	}}
	w := fixtureWorkspace(t, b)
	s := w.screen.(tcell.SimulationScreen)
	s.SetSize(112, 26)
	w.draw()

	// Persistent tab bar is rendered on row 0 on wide screens.
	header := navLine(w, 0)
	for _, want := range []string{"1 大模型 API", "2 算力服务器", "3 存储资源", "4 账单", "5 账户管理", "Ctrl+K"} {
		if !strings.Contains(header, want) {
			t.Fatalf("wide tab bar missing %q: %q", want, header)
		}
	}

	// Mouse click on Tab 2 hitbox switches directly to Tab 2.
	if len(w.tabHits) < 5 {
		t.Fatalf("expected 5 tab hitboxes, got %d", len(w.tabHits))
	}
	hit := w.tabHits[tabCompute]
	w.mouse(tcell.NewEventMouse(hit.left+1, 0, tcell.Button1, 0))
	w.mouse(tcell.NewEventMouse(hit.left+1, 0, tcell.ButtonNone, 0))
	if w.activeTab != tabCompute {
		t.Fatalf("clicking Tab 2 did not switch tab, active=%d", w.activeTab)
	}

	// Drill 2 levels deep in Tab 2 (instance detail -> maintenance).
	click(t, w, "101")
	click(t, w, "maintenance")
	if w.current().title != "更多维护" {
		t.Fatalf("expected maintenance page, got %q", w.current().title)
	}

	// Switch to Tab 3, Tab 1, and back to Tab 2: stack must be preserved intact.
	navType(w, "3")
	if w.activeTab != tabStorage || w.current().title != "存储资源" {
		t.Fatalf("expected tab 3 storage, active=%d title=%q", w.activeTab, w.current().title)
	}
	navType(w, "1")
	navType(w, "2")
	if w.current().title != "更多维护" {
		t.Fatalf("switching tabs lost Tab 2 stack: got %q", w.current().title)
	}

	// Open a dirty create form in Tab 2, switch to Tab 1, then press 'q':
	// cross-tab dirty guard must still protect the unsaved form in Tab 2!
	w.createForm(domain.Spec{ID: "s1", Name: "PyTorch"}, nil)
	click(t, w, "name")
	navType(w, "unsaved-exp")
	navPress(w, tcell.KeyEnter)
	navType(w, "1")
	navType(w, "q")
	if w.quit || !w.current().quitConfirm {
		t.Fatal("q ignored dirty form living on another tab")
	}
	navPress(w, tcell.KeyEscape)

	// Compact (76 cols) and narrow (54 cols) screens render cleanly.
	s.SetSize(76, 24)
	w.draw()
	if line := navLine(w, 0); !strings.Contains(line, "1大模型") || !strings.Contains(line, "2服务器") {
		t.Fatalf("76-col compact tab bar unexpected: %q", line)
	}
	s.SetSize(54, 18)
	w.draw()
	if len(w.tabHits) != 0 {
		t.Fatalf("narrow terminal should collapse tab bar, got %d hits", len(w.tabHits))
	}
	navType(w, "3")
	if w.activeTab != tabStorage {
		t.Fatal("1-5 global tab switching failed on narrow terminal")
	}
}

func TestCommandPaletteFuzzySearchAndZeroNetworkOpen(t *testing.T) {
	b := &fixtureBackend{reply: func(_ context.Context, method string, p map[string]any) (any, error) {
		switch method {
		case "quota.get":
			return map[string]any{"UserQuota:1": map[string]any{"gpu": 100}}, nil
		case "portal.read":
			return domain.PortalPage{Section: p["section"].(string), Models: []domain.PortalModel{{ID: "qwen3.8-27b", Name: "Qwen3.8", Kind: "chat"}}}, nil
		default:
			return domain.StatusReport{Source: "live"}, nil
		}
	}}
	w := fixtureWorkspace(t, b)
	w.report.Instances = []domain.Instance{{
		ID: "205", Name: "gpu-alpha", State: "running", Reserved: true,
		Nodes: []domain.Node{{
			ID: "9", Name: "n0", State: "running",
			Services: []domain.Service{{ID: "svc", Name: "jupyter", Healthy: true, InnerPort: 8888}},
		}},
	}}
	w.report.Routes = []domain.Route{{InstanceID: "205", NodeID: "9", State: "ready"}}
	w.report.Runs = []domain.Run{{ID: "job-7", Kind: "job", Name: "gpu-alpha", JobName: "train-bert", State: "running"}}
	w.cachedModels = []domain.PortalModel{{ID: "qwen3.8-27b", Name: "Qwen3.8", Kind: "chat"}}

	// Opening Ctrl+K triggers zero RPCs and starts immediately in filter/typing mode.
	navPress(w, tcell.KeyCtrlK)
	if !w.current().palette || !w.filtering || len(b.observed()) != 0 {
		t.Fatalf("palette state invalid: palette=%v filtering=%v calls=%d", w.current().palette, w.filtering, len(b.observed()))
	}

	// Fuzzy search for instance name jumps directly to instance detail on Tab 2.
	navType(w, "gpu-alpha")
	navPress(w, tcell.KeyEnter)
	if w.activeTab != tabCompute || w.current().bench != "instance" || w.current().instanceID != "205" {
		t.Fatalf("expected jump to instance 205, tab=%d bench=%q id=%q", w.activeTab, w.current().bench, w.current().instanceID)
	}

	// Search "转发" finds the running Jupyter forward entry.
	navPress(w, tcell.KeyCtrlK)
	navType(w, "转发")
	v := w.view(w.current())
	if len(v.rows) == 0 || !strings.Contains(v.rows[0].title, "jupyter") {
		t.Fatalf("expected jupyter forward match at top, got %+v", v.rows)
	}
	// Close with Ctrl+K toggle.
	navPress(w, tcell.KeyCtrlK)
	if w.current().palette {
		t.Fatal("second Ctrl+K did not close command palette")
	}

	// Search "配额" jumps directly to Tab 2 quota sub-view.
	navPress(w, tcell.KeyCtrlK)
	navType(w, "算力配额")
	navPress(w, tcell.KeyEnter)
	if w.activeTab != tabCompute || w.current().command != "bupt compute quota" {
		t.Fatalf("expected jump to quota sub-view on tab 2, tab=%d cmd=%q", w.activeTab, w.current().command)
	}

	// Search "网盘" jumps directly to Persistent Storage on Tab 3.
	navPress(w, tcell.KeyCtrlK)
	navType(w, "网盘")
	navPress(w, tcell.KeyEnter)
	if w.activeTab != tabStorage {
		t.Fatalf("expected jump to storage on tab 3, tab=%d title=%q", w.activeTab, w.current().title)
	}

	// Search cached model "qwen" with Down navigation selects secondary action and jumps to Tab 1.
	navPress(w, tcell.KeyCtrlK)
	navType(w, "qwen")
	navPress(w, tcell.KeyDown)
	if w.current().focus != 1 {
		t.Fatalf("Down inside Ctrl+K did not advance match focus, got %d", w.current().focus)
	}
	navPress(w, tcell.KeyEnter)
	if w.activeTab != tabAPI {
		t.Fatalf("expected jump to Tab 1 for model action, got tab=%d", w.activeTab)
	}
}

func TestGlobalKeymapHasZeroConflictsAcrossAllTabs(t *testing.T) {
	b := &fixtureBackend{reply: func(_ context.Context, method string, p map[string]any) (any, error) {
		return domain.PortalPage{Section: "usage"}, nil
	}}
	w := fixtureWorkspace(t, b)
	w.report.Instances = []domain.Instance{{
		ID: "101", Name: "gpu-dev", State: "running", Reserved: true, Managed: true,
		Nodes: []domain.Node{{ID: "1", Name: "n0", State: "running"}},
	}}
	w.report.Routes = []domain.Route{{InstanceID: "101", NodeID: "1", State: "ready"}}

	checkPage := func(label string, p *page) {
		t.Helper()
		for r := range p.shortcuts {
			if reservedGlobalRune(r) {
				t.Errorf("%s: shortcut %q collides with reserved global key", label, string(r))
			}
		}
		v := w.view(p)
		seen := map[rune]string{}
		for _, item := range v.rows {
			if item.hotkey == 0 {
				continue
			}
			if reservedGlobalRune(item.hotkey) {
				t.Errorf("%s: row %q hotkey %q collides with reserved global key", label, item.key, string(item.hotkey))
			}
			if prev, dup := seen[item.hotkey]; dup {
				t.Errorf("%s: duplicate row hotkey %q on %q and %q", label, string(item.hotkey), prev, item.key)
			}
			seen[item.hotkey] = item.key
		}
	}

	for i := range w.tabs {
		w.switchTab(i)
		checkPage(w.tabs[i].label, w.current())
	}
	w.switchTab(tabCompute)
	w.instancePage("101")
	checkPage("instance-detail", w.current())
	w.createForm(domain.Spec{ID: "spec-1", Name: "PyTorch"}, nil)
	checkPage("create-form", w.current())
}

func TestSubTabBarMouseClickAndDirectChatEntryAndHumanFormatters(t *testing.T) {
	b := &fixtureBackend{reply: func(_ context.Context, method string, p map[string]any) (any, error) {
		switch method {
		case "resources.overview":
			return domain.ResourceOverview{CatalogSource: "live"}, nil
		case "quota.get":
			return map[string]any{"UserQuota:1": map[string]any{"gpu": 100}}, nil
		case "portal.read":
			switch p["section"] {
			case "model":
				return domain.PortalPage{Section: "model", Models: []domain.PortalModel{{ID: "qwen-chat", Name: "Qwen Chat", Kind: "chat", Health: "ok"}}}, nil
			case "key":
				return domain.PortalPage{Section: "key"}, nil
			default:
				return domain.PortalPage{Section: "usage", Data: map[string]any{"days": 7, "usageAvailable": true}}, nil
			}
		case "compute.read":
			return map[string]any{"section": "billing", "items": []any{}}, nil
		default:
			return domain.StatusReport{Source: "live"}, nil
		}
	}}
	w := fixtureWorkspace(t, b)
	s := w.screen.(tcell.SimulationScreen)
	s.SetSize(112, 26)

	// Tab 2: sub-tab bar renders 5 sub-tabs and responds to mouse click.
	w.switchTab(tabCompute)
	w.draw()
	if len(w.subTabHits) != 5 {
		t.Fatalf("expected 5 compute sub-tabs, got %d", len(w.subTabHits))
	}
	subLine := navLine(w, w.subTabY)
	for _, want := range []string{"我的服务器", "算力池", "机型与报价", "后台任务", "配额与配置"} {
		if !strings.Contains(subLine, want) {
			t.Fatalf("compute sub-tab bar missing %q: %q", want, subLine)
		}
	}
	// Click the 3rd sub-tab ("机型与报价").
	catalogHit := w.subTabHits[2]
	w.mouse(tcell.NewEventMouse(catalogHit.left+1, w.subTabY, tcell.Button1, 0))
	w.mouse(tcell.NewEventMouse(catalogHit.left+1, w.subTabY, tcell.ButtonNone, 0))
	if w.current().command != "bupt compute catalog" {
		t.Fatalf("clicking catalog sub-tab failed, cmd=%q", w.current().command)
	}

	// Tab 4: sub-tab bar renders 3 sub-tabs ("总览", "大模型明细", "服务器账单") and responds to mouse click.
	w.switchTab(tabUsage)
	waitFor(t, w, func() bool { return !w.current().loading })
	w.draw()
	if len(w.subTabHits) != 3 {
		t.Fatalf("expected 3 billing sub-tabs, got %d", len(w.subTabHits))
	}
	billHit := w.subTabHits[2]
	w.mouse(tcell.NewEventMouse(billHit.left+1, w.subTabY, tcell.Button1, 0))
	w.mouse(tcell.NewEventMouse(billHit.left+1, w.subTabY, tcell.ButtonNone, 0))
	waitFor(t, w, func() bool { return !w.current().loading })
	if w.current().command != "bupt compute usage" {
		t.Fatalf("clicking compute billing sub-tab failed, cmd=%q", w.current().command)
	}

	// Tab 1: sub-tab bar has 5 frequency-ordered views: API 密钥 | 接入代码 | 模型与价格 | 对话调试 | 排行榜.
	w.switchTab(tabAPI)
	w.draw()
	if len(w.subTabHits) != 5 {
		t.Fatalf("expected 5 API sub-tabs, got %d", len(w.subTabHits))
	}
	apiSubLine := navLine(w, w.subTabY)
	for _, want := range []string{"API 密钥", "接入代码", "模型与价格", "对话调试", "排行榜"} {
		if !strings.Contains(apiSubLine, want) {
			t.Fatalf("API sub-tab bar missing %q: %q", want, apiSubLine)
		}
	}
	// Click "对话调试" sub-tab and launch streaming chat workbench on first healthy chat model.
	trialHit := w.subTabHits[3]
	w.mouse(tcell.NewEventMouse(trialHit.left+1, w.subTabY, tcell.Button1, 0))
	w.mouse(tcell.NewEventMouse(trialHit.left+1, w.subTabY, tcell.ButtonNone, 0))
	waitFor(t, w, func() bool { return !w.current().loading })
	click(t, w, "trial-chat")
	waitFor(t, w, func() bool { return !w.current().loading && w.current().custom != nil })
	cw, ok := w.current().custom.(*chatWorkbench)
	if !ok || w.current().title != "对话与调试" || cw.form.model.ID != "qwen-chat" {
		t.Fatalf("expected direct chat workbench on qwen-chat, title=%q custom=%T", w.current().title, w.current().custom)
	}

	// Formatting helpers: human-readable file sizes and runtimes.
	if got := formatByteSize(512); got != "512 B" {
		t.Errorf("formatByteSize(512) = %q", got)
	}
	if got := formatByteSize(1536); got != "1.5 KiB" {
		t.Errorf("formatByteSize(1536) = %q", got)
	}
	if got := formatByteSize(2147483648); got != "2.0 GiB" {
		t.Errorf("formatByteSize(2GiB) = %q", got)
	}
	if got := formatByteSize(-1); got != "—" {
		t.Errorf("formatByteSize(-1) = %q", got)
	}
	if got := formatSecondsHuman(big.NewInt(45)); got != "45 秒" {
		t.Errorf("formatSecondsHuman(45) = %q", got)
	}
	if got := formatSecondsHuman(big.NewInt(185)); got != "3 分 5 秒" {
		t.Errorf("formatSecondsHuman(185) = %q", got)
	}
	if got := formatSecondsHuman(big.NewInt(7320)); got != "2 小时 2 分" {
		t.Errorf("formatSecondsHuman(7320) = %q", got)
	}
}

func TestUXAuditFixesSubTabNavigationEscFilterReviewFocusSnapshotPromptAndNativeForms(t *testing.T) {
	var fg TerminalAction
	b := &fixtureBackend{reply: func(_ context.Context, method string, p map[string]any) (any, error) {
		switch method {
		case "resources.overview":
			return domain.ResourceOverview{CatalogSource: "live", Pools: []domain.ResourcePool{{ID: "p1", Name: "GPU", Templates: []domain.TemplateSummary{{ID: "s1", Name: "A100"}}}}}, nil
		case "spec.estimate":
			return map[string]any{"points_per_day": "9.5"}, nil
		case "snapshot.restore":
			return map[string]any{"dry_run": true}, nil
		case "compute.read":
			if p["section"] == "capabilities" {
				return map[string]any{"app": true, "hpc": false, "dataset": true}, nil
			}
			return map[string]any{"items": []any{}}, nil
		case "portal.read":
			return domain.PortalPage{Section: p["section"].(string)}, nil
		default:
			return domain.StatusReport{Source: "live"}, nil
		}
	}}
	w := fixtureWorkspace(t, b)
	w.Foreground = func(_ context.Context, a TerminalAction) error { fg = a; return nil }
	w.report.Instances = []domain.Instance{{
		ID: "101", Name: "gpu-dev", State: "stopped", Reserved: true,
		Nodes: []domain.Node{{
			ID: "7", Name: "n0", Type: "qemu", State: "stopped",
			Snapshots: []map[string]any{{"eid": "snap-1", "name": "clean-env"}},
			Storages:  []map[string]any{{"storageName": "cloud-disk", "mountPath": "/mnt/work"}},
		}},
	}}
	w.report.Routes = []domain.Route{{InstanceID: "101", NodeID: "7", State: "ready"}}

	// 1. Sub-page Esc clears filter BEFORE backing out.
	w.switchTab(tabCompute)
	click(t, w, "101")
	detail := w.current()
	navType(w, "/不存在的词")
	navPress(w, tcell.KeyEnter)
	if detail.filter == "" {
		t.Fatal("filter not active on sub-page")
	}
	navPress(w, tcell.KeyEscape)
	if w.current() != detail || detail.filter != "" {
		t.Fatalf("Esc on filtered sub-page exited instead of clearing filter: page=%q filter=%q", w.current().title, detail.filter)
	}

	// 2. Snapshot restore asks for snapshot name (NOT "输入实例 ID ... 确认永久删除") and review page focuses button immediately!
	click(t, w, "node/7")
	click(t, w, "snapshots")
	click(t, w, "snap-1")
	click(t, w, "restore")
	waitFor(t, w, func() bool { return !w.current().loading })
	reviewPage := w.current()
	reviewView := w.view(reviewPage)
	if sel := reviewPage.selected(reviewView); sel == nil || sel.key != "back" {
		t.Fatalf("review page should immediately focus an actionable row (no dead reading state), got %+v", sel)
	}
	click(t, w, "submit")
	if w.input == nil || !strings.Contains(w.input.title, "快照名 clean-env") || strings.Contains(w.input.title, "永久删除") {
		t.Fatalf("snapshot restore prompt misleading: %+v", w.input)
	}
	navPress(w, tcell.KeyEscape)

	// 3. Pressing '2' while deep inside Tab 2 resets straight back to Tab 2 root!
	navType(w, "2")
	if len(w.pages) != 1 || w.current().title != "算力服务器" {
		t.Fatalf("re-tapping active tab key did not reset to root: depth=%d title=%q", len(w.pages), w.current().title)
	}

	// 4. Pressing 'n' on Tab 2 "机型与报价" works (was silently broken!) and enables live hover quotes in picker!
	w.current().setSubView("catalog")
	navType(w, "n")
	waitFor(t, w, func() bool { return !w.current().loading })
	if w.current().title != "选择服务器机型" || w.current().onFocus == nil {
		t.Fatalf("n on catalog failed or create picker lost live hover quoting: title=%q hasOnFocus=%v", w.current().title, w.current().onFocus != nil)
	}
	navType(w, "2")
	w.current().setSubView("instances")

	// 5. Native 2-step port forward on running single-node server.
	w.report.Instances[0].State = "running"
	w.report.Instances[0].Nodes[0].State = "running"
	click(t, w, "101")
	click(t, w, "forward")
	if w.input == nil {
		t.Fatal("port forward did not prompt directly for port")
	}
	navType(w, "8888")
	navPress(w, tcell.KeyEnter)
	if fg.Name != "forward" || len(fg.Args) != 2 || fg.Args[0] != "101" || fg.Args[1] != "8888" {
		t.Fatalf("native 2-step port forward failed: %+v", fg)
	}

	// 6. Ctrl+K -> 服务器账单 switches Tab 4's root sub-view cleanly without pushing a duplicate 账单 page.
	navPress(w, tcell.KeyCtrlK)
	navType(w, "服务器账单")
	navPress(w, tcell.KeyEnter)
	if w.activeTab != tabUsage || len(w.pages) != 1 || w.current().command != "bupt compute usage" {
		t.Fatalf("Ctrl+K 服务器账单 stacked duplicate page: tab=%d depth=%d cmd=%q", w.activeTab, len(w.pages), w.current().command)
	}

	// 7. Native readable Chinese "服务开放情况" (no CLI flag builder / raw JSON).
	navType(w, "5")
	click(t, w, "features")
	waitFor(t, w, func() bool { return !w.current().loading })
	fv := w.view(w.current())
	var featText strings.Builder
	for _, r := range fv.rows {
		featText.WriteString(r.title + " " + r.detail + "\n")
	}
	if !strings.Contains(featText.String(), "✓ 已开放") || !strings.Contains(featText.String(), "— 未开放") {
		t.Fatalf("features page did not render readable Chinese status: %s", featText.String())
	}

	// 8. Shell command splitter for 1-line job form.
	parts, err := splitShellCommand(`python train.py --name "my run" --lr=1e-4`)
	if err != nil || len(parts) != 5 || parts[3] != "my run" {
		t.Fatalf("splitShellCommand failed: %v %v", parts, err)
	}
}
