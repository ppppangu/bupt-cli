package tui

import (
	"context"
	"strings"

	"bupt.local/cli/internal/feedback"
)

func (w *workspace) feedbackTopics() {
	w.feedbackPage(feedback.Incident{})
}

func (w *workspace) feedbackAction(issue feedback.Incident) row {
	r := navLink("feedback-error", "反馈此问题", "一键复制带错误码与脱敏诊断的反馈模板", "bupt feedback --template", func() {
		w.feedbackPage(issue)
	})
	r.recovery = true
	return r
}

func (w *workspace) copyFeedback(text, message string) {
	w.screen.SetClipboard([]byte(text))
	w.notice = message
}

func (w *workspace) authorContact() {
	w.feedbackPage(feedback.Incident{})
}

// feedbackPage collapses category selection, diagnostics attachment, and author
// email into one screen: open once, press Enter to copy a ready-to-send report.
func (w *workspace) feedbackPage(issue feedback.Incident) {
	categories := feedback.Categories()
	category := categories[0]
	if issue.Code != "" {
		category = issue.Category()
	}
	draft := feedback.Draft{Category: category, Incident: issue, Version: w.Version}
	render := func() content {
		draft.Category = category
		body := draft.Text()
		opts := make([]exampleChoice, 0, len(categories))
		for _, c := range categories {
			opts = append(opts, exampleChoice{c.ID, c.Label})
		}
		copyLabel := "复制反馈模板"
		copyDetail := "粘贴到邮件补充现象后发送（含脱敏环境信息）"
		if draft.Report != nil {
			copyLabel = "复制反馈模板（含脱敏诊断）"
		}
		v := content{
			facts: []string{
				"作者邮箱  " + feedback.Email + " · " + feedback.SchoolSupport,
				"模板仅含允许字段，不含密码、完整 API Key 或私钥。",
			},
			rows: []row{
				primaryLink("copy-mail", copyLabel, copyDetail, "", func() {
					w.copyFeedback(body, "已向终端请求复制反馈模板，粘贴到邮件发送即可。")
				}),
				link("copy-email", "复制作者邮箱", feedback.Email, "", func() {
					w.copyFeedback(feedback.Email, "已向终端请求复制作者邮箱")
				}),
				link("category", "问题类型  "+category.Label, "按需切换邮件分类", "", func() {
					w.chooseExample("选择问题类型", opts, category.ID, func(c exampleChoice) {
						if found, ok := feedback.FindCategory(c.id); ok {
							category = found
						}
					})
				}),
				sectionHeader("feedback-preview", "邮件预览"),
			},
		}
		preview := w.textContent(strings.TrimSpace(body))
		v.rows = append(v.rows, preview.rows...)
		return v
	}
	p := &page{
		title:          "反馈问题",
		command:        "bupt feedback --template",
		build:          render,
		readNavigation: render,
	}
	backend, version := w.Backend, w.Version
	p.load = func(ctx context.Context) (func() content, error) {
		var check func(context.Context) error
		if backend != nil {
			check = func(ctx context.Context) error { return feedback.CheckController(ctx, backend.Call) }
		}
		r := feedback.Collect(ctx, version, nil, check)
		return func() content {
			draft.Report = &r
			return render()
		}, nil
	}
	w.push(p)
	w.loadPage(p)
}

func (w *workspace) pageIncident(p *page, v content) feedback.Incident {
	if v.incident.Code != "" {
		return v.incident
	}
	if p.incident.Code != "" {
		return p.incident
	}
	if w.statusPage(p) && p.area == w.statusArea {
		return w.statusIncident
	}
	return feedback.Incident{}
}

func (w *workspace) diagnosticPage(ssh *TerminalAction, attach func(feedback.Report)) {
	p := &page{title: "脱敏诊断", command: "bupt doctor --report"}
	backend := w.Backend
	version, cached := w.Version, w.Cached
	p.load = func(ctx context.Context) (func() content, error) {
		var check func(context.Context) error
		if backend != nil {
			check = func(ctx context.Context) error { return feedback.CheckController(ctx, backend.Call) }
		}
		r := feedback.Collect(ctx, version, nil, check)
		var sshState string
		if ssh != nil && len(ssh.Args) > 0 && r.Controller == "reachable" && !cached {
			var detail struct {
				Checks []struct{ Check, State string }
			}
			err := backend.Call(ctx, "doctor", map[string]any{"target": ssh.Args[0], "node": ssh.Options["node"]}, &detail)
			sshState = "SSH 路由：待核查"
			if err != nil {
				sshState += " · " + feedback.FromError("", err).Code
			} else {
				for _, item := range detail.Checks {
					if item.Check != "ssh" {
						continue
					}
					switch item.State {
					case "reachable":
						sshState = "SSH 路由：可连接"
					case "unreachable":
						sshState = "SSH 路由：无法连接"
					case "not_prepared":
						sshState = "SSH 路由：尚未准备"
					}
				}
			}
		}
		return func() content {
			v := w.textContent(strings.TrimSpace(r.Text()))
			if sshState != "" {
				v.facts = []string{sshState}
			}
			actions := []row{link("copy-report", "复制脱敏诊断报告", "只复制预览中的诊断摘要", "", func() {
				w.copyFeedback(r.Text(), "已向终端请求复制脱敏诊断")
			})}
			if attach != nil {
				actions = append([]row{link("attach-report", "附加到邮件", "返回邮件预览", "", func() { attach(r) })}, actions...)
			}
			v.rows = append(actions, v.rows...)
			return v
		}, nil
	}
	w.push(p)
}

func (w *workspace) sshFailure(action TerminalAction, issue feedback.Incident) {
	reason := "无法建立 SSH 连接，或连接已中断。"
	switch issue.Code {
	case "SSH_NOT_PREPARED", "SSH_NOT_READY":
		reason = "实例的 SSH 路由尚未就绪。"
	case "SSH_HOST_KEY_MISMATCH":
		reason = "实例的主机密钥与已核验记录不同，请先检查连接状态。"
	case "AGENT_NOT_RUNNING", "CONTROLLER_CONNECT", "CONTROLLER_UNAVAILABLE":
		reason = "当前控制器无法连接。"
	}
	facts := []string{"实例  " + strings.Join(action.Args, " "), "原因  " + reason, "错误码  " + issue.Code}
	w.local("SSH 连接失败", "bupt ssh INSTANCE", func() content {
		return content{facts: facts, rows: []row{
			link("retry-ssh", "重试连接", "", "", func() { w.back(); w.foreground(action) }),
			navLink("check-ssh", "检查连接状态", "", "bupt doctor ssh", func() { w.diagnosticPage(&action, nil) }),
			w.feedbackAction(issue),
			navLink("back", "返回原页面", "", "", w.back),
		}}
	})
}
