package tui

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"bupt.local/cli/internal/domain"
	"github.com/gdamore/tcell/v2"
)

func TestCreateFormCleanupPolicyAdvancedFoldF2AndQuitGuard(t *testing.T) {
	var seenCleanup string
	b := &fixtureBackend{reply: func(_ context.Context, method string, p map[string]any) (any, error) {
		switch method {
		case "spec.estimate":
			return map[string]any{"points_per_day": "2.5"}, nil
		case "instance.create":
			if pol, ok := p["policy"].(map[string]any); ok {
				seenCleanup, _ = pol["cleanup"].(string)
			}
			return map[string]any{"dry_run": true, "points_per_day": "2.5", "billing_start": domain.BillingNoticeCreate, "run": domain.Run{Deadline: time.Now().Add(time.Hour), Policy: domain.RunPolicy{Cleanup: seenCleanup}}}, nil
		}
		return nil, nil
	}}
	w := fixtureWorkspace(t, b)
	w.createForm(domain.Spec{ID: "spec-1", Name: "PyTorch"}, nil)
	form := w.current()
	if form.nextKey != "preview" {
		t.Fatalf("expected F2 nextKey=preview, got %q", form.nextKey)
	}
	v := w.view(form)
	if _, ok := findPortalRow(v, "allocate"); ok {
		t.Fatal("low-frequency allocate mode should be collapsed under advanced options")
	}
	if _, ok := findPortalRow(v, "group/advanced"); !ok {
		t.Fatal("missing collapsible advanced options group")
	}
	// Choose cleanup policy via picker: release -> none
	click(t, w, "cleanup")
	if w.current().title != "选择到期自动处理" {
		t.Fatalf("expected cleanup picker, got %q", w.current().title)
	}
	click(t, w, "none")
	r, ok := objectRow(t, w, "cleanup")
	if !ok || !strings.Contains(r.detail, "保留运行") {
		t.Fatalf("expected cleanup=none summary, got %+v", r)
	}
	// Editing name makes the form dirty; q should ask confirmation rather than quitting immediately.
	click(t, w, "name")
	navType(w, "train-weights")
	navPress(w, tcell.KeyEnter)
	navType(w, "q")
	if w.quit || !w.current().quitConfirm {
		t.Fatal("dirty form quit without confirmation")
	}
	navPress(w, tcell.KeyEscape)
	if w.current() != form || w.quit {
		t.Fatal("Esc from quit confirmation did not stay on form")
	}
	// F2 triggers preview with the chosen cleanup=none policy.
	navPress(w, tcell.KeyF2)
	waitFor(t, w, func() bool { return !w.current().loading })
	if seenCleanup != "none" || w.current().title != "确认新建服务器" {
		t.Fatalf("expected review with cleanup=none, got cleanup=%q title=%q", seenCleanup, w.current().title)
	}
	// Clearing draft restores default cleanup policy.
	w.back()
	click(t, w, "group/advanced")
	if _, ok := objectRow(t, w, "allocate"); !ok {
		t.Fatal("expanding advanced options did not reveal allocate mode")
	}
	click(t, w, "clear-draft")
	r, _ = objectRow(t, w, "cleanup")
	if !strings.Contains(r.detail, "停止并归还算力") {
		t.Fatalf("clear-draft did not reset cleanup to default: %+v", r)
	}
}

func TestInstanceDetailGroupingAndZeroConflictHotkeys(t *testing.T) {
	var fg TerminalAction
	b := &fixtureBackend{reply: func(_ context.Context, method string, p map[string]any) (any, error) {
		if method == "down" && p["dry_run"] == true {
			return map[string]any{"dry_run": true, "run": domain.Run{Deadline: time.Now().Add(time.Hour)}}, nil
		}
		return map[string]any{}, nil
	}}
	w := fixtureWorkspace(t, b)
	w.Foreground = func(_ context.Context, act TerminalAction) error { fg = act; return nil }
	w.report.Instances = []domain.Instance{{
		ID: "101", Name: "gpu-train", State: "running", Reserved: true, Managed: true,
		Nodes: []domain.Node{{
			ID: "7", Name: "worker", State: "running",
			Services: []domain.Service{{ID: "svc1", Name: "jupyter", Healthy: true, InnerPort: 8888}},
		}},
	}}
	w.report.Routes = []domain.Route{{InstanceID: "101", NodeID: "7", State: "ready"}}
	w.instancePage("101")
	p := w.current()
	v := w.view(p)
	for _, sec := range []string{"section/connect", "section/work", "section/lifecycle", "section/inspect"} {
		r, ok := findPortalRow(v, sec)
		if !ok || r.kind != rowSection || r.open != nil {
			t.Fatalf("missing non-interactive section %s: %+v", sec, r)
		}
	}
	// Verify zero conflicts between declared row hotkeys and global reserved runes.
	seenHotkeys := map[rune]string{}
	for _, r := range v.rows {
		if r.hotkey == 0 {
			continue
		}
		if reservedGlobalRune(r.hotkey) {
			t.Fatalf("row %q hotkey %q collides with global reserved key", r.key, string(r.hotkey))
		}
		if prev, dup := seenHotkeys[r.hotkey]; dup {
			t.Fatalf("duplicate hotkey %q on %q and %q", string(r.hotkey), prev, r.key)
		}
		seenHotkeys[r.hotkey] = r.key
	}
	// Verify 'j' moves focus down instead of launching job form.
	initialKey := p.key
	navType(w, "j")
	if w.current() != p || p.key == initialKey {
		t.Fatalf("expected 'j' to move focus on instance page, stayed=%v key=%q", w.current() == p, p.key)
	}
	// 's' launches SSH foreground action.
	navType(w, "s")
	if fg.Name != "ssh" || !slices.Equal(fg.Args, []string{"101"}) {
		t.Fatalf("expected 's' to launch ssh, got %+v", fg)
	}
	// 't' opens job form.
	navType(w, "t")
	if w.current().title != "提交后台任务" {
		t.Fatalf("expected 't' to open job form, got %q", w.current().title)
	}
	w.back()
	// 'x' opens stop-and-release review (not destructive immediate submit).
	navType(w, "x")
	waitFor(t, w, func() bool { return !w.current().loading })
	if w.current().title != "确认停止并释放算力" {
		t.Fatalf("expected 'x' to open endReview, got %q", w.current().title)
	}
}

func TestUnifiedEditorEscCancelsAndF2SubmitsAndBackspaceStays(t *testing.T) {
	submitted := false
	model := domain.PortalModel{ID: "embed-1", Kind: "embedding"}
	tmpl, _ := domain.TrialFor(model)
	b := &fixtureBackend{reply: func(_ context.Context, method string, p map[string]any) (any, error) {
		if method == "portal.trial" {
			submitted = true
			cost := 1.4e-05
			return domain.TrialResult{Model: model.ID, Kind: "embedding", Vectors: [][]float64{{1, 0}}, CostPoints: &cost, ElapsedMS: 120}, nil
		}
		return domain.PortalPage{Section: "key", Keys: []domain.PortalKey{{ID: "k1", Status: "active", Stored: true, Models: []string{model.ID}}}}, nil
	}}
	w := fixtureWorkspace(t, b)
	w.modelPlayground(model, tmpl)
	p := w.current()
	waitFor(t, w, func() bool { return !p.loading })
	// Backspace with empty filter must NOT leave the page.
	depth := len(w.pages)
	navPress(w, tcell.KeyBackspace2)
	if len(w.pages) != depth {
		t.Fatal("Backspace navigated back when no filter was active")
	}
	// Multi-line editor: Esc discards changes just like single-line prompt.
	click(t, w, "item-0")
	typeTrialText(w, "discard-me")
	trialKey(w, tcell.KeyEscape)
	if p.editor != nil {
		t.Fatal("Esc did not close multi-line editor")
	}
	if r, _ := objectRow(t, w, "item-0"); strings.Contains(r.detail, "discard-me") {
		t.Fatalf("Esc saved draft instead of discarding: %+v", r)
	}
	// Ctrl+S saves draft without submitting.
	click(t, w, "item-0")
	typeTrialText(w, "keep-me")
	trialKey(w, tcell.KeyCtrlS)
	if submitted {
		t.Fatal("Ctrl+S unexpectedly submitted")
	}
	if r, _ := objectRow(t, w, "item-0"); !strings.Contains(r.detail, "keep-me") {
		t.Fatalf("Ctrl+S did not persist draft: %+v", r)
	}
	// F2 inside editor saves and submits immediately, and tiny cost renders without scientific notation.
	click(t, w, "item-0")
	typeTrialText(w, " now")
	trialKey(w, tcell.KeyF2)
	waitFor(t, w, func() bool { return !p.submitting })
	if !submitted {
		t.Fatal("F2 inside editor did not submit")
	}
	v := w.view(p)
	if !strings.Contains(v.panelFooter, "< 0.0001 积分") || strings.Contains(v.panelFooter, "e-") {
		t.Fatalf("unexpected formatted cost footer: %q", v.panelFooter)
	}
}
