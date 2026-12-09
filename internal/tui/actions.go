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
	title, method string
	args          []string
	params        map[string]any
	facts         []string
	resources     []string
	deleteName    string
	task          bool
	afterSubmit   func()
}

func (w *workspace) terminalReview(title, detail string, args []string, action TerminalAction) {
	w.terminalConfirmation(title, detail, args, func() { w.foreground(action) })
}
func (w *workspace) terminalConfirmation(title, detail string, args []string, apply func()) {
	display := cmdline(args...)
	w.local(title, display, func() content {
		return content{facts: []string{detail}, rows: []row{
			link("back", "返回", "取消操作", "", w.back),
			link("apply", title, "在当前终端执行", display, apply),
		}}
	})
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
			lines = append(lines, "实例名称  "+name)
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
						hardware = append(hardware, gpuConstraint(field.Value))
					case "CPU":
						hardware = append(hardware, field.Value+" 核")
					case "Memory":
						hardware = append(hardware, field.Value+" MiB 内存")
					case "AccelDisk":
						hardware = append(hardware, field.Value+" MiB 加速磁盘")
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
		v := w.textContent(strings.Join(lines, "\n"))
		v.rows = append(v.rows, navLink("back", "返回修改", "保留本次填写的内容", "", w.back))
		submit := link("submit", "确认"+op.title, "执行已核对的操作", command, func() {
			if op.method == "instance.create" || op.method == "instance.restore" {
				params["max_points_per_day"] = plan.PointsPerDay
			}
			if op.deleteName != "" {
				w.edit("输入实例 ID "+op.deleteName+" 确认永久删除", "", func(input string) error {
					if input != op.deleteName {
						return fmt.Errorf("实例 ID 不匹配")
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
		v.rows = append(v.rows, submit)
		return v
	})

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
	w.review(change{title: "停止并归还算力", method: "down", args: []string{"compute", "lease", "end", id, "--cleanup", "release"}, params: map[string]any{"target": id, "cleanup": "release"}, facts: []string{i.Name + " · " + id, domain.BillingNoticeRelease}})
}
func (w *workspace) deleteReview(i domain.Instance) {
	id := string(i.ID)
	w.review(change{title: "永久删除实例及磁盘", method: "instance.delete", args: []string{"compute", "instance", "delete", id, "--confirm", id}, params: map[string]any{"target": id}, facts: []string{i.Name + " · " + id, "平台将永久删除实例及其实例磁盘。"}, deleteName: string(i.ID), task: true})
}
func (w *workspace) cancelReview(r domain.Run) {
	w.review(change{title: "取消作业", method: "job.cancel", args: []string{"compute", "job", "cancel", r.ID}, params: map[string]any{"target": r.ID}, facts: []string{r.Name + " · " + r.ID, "作业终止后按周期策略清理 · " + label(r.Policy.Cleanup)}})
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

func (w *workspace) jobForm(i domain.Instance) {
	id := string(i.ID)
	var argv = []string{""}
	w.local("提交后台作业", "bupt compute job run --help", func() content {
		args := append([]string{"compute", "job", "run", "--detach", "--instance", id, "--"}, argv...)
		facts := []string{"实例 " + i.Name + " · 示例命令  python train.py", "作业结束或达到时限后，按本次托管策略清理。"}
		if r := w.instanceRun(i); r != nil {
			facts = append(facts, runDeadline(*r))
			if r.NodeID != "" {
				facts = append(facts, "运行节点  "+string(r.NodeID))
			}
		}
		v := content{facts: facts}
		for j, s := range argv {
			title := "可执行文件"
			if j > 0 {
				title = fmt.Sprintf("参数 %d", j)
			}
			detail := s
			if j == 0 && s == "" {
				detail = "例如 python"
			}
			v.rows = append(v.rows, link(fmt.Sprint(j), title, detail, "", func() { w.edit(title, s, func(val string) error { argv[j] = val; return nil }) }))
		}
		v.rows = append(v.rows, link("add", "+ 添加参数", "例如 train.py，每项单独填写", "", func() { w.edit("新参数", "", func(val string) error { argv = append(argv, val); return nil }) }))
		if len(argv) > 1 {
			v.rows = append(v.rows, link("remove", "移除末尾参数", argv[len(argv)-1], "", func() { argv = argv[:len(argv)-1] }))
		}
		v.rows = append(v.rows, primaryLink("preview", "预览作业", "提交后可从作业记录查看日志", cmdline(args...), func() {
			if strings.TrimSpace(argv[0]) == "" {
				w.notice = "请先填写可执行文件"
				return
			}
			w.review(change{title: "提交作业", method: "job.run", args: args, params: map[string]any{"target": id, "command": append([]string{}, argv...), "detach": true, "inherit_policy": true}, facts: facts})
		}))
		return v
	})
	p := w.current()
	p.nextKey = "preview"
	p.dirty = func() bool { return strings.TrimSpace(argv[0]) != "" || len(argv) > 1 }
}
