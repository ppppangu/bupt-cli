package tui

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"bupt.local/cli/internal/domain"
	"bupt.local/cli/internal/feedback"
	"github.com/google/uuid"
)

type change struct {
	title, method   string
	args            []string
	params          map[string]any
	facts           []string
	resources       []string
	deleteName      string
	confirmPrompt   string
	confirmMismatch string
	task            bool
	afterSubmit     func()
}

func (w *workspace) terminalReview(title, detail string, args []string, action TerminalAction) {
	w.terminalConfirmation(title, detail, args, func() { w.foreground(action) })
}
func (w *workspace) terminalConfirmation(title, detail string, args []string, apply func()) {
	display := cmdline(args...)
	p := &page{
		title:   title,
		command: display,
		nextKey: "apply",
		build: func() content {
			goBtn := primaryLink("apply", "确认"+title, "在当前终端执行", display, apply)
			goBtn.verb = "执行"
			return content{
				facts: []string{detail},
				rows: []row{
					sectionHeader("term-confirm", "确认执行"),
					goBtn,
					link("back", "返回", "取消操作", "", w.back),
				},
			}
		},
	}
	w.push(p)
}
func (w *workspace) review(op change) {
	if w.Cached {
		return
	}
	params := maps.Clone(op.params)
	params["idempotency_key"] = uuid.NewString()
	params["wait"] = false
	test := maps.Clone(params)
	test["dry_run"] = true
	command := cmdline(op.args...)

	var p *page
	p = queryPage(w, "确认"+op.title, command, op.method, test, true, func(plan domain.InstanceCreatePreview) content {
		lines := slices.Clone(op.facts)
		if !plan.DryRun {
			return w.textContent("控制器未返回有效预览")
		}
		if plan.Run != nil && plan.Run.Noop {
			return w.textContent("实例已达到请求状态，无需提交")
		}
		switch op.method {
		case "instance.start", "instance.create", "instance.restore", "instance.restart":
			if plan.Run == nil || plan.Run.Deadline.IsZero() {
				return w.textContent("尚未取得托管截止时间，请返回核对时限。")
			}
		}
		if name, ok := params["name"].(string); ok {
			lines = append(lines, "服务器名称  "+name)
		}
		if len(plan.ResourceConstraints) == 0 {
			lines = append(lines, op.resources...)
			if params["resources"] != nil {
				lines = append(lines, "完整资源组合以学校核定结果为准。")
			}
		} else {
			for _, group := range orderedKeys(plan.ResourceConstraints) {
				var hardware []string
				for _, field := range plan.ResourceConstraints[group] {
					switch field.Type {
					case "GPU":
						hardware = append(hardware, formatGPUOption(field.Value))
					case "CPU":
						hardware = append(hardware, field.Value+" 核")
					case "Memory":
						hardware = append(hardware, formatMiBValue(field.Value)+" 内存")
					case "AccelDisk":
						hardware = append(hardware, formatMiBValue(field.Value)+" 加速磁盘")
					}
				}
				if len(hardware) != 0 {
					label := "本次配置"
					if len(plan.ResourceConstraints) > 1 {
						label = "节点组 " + group
					}
					lines = append(lines, label+"  "+strings.Join(hardware, " · "))
				}
			}
		}
		if plan.Run != nil {
			limit := "截止"
			if _, ok := params["max_runtime"].(string); ok {
				limit = "预计截止"
			}
			lines = append(lines, limit+"  "+moment(plan.Run.Deadline), "到期处理  "+label(plan.Run.Policy.Cleanup)+" · 自动续期 "+yes(plan.Run.Policy.AutoRenew))
		}
		if op.method == "instance.create" || op.method == "instance.restore" {
			if plan.PointsPerDay == "" {
				return w.textContent("尚未取得学校估价，请返回重新核对")
			}
			lines = append(lines, "学校估价  "+plan.PointsPerDay+" 积分/天", plan.BillingStart)
		}
		v := content{fullWidth: true}
		v.rows = append(v.rows, sectionHeader("review-info", "操作核对"))
		for _, r := range w.textContent(strings.Join(lines, "\n")).rows {
			r.kind = rowInfo
			v.rows = append(v.rows, r)
		}
		destructive := op.deleteName != "" || op.method == "down" || op.method == "instance.delete" || op.method == "job.cancel" || op.method == "snapshot.delete"
		makeSubmit := primaryLink
		if destructive {
			makeSubmit = dangerLink
		}
		submit := makeSubmit("submit", "确认"+op.title, "按 Enter 或 F2 提交已核对的操作", command, func() {
			if op.method == "instance.create" || op.method == "instance.restore" {
				params["max_points_per_day"] = plan.PointsPerDay
			}
			if op.deleteName != "" {
				promptText := op.confirmPrompt
				if promptText == "" {
					promptText = "输入服务器 ID " + op.deleteName + " 确认永久删除"
				}
				mismatchText := op.confirmMismatch
				if mismatchText == "" {
					mismatchText = "服务器 ID 不匹配"
				}
				w.edit(promptText, "", func(input string) error {
					if input != op.deleteName {
						return fmt.Errorf("%s", mismatchText)
					}
					params["confirm"] = input
					w.submit(p, op, params)
					return nil
				})
			} else {
				w.submit(p, op, params)
			}
		})
		submit.verb = "确认" + op.title
		backRow := navLink("back", "返回修改", "保留本次填写的内容", "", w.back)
		v.rows = append(v.rows, sectionHeader("review-act", "确认操作"))
		if destructive {
			v.rows = append(v.rows, backRow, submit)
		} else {
			v.rows = append(v.rows, submit, backRow)
		}
		return v
	})

	p.nextKey = "submit"
	p.unsubmitted = true
	w.push(p)
}
func gpuConstraint(raw string) string {
	parts := strings.Split(raw, ":")
	if len(parts) == 2 || len(parts) == 3 {
		fraction, err := strconv.ParseFloat(parts[0], 64)
		if err == nil && fraction > 0 && parts[1] != "" {
			name := parts[0] + " 张 " + parts[1]
			if len(parts) == 2 {
				return name
			}
			if _, err := strconv.ParseUint(parts[2], 10, 64); err == nil {
				return name + " · 显存 " + parts[2] + " MiB"
			}
		}
	}
	return "GPU " + raw
}

func (w *workspace) submit(p *page, op change, params map[string]any) {
	if p.submitting || w.current() != p {
		return
	}
	p.submitting, p.unsubmitted = true, false
	p.incident = feedback.Incident{}
	w.notice = ""
	go func() {
		ctx, cancel := context.WithTimeout(w.ctx, w.Timeout)
		defer cancel()
		var receipt struct {
			ID string `json:"id"`
		}
		err := w.Backend.Call(ctx, op.method, params, &receipt)
		w.post(w.ctx, func() {
			p.submitting = false
			if err != nil {
				issue := feedback.FromError(op.method, err)
				p.incident = issue
				var detail *domain.Error
				if errors.As(err, &detail) {
					ref := detail.RunID
					if ref == "" {
						ref = detail.TaskID
					}
					if ref != "" {
						if instanceChange(op.method) {
							w.trackInstance(op, ref, detail.RunID == "")
						} else if detail.RunID != "" {
							w.runPage(ref)
						} else {
							w.taskPage(ref)
						}
						w.current().incident = issue
					}
				}
				w.notice = whenError(err)
				return
			}
			if receipt.ID == "" {
				w.notice = "控制器未返回回执，请查看作业与记录"
				p.incident = feedback.FromError(op.method, domain.E("MISSING_RECEIPT", ""))
				return
			}
			if op.afterSubmit != nil {
				op.afterSubmit()
			}
			if instanceChange(op.method) {
				w.trackInstance(op, receipt.ID, op.task)
				return
			}
			w.back()
			if op.task {
				w.taskPage(receipt.ID)
			} else {
				w.runPage(receipt.ID)
			}
			w.notice = "已提交 · " + receipt.ID
			w.refreshStatus(false)
		})
	}()
}
func instanceChange(method string) bool {
	return method == "up" || method == "down" || strings.HasPrefix(method, "instance.")
}
func (w *workspace) trackInstance(op change, ref string, task bool) {
	target := domain.ID(value(op.params["target"]))
	var p *page
	if target != "" {
		for i := len(w.pages) - 2; i >= 0; i-- {
			candidate := w.pages[i]
			if candidate.bench == "instance" && candidate.instanceID == target {
				p = candidate
				break
			}
		}
	}
	w.back()
	if p != nil {
		for w.current() != p {
			w.back()
		}
	} else {
		for len(w.pages) > 1 && (w.current().createStep || w.current().overlay) {
			w.back()
		}
		title := value(op.params["name"])
		if title == "" {
			title = string(target)
		}
		if title == "" {
			title = "实例详情"
		}
		p = w.instanceWorkspace(target, title, nil)
	}
	progress := &instanceOperation{id: ref, label: op.title, method: op.method, task: task}
	if p.cancel != nil {
		p.cancel()
		p.generation++
		p.loading = false
	}
	p.tracking = progress
	p.watch = !w.Cached
	p.load = nil
	if task {
		p.load = func(ctx context.Context) (func() content, error) {
			var t domain.TaskRecord
			err := w.Backend.Call(ctx, "task.get", map[string]any{"target": ref}, &t)
			return func() content {
				progress.problem = ""
				if err != nil {
					progress.problem = readProblem(err)
				} else if t.ID == ref {
					progress.record = t
				} else {
					progress.problem = "学校回执尚待核对"
				}
				return w.instanceContent(p)
			}, nil
		}
		w.loadPage(p)
	} else {
		p.build = func() content { return w.instanceContent(p) }
	}
	w.notice = "请求已提交，实例状态将自动更新"
	w.refreshStatus(false)
}
func (w *workspace) endReview(i domain.Instance) {
	id := string(i.ID)
	w.review(change{title: "停止并释放算力", method: "down", args: []string{"compute", "lease", "end", id, "--cleanup", "release"}, params: map[string]any{"target": id, "cleanup": "release"}, facts: []string{i.Name + " · " + id, domain.BillingNoticeRelease}})
}
func (w *workspace) deleteReview(i domain.Instance) {
	id := string(i.ID)
	w.review(change{title: "永久删除服务器及磁盘", method: "instance.delete", args: []string{"compute", "instance", "delete", id, "--confirm", id}, params: map[string]any{"target": id}, facts: []string{i.Name + " · " + id, "平台将永久删除此服务器及其实例磁盘（不影响云端网盘）。"}, deleteName: string(i.ID), confirmPrompt: "输入服务器 ID " + id + " 确认永久删除", confirmMismatch: "服务器 ID 不匹配", task: true})
}
func (w *workspace) cancelReview(r domain.Run) {
	w.review(change{title: "取消后台任务", method: "job.cancel", args: []string{"compute", "job", "cancel", r.ID}, params: map[string]any{"target": r.ID}, facts: []string{r.Name + " · " + r.ID, "任务终止后按当前托管策略清理 · " + label(r.Policy.Cleanup)}})
}

func (w *workspace) field(key, title string, dest *string, placeholder string, changed ...func()) row {
	detail := *dest
	if detail == "" {
		detail = placeholder
	}
	r := link(key, title, detail, "", func() {
		w.edit(title, *dest, func(s string) error {
			*dest = strings.TrimSpace(s)
			for _, apply := range changed {
				apply()
			}
			return nil
		})
	})
	r.verb = "编辑"
	return r
}

func splitShellCommand(line string) ([]string, error) {
	var args []string
	var cur strings.Builder
	var quote rune
	inToken := false
	escaped := false
	for _, r := range line {
		switch {
		case escaped:
			cur.WriteRune(r)
			escaped = false
			inToken = true
		case r == '\\' && quote != '\'':
			escaped = true
			inToken = true
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote = r
			inToken = true
		case r == ' ' || r == '\t' || r == '\n':
			if inToken {
				args = append(args, cur.String())
				cur.Reset()
				inToken = false
			}
		default:
			cur.WriteRune(r)
			inToken = true
		}
	}
	if escaped {
		return nil, fmt.Errorf("命令末尾有未结束的转义符 \\")
	}
	if quote != 0 {
		return nil, fmt.Errorf("命令中有未闭合的引号 %c", quote)
	}
	if inToken {
		args = append(args, cur.String())
	}
	return args, nil
}

func (w *workspace) jobForm(i domain.Instance) {
	id := string(i.ID)
	commandLine := ""
	w.local("提交后台任务", "bupt compute job run --help", func() content {
		argv, parseErr := splitShellCommand(commandLine)
		args := append([]string{"compute", "job", "run", "--detach", "--instance", id, "--"}, argv...)
		facts := []string{"服务器 " + i.Name + " · 断网不中断，任务结束或到期后按托管策略清理"}
		v := content{facts: facts}
		v.rows = append(v.rows, sectionHeader("job-env", "运行环境"), info("目标服务器", i.Name+"（"+id+"）"))
		if r := w.instanceRun(i); r != nil {
			v.rows = append(v.rows, info("托管截止", runDeadline(*r)))
			if r.NodeID != "" {
				v.rows = append(v.rows, info("运行节点", string(r.NodeID)))
			}
		}
		detail := commandLine
		if detail == "" {
			detail = "回车输入完整命令，例如 python train.py --epochs 10"
		} else if parseErr != nil {
			detail = commandLine + "（" + parseErr.Error() + "）"
		}
		cmdRow := link("cmd", "启动命令", detail, "", func() {
			w.edit("输入后台运行命令（如 python train.py --epochs 10）", commandLine, func(val string) error {
				val = strings.TrimSpace(val)
				if val == "" {
					commandLine = ""
					return nil
				}
				if _, err := splitShellCommand(val); err != nil {
					return err
				}
				commandLine = val
				return nil
			})
		})
		cmdRow.verb = "编辑命令"
		v.rows = append(v.rows,
			sectionHeader("job-cmd", "任务命令"),
			cmdRow,
			sectionHeader("job-go", "提交"),
			primaryLink("preview", "核对并提交后台任务", "提交后可在「后台任务」查看 stdout / stderr 日志", cmdline(args...), func() {
				parsed, err := splitShellCommand(commandLine)
				if err != nil {
					w.notice = err.Error()
					return
				}
				if len(parsed) == 0 {
					w.current().key = "cmd"
					w.notice = "请先输入要运行的命令，例如 python train.py"
					return
				}
				reviewFacts := append(slices.Clone(facts), "运行命令  "+commandLine)
				w.review(change{title: "提交后台任务", method: "job.run", args: args, params: map[string]any{"target": id, "command": parsed, "detach": true, "inherit_policy": true}, facts: reviewFacts})
			}),
		)
		return v
	})
	p := w.current()
	p.nextKey = "preview"
	p.dirty = func() bool { return strings.TrimSpace(commandLine) != "" }
}
