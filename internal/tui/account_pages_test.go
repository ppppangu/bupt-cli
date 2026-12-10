package tui

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"bupt.local/cli/internal/domain"
	"github.com/gdamore/tcell/v2"
)

func TestLoginRefreshesMetadataOnExamplesAndTrialPages(t *testing.T) {
	for _, tc := range []struct{ entry, denied string }{{"guide", "guide"}, {"guide", "model"}, {"trial", "key"}} {
		t.Run(tc.entry+"_"+tc.denied, func(t *testing.T) {
			w, b := testWindow(t, false, filepath.Join(t.TempDir(), "config"))
			var authorized atomic.Bool
			b.reply = func(_ context.Context, method string, params map[string]any) (any, error) {
				if method != "portal.read" {
					return nil, errors.New("unexpected write or inference request")
				}
				section := params["section"].(string)
				if section == tc.denied && !authorized.Load() {
					return nil, domain.E("AUTH_REQUIRED", "metadata needs a login")
				}
				page := domain.PortalPage{Section: section}
				switch section {
				case "guide":
					page.Data = map[string]any{"base_url": "https://example.edu/v1"}
				case "model":
					page.Models = []domain.PortalModel{{ID: "chat", Kind: "chat"}}
				case "key":
					page.Keys = []domain.PortalKey{{ID: "new-key", Stored: true, Status: "active", Models: []string{"chat"}}}
				}
				return page, nil
			}
			w.startAccountView()
			stream := b.stream(t, true)
			if tc.entry == "guide" {
				w.current().setSubView("guide")
			} else {
				w.openDirectChatTrial()
			}
			p := w.current()
			waitFor(t, w, func() bool { return !p.loading && (tc.entry != "trial" || p.custom != nil) })
			if !p.blockedByLogin || p.problem != "" {
				t.Fatal("partial metadata did not register a recoverable rejection")
			}
			hasDraft := tc.entry == "trial" || tc.denied == "guide"
			if tc.entry == "trial" {
				// Chat workbench starts focused in composer; type directly.
				navType(w, "临时输入")
			} else if hasDraft {
				click(t, w, "prompt")
				trialKey(w, tcell.KeyCtrlU)
				typeTrialText(w, "临时输入")
			}
			editor := w.current().editor
			cw, _ := p.custom.(*chatWorkbench)
			before := len(b.observed())
			authorized.Store(true)
			stream.send(t, positiveFrame(w.Config.Selected))
			waitFor(t, w, func() bool { return w.bar.snapshot.Platform == "authenticated" })
			if editor != w.current().editor {
				t.Fatal("external login replaced the active editor")
			}
			if w.current() != p {
				if len(b.observed()) != before {
					t.Fatal("read hidden example page before returning to it")
				}
				trialKey(w, tcell.KeyCtrlS)
				w.back()
			}
			waitFor(t, w, func() bool { return !p.loading && !p.blockedByLogin })
			for _, call := range b.observed()[before:] {
				if call.method != "portal.read" || call.params["refresh"] != true {
					t.Fatalf("unexpected post-login request: %+v", call)
				}
			}
			expected := 2
			if tc.entry == "trial" {
				expected = 1
			}
			if len(b.observed()) != before+expected || p.problem != "" {
				t.Fatal("metadata was not refreshed exactly once per section", b.observed())
			}
			if tc.entry == "trial" {
				if cw == nil || cw.form.key != "new-key" || cw.composerText() != "临时输入" {
					t.Fatalf("chat workbench did not restore key and retain draft: key=%q draft=%q", cw.form.key, cw.composerText())
				}
				return
			}
			if w.current().editor != nil {
				trialKey(w, tcell.KeyCtrlS)
			}
			click(t, w, "base")
			if string(w.screen.(tcell.SimulationScreen).GetClipboardData()) != "https://example.edu/v1" {
				t.Fatal("missing recovered gateway")
			}
			if hasDraft {
				for _, r := range w.view(w.current()).rows {
					if r.key == "prompt" && strings.Contains(r.detail, "临时输入") {
						return
					}
				}
				t.Fatal("lost model draft")
			}
		})
	}
}
