package tui

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"bupt.local/cli/internal/config"
	"bupt.local/cli/internal/domain"
	"bupt.local/cli/internal/navigation"
	"github.com/gdamore/tcell/v2"
)

type observed struct {
	method string
	params map[string]any
}
type fixtureBackend struct {
	mu    sync.Mutex
	calls []observed
	reply func(context.Context, string, map[string]any) (any, error)
}

func (f *fixtureBackend) Call(ctx context.Context, method string, params, out any) error {
	var m map[string]any
	_ = json.Unmarshal(domain.Result(params), &m)
	f.mu.Lock()
	f.calls = append(f.calls, observed{method, m})
	f.mu.Unlock()
	value, err := f.reply(ctx, method, m)
	if err != nil {
		return err
	}
	return json.Unmarshal(domain.Result(value), out)
}
func (f *fixtureBackend) Stream(context.Context, string, any, io.Reader, io.Writer) (map[string]any, error) {
	return nil, errors.New("unexpected stream")
}
func (f *fixtureBackend) observed() []observed {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]observed{}, f.calls...)
}
func fixtureWorkspace(t *testing.T, f *fixtureBackend) *workspace {
	t.Helper()
	ctx, stop := context.WithCancel(t.Context())
	t.Cleanup(stop)
	cfg, e := config.Load(config.Options{HomeDir: t.TempDir(), Env: map[string]string{}, NoProject: true})
	if e != nil {
		t.Fatal(e)
	}
	cfg.Policy.MaxRuntime = "20m"
	s := tcell.NewSimulationScreen("UTF-8")
	if e := s.Init(); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(s.Fini)
	s.SetSize(80, 24)
	w := &workspace{Options: Options{Config: cfg, Backend: f, Timeout: time.Second}, screen: s, ctx: ctx, events: make(chan func(), 16), hasReport: true,
		report: domain.StatusReport{Profile: "test", Platform: "authenticated", Gateway: "authenticated", Source: "live", SnapshotAvailable: true, Instances: []domain.Instance{{ID: "101", Name: "gpu-dev", State: "stopped"}}, Runs: []domain.Run{}}}
	w.initShell()
	return w
}
func click(t *testing.T, w *workspace, key string) {
	t.Helper()
	for i, r := range w.view(w.current()).rows {
		if r.key == key {
			w.move(i)
			w.handleKey(tcell.NewEventKey(tcell.KeyEnter, 0, 0))
			return
		}
	}
	t.Fatalf("row %q missing on %q", key, w.current().title)
}
func waitFor(t *testing.T, w *workspace, predicate func() bool) {
	t.Helper()
	deadline := time.After(3 * time.Second)
	for !predicate() {
		select {
		case f := <-w.events:
			f()
		case <-deadline:
			t.Fatalf("timed out on %s", w.current().title)
		}
	}
}
func TestNavigationPreviewsThenSubmitsOnceByStableID(t *testing.T) {
	f := &fixtureBackend{reply: func(_ context.Context, method string, p map[string]any) (any, error) {
		switch method {
		case "instance.start":
			if p["dry_run"] == true {
				return map[string]any{"dry_run": true, "points_per_day": "1.25", "billing_start": "从预留开始可能计费", "run": domain.Run{InstanceID: "101", Deadline: time.Now().Add(20 * time.Minute), Policy: domain.RunPolicy{Cleanup: "release"}}}, nil
			}
			return domain.Run{ID: "run-receipt"}, nil
		case "status.get":
			return domain.StatusReport{Source: "live", Platform: "authenticated", Runs: []domain.Run{{ID: "run-receipt", Name: "gpu-dev", State: "preparing"}}}, nil
		}
		return nil, errors.New("unexpected method " + method)
	}}
	w := fixtureWorkspace(t, f)
	w.report.Instances[0].Reserved = true
	w.switchTab(tabCompute)
	click(t, w, "101")
	click(t, w, "start")
	if len(f.observed()) != 0 {
		t.Fatal("browsing submitted a request")
	}
	click(t, w, "preview")
	waitFor(t, w, func() bool { return !w.current().loading })
	if len(f.observed()) != 1 || f.observed()[0].params["dry_run"] != true {
		t.Fatal(f.observed())
	}
	w.back()
	if w.current().title != "启动服务器" {
		t.Fatal(w.current().title)
	}
	click(t, w, "preview")
	waitFor(t, w, func() bool { return !w.current().loading })
	click(t, w, "submit")
	w.activate()
	waitFor(t, w, func() bool { return w.current().bench == "instance" && w.current().tracking != nil && !w.refreshing })
	var submitted []observed
	var previewKey any
	for _, c := range f.observed() {
		if c.method != "instance.start" {
			continue
		}
		if c.params["dry_run"] == true {
			previewKey = c.params["idempotency_key"]
		} else {
			submitted = append(submitted, c)
		}
	}
	if len(submitted) != 1 {
		t.Fatal(f.observed())
	}
	p := submitted[0].params
	if p["target"] != "101" || p["adopt"] != true || p["wait"] != false || p["max_runtime"] != "20m" || p["idempotency_key"] == "" || p["idempotency_key"] != previewKey {
		t.Fatal(p)
	}
}
func TestCachedBrowsingAndCancelOfSlowList(t *testing.T) {
	started := make(chan struct{})
	cancelled := make(chan struct{})
	f := &fixtureBackend{reply: func(ctx context.Context, method string, p map[string]any) (any, error) {
		if method == "status.get" && p["cached"] == true {
			return domain.StatusReport{Source: "cached"}, nil
		}
		if method == "data.config" {
			close(started)
			<-ctx.Done()
			close(cancelled)
			return nil, ctx.Err()
		}
		return nil, errors.New("unexpected " + method)
	}}
	w := fixtureWorkspace(t, f)
	w.Cached = true
	w.refreshStatus(true)
	waitFor(t, w, func() bool { return !w.refreshing })
	w.switchTab(tabStorage)
	if w.current().problem == "" || len(f.observed()) != 1 {
		t.Fatal(f.observed())
	}
	w.Cached = false
	w.refresh()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("read never started")
	}
	w.current().setSubView("transfer")
	select {
	case <-cancelled:
	case <-time.After(time.Second):
		t.Fatal("leaving a sub-tab did not cancel its fetch")
	}
	if w.current().title != "存储资源" || w.current().command != "bupt cp --help" {
		t.Fatal(w.current().title, w.current().command)
	}
}
func TestProgressiveScreenFitsSmallTerminalAndIgnoresPastedCommands(t *testing.T) {
	w := fixtureWorkspace(t, &fixtureBackend{})
	for _, size := range [][2]int{{100, 26}, {52, 15}, {30, 10}} {
		s := w.screen.(tcell.SimulationScreen)
		s.SetSize(size[0], size[1])
		w.draw()
		if w.listHeight < 1 || w.listTop+w.listHeight > size[1] {
			t.Fatal(size, w.listTop, w.listHeight)
		}
		var screen strings.Builder
		for y := 0; y < size[1]; y++ {
			for x := 0; x < size[0]; {
				r, comb, _, width := s.GetContent(x, y)
				screen.WriteRune(r)
				screen.WriteString(string(comb))
				x += max(1, width)
			}
			screen.WriteByte('\n')
		}
		if !strings.Contains(screen.String(), "模型") || strings.Contains(screen.String(), "--force-stop") {
			t.Fatalf("wrong first layer: %q", screen.String())
		}
	}
	w.paste = true
	w.handleKey(tcell.NewEventKey(tcell.KeyRune, 'q', 0))
	w.handleKey(tcell.NewEventKey(tcell.KeyEnter, 0, 0))
	if w.quit || len(w.pages) != 1 {
		t.Fatal("pasted characters activated navigation")
	}
	w.paste = false
	area, _ := navigation.Find("compute")
	w.openArea(area)
	w.report.Instances = append(w.report.Instances, domain.Instance{ID: "102", Name: "second"})
	rows := w.view(w.current()).rows
	idx := slices.IndexFunc(rows, func(r row) bool { return r.key == "102" })
	w.move(idx)
	w.report.Instances[0], w.report.Instances[1] = w.report.Instances[1], w.report.Instances[0]
	w.draw()
	newIdx := slices.IndexFunc(w.view(w.current()).rows, func(r row) bool { return r.key == "102" })
	if w.current().key != "102" || w.current().focus != newIdx {
		t.Fatal("selection was retargeted on refresh")
	}
}

func TestLoginMenuOffersBothSSOMethodsWithoutStartingEither(t *testing.T) {
	f := &fixtureBackend{}
	w := fixtureWorkspace(t, f)
	w.switchTab(tabAccount)
	click(t, w, "login")
	choices := w.view(w.current()).rows
	if len(choices) != 2 || choices[0].command != "bupt login" || choices[1].command != "bupt login --sso-password" || len(f.observed()) != 0 {
		t.Fatal("login choices did not reflect the CLI")
	}
	w.back()
	if w.current().title != navigation.AccountTitle {
		t.Fatal("login menu lost its place")
	}
}

func TestTwoServicesExposeModelDetailsAndContextualKeyCreation(t *testing.T) {
	f := &fixtureBackend{reply: func(_ context.Context, method string, p map[string]any) (any, error) {
		if method != "portal.read" {
			t.Fatal("navigation caused a write or compute call", method)
		}
		page := domain.PortalPage{Section: p["section"].(string), Source: "live"}
		if page.Section == "model" {
			page.Models = []domain.PortalModel{{ID: "m-1", Name: "教学模型", Kind: "chat", Health: "ok", Context: "128K"}}
		}
		return page, nil
	}}
	w := fixtureWorkspace(t, f)
	w.current().setSubView("models")
	waitFor(t, w, func() bool { return !w.current().loading })
	click(t, w, "m-1")
	if w.current().command != "bupt api model show m-1" {
		t.Fatal(w.current().command)
	}
	click(t, w, "create")
	waitFor(t, w, func() bool { return !w.current().loading })
	v := w.view(w.current())
	if !strings.Contains(strings.Join(v.facts, " "), "授权模型  m-1") {
		t.Fatal("model creation lost its scope", v.facts)
	}
}

func TestAccountLogoutOpensReviewAndIsHiddenWhenCached(t *testing.T) {
	f := &fixtureBackend{}
	w := fixtureWorkspace(t, f)
	w.acceptAccount(positiveFrame(w.Config.Selected))
	w.switchTab(tabAccount)
	click(t, w, "logout")
	if _, hasBack := objectRow(t, w, "back"); w.current().title != "退出登录" || w.current().command != "bupt logout" || !hasBack || len(f.observed()) != 0 {
		t.Fatal("logout navigation did not open a cancellable preview")
	}
	w.back()
	w.Cached = true
	for _, r := range w.view(w.current()).rows {
		if r.key == "logout" {
			t.Fatal("logout available in cached mode")
		}
	}
}

func TestPlannedNavigationTreeThroughTabShell(t *testing.T) {
	backend := &fixtureBackend{reply: func(_ context.Context, method string, p map[string]any) (any, error) {
		switch method {
		case "portal.read":
			return map[string]any{"section": "usage", "data": map[string]any{"days": 7, "periodCalls": 1, "inputSeries": []int{2}, "outputSeries": []int{4}, "dates": []string{"2026-11-18"}}}, nil
		case "pools.list":
			return domain.ComputePoolsReport{ObservedAt: time.Now(), Pools: []domain.ComputePool{{ID: "1", Name: "instance", DisplayName: "普惠1号资源池"}}}, nil
		case "resources.overview":
			return domain.ResourceOverview{CatalogSource: "live", Pools: []domain.ResourcePool{{ID: "p", Templates: []domain.TemplateSummary{{ID: "7", Name: "教学实例"}}}}}, nil
		case "spec.estimate":
			return map[string]any{"points_per_day": 0}, nil
		default:
			return nil, errors.New("unexpected navigation call " + method)
		}
	}}
	w := fixtureWorkspace(t, backend)
	names := func(prefix string) []string {
		var out []string
		for _, r := range w.view(w.current()).rows {
			if r.kind == rowSection {
				continue
			}
			if strings.HasPrefix(r.key, prefix) {
				out = append(out, strings.TrimSuffix(r.title, "  · 当前"))
			}
		}
		return out
	}
	check := func(prefix string, want ...string) {
		t.Helper()
		if got := names(prefix); !slices.Equal(got, want) {
			t.Fatalf("%s menu: %v; want %v", w.current().title, got, want)
		}
	}
	for _, width := range []int{60, 80, 120} {
		w.screen.(tcell.SimulationScreen).SetSize(width, 24)
		navType(w, "1")
		if v := w.view(w.current()); v.subTabs == nil || len(v.subTabs.items) != 5 || v.subTabs.items[0].id != "keys" || v.subTabs.items[4].id != "leaderboard" {
			t.Fatalf("tab 1 sub-tabs unexpected: %+v", v.subTabs)
		}
		navType(w, "2")
		if _, ok := objectRow(t, w, "101"); !ok {
			t.Fatal("tab 2 did not land directly on servers")
		}
		navPress(w, tcell.KeyRight) // → 算力池
		waitFor(t, w, func() bool { _, ok := objectRow(t, w, "pool/instance"); return ok })
		navPress(w, tcell.KeyRight) // → 机型与报价
		waitFor(t, w, func() bool { _, ok := objectRow(t, w, "spec/7"); return ok })
		w.draw()
		if w.current().key != "spec/7" {
			t.Fatalf("catalog sub-tab did not focus spec/7: %q", w.current().key)
		}
		navPress(w, tcell.KeyRight)
		if w.current().command != "bupt compute job ls --filter kind=job" {
			t.Fatalf("Right arrow did not switch to background tasks: %q", w.current().command)
		}
		navPress(w, tcell.KeyRight)
		if _, ok := objectRow(t, w, "group/more"); !ok {
			t.Fatal("quota sub-tab missing folded more compute services")
		}
		navPress(w, tcell.KeyRight)
		navType(w, "3")
		if v := w.view(w.current()); v.subTabs == nil || len(v.subTabs.items) != 4 || v.subTabs.items[0].id != "stores" {
			t.Fatalf("tab 3 sub-tabs unexpected: %+v", v.subTabs)
		}
		navPress(w, tcell.KeyRight)
		if w.current().command != "bupt cp --help" {
			t.Fatalf("tab 3 Right arrow did not switch to direct transfer: %q", w.current().command)
		}
		navPress(w, tcell.KeyLeft)
		navType(w, "4")
		usage := w.current()
		waitFor(t, w, func() bool { return !usage.loading })
		if v := w.view(usage); v.subTabs == nil || len(v.subTabs.items) != 3 {
			t.Fatalf("billing sub-tab bar missing: %+v", v.subTabs)
		}
		navPress(w, tcell.KeyRight)
		if _, ok := objectRow(t, w, "in"); !ok || w.current() != usage {
			t.Fatal("model billing sub-tab missing trend data")
		}
		if _, ok := objectRow(t, w, "day/1"); !ok {
			t.Fatal("model billing sub-tab missing daily breakdown")
		}
		navPress(w, tcell.KeyLeft)
		navType(w, "5")
		if w.current().title != navigation.AccountTitle {
			t.Fatalf("tab 5 did not open account: %q", w.current().title)
		}
		click(t, w, "help-home")
		check("", "反馈与联系作者", "使用帮助", "运行诊断")
		click(t, w, "feedback-topics")
		waitFor(t, w, func() bool { return !w.current().loading })
		if v := w.view(w.current()); len(v.rows) < 3 || v.rows[0].key != "copy-mail" || v.rows[1].key != "copy-email" {
			t.Fatalf("simplified feedback page rows unexpected: %+v", v.rows)
		}
		click(t, w, "copy-mail")
		if clip := string(w.screen.(tcell.SimulationScreen).GetClipboardData()); !strings.Contains(clip, "bupt 脱敏诊断") || !strings.Contains(clip, "收件人：") {
			t.Fatalf("feedback copy did not include sanitized diagnostics: %q", clip)
		}
		w.back()
		click(t, w, "usage-help")
		check("", "快捷键说明", "大模型 API 指南", "开卡与存储使用")
		click(t, w, "keys")
		click(t, w, "tutorials")
		if _, ok := objectRow(t, w, "compute"); !ok {
			t.Fatal("complete tutorials inaccessible")
		}
		navType(w, "5") // Re-tapping active tab key returns directly to Tab 5 root!
		if len(w.pages) != 1 || w.current().title != navigation.AccountTitle {
			t.Fatalf("re-tapping tab 5 did not reset to root: depth=%d title=%q", len(w.pages), w.current().title)
		}
		navType(w, "1")
	}
}
