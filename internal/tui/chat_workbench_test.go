package tui

import (
	"context"
	"encoding/json"
	"io"
	"strings"
	"sync"
	"testing"

	"bupt.local/cli/internal/domain"
	"github.com/gdamore/tcell/v2"
)

type streamingTrialBackend struct {
	*fixtureBackend
	mu     sync.Mutex
	stream func(ctx context.Context, method string, params map[string]any, out io.Writer) (map[string]any, error)
}

func (b *streamingTrialBackend) Stream(ctx context.Context, method string, params any, _ io.Reader, out io.Writer) (map[string]any, error) {
	var m map[string]any
	_ = json.Unmarshal(domain.Result(params), &m)
	b.mu.Lock()
	fn := b.stream
	b.mu.Unlock()
	if fn == nil {
		return nil, domain.E("UNKNOWN_METHOD", "no stream handler")
	}
	return fn(ctx, method, m, out)
}

func TestChatWorkbenchStreamingMultiTurnCodeExportAndFormatting(t *testing.T) {
	model := domain.PortalModel{ID: "qwen3.8-27b", Name: "Qwen3.8", Kind: "chat"}
	tmpl, _ := domain.TrialFor(model)
	var seenInputs []domain.TrialInput
	chunkReady := make(chan struct{})
	finishStream := make(chan struct{})

	base := &fixtureBackend{reply: func(_ context.Context, method string, p map[string]any) (any, error) {
		switch p["section"] {
		case "key":
			return domain.PortalPage{Section: "key", Keys: []domain.PortalKey{{ID: "k-chat", Name: "对话密钥", Status: "active", Stored: true, Models: []string{model.ID}}}}, nil
		case "model":
			return domain.PortalPage{Section: "model", Models: []domain.PortalModel{model}}, nil
		case "guide":
			return domain.PortalPage{Section: "guide", Data: map[string]any{"base_url": "https://myai.bupt.edu.cn/llm-gw/v1"}}, nil
		}
		return domain.PortalPage{}, nil
	}}
	sb := &streamingTrialBackend{
		fixtureBackend: base,
		stream: func(ctx context.Context, method string, p map[string]any, out io.Writer) (map[string]any, error) {
			if method != "portal.trial.stream" {
				t.Errorf("unexpected stream method %s", method)
			}
			var in domain.TrialInput
			_ = json.Unmarshal(domain.Result(p["input"]), &in)
			seenInputs = append(seenInputs, in)
			turn := len(seenInputs)
			if turn == 1 {
				_, _ = out.Write(append(domain.Result(domain.TrialDelta{Text: "TCP "}), '\n'))
				close(chunkReady)
				<-finishStream
				_, _ = out.Write(append(domain.Result(domain.TrialDelta{Text: "提供可靠传输。"}), '\n'))
				tiny := 1.4e-05
				total := 24
				return map[string]any{"result": domain.TrialResult{
					Model: model.ID, Kind: "chat", Answer: "TCP 提供可靠传输。", Finish: "stop",
					CostPoints: &tiny, ElapsedMS: 420, Usage: &domain.TrialUsage{Total: &total},
				}}, nil
			}
			_, _ = out.Write(append(domain.Result(domain.TrialDelta{Text: "通过三次握手建立连接。"}), '\n'))
			cost := 0.0025
			return map[string]any{"result": domain.TrialResult{
				Model: model.ID, Kind: "chat", Answer: "通过三次握手建立连接。", Finish: "stop",
				CostPoints: &cost, ElapsedMS: 310,
			}}, nil
		},
	}

	w := fixtureWorkspace(t, base)
	w.Backend = sb
	w.modelPlayground(model, tmpl, model)
	p := w.current()
	cw := p.custom.(*chatWorkbench)
	waitFor(t, w, func() bool { return !p.loading })

	// Turn 1: stream partial chunk live before completion.
	navType(w, "TCP 有什么特点？")
	navPress(w, tcell.KeyEnter)
	<-chunkReady
	waitFor(t, w, func() bool { return len(cw.turns) == 1 && cw.turns[0].assistant == "TCP " })
	close(finishStream)
	waitFor(t, w, func() bool { return !p.submitting })

	// Verify tiny cost formats as "< 0.0001 积分" and never scientific notation.
	w.screen.(tcell.SimulationScreen).SetSize(100, 26)
	w.draw()
	var screenText strings.Builder
	for y := 0; y < 26; y++ {
		screenText.WriteString(navLine(w, y))
		screenText.WriteByte('\n')
	}
	rendered := screenText.String()
	if !strings.Contains(rendered, "TCP 提供可靠传输。") || !strings.Contains(rendered, "< 0.0001 积分") || strings.Contains(rendered, "e-05") {
		t.Fatalf("unexpected rendered chat stream:\n%s", rendered)
	}

	// Turn 2: sends multi-turn Messages carrying Turn 1 context.
	navType(w, "如何建立连接？")
	navPress(w, tcell.KeyEnter)
	waitFor(t, w, func() bool { return !p.submitting })
	if len(seenInputs) != 2 || len(seenInputs[1].Messages) != 3 {
		t.Fatalf("expected 3-message multi-turn history on turn 2, got %+v", seenInputs)
	}
	if seenInputs[1].Messages[0].Content != "TCP 有什么特点？" || seenInputs[1].Messages[1].Content != "TCP 提供可靠传输。" || seenInputs[1].Messages[2].Content != "如何建立连接？" {
		t.Fatalf("multi-turn context mismatch: %+v", seenInputs[1].Messages)
	}

	// Export code via top-bar shortcut 'g' carries the multi-turn conversation payload.
	navPress(w, tcell.KeyEscape) // browse mode
	navType(w, "g")
	waitFor(t, w, func() bool { return !w.current().loading })
	click(t, w, "format")
	click(t, w, "json")
	w.view(w.current())
	if !strings.Contains(w.current().copyText, "TCP 提供可靠传输。") {
		t.Fatalf("exported JSON did not carry multi-turn context: %s", w.current().copyText)
	}
	w.back()

	// 'c' asks confirmation before wiping multi-turn conversation history.
	navType(w, "c")
	if len(cw.turns) == 0 || !w.current().overlay {
		t.Fatal("c should ask confirmation before wiping non-empty chat turns")
	}
	click(t, w, "clear")
	if len(cw.turns) != 0 {
		t.Fatal("confirming c did not clear chat turns")
	}

	// Narrow screen renders without panic.
	for _, size := range [][2]int{{40, 14}, {60, 18}, {120, 32}} {
		w.screen.(tcell.SimulationScreen).SetSize(size[0], size[1])
		w.draw()
	}
}

func TestChatWorkbenchUnknownAckDoesNotRelockAfterDefiniteError(t *testing.T) {
	cw := &chatWorkbench{
		turns: []chatTurn{
			{user: "u1", unknown: true, errMsg: "timeout", reference: "ref-1"},
		},
	}
	if cw.pendingUnknown() == nil {
		t.Fatal("expected unacknowledged unknown turn to block sending")
	}
	cw.turns[0].acknowledged = true
	if cw.pendingUnknown() != nil {
		t.Fatal("acknowledged unknown turn must not block")
	}
	if cw.lastUnknownRef() != "ref-1" {
		t.Fatalf("expected resend_after ref-1, got %q", cw.lastUnknownRef())
	}
	// A later definite error must not re-lock on the older acknowledged unknown turn.
	cw.turns = append(cw.turns, chatTurn{user: "u2", unknown: false, errMsg: "key disabled", reference: "ref-2"})
	if cw.pendingUnknown() != nil {
		t.Fatal("older acknowledged unknown turn re-locked after a definite error")
	}
	// A new unknown error must block again until acknowledged.
	cw.turns = append(cw.turns, chatTurn{user: "u3", unknown: true, errMsg: "timeout 2", reference: "ref-3"})
	if unk := cw.pendingUnknown(); unk == nil || unk.reference != "ref-3" {
		t.Fatalf("new unknown turn should block, got %+v", unk)
	}
}

func TestChatWorkbenchDisplaysReasoningAndLengthLimitFallback(t *testing.T) {
	model := domain.PortalModel{ID: "deepseek-r1", Name: "DeepSeek-R1", Kind: "chat"}
	tmpl, _ := domain.TrialFor(model)
	if tmpl.Sample.MaxTokens < 1024 {
		t.Fatalf("default chat max_tokens should support reasoning models, got %d", tmpl.Sample.MaxTokens)
	}
	base := &fixtureBackend{reply: func(_ context.Context, method string, p map[string]any) (any, error) {
		switch p["section"] {
		case "key":
			return domain.PortalPage{Section: "key", Keys: []domain.PortalKey{{ID: "k-r1", Name: "推理密钥", Status: "active", Stored: true, Models: []string{model.ID}}}}, nil
		case "model":
			return domain.PortalPage{Section: "model", Models: []domain.PortalModel{model}}, nil
		}
		return domain.PortalPage{}, nil
	}}
	turn := 0
	sb := &streamingTrialBackend{
		fixtureBackend: base,
		stream: func(ctx context.Context, method string, p map[string]any, out io.Writer) (map[string]any, error) {
			turn++
			if turn == 1 {
				_, _ = out.Write(append(domain.Result(domain.TrialDelta{Reasoning: "先思考步骤。"}), '\n'))
				_, _ = out.Write(append(domain.Result(domain.TrialDelta{Text: "最终答案是 42。"}), '\n'))
				return map[string]any{"result": domain.TrialResult{
					Model: model.ID, Kind: "chat", Reasoning: "先思考步骤。", Answer: "最终答案是 42。", Finish: "stop", ElapsedMS: 200,
				}}, nil
			}
			// Turn 2: model spends entire token cap inside reasoning_content and returns empty answer.
			_, _ = out.Write(append(domain.Result(domain.TrialDelta{Reasoning: "仍在推导中"}), '\n'))
			return map[string]any{"result": domain.TrialResult{
				Model: model.ID, Kind: "chat", Reasoning: "仍在推导中", Answer: "", Finish: "length", ElapsedMS: 300,
			}}, nil
		},
	}
	w := fixtureWorkspace(t, base)
	w.Backend = sb
	w.modelPlayground(model, tmpl, model)
	p := w.current()
	waitFor(t, w, func() bool { return !p.loading })

	navType(w, "生命的意义？")
	navPress(w, tcell.KeyEnter)
	waitFor(t, w, func() bool { return !p.submitting })
	w.screen.(tcell.SimulationScreen).SetSize(100, 26)
	w.draw()
	var s1 strings.Builder
	for y := 0; y < 26; y++ {
		s1.WriteString(navLine(w, y))
		s1.WriteByte('\n')
	}
	if !strings.Contains(s1.String(), "思考 › 先思考步骤。") || !strings.Contains(s1.String(), "模型 › 最终答案是 42。") {
		t.Fatalf("reasoning + answer not displayed:\n%s", s1.String())
	}

	navType(w, "证明费马大定理")
	navPress(w, tcell.KeyEnter)
	waitFor(t, w, func() bool { return !p.submitting })
	w.draw()
	var s2 strings.Builder
	for y := 0; y < 26; y++ {
		s2.WriteString(navLine(w, y))
		s2.WriteByte('\n')
	}
	if !strings.Contains(s2.String(), "思考 › 仍在推导中") || !strings.Contains(s2.String(), "已达输出上限") {
		t.Fatalf("length-capped reasoning reply vanished:\n%s", s2.String())
	}
}
