package tui

import (
	"bupt.local/cli/internal/domain"
	"context"
	"encoding/json"
	"github.com/gdamore/tcell/v2"
	"strings"
	"testing"
)

func trialKey(w *workspace, k tcell.Key) { w.handleKey(tcell.NewEventKey(k, 0, 0)) }
func typeTrialText(w *workspace, s string) {
	for _, r := range s {
		if r == '\n' {
			trialKey(w, tcell.KeyEnter)
		} else {
			w.handleKey(tcell.NewEventKey(tcell.KeyRune, r, 0))
		}
	}
}
func TestTypeAndSendOwnTextInTUI(t *testing.T) {
	for _, kind := range []string{"chat", "embedding", "rerank"} {
		t.Run(kind, func(t *testing.T) {
			model := domain.PortalModel{ID: "m-" + kind, Kind: kind}
			tmpl, _ := domain.TrialFor(model)
			sent := make(chan domain.TrialInput, 3)
			release := make(chan struct{})
			f := &fixtureBackend{reply: func(ctx context.Context, method string, p map[string]any) (any, error) {
				if method == "portal.read" {
					page := domain.PortalPage{Section: p["section"].(string)}
					if page.Section == "key" {
						page.Keys = []domain.PortalKey{{ID: "key-ok", Name: "教学", Status: "active", Stored: true, Models: []string{model.ID}}, {ID: "key-disabled", Status: "disabled", Stored: true, Models: []string{model.ID}}}
					}
					if page.Section == "guide" {
						page.Data = map[string]any{"base_url": "https://myai.bupt.edu.cn/llm-gw/v1"}
					}
					return page, nil
				}
				if method != "portal.trial" || p["key_id"] != "key-ok" || p["model"] != model.ID || p["idempotency_key"] == "" {
					t.Error("wrong submit or key", method)
				}
				var in domain.TrialInput
				_ = json.Unmarshal(domain.Result(p["input"]), &in)
				sent <- in
				select {
				case <-release:
				case <-ctx.Done():
					return nil, ctx.Err()
				}
				return domain.TrialResult{Model: model.ID, Kind: kind, Answer: "模型回复在这里", Vectors: [][]float64{{1, 0}}, Ranked: []domain.RankedText{{Index: 1, Text: "候选乙", Score: .9}}}, nil
			}}
			w := fixtureWorkspace(t, f)
			w.modelPlayground(model, tmpl)
			p := w.current()
			waitFor(t, w, func() bool { return !p.loading })
			switch kind {
			case "embedding":
				click(t, w, "item-0")
			case "rerank":
				click(t, w, "query")
			case "chat":
				cw := p.custom.(*chatWorkbench)
				// Empty Enter must not send.
				trialKey(w, tcell.KeyEnter)
				if p.submitting || len(sent) > 0 {
					t.Fatal("chat workbench submitted empty input")
				}
				w.paste = true
				typeTrialText(w, "是我输入的\n下一行")
				w.paste = false
				if p.submitting || len(sent) > 0 {
					t.Fatal("paste submitted chat prompt")
				}
				trialKey(w, tcell.KeyEnter)
				if !p.submitting {
					t.Fatal("explicit Enter did not submit chat turn")
				}
				in := <-sent
				if strings.Join(in.Texts, "") != "是我输入的\n下一行" {
					t.Fatal(in)
				}
				close(release)
				waitFor(t, w, func() bool { return !p.submitting })
				if w.current() != p || len(cw.turns) != 1 || cw.turns[0].assistant != "模型回复在这里" {
					t.Fatalf("chat turn missing reply: %+v", cw.turns)
				}
				trialKey(w, tcell.KeyEscape) // browse mode
				w.refresh()
				waitFor(t, w, func() bool { return !p.loading })
				calls := 0
				for _, c := range f.observed() {
					if c.method == "portal.trial" {
						calls++
					}
				}
				if calls != 1 {
					t.Fatal("extra paid calls", calls)
				}
				return
			}
			if w.current().editor == nil || string(w.current().editor.text) != "" {
				t.Fatal("input is not an empty editable field")
			}
			w.paste = true
			typeTrialText(w, "是我输入的\n下一行")
			trialKey(w, tcell.KeyCtrlD)
			w.paste = false
			if w.current().editor == nil || len(sent) > 0 {
				t.Fatal("paste submitted the prompt")
			}
			if kind == "rerank" {
				trialKey(w, tcell.KeyCtrlS)
				for i, key := range []string{"item-0", "item-1"} {
					click(t, w, key)
					typeTrialText(w, []string{"候选甲", "候选乙"}[i])
					trialKey(w, tcell.KeyCtrlS)
				}
				click(t, w, "send")
			} else {
				trialKey(w, tcell.KeyCtrlS)
				row, _ := objectRow(t, w, "send")
				if row.open == nil {
					t.Fatal("valid draft cannot send")
				}
				w.paste = true
				trialKey(w, tcell.KeyEnter)
				w.paste = false
				if p.submitting {
					t.Fatal("paste submitted from workbench")
				}
				click(t, w, "send")
			}
			if !p.submitting {
				t.Fatal("explicit submit did not start")
			}
			trialKey(w, tcell.KeyEnter)
			in := <-sent
			if kind == "rerank" {
				if in.Query != "是我输入的\n下一行" || strings.Join(in.Documents, ",") != "候选甲,候选乙" {
					t.Fatal(in)
				}
			} else if strings.Join(in.Texts, "") != "是我输入的\n下一行" {
				t.Fatal(in)
			}
			close(release)
			waitFor(t, w, func() bool { return !p.submitting })
			if p.submitting {
				t.Fatal("stuck submitting")
			}
			if w.current() != p || !strings.Contains(w.view(p).panelTitle, "成功") {
				t.Fatal("result left workbench", w.view(p))
			}
			click(t, w, p.key)
			if w.current().editor == nil {
				t.Fatal("cannot edit next request")
			}
			trialKey(w, tcell.KeyEscape)
			w.refresh()
			waitFor(t, w, func() bool { return !p.loading })
			calls := 0
			for _, c := range f.observed() {
				if c.method == "portal.trial" {
					calls++
				}
			}
			if calls != 1 {
				t.Fatal("extra paid calls", calls)
			}
		})
	}
}
func TestOfflineTrialCanEditButCannotSend(t *testing.T) {
	m := domain.PortalModel{ID: "m", Kind: "chat"}
	tpl, _ := domain.TrialFor(m)
	b := &fixtureBackend{reply: func(_ context.Context, method string, p map[string]any) (any, error) {
		if method != "portal.read" || p["cached"] != true {
			t.Error("network or send in cached mode", method, p)
		}
		return domain.PortalPage{Section: p["section"].(string), Models: []domain.PortalModel{m}}, nil
	}}
	w := fixtureWorkspace(t, b)
	w.Cached = true
	w.modelPlayground(m, tpl)
	p := w.current()
	waitFor(t, w, func() bool { return !p.loading })
	cw := p.custom.(*chatWorkbench)
	if ok, _ := cw.canSend(w); ok {
		t.Fatal("cached mode allowed sending")
	}
	navType(w, "跳过")
	trialKey(w, tcell.KeyCtrlJ)
	navType(w, "保存")
	trialKey(w, tcell.KeyEnter)
	if p.submitting {
		t.Fatal("cached keyboard send")
	}
	trialKey(w, tcell.KeyEscape) // browse mode
	navType(w, "g")              // export code
	waitFor(t, w, func() bool { return !w.current().loading })
	click(t, w, "format")
	click(t, w, "json")
	w.view(w.current())
	if w.current().bench != "code" || !json.Valid([]byte(w.current().copyText)) {
		t.Fatal("offline preview missing")
	}
}

func TestChatChoosesKeyAndRechecksBeforeSending(t *testing.T) {
	model := domain.PortalModel{ID: "chat", Kind: "chat"}
	template, _ := domain.TrialFor(model)
	f := &fixtureBackend{reply: func(_ context.Context, method string, params map[string]any) (any, error) {
		if method == "portal.trial" {
			return domain.TrialResult{Kind: "chat", Model: model.ID, Answer: "收到"}, nil
		}
		return domain.PortalPage{Section: params["section"].(string), Keys: []domain.PortalKey{
			{ID: "A", Status: "active", Stored: true, Models: []string{model.ID}},
			{ID: "B", Status: "active", Stored: true, Models: []string{model.ID}},
		}}, nil
	}}
	w := fixtureWorkspace(t, f)
	w.screen.(tcell.SimulationScreen).SetSize(60, 24)
	w.modelPlayground(model, template)
	p := w.current()
	cw := p.custom.(*chatWorkbench)
	navType(w, "课堂提问")
	waitFor(t, w, func() bool { return !p.loading })
	trialKey(w, tcell.KeyEscape) // browse mode
	navType(w, "k")              // open key picker
	if !w.current().overlay {
		t.Fatal("key is not a local picker")
	}
	navPress(w, tcell.KeyEscape)
	if w.current() != p {
		t.Fatal("cancel changed location")
	}
	navType(w, "k")
	click(t, w, "B")
	if w.current() != p {
		t.Fatal("applying a key required a second back")
	}
	w.bar.snapshot.Platform = "expired"
	if ok, _ := cw.canSend(w); ok {
		t.Fatal("stale authorization")
	}
	w.bar.snapshot = positiveFrame(w.Config.Selected)
	if cw.composerText() != "课堂提问" {
		t.Fatal(cw.composerText())
	}
	trialKey(w, tcell.KeyF2)
	waitFor(t, w, func() bool { return !p.submitting })
	if w.current() != p {
		t.Fatal("result replaced workbench")
	}

	calls := f.observed()
	if len(calls) != 2 || calls[1].method != "portal.trial" || calls[1].params["key_id"] != "B" {
		t.Fatal("expected two metadata reads and one explicit send with B", calls)
	}
}

func TestPlaygroundShortcutAndKeyCreationReturnToDraft(t *testing.T) {
	model := domain.PortalModel{ID: "class-model", Kind: "chat"}
	created := false
	f := &fixtureBackend{reply: func(_ context.Context, method string, p map[string]any) (any, error) {
		if method == "portal.change" {
			if p["action"] != "key.create" {
				t.Error(method, p)
			}
			created = true
			return map[string]any{"id": "new-key"}, nil
		}
		if method != "portal.read" {
			t.Error("unexpected submission", method)
		}
		page := domain.PortalPage{Section: p["section"].(string)}
		if page.Section == "model" {
			page.Models = []domain.PortalModel{model}
		}
		if page.Section == "key" && created {
			page.Keys = []domain.PortalKey{{ID: "new-key", Name: "new", Stored: true, Status: "active", Models: []string{model.ID}}}
		}
		return page, nil
	}}
	w := fixtureWorkspace(t, f)
	click(t, w, "trial")
	waitFor(t, w, func() bool { return !w.current().loading })
	click(t, w, "chat")
	p := w.current()
	cw := p.custom.(*chatWorkbench)
	navType(w, "我的草稿")
	waitFor(t, w, func() bool { return !p.loading })
	if ok, _ := cw.canSend(w); ok {
		t.Fatal("send without key")
	}
	trialKey(w, tcell.KeyEscape) // browse mode
	navType(w, "k")              // no usable key -> opens key creation directly
	waitFor(t, w, func() bool { return !w.current().loading })
	click(t, w, "name")
	typeTrialText(w, "new")
	trialKey(w, tcell.KeyEnter)
	click(t, w, "preview")
	click(t, w, "submit")
	waitFor(t, w, func() bool { return w.current() == p && !p.loading })
	if cw.composerText() != "我的草稿" || cw.form.keyName != "new" || w.current() != p {
		t.Fatalf("new key did not return to saved input: draft=%q key=%q", cw.composerText(), cw.form.keyName)
	}
}

func TestTrialPurposesSwitchModelAndKeepDraft(t *testing.T) {
	models := []domain.PortalModel{{ID: "embedding", Kind: "embedding"}, {ID: "chat-A", Kind: "chat", Health: "ok"}, {ID: "chat-B", Kind: "chat"}}
	b := &fixtureBackend{reply: func(_ context.Context, method string, params map[string]any) (any, error) {
		if method != "portal.read" {
			t.Errorf("browsing or editing submitted %s", method)
		}
		return domain.PortalPage{Section: params["section"].(string), Models: models, Keys: []domain.PortalKey{
			{ID: "a", Name: "课程 A", Status: "active", Stored: true, Models: []string{"chat-A"}},
			{ID: "b", Status: "disabled", Stored: true, Models: []string{"chat-B"}},
			{ID: "c", Status: "active", Models: []string{"chat-B"}},
		}}, nil
	}}
	w := fixtureWorkspace(t, b)
	w.chooseTrialModel()
	waitFor(t, w, func() bool { return !w.current().loading })
	menu := w.view(w.current())
	if len(menu.rows) < 2 || menu.rows[0].key != "chat" || menu.rows[1].key != "embedding" {
		t.Fatal("default order must follow purpose", menu.rows)
	}
	trialKey(w, tcell.KeyEnter)
	if !w.current().overlay {
		t.Fatal("missing compatible-model picker")
	}
	click(t, w, "chat-A")
	p := w.current()
	cw := p.custom.(*chatWorkbench)
	waitFor(t, w, func() bool { return !p.loading })
	navType(w, "你好")
	trialKey(w, tcell.KeyCtrlJ)
	navType(w, "第二段")
	if ok, _ := cw.canSend(w); !ok {
		t.Fatal("completed draft should allow explicit send with authorized key")
	}
	trialKey(w, tcell.KeyEscape) // browse mode
	navType(w, "m")              // switch model
	click(t, w, "chat-B")
	if cw.composerText() != "你好\n第二段" {
		t.Fatal("new model did not retain draft", cw.composerText())
	}
	if ok, _ := cw.canSend(w); ok {
		t.Fatal("new model with unauthorized key should not be sendable")
	}
	navType(w, "i")
	navType(w, "。")
	trialKey(w, tcell.KeyEscape)
	navType(w, "m")
	click(t, w, "chat-A")
	cw.syncKeys(w)
	if !strings.HasSuffix(cw.composerText(), "。") || cw.form.keyName != "课程 A" {
		t.Fatalf("returning from model switch lost draft or key: draft=%q key=%q", cw.composerText(), cw.form.keyName)
	}
}

func TestEditorMovesThroughWrappedChineseAndDeletesGraphemes(t *testing.T) {
	w := fixtureWorkspace(t, &fixtureBackend{})
	w.screen.(tcell.SimulationScreen).SetSize(28, 10)
	text := strings.Repeat("中", 14) + "e\u0301"
	var saved string
	w.editTrialText("你的问题", text, func(v string) { saved = v })
	trialKey(w, tcell.KeyHome)
	trialKey(w, tcell.KeyDown)
	if w.current().editor.done || w.current().editor.pos != 12 {
		t.Fatal("Down skipped a visible wrapped line", w.current().editor.pos)
	}
	trialKey(w, tcell.KeyEnd)
	trialKey(w, tcell.KeyBackspace2)
	trialKey(w, tcell.KeyDown)
	trialKey(w, tcell.KeyEnter)
	if saved != strings.Repeat("中", 14) {
		t.Fatal("expected the full grapheme to be removed", saved)
	}
}

func TestChatSampleAndUncertainCallLinkToUsage(t *testing.T) {
	m := domain.PortalModel{ID: "chat", Kind: "chat"}
	tpl, _ := domain.TrialFor(m)
	b := &fixtureBackend{reply: func(_ context.Context, method string, p map[string]any) (any, error) {
		if method == "portal.trial" {
			return nil, domain.E("MODEL_RESULT_UNKNOWN", "请核对用量")
		}
		if p["section"] == "usage" {
			return map[string]any{"data": map[string]any{"days": 7, "periodCalls": 1}}, nil
		}
		return domain.PortalPage{Section: p["section"].(string), Keys: []domain.PortalKey{{ID: "key", Status: "active", Stored: true, Models: []string{m.ID}}}}, nil
	}}
	w := fixtureWorkspace(t, b)
	w.modelPlayground(m, tpl)
	form := w.current()
	cw := form.custom.(*chatWorkbench)
	waitFor(t, w, func() bool { return !form.loading })
	trialKey(w, tcell.KeyEscape) // browse mode
	navType(w, "e")              // fill sample (empty -> fills directly & focuses composer)
	if cw.composerText() != tpl.Sample.Texts[0] {
		t.Fatal("empty sample missing", cw.composerText())
	}
	navType(w, "！")
	trialKey(w, tcell.KeyEscape) // browse mode
	navType(w, "e")              // non-empty -> asks confirmation overlay
	if !w.current().overlay {
		t.Fatal("overwrote existing input")
	}
	navPress(w, tcell.KeyEscape)
	if cw.composerText() != tpl.Sample.Texts[0]+"！" {
		t.Fatal(cw.composerText())
	}
	trialKey(w, tcell.KeyF2)
	waitFor(t, w, func() bool { return !form.submitting })
	if w.current() != form || cw.pendingUnknown() == nil {
		t.Fatal("unknown outcome not tracked in place")
	}
	if ok, _ := cw.canSend(w); ok {
		t.Fatal("offered immediate duplicate while unknown outcome pending")
	}
	navType(w, "u") // check recent usage
	waitFor(t, w, func() bool { return !w.current().loading })
	click(t, w, "ack")
	if w.current() != form {
		t.Fatal("did not return to workbench")
	}
	if ok, _ := cw.canSend(w); !ok {
		t.Fatal("manual sending still blocked after acknowledgment")
	}
	calls := b.observed()
	if len(calls) != 3 || calls[1].method != "portal.trial" || calls[2].params["days"] != float64(7) {
		t.Fatal(calls)
	}
}

func TestInterruptedWaitAndRejectedKeyHaveDistinctRetryBehavior(t *testing.T) {
	for _, interrupted := range []bool{false, true} {
		t.Run(map[bool]string{false: "key-rejected", true: "Ctrl-C"}[interrupted], func(t *testing.T) {
			m := domain.PortalModel{ID: "course", Kind: "chat"}
			template, _ := domain.TrialFor(m)
			started := make(chan struct{})
			b := &fixtureBackend{reply: func(ctx context.Context, method string, params map[string]any) (any, error) {
				if method == "portal.read" {
					return domain.PortalPage{Section: "key", Keys: []domain.PortalKey{{ID: "course-key", Stored: true, Status: "active", Models: []string{m.ID}}}}, nil
				}
				close(started)
				if interrupted {
					<-ctx.Done()
					return nil, ctx.Err()
				}
				return nil, domain.E("MODEL_KEY_REJECTED", "密钥无效")
			}}
			w := fixtureWorkspace(t, b)
			w.modelPlayground(m, template)
			p := w.current()
			cw := p.custom.(*chatWorkbench)
			waitFor(t, w, func() bool { return !p.loading })
			trialKey(w, tcell.KeyEscape)
			navType(w, "e")
			trialKey(w, tcell.KeyEnter)
			<-started
			if interrupted {
				trialKey(w, tcell.KeyCtrlC)
			}
			waitFor(t, w, func() bool { return !p.submitting })
			if w.current() != p || w.quit || (cw.pendingUnknown() != nil) != interrupted {
				t.Fatalf("wrong disposition unknown=%v interrupted=%v", cw.pendingUnknown() != nil, interrupted)
			}
			if len(b.observed()) != 2 {
				t.Fatal("automatic resubmission")
			}
		})
	}
}

func TestChangingTasksInPlacePreservesDraftAndFitsTerminal(t *testing.T) {
	models := []domain.PortalModel{{ID: "vec", Kind: "embedding"}, {ID: "chat", Kind: "chat"}, {ID: "unknown", Kind: "video"}}
	b := &fixtureBackend{reply: func(_ context.Context, method string, params map[string]any) (any, error) {
		if method == "portal.trial" {
			return domain.TrialResult{Kind: "embedding", Model: "vec", Vectors: [][]float64{{1, 0}, {0, 1}}}, nil
		}
		return domain.PortalPage{Section: params["section"].(string), Models: models, Keys: []domain.PortalKey{{ID: "mine", Stored: true, Status: "active", Models: []string{"vec", "chat"}}}}, nil
	}}
	w := fixtureWorkspace(t, b)
	root := w.current()
	w.chooseTrialModel()
	p := w.current()
	settle := func() { waitFor(t, w, func() bool { return !p.loading && !p.submitting }) }
	settle()
	if r, _ := objectRow(t, w, "rerank"); r.open != nil {
		t.Fatal("unpublished task")
	}
	click(t, w, "chat")
	settle()
	navType(w, "保留的问题")
	trialKey(w, tcell.KeyEscape) // browse mode
	navType(w, "t")              // change task
	click(t, w, "similarity")
	settle()
	if w.current() != p || p.custom != nil {
		t.Fatal("switching tasks grew the navigation stack or kept chat custom view")
	}
	click(t, w, "sample")
	click(t, w, "send")
	settle()
	for _, columns := range []int{60, 80, 120} {
		w.screen.(tcell.SimulationScreen).SetSize(columns, 24)
		w.draw()
		full := func() string {
			var s strings.Builder
			for i := 0; i < 24; i++ {
				s.WriteString(navLine(w, i))
				s.WriteByte('\n')
			}
			return s.String()
		}
		if !strings.Contains(full(), "余弦相似度  0.0000") || !strings.Contains(full(), "发送请求") {
			t.Fatalf("missing action or result at %d columns\n%s", columns, full())
		}
		click(t, w, "item-0")
		w.draw()
		if !strings.Contains(full(), "余弦相似度") {
			t.Fatal("editing hid the result", columns)
		}
		trialKey(w, tcell.KeyEscape)
	}
	click(t, w, "task")
	click(t, w, "chat")
	settle()
	cw := p.custom.(*chatWorkbench)
	if cw.composerText() != "保留的问题" {
		t.Fatal("switch back lost its previous draft", cw.composerText())
	}
	trialKey(w, tcell.KeyEscape) // exit composer to browse mode
	trialKey(w, tcell.KeyEscape) // back to root
	if w.current() != root {
		t.Fatal("Esc returned to a spent task picker")
	}
}
