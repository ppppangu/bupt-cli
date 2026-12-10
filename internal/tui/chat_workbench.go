package tui

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"bupt.local/cli/internal/domain"
	"bupt.local/cli/internal/feedback"
	"github.com/gdamore/tcell/v2"
	"github.com/google/uuid"
	"github.com/rivo/uniseg"
)

type chatTurn struct {
	user         string
	reasoning    string
	assistant    string
	result       *domain.TrialResult
	streaming    bool
	interrupted  bool
	errMsg       string
	unknown      bool
	acknowledged bool
	reference    string
	incident     feedback.Incident
}

type chatLine struct {
	text  string
	style func(palette) tcell.Style
}

type chatWorkbench struct {
	page         *page
	form         *trialForm
	opts         trialOptions
	turns        []chatTurn
	composer     trialEditor
	editing      bool
	scroll       int
	followBottom bool
	viewHeight   int
}

func newChatWorkbench(p *page, f *trialForm, saved []chatTurn) *chatWorkbench {
	initialText := ""
	if len(f.input.Texts) > 0 {
		initialText = f.input.Texts[0]
	}
	cw := &chatWorkbench{
		page:         p,
		form:         f,
		turns:        slices.Clone(saved),
		editing:      true,
		followBottom: true,
	}
	cw.setComposerText(initialText)
	return cw
}

func (cw *chatWorkbench) setComposerText(text string) {
	rs := []rune(text)
	cw.composer = trialEditor{
		text: rs,
		pos:  len(rs),
		size: len(text),
	}
}

func (cw *chatWorkbench) composerText() string {
	return string(cw.composer.text)
}

func (cw *chatWorkbench) Dirty() bool {
	return strings.TrimSpace(cw.composerText()) != "" || cw.page.submitting
}

func (cw *chatWorkbench) HelpText() string {
	return "对话工作台：输入态 Enter 发送（按用量计费）、Ctrl+J/Alt+Enter 换行、F2 发送、Esc 切到浏览/快捷态。\n" +
		"浏览态：↑↓/PgUp/PgDn 滚消息，i/Enter 继续输入，m 换模型，k 换密钥，g 导出代码，t 换任务，c 新对话，e 填示例，x 设输出上限，y 复制末条回复，s 另存对话，Esc 返回上一级。"
}

func (cw *chatWorkbench) syncKeys(w *workspace) []domain.PortalKey {
	keys := usableModelKeys(cw.opts.keys, cw.form.model.ID)
	at := slices.IndexFunc(keys, func(k domain.PortalKey) bool { return k.ID == cw.form.key })
	if !cw.page.loading && cw.opts.keyProblem == "" {
		if at < 0 {
			cw.form.key, cw.form.keyName = "", ""
			if len(keys) == 1 {
				at = 0
			}
		}
		if at >= 0 {
			k := keys[at]
			cw.form.key, cw.form.keyName = k.ID, cmp.Or(k.Name, k.ID)
			cw.form.keyModels = k.Models
		}
	}
	return keys
}

func (cw *chatWorkbench) pendingUnknown() *chatTurn {
	for i := len(cw.turns) - 1; i >= 0; i-- {
		if cw.turns[i].unknown && !cw.turns[i].acknowledged {
			return &cw.turns[i]
		}
	}
	return nil
}

func (cw *chatWorkbench) latestIncident() feedback.Incident {
	for i := len(cw.turns) - 1; i >= 0; i-- {
		if cw.turns[i].incident.Code != "" {
			return cw.turns[i].incident
		}
	}
	return feedback.Incident{}
}

// buildMessages builds the multi-turn conversation payload ending with userPrompt.
func (cw *chatWorkbench) buildMessages(userPrompt string) []domain.ChatMessage {
	msgs := make([]domain.ChatMessage, 0, len(cw.turns)*2+1)
	for _, t := range cw.turns {
		if strings.TrimSpace(t.user) == "" || strings.TrimSpace(t.assistant) == "" || t.errMsg != "" || t.streaming || t.interrupted {
			continue
		}
		msgs = append(msgs,
			domain.ChatMessage{Role: "user", Content: t.user},
			domain.ChatMessage{Role: "assistant", Content: t.assistant},
		)
	}
	if strings.TrimSpace(userPrompt) != "" {
		msgs = append(msgs, domain.ChatMessage{Role: "user", Content: userPrompt})
	}
	return msgs
}

// syncFormForExport keeps form.input aligned when transferring to Code Workbench or leaving.
// The exported request always ends with a user message so it is immediately runnable.
func (cw *chatWorkbench) syncFormForExport() {
	draft := strings.TrimSpace(cw.composerText())
	if draft != "" {
		msgs := cw.buildMessages(cw.composerText())
		if len(msgs) > 1 {
			cw.form.input.Messages = msgs
			cw.form.input.Texts = nil
		} else {
			cw.form.input.Messages = nil
			cw.form.input.Texts = []string{cw.composerText()}
		}
		return
	}
	// Composer is empty: export the last turn's runnable request (prior turns + last user prompt).
	if len(cw.turns) > 0 {
		lastIdx := len(cw.turns) - 1
		msgs := make([]domain.ChatMessage, 0, lastIdx*2+1)
		for i := 0; i < lastIdx; i++ {
			t := cw.turns[i]
			if strings.TrimSpace(t.user) == "" || strings.TrimSpace(t.assistant) == "" || t.errMsg != "" || t.streaming || t.interrupted {
				continue
			}
			msgs = append(msgs,
				domain.ChatMessage{Role: "user", Content: t.user},
				domain.ChatMessage{Role: "assistant", Content: t.assistant},
			)
		}
		if user := strings.TrimSpace(cw.turns[lastIdx].user); user != "" {
			msgs = append(msgs, domain.ChatMessage{Role: "user", Content: cw.turns[lastIdx].user})
		}
		if len(msgs) > 1 {
			cw.form.input.Messages = msgs
			cw.form.input.Texts = nil
			return
		}
		if len(msgs) == 1 {
			cw.form.input.Messages = nil
			cw.form.input.Texts = []string{msgs[0].Content}
			return
		}
	}
	cw.form.input.Messages = nil
	cw.form.input.Texts = []string{""}
}

func (cw *chatWorkbench) canSend(w *workspace) (bool, string) {
	keys := cw.syncKeys(w)
	switch {
	case cw.page.submitting:
		return false, "正在流式生成，按 Ctrl+C 可中断"
	case w.Cached:
		return false, "离线浏览模式不可发送，可按 g 导出代码"
	case cw.opts.keyProblem != "":
		return false, cw.opts.keyProblem
	case cw.page.loading:
		return false, "正在读取可用密钥…"
	case cw.page.problemCode != "" || w.needsLogin() || w.bar.snapshot.Effective(time.Now()).ConsentRequired:
		return false, "请先完成学校登录与协议确认"
	case cw.pendingUnknown() != nil:
		return false, "上次结果未知，请先按 u 核查近期用量"
	case cw.form.key == "" || !slices.ContainsFunc(keys, func(k domain.PortalKey) bool { return k.ID == cw.form.key }):
		if len(keys) == 0 {
			return false, "暂无可用密钥，请按 Esc 后按 k 创建或选择密钥"
		}
		return false, "请先按 Esc 后按 k 选择调用密钥"
	default:
		return true, ""
	}
}

func (cw *chatWorkbench) send(w *workspace) {
	ok, reason := cw.canSend(w)
	if !ok {
		// If only the API key is missing/unselected, open the key selector or creator directly
		// instead of forcing the user to memorize Esc -> k.
		keys := cw.syncKeys(w)
		if !w.Cached && !cw.page.submitting && !cw.page.loading && cw.opts.keyProblem == "" &&
			cw.page.problemCode == "" && !w.needsLogin() && !w.bar.snapshot.Effective(time.Now()).ConsentRequired &&
			cw.pendingUnknown() == nil && (cw.form.key == "" || !slices.ContainsFunc(keys, func(k domain.PortalKey) bool { return k.ID == cw.form.key })) {
			if len(keys) == 0 {
				w.notice = "请先为此模型创建一把调用密钥，完成后按 Enter 直接发送"
				w.createTrialKey(cw.page, cw.form)
			} else {
				w.notice = "请先选择调用密钥，选择后按 Enter 直接发送"
				w.selectTrialKey(cw.page, cw.form, cw.opts.keys, false)
			}
			return
		}
		w.notice = reason
		return
	}
	prompt := cw.composerText()
	if strings.TrimSpace(prompt) == "" {
		w.notice = "请先输入问题后再发送"
		return
	}
	in := domain.TrialInput{MaxTokens: cw.form.input.MaxTokens}
	msgs := cw.buildMessages(prompt)
	if len(msgs) > 1 {
		in.Messages = msgs
	} else {
		in.Texts = []string{prompt}
	}
	if _, err := cw.form.model.TrialRequest(in); err != nil {
		w.notice = whenError(err)
		return
	}
	ref := uuid.NewString()
	params := domain.ModelInvocation{
		Model:          cw.form.model.ID,
		KeyID:          cw.form.key,
		Input:          in,
		IdempotencyKey: ref,
	}
	if prev := cw.lastUnknownRef(); prev != "" {
		params.ResendAfter = prev
	}
	cw.setComposerText("")
	cw.turns = append(cw.turns, chatTurn{
		user:      prompt,
		streaming: true,
		reference: ref,
	})
	turnIdx := len(cw.turns) - 1
	cw.followBottom = true
	cw.syncFormForExport()

	ctx, cancel := context.WithTimeout(w.ctx, max(w.Timeout, 90*time.Second))
	cw.page.submitting, cw.page.interrupt = true, cancel
	w.notice = ""

	go func() {
		defer cancel()
		r, err := cw.invokeStreamOrUnary(ctx, w, params, func(delta domain.TrialDelta) {
			if delta.Text == "" && delta.Reasoning == "" {
				return
			}
			w.post(w.ctx, func() {
				if turnIdx < len(cw.turns) && cw.turns[turnIdx].reference == ref {
					if delta.Reasoning != "" {
						cw.turns[turnIdx].reasoning += delta.Reasoning
					}
					if delta.Text != "" {
						cw.turns[turnIdx].assistant += delta.Text
					}
				}
			})
		})
		interrupted := ctx.Err() != nil
		w.post(w.ctx, func() {
			cw.page.submitting = false
			cw.page.interrupt = nil
			if turnIdx >= len(cw.turns) || cw.turns[turnIdx].reference != ref {
				return
			}
			turn := &cw.turns[turnIdx]
			turn.streaming = false
			if err != nil {
				var de *domain.Error
				code := errorCode(err)
				turn.interrupted = interrupted
				turn.unknown = !errors.As(err, &de) ||
					slices.Contains([]string{"MODEL_RESULT_UNKNOWN", "MODEL_RECONCILIATION_REQUIRED", "TRIAL_ALREADY_SUBMITTED", "MODEL_GATEWAY_ERROR", "MODEL_RESPONSE_LARGE", "MODEL_PROTOCOL"}, code) ||
					connectionError(code) || interrupted
				turn.errMsg = whenError(err)
				if de != nil && de.RequestID != "" && (code == "MODEL_RECONCILIATION_REQUIRED" || code == "TRIAL_ALREADY_SUBMITTED") {
					turn.reference = de.RequestID
				} else if de != nil && de.RequestID != "" {
					turn.errMsg += " · 网关请求编号 " + de.RequestID
				}
				turn.incident = feedback.FromError("portal.trial", err)
				if turn.incident.RequestID == "" {
					turn.incident.RequestID = turn.reference
				}
				if turn.unknown {
					turn.incident.State = "uncertain"
				}
				cw.editing = false
				return
			}
			turn.result = &r
			if r.Answer != "" {
				turn.assistant = r.Answer
			}
			if r.Reasoning != "" {
				turn.reasoning = r.Reasoning
			}
			cw.syncFormForExport()
		})
	}()
}

func (cw *chatWorkbench) lastUnknownRef() string {
	for i := len(cw.turns) - 1; i >= 0; i-- {
		if cw.turns[i].unknown && cw.turns[i].acknowledged && cw.turns[i].reference != "" {
			return cw.turns[i].reference
		}
	}
	return ""
}

func (cw *chatWorkbench) invokeStreamOrUnary(ctx context.Context, w *workspace, params domain.ModelInvocation, onDelta func(domain.TrialDelta)) (domain.TrialResult, error) {
	var streamBuf bytes.Buffer
	writer := &deltaStreamWriter{
		buf: &streamBuf,
		emit: func(d domain.TrialDelta) {
			if onDelta != nil {
				onDelta(d)
			}
		},
	}
	meta, err := w.Backend.Stream(ctx, "portal.trial.stream", params, nil, writer)
	if err == nil {
		var res domain.TrialResult
		if raw, ok := meta["result"]; ok {
			_ = json.Unmarshal(domain.Result(raw), &res)
		}
		return res, nil
	}
	if !shouldFallbackToUnaryTrial(err) {
		return domain.TrialResult{}, err
	}
	var res domain.TrialResult
	err = w.Backend.Call(ctx, "portal.trial", params, &res)
	if err != nil && len(params.Input.Messages) > 1 && errorCode(err) == "INVALID_TRIAL_INPUT" {
		return domain.TrialResult{}, domain.E("CONTROLLER_OUTDATED", "本机后台控制器版本较旧，尚不支持多轮对话上下文；请先执行 bupt agent stop && bupt agent install 后重试。")
	}
	return res, err
}

func shouldFallbackToUnaryTrial(err error) bool {
	if err == nil {
		return false
	}
	code := errorCode(err)
	if code == "UNKNOWN_METHOD" || code == "UNSUPPORTED" {
		return true
	}
	return code == "" && strings.Contains(err.Error(), "unexpected stream")
}

type deltaStreamWriter struct {
	buf  *bytes.Buffer
	emit func(domain.TrialDelta)
}

func (d *deltaStreamWriter) Write(p []byte) (int, error) {
	n, err := d.buf.Write(p)
	for {
		line, readErr := d.buf.ReadBytes('\n')
		if readErr != nil {
			// Put incomplete line back until the next Write delivers '\n'.
			d.buf.Write(line)
			break
		}
		var delta domain.TrialDelta
		if json.Unmarshal(bytes.TrimSpace(line), &delta) == nil && d.emit != nil {
			d.emit(delta)
		}
	}
	return n, err
}

func (cw *chatWorkbench) HandleKey(w *workspace, e *tcell.EventKey) bool {
	k := e.Key()
	if w.paste {
		if !cw.editing || cw.page.submitting {
			return true
		}
		switch k {
		case tcell.KeyRune:
			if !unicode.IsControl(e.Rune()) {
				cw.composer.insert(e.Rune())
			}
		case tcell.KeyEnter, tcell.KeyCtrlJ:
			cw.composer.insert('\n')
		case tcell.KeyTab:
			cw.composer.insert(' ')
		}
		return true
	}
	if k == tcell.KeyCtrlC {
		if cw.page.interrupt != nil {
			cw.page.interrupt()
			w.notice = "正在中断流式回复…"
			return true
		}
		if cw.editing {
			cw.editing = false
			w.notice = "已切换到浏览/快捷态（草稿保留）"
			return true
		}
		return false
	}
	if cw.page.submitting {
		if k == tcell.KeyEscape {
			w.notice = "正在流式生成，按 Ctrl+C 中断"
			return true
		}
		if k == tcell.KeyUp || k == tcell.KeyDown || k == tcell.KeyPgUp || k == tcell.KeyPgDn {
			cw.scrollBy(scrollDelta(k, cw.viewHeight))
			return true
		}
		if k == tcell.KeyRune && e.Rune() == 'q' {
			w.requestQuit()
			return true
		}
		return true
	}
	if cw.editing {
		return cw.handleComposerKey(w, e)
	}
	return cw.handleBrowseKey(w, e)
}

func scrollDelta(k tcell.Key, viewHeight int) int {
	page := max(1, viewHeight-1)
	switch k {
	case tcell.KeyUp:
		return -1
	case tcell.KeyDown:
		return 1
	case tcell.KeyPgUp:
		return -page
	case tcell.KeyPgDn:
		return page
	default:
		return 0
	}
}

func (cw *chatWorkbench) scrollBy(delta int) {
	if delta == 0 {
		return
	}
	cw.scroll += delta
	if cw.scroll < 0 {
		cw.scroll = 0
	}
	if delta < 0 {
		cw.followBottom = false
	}
}

func (cw *chatWorkbench) handleComposerKey(w *workspace, e *tcell.EventKey) bool {
	k := e.Key()
	switch k {
	case tcell.KeyEscape:
		cw.editing = false
		w.notice = "浏览态：m 换模型 · k 换Key · g 导出代码 · i 继续输入 · Esc 返回"
		return true
	case tcell.KeyF2:
		cw.send(w)
		return true
	case tcell.KeyEnter:
		if e.Modifiers()&tcell.ModAlt != 0 {
			cw.composer.insert('\n')
		} else {
			cw.send(w)
		}
		return true
	case tcell.KeyCtrlJ:
		cw.composer.insert('\n')
		return true
	case tcell.KeyCtrlU:
		cw.setComposerText("")
		return true
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if cw.composer.pos > 0 {
			cw.composer.remove(graphemeStep(cw.composer.text, cw.composer.pos, -1), cw.composer.pos)
		}
		return true
	case tcell.KeyDelete:
		if cw.composer.pos < len(cw.composer.text) {
			cw.composer.remove(cw.composer.pos, graphemeStep(cw.composer.text, cw.composer.pos, 1))
		}
		return true
	case tcell.KeyLeft:
		cw.composer.pos = graphemeStep(cw.composer.text, cw.composer.pos, -1)
		return true
	case tcell.KeyRight:
		cw.composer.pos = graphemeStep(cw.composer.text, cw.composer.pos, 1)
		return true
	case tcell.KeyHome, tcell.KeyCtrlA:
		cw.composer.pos = cw.composer.lineStart(cw.composer.pos)
		return true
	case tcell.KeyEnd, tcell.KeyCtrlE:
		cw.composer.pos = cw.composer.lineEnd(cw.composer.pos)
		return true
	case tcell.KeyUp, tcell.KeyDown:
		cols, _ := w.screen.Size()
		width := max(8, cols-6)
		lines := cw.composer.lines(width)
		_, cy := cw.composer.caret(lines)
		if k == tcell.KeyUp && cy == 0 {
			cw.scrollBy(-1)
			return true
		}
		if k == tcell.KeyDown && cy >= len(lines)-1 {
			cw.scrollBy(1)
			return true
		}
		dir := 1
		if k == tcell.KeyUp {
			dir = -1
		}
		cw.composer.vertical(dir, width)
		cw.composer.done = false
		return true
	case tcell.KeyPgUp, tcell.KeyPgDn:
		cw.scrollBy(scrollDelta(k, cw.viewHeight))
		return true
	case tcell.KeyCtrlK:
		cw.editing = false
		w.openCommandPalette()
		return true
	case tcell.KeyRune:
		if !unicode.IsControl(e.Rune()) {
			cw.composer.insert(e.Rune())
		}
		return true
	}
	return true
}

func (cw *chatWorkbench) handleBrowseKey(w *workspace, e *tcell.EventKey) bool {
	switch e.Key() {
	case tcell.KeyUp, tcell.KeyDown, tcell.KeyPgUp, tcell.KeyPgDn:
		cw.scrollBy(scrollDelta(e.Key(), cw.viewHeight))
		return true
	case tcell.KeyHome:
		cw.scroll = 0
		cw.followBottom = false
		return true
	case tcell.KeyEnd:
		cw.followBottom = true
		return true
	case tcell.KeyEnter:
		cw.editing = true
		w.notice = ""
		return true
	case tcell.KeyF2:
		cw.send(w)
		return true
	case tcell.KeyRune:
		switch e.Rune() {
		case 'i':
			cw.editing = true
			w.notice = ""
			return true
		case 'm':
			w.changeTrialModel(cw.form)
			return true
		case 'k':
			if !w.Cached {
				keys := cw.syncKeys(w)
				if len(keys) == 0 && !cw.page.loading && cw.opts.keyProblem == "" && !w.needsLogin() {
					w.createTrialKey(cw.page, cw.form)
				} else {
					w.selectTrialKey(cw.page, cw.form, cw.opts.keys, false)
				}
			} else {
				w.notice = "离线浏览模式不可切换或创建密钥"
			}
			return true
		case 'g':
			cw.syncFormForExport()
			w.switchWorkbench("code", cw.form)
			return true
		case 't':
			cw.syncFormForExport()
			w.changeTask(cw.page, cw.form)
			return true
		case 'c':
			if len(cw.turns) == 0 {
				w.notice = "当前对话已是空的"
				return true
			}
			w.picker("清空当前对话上下文？", func() content {
				return content{
					facts: []string{fmt.Sprintf("将清空已进行的 %d 轮对话记录（未发送草稿保留）。", len(cw.turns))},
					rows: []row{
						link("back", "保留当前对话", "", "", w.back),
						dangerLink("clear", "确认清空并开始新对话", "", "", func() {
							w.back()
							cw.turns = nil
							cw.scroll = 0
							cw.followBottom = true
							cw.syncFormForExport()
							w.notice = "已清空对话上下文"
						}),
					},
				}
			})
			return true
		case 'e':
			sample := ""
			if len(cw.form.template.Sample.Texts) > 0 {
				sample = cw.form.template.Sample.Texts[0]
			}
			if sample == "" {
				return true
			}
			if strings.TrimSpace(cw.composerText()) == "" {
				cw.setComposerText(sample)
				cw.editing = true
				w.notice = "已填入示例，按 Enter 发送或继续编辑"
				return true
			}
			w.picker("用示例覆盖当前草稿？", func() content {
				return content{rows: []row{
					link("back", "保留当前草稿", "", "", w.back),
					link("replace", "覆盖并填入示例", "", "", func() {
						w.back()
						cw.setComposerText(sample)
						cw.editing = true
						w.notice = "已填入示例"
					}),
				}}
			})
			return true
		case 'x':
			w.edit("输出上限（1 至 8192 Token）", strconv.Itoa(cw.form.input.MaxTokens), func(raw string) error {
				n, err := strconv.Atoi(strings.TrimSpace(raw))
				if err != nil || n < 1 || n > 8192 {
					return fmt.Errorf("请填写 1 至 8192 的整数")
				}
				cw.form.input.MaxTokens = n
				w.saveModelDraft(cw.form)
				w.notice = fmt.Sprintf("输出上限已设为 %d Token", n)
				return nil
			})
			return true
		case 'y':
			if last := cw.lastAnswer(); last != "" {
				w.copySnippet(last)
			} else {
				w.notice = "当前对话还没有模型回复可复制"
			}
			return true
		case 's':
			if text := cw.transcriptText(); text != "" {
				w.saveSnippet(text)
			} else {
				w.notice = "当前没有对话内容可保存"
			}
			return true
		case 'u':
			if unk := cw.pendingUnknown(); unk != nil {
				cw.openUsageCheck(w, unk.reference)
				return true
			}
		case 'l':
			if !w.Cached && (cw.page.blockedByLogin || w.needsLogin()) {
				w.loginMethods()
				return true
			}
		case 'f':
			if inc := cw.latestIncident(); inc.Code != "" {
				w.feedbackAction(inc).open()
				return true
			}
		}
	}
	return false
}

func (cw *chatWorkbench) openUsageCheck(w *workspace, ref string) {
	w.popup(queryPage(w, "核查近期 API 用量", "bupt api usage --days 7", "portal.read", map[string]any{"section": "usage", "days": 7, "refresh": true}, false, func(r domain.PortalContent[domain.PortalUsage]) content {
		v := content{facts: []string{
			"本次提交编号 " + ref,
			"学校近 7 天合计 · " + countText(r.Data.Calls) + " 次调用 · " + countText(r.Data.Tokens) + " Token",
			"汇总可能有延迟，无法据此判定单次扣费。",
		}}
		v.rows = []row{
			link("back", "返回对话", "", "", w.back),
			link("ack", "已核查，允许手动发起新请求", "仍需重新输入并按 Enter 发送", "", func() {
				for i := range cw.turns {
					if cw.turns[i].unknown {
						cw.turns[i].acknowledged = true
					}
				}
				w.back()
			}),
		}
		return v
	}))
}

func (cw *chatWorkbench) lastAnswer() string {
	for i := len(cw.turns) - 1; i >= 0; i-- {
		if cw.turns[i].assistant != "" {
			return cw.turns[i].assistant
		}
	}
	return ""
}

func (cw *chatWorkbench) transcriptText() string {
	var b strings.Builder
	for i, t := range cw.turns {
		if i > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString("用户：\n")
		b.WriteString(t.user)
		if t.reasoning != "" {
			b.WriteString("\n\n思考过程：\n")
			b.WriteString(t.reasoning)
		}
		if t.assistant != "" {
			b.WriteString("\n\n模型（" + cw.form.model.ID + "）：\n")
			b.WriteString(t.assistant)
		}
		if t.result != nil {
			b.WriteString("\n[" + t.result.Metrics() + "]")
		}
	}
	return b.String()
}

func (cw *chatWorkbench) HandleMouse(w *workspace, e *tcell.EventMouse) bool {
	buttons := e.Buttons()
	switch {
	case buttons&tcell.WheelDown != 0:
		cw.scrollBy(2)
		return true
	case buttons&tcell.WheelUp != 0:
		cw.scrollBy(-2)
		return true
	}
	return false
}

func (cw *chatWorkbench) renderTranscript(width int) []chatLine {
	var lines []chatLine
	wrap := func(prefix, text string, style func(palette) tcell.Style) {
		text = strings.ReplaceAll(text, "\r\n", "\n")
		indent := strings.Repeat(" ", uniseg.StringWidth(prefix))
		first := true
		for _, para := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
			head := indent
			if first {
				head = prefix
				first = false
			}
			budget := max(4, width-uniseg.StringWidth(head))
			rem := clean(para)
			if rem == "" {
				lines = append(lines, chatLine{text: head, style: style})
				continue
			}
			for rem != "" {
				part, next := cutCells(rem, budget)
				if part == "" {
					_, sz := utf8.DecodeRuneInString(rem)
					part, next = rem[:sz], rem[sz:]
				}
				lines = append(lines, chatLine{text: head + part, style: style})
				head = indent
				budget = max(4, width-uniseg.StringWidth(head))
				rem = next
			}
		}
	}
	if len(cw.turns) == 0 {
		price := "输入 " + domain.FormatPoints(cw.form.model.InputPrice) + " / 输出 " + domain.FormatPoints(cw.form.model.OutputPrice) + " 积分/百万 Token"
		lines = append(lines,
			chatLine{text: "开始多轮对话 · 模型 " + cw.form.model.ID, style: func(c palette) tcell.Style { return c.title }},
			chatLine{text: price, style: func(c palette) tcell.Style { return c.muted }},
			chatLine{text: "在底部输入框直接打字，按 Enter 流式发送（按用量计费）。按 Esc 切到快捷栏后可按 e 填入示例、m 换模型、k 选密钥、g 导出代码。", style: func(c palette) tcell.Style { return c.muted }},
		)
		return lines
	}
	for i, t := range cw.turns {
		if i > 0 {
			lines = append(lines, chatLine{text: "", style: func(c palette) tcell.Style { return c.base }})
		}
		wrap("你 › ", t.user, func(c palette) tcell.Style { return c.accent })
		body := t.assistant
		thought := t.reasoning
		if t.streaming {
			if thought != "" && body == "" {
				wrap("思考 › ", thought+"▌", func(c palette) tcell.Style { return c.muted })
			} else {
				if thought != "" {
					wrap("思考 › ", thought, func(c palette) tcell.Style { return c.muted })
				}
				if body == "" {
					wrap("模型 › ", "正在思考并等待首个响应…", func(c palette) tcell.Style { return c.muted })
				} else {
					wrap("模型 › ", body+"▌", func(c palette) tcell.Style { return c.base })
				}
			}
			continue
		}
		if thought != "" {
			wrap("思考 › ", thought, func(c palette) tcell.Style { return c.muted })
		}
		if body != "" {
			wrap("模型 › ", body, func(c palette) tcell.Style { return c.base })
		} else if t.errMsg == "" {
			emptyNote := "（模型返回了空文本）"
			if t.result != nil {
				switch t.result.Finish {
				case "length":
					emptyNote = "（已达输出上限，未生成正文回复；按 Esc 后按 x 调大输出上限）"
				case "content_filter":
					emptyNote = "（回复已被网关内容策略过滤）"
				}
			}
			wrap("模型 › ", emptyNote, func(c palette) tcell.Style { return c.warning })
		}
		switch {
		case t.errMsg != "":
			tag := "失败 · " + t.errMsg
			if t.unknown {
				if t.acknowledged {
					tag = "结果未知（已核查） · " + t.errMsg
				} else {
					tag = "结果未知 · " + t.errMsg + "（Esc 后按 u 核查用量，f 反馈）"
				}
			}
			wrap("  ", tag, func(c palette) tcell.Style { return c.warning })
		case t.result != nil:
			meta := t.result.Metrics()
			if t.result.Finish != "" && t.result.Finish != "stop" {
				meta = "结束原因 " + t.result.Finish + " · " + meta
			}
			wrap("  ", meta, func(c palette) tcell.Style { return c.muted })
		}
	}
	return lines
}

func (cw *chatWorkbench) Draw(w *workspace, cols, height int, c palette) {
	s := w.screen
	margin := 2
	if cols < 50 {
		margin = 1
	}
	width := cols - 2*margin
	y := 3
	if height > 15 {
		y = 4
	}
	cw.syncKeys(w)

	// Top context bar: model, key, turns, token cap + shortcut bar.
	keyLabel := cmp.Or(cw.form.keyName, cw.form.key, "未选密钥")
	if cw.page.loading {
		keyLabel = "读取密钥中…"
	}
	topMeta := fmt.Sprintf("对话 · %s  ·  密钥 %s  ·  %d 轮  ·  上限 %d", cw.form.model.ID, keyLabel, len(cw.turns), cw.form.input.MaxTokens)
	put(s, margin, y, width, topMeta, c.title)
	y++
	if height >= 16 {
		barText := "输入中：Enter 发送 · Ctrl+J 换行 · Esc 切到快捷栏（换模型/密钥/导代码）"
		if !cw.editing {
			barText = "快捷操作：i 继续输入  m 换模型  k 换密钥  g 接入代码  t 换任务  c 新对话  y 复制  s 另存"
		}
		put(s, margin, y, width, barText, c.muted)
		y++
	}
	if status := cw.topWarning(w); status != "" && y < height-5 {
		put(s, margin, y, width, status, c.warning)
		y++
	}

	// Reserve bottom composer region (2–4 input lines + divider + status/hint lines).
	composerLines := 2
	if height >= 24 {
		composerLines = 3
	}
	if height < 14 {
		composerLines = 1
	}
	footerRows := composerLines + 3 // divider + composer lines + notice + key hint
	streamTop := y
	streamBottom := max(streamTop+1, height-footerRows)
	cw.viewHeight = max(1, streamBottom-streamTop)

	// Render scrollable message stream.
	transcript := cw.renderTranscript(width)
	maxScroll := max(0, len(transcript)-cw.viewHeight)
	if cw.followBottom {
		cw.scroll = maxScroll
	} else {
		cw.scroll = max(0, min(cw.scroll, maxScroll))
		if cw.scroll == maxScroll {
			cw.followBottom = true
		}
	}
	for rowIdx := 0; rowIdx < cw.viewHeight && cw.scroll+rowIdx < len(transcript); rowIdx++ {
		line := transcript[cw.scroll+rowIdx]
		put(s, margin, streamTop+rowIdx, width, line.text, line.style(c))
	}

	// Composer divider + multi-line input box.
	divY := streamBottom
	bar(s, divY, cols, c.muted, '─')
	modeTag := " 输入态（Enter 发送 · Ctrl+J 换行 · Esc 切到快捷栏）"
	if cw.page.submitting {
		modeTag = " 流式生成中…（Ctrl+C 中断）"
	} else if !cw.editing {
		modeTag = " 浏览态（↑↓ 滚消息 · i/Enter 输入 · m 模型 · k 密钥 · g 代码 · Esc 返回）"
	}
	put(s, margin, divY, width, modeTag, c.accent)

	inputTop := divY + 1
	promptPrefix := "› "
	inputWidth := max(4, width-uniseg.StringWidth(promptPrefix))
	wrapped := cw.composer.lines(inputWidth)
	cx, cy := cw.composer.caret(wrapped)
	startLine := max(0, cy-composerLines+1)
	for i := 0; i < composerLines; i++ {
		ly := inputTop + i
		if ly >= height-2 {
			break
		}
		prefix := "  "
		if i == 0 {
			prefix = promptPrefix
		}
		idx := startLine + i
		if idx < len(wrapped) {
			seg := wrapped[idx]
			text := string(cw.composer.text[seg.start:seg.end])
			put(s, margin, ly, width, prefix+text, c.base)
		}
	}
	if len(cw.composer.text) == 0 && inputTop < height-2 {
		placeholder := "输入问题，按 Enter 发送（按用量计费）…"
		if !cw.editing {
			placeholder = "按 i 或 Enter 聚焦输入框…"
		}
		put(s, margin, inputTop, width, promptPrefix+placeholder, c.muted)
	}
	if cw.editing && !cw.page.submitting && w.input == nil && !w.filtering && w.current() == cw.page {
		cursorY := inputTop + (cy - startLine)
		if cursorY >= inputTop && cursorY < height-2 {
			s.ShowCursor(margin+uniseg.StringWidth(promptPrefix)+min(cx, inputWidth-1), cursorY)
		}
	}

	// Status notice & footer key hints.
	notice, noticeStyle := w.notice, c.warning
	if notice == "" {
		if _, reason := cw.canSend(w); reason != "" {
			notice, noticeStyle = reason, c.muted
		} else if len(transcript) > cw.viewHeight {
			notice, noticeStyle = fmt.Sprintf("消息 %d–%d / %d 行", cw.scroll+1, min(cw.scroll+cw.viewHeight, len(transcript)), len(transcript)), c.muted
		}
	}
	put(s, margin, height-2, width, notice, noticeStyle)
	footer := "Enter 发送(计费)  Ctrl+J 换行  F2 发送  Esc 快捷栏  Ctrl+K 跳转"
	if !cw.editing {
		footer = "↑↓ 滚消息  i 输入  m 模型  k 密钥  g 导出代码  c 新对话  Esc 返回  ? 帮助"
	}
	put(s, margin, height-1, width, footer, c.base)
}

func (cw *chatWorkbench) topWarning(w *workspace) string {
	if cw.page.blockedByLogin || w.needsLogin() {
		return "学校会话待确认：按 Esc 后按 l 登录，原对话草稿保留"
	}
	if cw.page.problemCode == "AGREEMENT_REQUIRED" || w.bar.snapshot.Effective(time.Now()).ConsentRequired {
		return "学校要求先确认服务协议，请先到账户页完成确认"
	}
	if cw.opts.keyProblem != "" {
		return cw.opts.keyProblem
	}
	if cw.page.problem != "" {
		return cw.page.problem
	}
	return ""
}
