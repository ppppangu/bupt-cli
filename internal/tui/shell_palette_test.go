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
	if w.current().title != "更多操作与维护" {
		t.Fatalf("expected maintenance page, got %q", w.current().title)
	}

	// Switch to Tab 3, Tab 1, and back to Tab 2: stack must be preserved intact.
	navType(w, "3")
	if w.activeTab != tabStorage || w.current().title != "存储资源" {
		t.Fatalf("expected tab 3 storage, active=%d title=%q", w.activeTab, w.current().title)
	}
	navType(w, "1")
	navType(w, "2")
	if w.current().title != "更多操作与维护" {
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

	// Tab 2: sub-tab bar renders 4 sub-tabs and responds to mouse click.
	w.switchTab(tabCompute)
	w.draw()
	if len(w.subTabHits) != 4 {
		t.Fatalf("expected 4 compute sub-tabs, got %d", len(w.subTabHits))
	}
	subLine := navLine(w, w.subTabY)
	for _, want := range []string{"我的服务器", "后台任务", "机型与报价", "配额与配置"} {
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

	// Tab 1: hotkey 'd' opens streaming chat workbench directly on first healthy chat model.
	w.switchTab(tabAPI)
	navType(w, "d")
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
