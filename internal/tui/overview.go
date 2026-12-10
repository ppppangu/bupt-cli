package tui

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"bupt.local/cli/internal/domain"
	"bupt.local/cli/internal/feedback"
	"bupt.local/cli/internal/navigation"
	"bupt.local/cli/internal/shellquote"
)

var stateLabels = map[string]string{
	"authenticated": "已登录", "expired": "已过期", "blocked_by_gateway": "等待 WebVPN", "not_checked": "未检查", "unknown": "未知", "action_required": "需要认证",
	"running": "运行中", "ssh_preparing": "配置 SSH 中", "create_pending": "提交创建中", "reserve_queuing": "排队分配中", "restoring": "分配算力中", "queuing": "排队中", "restart_failed": "重启失败", "starting": "启动中", "stopping": "停机中", "stopped": "已停机", "ready": "就绪", "released": "已释放", "allocated": "已分配", "preparing": "准备中", "pending": "等待中", "failed": "失败", "complete": "完成", "completed": "完成", "cancelled": "已取消", "rejected": "已拒绝", "uncertain": "等待回执", "cleanup_pending": "清理中", "approved": "已批准", "pending_approval": "待审批", "session": "服务器周期", "allocation": "算力申请", "job": "后台任务", "direct": "直连", "relay": "中继", "release": "停机并释放", "stop": "仅停机（继续计费）", "none": "保持运行", "delete": "永久删除", "ip_changed": "出口 IP 已变化",
}

func label(s string) string {
	if s == "" {
		return "—"
	}
	if v, ok := stateLabels[s]; ok {
		return v
	}
	return s
}
func active(r domain.Run) bool {
	switch r.State {
	case "done", "complete", "completed", "stopped", "released", "deleted", "failed", "expired", "cancelled", "canceled":
		return false
	}
	return true
}
func moment(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.Local().Format("01-02 15:04:05")
}
func yes(v bool) string {
	if v {
		return "是"
	}
	return "否"
}
func cmdline(args ...string) string {
	return shellquote.Command("bupt", args...)
}
func info(key, value string) row { return row{kind: rowInfo, key: key, title: key, detail: value} }
func sectionHeader(key, title string) row {
	return row{kind: rowSection, key: "section/" + key, title: title}
}
func link(key, title, detail, cmd string, open func()) row {
	return row{key: key, title: title, detail: detail, command: cmd, open: open}
}
func primaryLink(key, title, detail, cmd string, open func()) row {
	r := link(key, title, detail, cmd, open)
	r.kind = rowPrimary
	return r
}
func dangerLink(key, title, detail, cmd string, open func()) row {
	r := link(key, title, detail, cmd, open)
	r.kind = rowDanger
	return r
}
func withHotkey(r row, key rune) row {
	r.hotkey = key
	return r
}

// navLink can open a read-only destination with either Enter or Right.
// All other callbacks, including toggles, forms and submissions, require Enter.
func navLink(key, title, detail, cmd string, open func()) row {
	r := link(key, title, detail, cmd, open)
	r.forward = true
	return r
}
func (w *workspace) local(title, cmd string, body func() content) {
	w.push(&page{title: title, command: cmd, build: body})
}
func (w *workspace) needsLogin() bool {
	s := w.bar.snapshot.Effective(time.Now())
	return s.VPN == "expired" || s.VPN == "unauthenticated" || s.Platform == "expired" || s.Platform == "blocked_by_gateway" || s.Platform == "unauthenticated"
}
func (w *workspace) openArea(a navigation.Area) {
	if len(w.tabs) > 0 {
		switch a.ID {
		case "api":
			w.switchTab(tabAPI)
		case "compute":
			w.switchTab(tabCompute)
			if w.current().setSubView != nil {
				w.current().setSubView("instances")
			}
		case "work":
			w.switchTab(tabCompute)
			if w.current().setSubView != nil {
				w.current().setSubView("jobs")
			}
		case "resources":
			w.switchTab(tabCompute)
			if w.current().setSubView != nil {
				w.current().setSubView("catalog")
			}
		case "files":
			w.switchTab(tabStorage)
		case "access":
			w.switchTab(tabAccount)
		default:
			w.switchTab(tabAPI)
		}
		return
	}
	if a.ID == "api" {
		w.apiHome()
		return
	}
	if a.ID == "compute" {
		w.computeHome()
		return
	}
	sections := map[string]struct {
		cmd  string
		body func() content
	}{
		"compute": {"bupt compute instance ls", w.instances}, "resources": {"bupt compute catalog", w.resources},
		"work": {"bupt compute job ls", w.work}, "files": {"bupt compute storage stores", w.files}, "access": {"bupt status", w.access},
	}
	section := sections[a.ID]
	w.push(&page{title: a.Name, area: a.ID, command: section.cmd, build: section.body})
}
func (w *workspace) instance(id domain.ID) (domain.Instance, bool) {
	for _, i := range w.report.Instances {
		if i.ID == id {
			return i, true
		}
	}
	return domain.Instance{}, false
}
func (w *workspace) instanceName(i domain.Instance) string {
	var name string
	var at time.Time
	for _, r := range w.report.Runs {
		if r.InstanceID == i.ID && r.Name != "" && (name == "" || r.CreatedAt.After(at)) {
			at = r.CreatedAt
			name = r.Name
		}
	}
	if name == "" {
		return i.Name
	}
	return name
}
func isInstanceTransitioning(state string) bool {
	switch state {
	case "starting", "stopping", "restoring", "reserve_queuing", "queuing", "queued", "pending_approval", "creating", "removing":
		return true
	}
	return false
}

func instanceComputeState(i domain.Instance) string {
	switch {
	case isInstanceTransitioning(i.State):
		return label(i.State)
	case i.ReserveType == "no":
		return "按需计费"
	case i.Reserved || i.State == "running":
		return "占卡计费中"
	default:
		return "已释放（回收站）"
	}
}

func instanceHeroStatus(i domain.Instance, sshState string) string {
	switch {
	case isInstanceTransitioning(i.State):
		return label(i.State) + " · 按 r 刷新"
	case i.State == "running":
		return fmt.Sprintf("运行中 · %s · SSH %s", instanceComputeState(i), label(sshState))
	case (i.State == "stopped" || i.State == "approved") && (i.Reserved || i.ReserveType == "no"):
		return "已停机 · 占卡计费中"
	case i.State == "stopped" && !i.Reserved:
		return "回收站 · 已释放不计费（占 1 个实例名额）"
	default:
		return fmt.Sprintf("%s · %s", label(i.State), instanceComputeState(i))
	}
}

func (w *workspace) instances() content {
	v := content{split: true, empty: "暂无服务器，按 n 新建。"}
	if w.hasReport && !w.report.SnapshotAvailable && w.report.Source != "live" && len(w.report.Instances) == 0 {
		v.empty = "请先在「5 " + navigation.AccountTitle + "」登录学校账号。"
	}
	var topParts []string
	if compBal, _ := w.effectiveComputeBalance(); compBal != nil {
		topParts = append(topParts, "算力积分 "+domain.FormatPoints(compBal))
	}
	quotaLine, instanceFull, instTxt := computeQuotaSummary(w.report.Capacity)
	if quotaLine != "" {
		topParts = append(topParts, quotaLine)
	}
	if len(topParts) > 0 {
		v.facts = append(v.facts, strings.Join(topParts, "  ·  "))
	}
	if instanceFull {
		v.facts = append(v.facts, "实例名额已满（"+instTxt+"）：回收站旧机也占名额，可删旧机或提额")
	}
	now := time.Now()
	var serverRows []row
	for _, i := range w.report.Instances {
		title := i.Name
		if alias := w.instanceName(i); alias != title {
			title += " · " + alias
		}
		res := instanceComputeState(i)
		sshState := w.instanceSSHState(i)
		run := w.instanceRun(i)
		expiry, next := instanceTiming(i.ExpiresAt, run, now)
		if !next.IsZero() && (v.redrawAt.IsZero() || next.Before(v.redrawAt)) {
			v.redrawAt = next
		}
		var detail []string
		switch {
		case isInstanceTransitioning(i.State):
			detail = []string{label(i.State)}
			if run != nil && run.Phase == "cleanup" {
				detail = []string{label(i.State) + " · 清理中"}
			}
		case i.State == "running":
			detail = []string{"SSH " + label(sshState), expiry, "运行中", res}
		case (i.State == "stopped" || i.State == "approved") && (i.Reserved || i.ReserveType == "no"):
			detail = []string{"已停机 · 仍计费"}
			if !i.ExpiresAt.IsZero() || run != nil {
				detail = append(detail, expiry)
			}
		case i.State == "stopped" && !i.Reserved:
			detail = []string{"回收站 · 已释放"}
		default:
			detail = []string{label(i.State), res}
		}
		r := navLink(string(i.ID), title, strings.Join(detail, " · "), cmdline("compute", "instance", "show", string(i.ID)), func() { w.instancePage(i.ID) })
		r.preview = []string{"服务器 ID " + string(i.ID), instanceHeroStatus(i, sshState)}
		if len(i.Nodes) > 0 {
			if spec := resourceSummary(i.Nodes[0].Resources); spec != "" {
				r.preview = append(r.preview, "配置 "+spec)
			}
		}
		if rate := dailyRate(i.Meta); rate != "" {
			r.preview = append(r.preview, "日价 "+formatDailyRate(rate))
		}
		if !i.ExpiresAt.IsZero() {
			r.preview = append(r.preview, "平台预留到期 "+moment(i.ExpiresAt))
		}
		if run != nil {
			r.preview = append(r.preview, runDeadline(*run))
		}
		for _, n := range i.Nodes {
			node := n.Name
			if resources := resourceSummary(n.Resources); resources != "" {
				node += " · " + resources
			}
			r.preview = append(r.preview, "节点 "+node)
		}
		serverRows = append(serverRows, r)
	}
	if len(serverRows) > 0 {
		v.rows = append(v.rows, sectionHeader("servers-list", fmt.Sprintf("我的服务器（%d 台）", len(serverRows))))
		v.rows = append(v.rows, serverRows...)
	}
	var quickRows []row
	for _, r := range w.report.Runs {
		if awaitingInstance(r) {
			quickRows = append(quickRows, navLink("pending/"+r.ID, "申请进度 · "+r.Name, label(r.State), cmdline("status", r.ID), func() {
				w.instanceWorkspace("", r.Name, &instanceOperation{id: r.ID, label: "新建服务器", method: "instance.create"})
				w.refreshStatus(false)
			}))
		}
	}
	targets := w.sshTargets().rows
	if len(targets) == 1 {
		quickRows = append(quickRows, targets[0])
	} else if len(targets) > 1 {
		quickRows = append(quickRows, navLink("ssh/choose", "快捷 SSH 连接", fmt.Sprintf("%d 个就绪节点", len(targets)), "bupt compute instance", func() { w.picker("选择 SSH 连接", w.sshTargets) }))
	}
	if !w.Cached {
		if len(serverRows) == 0 && len(quickRows) == 0 {
			v.facts = append(v.facts, v.empty)
		}
		newDetail := "选机型与规格（n）"
		if instanceFull {
			newDetail = "实例名额 " + instTxt + " 已满，先删旧机或提额（n）"
		}
		newRow := primaryLink("new", "新建服务器", newDetail, "bupt compute catalog", w.chooseTemplate)
		newRow.forward = true
		quickRows = append(quickRows, newRow)
	}
	if len(quickRows) > 0 {
		v.rows = append(v.rows, sectionHeader("servers-quick", "快捷操作"))
		v.rows = append(v.rows, quickRows...)
	}
	return v
}

func (w *workspace) instanceRun(i domain.Instance) *domain.Run {
	var latest *domain.Run
	for n := range w.report.Runs {
		r := &w.report.Runs[n]
		if r.InstanceID != i.ID || r.ID == "" || r.State == "" || !active(*r) {
			continue
		}
		if r.ID == i.RunID {
			return r
		}
		if i.RunID == "" && (latest == nil || r.CreatedAt.After(latest.CreatedAt)) {
			latest = r
		}
	}
	return latest
}

func runDeadline(r domain.Run) string {
	action := "到期处理待确认"
	if r.Policy.Cleanup != "" {
		action = "到期" + label(r.Policy.Cleanup)
	}
	return "本次托管截止 " + moment(r.Deadline) + " · " + action
}

// Display the first relevant boundary. A keep-resources policy does not stop the machine.
func instanceTiming(platform time.Time, r *domain.Run, now time.Time) (string, time.Time) {
	if r != nil && (r.Phase == "cleanup" || r.State == "cleanup_pending" || r.CancelRequested) {
		return "正在核对清理结果", time.Time{}
	}
	if r != nil && r.Phase == "manual_wait" {
		return "等待人工处理", time.Time{}
	}
	action := ""
	if r != nil {
		switch r.Policy.Cleanup {
		case "stop":
			action = "停止运行"
		case "release":
			action = "停止并释放"
		case "delete":
			action = "删除实例及磁盘"
		}
	}
	if action != "" && !r.Deadline.IsZero() && (platform.IsZero() || !r.Deadline.After(platform)) {
		if !r.Deadline.After(now) {
			return "托管已到期 · 清理待核对", time.Time{}
		}
		left, next := timeLeft(r.Deadline, now)
		return left + "后" + action, next
	}
	if platform.IsZero() {
		return "平台到期待确认", time.Time{}
	}
	if !platform.After(now) {
		return "平台预留已到期", time.Time{}
	}
	left, next := timeLeft(platform, now)
	return "平台预留剩余 " + left, next
}

// Also return when this label next changes, so idle lists need no network poll.
func timeLeft(expires, now time.Time) (string, time.Time) {
	left := expires.Sub(now)
	minutes := int64((left-1)/time.Minute) + 1
	next := expires.Add(-time.Duration(minutes-1) * time.Minute)
	if minutes < 60 {
		return fmt.Sprintf("%d 分钟", minutes), next
	}
	if minutes%60 == 0 {
		return fmt.Sprintf("%d 小时", minutes/60), next
	}
	return fmt.Sprintf("%d小时%d分", minutes/60, minutes%60), next
}

func (w *workspace) verifiedNode(i domain.Instance, route domain.Route) (domain.Node, bool) {
	if route.State != "ready" || route.NodeID == "" || route.InstanceID == "" {
		return domain.Node{}, false
	}
	live := w.report.Source == "live"
	if i.State != "running" && (live || i.State != "" && i.State != "unknown") {
		return domain.Node{}, false
	}
	for _, n := range i.Nodes {
		if n.ID == route.NodeID {
			return n, n.State != "stopped"
		}
	}
	// A verified local route can outlive the school session or its snapshot.
	return domain.Node{ID: route.NodeID}, !live && len(i.Nodes) == 0
}

func (w *workspace) instanceSSHState(i domain.Instance) string {
	for _, route := range w.report.Routes {
		if route.InstanceID == i.ID {
			if _, ok := w.verifiedNode(i, route); ok {
				return "ready"
			}
		}
	}
	if i.SSHState == "ready" {
		return "unknown"
	}
	return i.SSHState
}

func (w *workspace) sshTargets() content {
	v := content{empty: "当前没有已准备好的 SSH 连接。"}
	if w.Cached {
		return v
	}
	for _, route := range w.report.Routes {
		i, found := w.instance(route.InstanceID)
		if !found {
			i = domain.Instance{ID: route.InstanceID, Name: route.Name}
		}
		n, ok := w.verifiedNode(i, route)
		if !ok {
			continue
		}
		name := cmp.Or(w.instanceName(i), route.Name, string(i.ID))
		n.Name = cmp.Or(n.Name, string(n.ID))
		r := w.sshRow(route.InstanceID, n, true)
		r.key = "ssh/" + string(route.InstanceID) + "/" + string(n.ID)
		r.title = "连接 " + name
		r.detail = "SSH 就绪 · " + n.Name + " · 实例 " + string(route.InstanceID)
		v.rows = append(v.rows, r)
	}
	return v
}

type instanceOperation struct {
	id, label, method string
	task, observed    bool
	record            domain.TaskRecord
	problem           string
}

func (w *workspace) instancePage(id domain.ID) {
	title := string(id)
	if i, ok := w.instance(id); ok && i.Name != "" {
		title = i.Name
	}
	w.instanceWorkspace(id, title, nil)
}
func (w *workspace) instanceWorkspace(id domain.ID, title string, tracking *instanceOperation) *page {
	p := &page{title: title, area: "compute", bench: "instance", instanceID: id, tracking: tracking, command: cmdline("compute", "instance", "show", string(id))}
	p.build = func() content { return w.instanceContent(p) }
	w.push(p)
	return p
}
func (w *workspace) instanceContent(p *page) content {
	op := p.tracking
	var issue feedback.Incident
	var progress []string
	var lastTaskID, lastErrCode string
	var runFailed bool
	outstanding := false
	expectInstance := false
	if op != nil {
		state := "请求已提交"
		outstanding = true
		if op.task {
			t := op.record
			if t.ID == op.id && t.State != "" {
				state = label(t.State)
				outstanding = !slices.Contains([]string{"complete", "aborted", "failed", "rejected", "need_repeat"}, t.State)
				if t.Result != nil && t.Result.Message != "" {
					progress = append(progress, t.Result.Message)
				}
				if slices.Contains([]string{"failed", "rejected", "aborted", "need_repeat", "uncertain"}, t.State) {
					code := "INSTANCE_TASK_FAILED"
					if t.Result != nil && t.Result.Code != 0 {
						code = fmt.Sprintf("TASK_%d", t.Result.Code)
					}
					lastErrCode = code
					if hint := explainTaskError(code); hint != "" {
						progress = append(progress, hint)
					}
					issue = feedback.Incident{Operation: op.method, Code: code, State: t.State, TaskID: t.ID, Time: t.UpdatedAt}
				}
			}
			if op.problem != "" {
				progress = append(progress, op.problem)
			}
		} else {
			for _, r := range w.report.Runs {
				if r.ID == op.id && (p.instanceID == "" || r.InstanceID == "" || r.InstanceID == p.instanceID) {
					if r.InstanceID != "" {
						p.instanceID = r.InstanceID
						p.command = cmdline("compute", "instance", "show", string(r.InstanceID))
					} else if p.instanceID == "" && r.LastTaskID != "" {
						for _, inst := range w.report.Instances {
							if inst.OperateTaskID == r.LastTaskID {
								p.instanceID = inst.ID
								p.command = cmdline("compute", "instance", "show", string(inst.ID))
								break
							}
						}
					}
					state = label(r.State)
					runFailed = r.State == "failed"
					lastTaskID = r.LastTaskID
					outstanding = active(r) && !slices.Contains([]string{"ready", "running", "allocated"}, r.State)
					expectInstance = active(r)
					if p.instanceID == "" && active(r) {
						outstanding = true
					}
					if r.LastError != "" {
						lastErrCode = r.LastError
						progress = append(progress, "诊断  "+r.LastError)
						if hint := explainTaskError(r.LastError); hint != "" {
							progress = append(progress, hint)
						}
						issue = feedback.Incident{Operation: op.method, Code: r.LastError, State: r.State, RunID: r.ID, TaskID: r.LastTaskID, Time: r.UpdatedAt}
					}
					break
				}
			}
		}
		progress = append([]string{op.label + " · " + state + "  /  " + op.id}, progress...)
	}
	id := p.instanceID
	cmd := p.command
	i, ok := w.instance(id)
	if !ok {
		p.watch = !w.Cached && (outstanding || expectInstance)
		rows := []row{}
		if op != nil && op.method == "instance.delete" && op.record.State == "complete" && w.report.Source == "live" {
			progress = append(progress, "学校已确认销毁实例及磁盘。")
		} else if op != nil && (outstanding || expectInstance) {
			progress = append(progress, "正在等待学校更新实例状态。")
		} else if op != nil && (op.method == "instance.create" || op.method == "instance.clone") && (runFailed || lastErrCode != "") {
			progress = append(progress, "学校平台未创建此服务器，请先检查配额与已有服务器。")
			if lastTaskID != "" {
				tid := lastTaskID
				rows = append(rows, navLink("task-detail", "查看平台操作回执", tid, cmdline("compute", "task", "show", tid), func() { w.taskPage(tid) }))
			}
			rows = append(rows, navLink("check-quota", "查看我的算力配额", "核对实例数量与 GPU/CPU/内存上限", "bupt compute quota", w.quotas))
			if !w.Cached {
				rows = append(rows, navLink("req-quota", "申请提高算力配额…", "向学校提交实例或算力提额申请", "bupt compute quota request", w.quotaRequests))
			}
		} else {
			progress = append(progress, "当前快照中没有此实例。")
		}
		refreshDetail := "按 r 同步最新状态"
		if w.report.Source == "live" && !w.report.CheckedAt.IsZero() {
			refreshDetail = "上次同步 " + w.report.CheckedAt.Local().Format("15:04:05") + "（r）"
		}
		rows = append(rows, link("refresh", "刷新状态", refreshDetail, "", w.refresh))
		return content{facts: progress, incident: issue, rows: rows}
	}
	if i.Name != "" {
		p.title = i.Name
	}
	if op != nil && op.task && op.record.State == "complete" && !op.observed {
		switch op.method {
		case "instance.stop":
			outstanding = i.State != "stopped"
		case "instance.release":
			outstanding = i.Reserved
		case "instance.delete":
			outstanding = true
		}
		if outstanding {
			progress = append(progress, "已收到操作回执，正在核对实例状态。")
		} else if w.report.Source == "live" {
			op.observed = true
		}
	}
	if op != nil && expectInstance && !op.observed {
		switch op.method {
		case "instance.start", "instance.restart", "instance.create":
			outstanding = outstanding || i.State != "running"
		case "instance.restore":
			if !outstanding && !i.Reserved {
				progress = append(progress, "已收到分配结果，正在核对可用算力。")
				outstanding = true
			}
		}
		op.observed = !outstanding && w.report.Source == "live"
	}
	if op != nil && w.statusArea == "compute" && w.statusErr != "" {
		progress = append(progress, w.statusErr)
	}
	if op != nil && w.report.Source == "cached" {
		progress = append(progress, "实例状态来自控制器快照。")
	}
	p.watch = !w.Cached && (outstanding || isInstanceTransitioning(i.State))
	sshState := w.instanceSSHState(i)
	run := w.instanceRun(i)
	heroFacts := []string{instanceHeroStatus(i, sshState)}
	var specParts []string
	if len(i.Nodes) > 0 {
		if s := resourceSummary(i.Nodes[0].Resources); s != "" {
			specParts = append(specParts, s)
		}
	}
	if rate := dailyRate(i.Meta); rate != "" {
		specParts = append(specParts, formatDailyRate(rate))
	}
	if i.State == "running" || i.Reserved {
		if timing, next := instanceTiming(i.ExpiresAt, run, time.Now()); timing != "" && timing != "平台到期待确认" {
			specParts = append(specParts, timing)
			if !next.IsZero() && (p.watch || true) {
				_ = next
			}
		}
	}
	if len(specParts) > 0 {
		heroFacts = append(heroFacts, "配置  "+strings.Join(specParts, " · "))
	}
	v := content{incident: issue, facts: append(progress, heroFacts...)}

	var connectRows, workRows, lifeRows, inspectRows, infoRows []row
	if !w.Cached {
		if i.State == "running" || sshState == "ready" {
			sshList := w.sshRows(i, w.report.Routes, "")
			if len(sshList) > 0 {
				sshList[0].kind = rowPrimary
				sshList[0] = withHotkey(sshList[0], 's')
			}
			connectRows = append(connectRows, sshList...)
			if i.State == "running" {
				hub := withHotkey(navLink("connect-hub", "更多连接方式", "tmux 防断线 · VS Code Remote-SSH · 学校终端 · SFTP", cmdline("ssh", string(id)), func() {
					w.connectHubPage(i)
				}), 'c')
				hub.verb = "连接方式"
				connectRows = append(connectRows, hub)
			}
			ideHotkeyUsed := false
			for _, n := range i.Nodes {
				node := n
				if i.State != "running" || node.State == "stopped" || !readyRoute(w.report.Routes, i.ID, node.ID) {
					continue
				}
				for _, svc := range node.Services {
					if svc.Healthy && svc.InnerPort > 0 && svc.InnerPort <= 65535 && slices.Contains([]string{"jupyter", "jupyterhub", "code-server", "vscode", "webide"}, strings.ToLower(svc.Name)) {
						args := []string{"forward", "--node", string(node.ID), "--", string(i.ID), strconv.Itoa(svc.InnerPort)}
						portStr := strconv.Itoa(svc.InnerPort)
						fwd := link("ide/"+string(node.ID)+"/"+string(svc.ID), "转发 "+svc.Name+" 到本机", node.Name+" · 在浏览器打开终端显示的本机地址", cmdline(args...), func() {
							w.foreground(TerminalAction{Name: "forward", Args: []string{string(i.ID), portStr}, Options: map[string]string{"node": string(node.ID)}, Meta: w.sshActionMeta(i, node)})
						})
						fwd.verb = "转发"
						if !ideHotkeyUsed {
							fwd = withHotkey(fwd, 'f')
							ideHotkeyUsed = true
						}
						connectRows = append(connectRows, fwd)
					}
				}
			}
			if sshState == "ready" {
				if !ideHotkeyUsed && len(i.Nodes) == 1 && i.Nodes[0].ID != "" {
					node := i.Nodes[0]
					nodeID := string(node.ID)
					fwd := withHotkey(link("forward", "端口转发", "映射端口到本机（如 8888 / 6006）", cmdline("forward", "--node", nodeID, "--", string(id), "PORT"), func() {
						w.promptPortForward(i, node)
					}), 'f')
					fwd.verb = "转发"
					connectRows = append(connectRows, fwd)
				}
				up := withHotkey(link("upload", "上传文件", "本机传到服务器本地盘", cmdline("cp", "LOCAL", string(id)+":PATH"), func() { w.uploadToInstance(i) }), 'u')
				up.verb = "上传"
				connectRows = append(connectRows, up)
			}
			if i.Managed {
				jobRow := withHotkey(navLink("job", "运行后台命令", "断网不中断，可看日志", cmdline("compute", "job", "run", "--instance", string(id), "--", "COMMAND"), func() { w.jobForm(i) }), 't')
				jobRow.verb = "提任务"
				workRows = append(workRows, jobRow)
			}
		}
		switch {
		case (i.State == "stopped" || i.State == "approved") && (i.Reserved || i.ReserveType == "no"):
			start := primaryLink("start", "启动服务器", "启动并配置 SSH", "bupt compute instance start "+quoteArg(w.instanceName(i)), func() { w.startForm(i) })
			start.verb = "启动"
			if len(connectRows) == 0 {
				start = withHotkey(start, 's')
			}
			lifeRows = append(lifeRows, start)
		case i.State == "stopped" && !i.Reserved:
			const title = "恢复服务器"
			restore := navLink("restore", title, "重新分配算力，保留磁盘和环境", cmdline("compute", "instance", "restore", string(i.ID)), func() {
				policy := w.Config.Policy
				if preset, ok := w.Config.Presets[w.Config.DefaultPreset]; ok {
					policy = preset.Policy
				}
				w.resourceForm(title, &draft{instance: &i, restore: true, name: w.instanceName(i), policy: policy, limit: policy.MaxRuntime})
			})
			restore.kind = rowPrimary
			lifeRows = append(lifeRows, restore)
			if len(i.Nodes) == 1 && i.SpecID != "" {
				n := i.Nodes[0]
				lifeRows = append(lifeRows, navLink("resize-direct", "调整规格", "切换 GPU / CPU / 内存档位", cmdline("compute", "instance", "resize", "--node="+string(n.ID), string(id)), func() {
					w.resizeNodeForm(i, n)
				}))
			}
		}
	}
	if w.Cached && i.State == "running" {
		connectRows = append(connectRows, navLink("connect-hub", "连接命令参考", "查看 SSH / tmux / VS Code 等效命令（离线只读）", cmdline("ssh", w.instanceName(i)), func() {
			w.connectHubPage(i)
		}))
	}
	if run != nil {
		workRows = append(workRows, navLink("progress", "当前运行进度", label(run.State), cmdline("status", run.ID), func() { w.runPage(run.ID) }))
	}
	var lifeContent content
	w.lifecycleRows(&lifeContent, i)
	lifeRows = append(lifeRows, lifeContent.rows...)
	if !w.Cached && i.State == "running" && run != nil {
		rCopy := *run
		iCopy := i
		lifeRows = append(lifeRows, link("renew-lease", "延长时长", "延长运行截止时间（必要时同步向平台申请延期）", cmdline("compute", "lease", "renew", rCopy.ID, "--duration", "2h", "--extend-deadline"), func() {
			w.pickRuntimeDuration("选择延长时长", "2h", func(dur string) {
				dur = strings.TrimSpace(dur)
				if dur == "" {
					return
				}
				d, err := time.ParseDuration(dur)
				if err != nil || d < time.Second {
					w.notice = "时长格式如 30m、2h"
					return
				}
				if !iCopy.ExpiresAt.IsZero() && !rCopy.Deadline.IsZero() {
					newLocal := rCopy.Deadline.Add(d)
					if !newLocal.After(iCopy.ExpiresAt) {
						until := newLocal.UTC().Format(time.RFC3339)
						w.review(change{
							title:       "延长托管时长",
							submitLabel: "确认延长时长",
							method:      "lease.set",
							params:      map[string]any{"target": rCopy.ID, "until": until, "revision": rCopy.PolicyRevision},
							args:        []string{"compute", "lease", "set", rCopy.ID, "--until", until},
							facts: []string{
								fmt.Sprintf("%s · %s", iCopy.Name, rCopy.ID),
								fmt.Sprintf("托管截止  %s → %s（+%s）", moment(rCopy.Deadline), moment(newLocal), dur),
								fmt.Sprintf("平台到期 %s 已覆盖该时段，无需额外审批，立即生效。", moment(iCopy.ExpiresAt)),
							},
						})
						return
					}
				}
				facts := []string{fmt.Sprintf("%s · %s", iCopy.Name, rCopy.ID)}
				if !iCopy.ExpiresAt.IsZero() {
					newExp := iCopy.ExpiresAt.Add(d)
					facts = append(facts,
						fmt.Sprintf("当前平台到期 %s · 托管截止 %s", moment(iCopy.ExpiresAt), moment(rCopy.Deadline)),
						fmt.Sprintf("延长 +%s 至约 %s（同步调高本机托管截止时间）", dur, moment(newExp)),
					)
				} else {
					facts = append(facts, "申请延长 "+dur+"（同步调高本机托管截止时间）")
				}
				w.review(change{
					title:       "延长时长",
					submitLabel: "提交延期申请",
					method:      "lease.renew",
					params:      map[string]any{"target": rCopy.ID, "duration": dur, "extend_deadline": true},
					args:        []string{"compute", "lease", "renew", rCopy.ID, "--duration", dur, "--extend-deadline"},
					facts:       facts,
					task:        true,
				})
			})
		}))
	}
	if !w.Cached && i.State == "stopped" && !i.Reserved {
		del := dangerLink("delete", "永久删除", "清空磁盘并释放名额（输后 4 位确认）", cmdline("instance", "delete", string(id)), func() { w.deleteReview(i) })
		del.verb = "删除"
		lifeRows = append(lifeRows, del)
	}
	if outstanding {
		lifeRows = slices.DeleteFunc(lifeRows, func(r row) bool {
			return slices.Contains([]string{"start", "down", "stop", "release", "restore", "delete", "resize-direct"}, r.key)
		})
	}
	if isInstanceTransitioning(i.State) {
		refreshDetail := "按 r 同步最新状态"
		if w.report.Source == "live" && !w.report.CheckedAt.IsZero() {
			refreshDetail = "上次同步 " + w.report.CheckedAt.Local().Format("15:04:05") + "（r）"
		}
		workRows = append(workRows, link("refresh-state", "刷新状态", refreshDetail, "", w.refresh))
		if !w.Cached && strings.Contains(i.State, "queu") {
			workRows = append(workRows, navLink("pool-queue", "查看算力池排队", "查看当前排位与最快释放时间", "bupt compute pools", func() {
				w.poolDetailPage("", "")
			}))
		}
	}

	hist := withHotkey(navLink("history", "运行记录", "后台任务与历史周期", cmdline("status", string(id)), func() { w.runsPage(id, false) }), 'l')
	hist.verb = "记录"
	bill := withHotkey(navLink("billing", "费用明细", "计费时长与实扣积分", "bupt compute usage", func() { w.instanceBills(i) }), 'b')
	bill.verb = "费用"
	inspectRows = append(inspectRows, bill, hist)
	for _, n := range i.Nodes {
		inspectRows = append(inspectRows, navLink("node/"+string(n.ID), "节点 "+n.Name, resourceSummary(n.Resources)+" · 端口/快照/改配", cmd, func() { w.nodePage(i, n) }))
	}
	inspectRows = append(inspectRows, navLink("maintenance", "更多维护", "回执、常用配置、托管与克隆", "bupt help instance", func() {
		w.local("更多维护", "bupt help instance", func() content {
			current, ok := w.instance(id)
			if !ok {
				return content{empty: "当前快照中已找不到此服务器。"}
			}
			maintenance := content{rows: []row{navLink("receipts", "平台操作记录", "审批与执行回执", "bupt compute task ls", func() { w.scopedTasks(id) })}}
			if !w.Cached {
				target := string(current.ID)
				maintenance.rows = append(maintenance.rows,
					w.contextAction("事件日志", "服务器事件记录", []string{"compute", "instance", "events"}, target),
					w.contextAction("等待状态变更", "等待进入指定状态", []string{"compute", "instance", "wait"}, target),
				)
				if len(current.Nodes) == 1 {
					maintenance.rows = append(maintenance.rows, w.contextAction("保存为常用配置", "下次开卡直接复用", []string{"compute", "preset", "set"}, "--from="+target))
				}
				if !current.Managed {
					maintenance.rows = append(maintenance.rows, w.contextAction("纳入托管", "设置时限与自动释放", []string{"compute", "instance", "adopt"}, target))
				}
				if len(current.Nodes) == 1 && current.Nodes[0].Type == "qemu" && (current.State == "stopped" || current.State == "approved") {
					maintenance.rows = append(maintenance.rows, w.contextAction("克隆服务器", "复制一台新机器", []string{"compute", "instance", "clone"}, target))
				}
			}
			return maintenance
		})
	}))

	infoRows = append(infoRows, info("服务器 ID", string(i.ID)+" · 逻辑名 "+w.instanceName(i)))
	if i.Health != "" {
		infoRows = append(infoRows, info("健康状态", label(i.Health)))
	}
	if !i.ExpiresAt.IsZero() {
		infoRows = append(infoRows, info("平台预留到期", moment(i.ExpiresAt)))
	}
	if w.Cached && i.State == "running" {
		connectRows = append(connectRows, navLink("connect-hub", "连接命令参考", "查看 SSH / tmux / VS Code 等效命令（离线只读）", cmdline("ssh", w.instanceName(i)), func() {
			w.connectHubPage(i)
		}))
	}
	if run != nil {
		infoRows = append(infoRows, info("托管期限", moment(run.CreatedAt)+" 起 · "+runDeadline(*run)))
	}
	if mounts := instanceStoragePaths(i); len(mounts) > 0 {
		infoRows = append(infoRows, info("挂载路径", strings.Join(mounts, " · ")))
	}

	appendGroup := func(key, title string, items []row) {
		if len(items) == 0 {
			return
		}
		v.rows = append(v.rows, sectionHeader(key, title))
		v.rows = append(v.rows, items...)
	}
	appendGroup("connect", "连接", connectRows)
	appendGroup("work", "任务与进度", workRows)
	lifeTitle := "电源与释放"
	if i.State == "stopped" && !i.Reserved {
		lifeTitle = "恢复与管理"
	} else if isInstanceTransitioning(i.State) {
		lifeTitle = "排队中"
	}
	appendGroup("lifecycle", lifeTitle, lifeRows)
	appendGroup("inspect", "节点与账单", inspectRows)
	appendGroup("server-info", "基本信息", infoRows)
	return v
}
func quoteArg(s string) string { return strings.TrimPrefix(cmdline(s), "bupt ") }
func readyRoute(routes []domain.Route, instance, node domain.ID) bool {
	return slices.ContainsFunc(routes, func(r domain.Route) bool {
		return r.InstanceID == instance && r.NodeID == node && r.State == "ready"
	})
}
func (w *workspace) sshRows(i domain.Instance, routes []domain.Route, node domain.ID) []row {
	var ready, pending []row
	if len(i.Nodes) == 0 {
		for _, route := range routes {
			if route.InstanceID == i.ID && (node == "" || node == route.NodeID) {
				if n, ok := w.verifiedNode(i, route); ok {
					n.Name = string(n.ID)
					ready = append(ready, w.sshRow(i.ID, n, true))
				}
			}
		}
		return ready
	}
	for _, n := range i.Nodes {
		if n.ID == "" || n.State == "stopped" || (node != "" && n.ID != node) {
			continue
		}
		verified := readyRoute(routes, i.ID, n.ID)
		r := w.sshRow(i.ID, n, verified)
		if verified {
			ready = append(ready, r)
		} else if i.State == "running" {
			pending = append(pending, r)
		}
	}
	return append(ready, pending...)
}
func (w *workspace) addSSH(v *content, i domain.Instance, n domain.Node) {
	if n.ID != "" && n.State != "stopped" {
		v.rows = append(v.rows, w.sshRow(i.ID, n, readyRoute(w.report.Routes, i.ID, n.ID)))
	}
}
func (w *workspace) node(instanceID, nodeID domain.ID) (domain.Instance, domain.Node, bool) {
	i, ok := w.instance(instanceID)
	if ok {
		for _, n := range i.Nodes {
			if n.ID == nodeID {
				return i, n, true
			}
		}
	}
	return i, domain.Node{}, false
}
func instanceStoragePaths(i domain.Instance) []string {
	var paths []string
	seen := map[string]bool{}
	for _, n := range i.Nodes {
		for _, s := range n.Storages {
			p := cmp.Or(value(s["mountPath"]), value(s["nodePath"]))
			name := cmp.Or(value(s["storageName"]), value(s["type"]))
			if p == "" {
				continue
			}
			entry := p
			if name != "" {
				entry = name + ":" + p
			}
			if !seen[entry] {
				seen[entry] = true
				paths = append(paths, entry)
			}
		}
	}
	return paths
}

func (w *workspace) promptPortForward(i domain.Instance, n domain.Node) {
	if w.Cached {
		w.notice = "当前为缓存浏览模式"
		return
	}
	instanceID := string(i.ID)
	nodeID := string(n.ID)
	w.edit("服务器端口号（如 8888 或 6006）", "", func(raw string) error {
		portStr := strings.TrimSpace(raw)
		port, err := strconv.Atoi(portStr)
		if err != nil || port < 1 || port > 65535 {
			return fmt.Errorf("请输入 1 至 65535 的端口号")
		}
		opts := map[string]string{}
		if nodeID != "" {
			opts["node"] = nodeID
		}
		w.foreground(TerminalAction{
			Name:    "forward",
			Args:    []string{instanceID, portStr},
			Options: opts,
			Meta:    w.sshActionMeta(i, n),
		})
		return nil
	})
}

func (w *workspace) nodePage(i domain.Instance, n domain.Node) {
	w.local(n.Name, cmdline("compute", "instance", "show", string(i.ID)), func() content {
		current, n, ok := w.node(i.ID, n.ID)
		if !ok {
			return content{empty: "当前服务器中已找不到此节点。"}
		}
		v := content{facts: []string{n.Type + " · " + n.Role + " · " + label(n.State), resourceSummary(n.Resources)}}
		target, node := string(current.ID), "--node="+string(n.ID)
		v.rows = append(v.rows,
			sectionHeader("node-info", "节点信息"),
			info("节点 ID", string(n.ID)),
			info("登录用户", n.Username),
		)
		if n.Image != "" {
			v.rows = append(v.rows, info("镜像", n.Image))
		}
		for _, s := range n.Storages {
			mount := cmp.Or(value(s["mountPath"]), value(s["nodePath"]))
			desc := strings.TrimSpace(mount + " " + quantity(s["size"], 1024, " GiB"))
			kind := cmp.Or(value(s["storageName"]), value(s["type"]))
			v.rows = append(v.rows, info("挂载 / "+kind, desc))
		}
		for _, s := range n.Services {
			detail := s.Type
			if s.Port > 0 {
				detail += fmt.Sprintf(" · %s:%d", s.Host, s.Port)
			}
			v.rows = append(v.rows, info("服务 "+s.Name, detail))
		}
		var actions []row
		if n.Type == "qemu" || len(n.Snapshots) > 0 {
			actions = append(actions, navLink("snapshots", "节点快照", fmt.Sprintf("%d 个", len(n.Snapshots)), cmdline("compute", "snapshot", "ls", target, node), func() { w.nodeSnapshots(current, n) }))
		}
		if !w.Cached {
			if current.State == "running" {
				actions = append(actions, navLink("connection", "连接与终端", "SSH、命令、端口转发与 SFTP", cmdline("ssh", target, node), func() {
					w.nodeConnections(current.ID, n.ID)
				}))
			}
			canResize := (!current.Reserved || current.ReserveType == "no") && slices.Contains([]string{"stopped", "approved", "pending_approval", "queuing", "reserve_queuing"}, current.State)
			canGrow := n.Type == "qemu" && (current.State == "stopped" || current.State == "approved")
			if canResize || canGrow {
				detail := "从学校模板可选档位中选择目标规格"
				if !canResize {
					detail = "指定 QEMU 磁盘的目标总容量"
				}
				actions = append(actions, navLink("action/compute/instance/resize", "调整节点规格", detail, cmdline("compute", "instance", "resize", node, target), func() {
					w.resizeNodeForm(current, n)
				}))
			}
			if current.State == "running" || current.State == "stopped" {
				actions = append(actions, w.contextAction("新增服务映射", "为此节点指定服务名称、绑定地址和端口", []string{"compute", "service", "add"}, node, target))
				for _, s := range n.Services {
					if s.Type == "tcp" && !s.Builtin && s.ID != "" {
						detail := s.Type
						if s.Port > 0 {
							detail += fmt.Sprintf(" · %s:%d", s.Host, s.Port)
						}
						remove := w.contextAction("移除服务 "+s.Name, detail, []string{"compute", "service", "delete"}, node, target, string(s.ID))
						remove.key = "remove-service/" + string(s.ID)
						remove.kind = rowDanger
						actions = append(actions, remove)
					}
				}
			}
		}
		if len(actions) > 0 {
			v.rows = append(v.rows, sectionHeader("node-actions", "节点操作"))
			v.rows = append(v.rows, actions...)
		}
		return v
	})
}
func (w *workspace) nodeConnections(instanceID, nodeID domain.ID) {
	w.connectHubForNode(instanceID, nodeID)
}

func (w *workspace) loginMethods() {
	if w.Cached {
		return
	}
	origin := w.current()
	menu := &page{title: "学校登录", command: "bupt login", loginMenu: true}
	login := func(password bool) {
		action := TerminalAction{Name: "login"}
		if password {
			action.Options = map[string]string{"sso-password": "true"}
		}
		if !w.foreground(action) || w.current() != menu {
			return
		}
		w.bar.loginRevision++ // Compute can require a new ticket while the portal remains signed in.
		w.connection.offerLogin = false
		w.back()
		if w.current() == origin && origin.blockedByLogin && !origin.loading && !origin.submitting && origin.queryMethod != "" {
			w.fetchPage(origin, true)
		}
		w.notice = "学校登录已完成"
	}
	menu.build = func() content {
		label := "先完成 WebVPN 扫码，再用下列方式确认学校身份。"
		pr, _ := w.Config.SelectedProfile()
		if pr.GatewayURL == "" || w.bar.snapshot.Effective(time.Now()).VPN == "authenticated" {
			label = "选择统一身份认证方式。学校要求核验网络时会先显示 WebVPN 二维码。"
		}
		return content{facts: []string{label}, rows: []row{
			link("qr", "扫码登录", "在手机上确认学校身份", "bupt login", func() { login(false) }),
			link("sso-password", "账号密码登录", "使用统一身份认证账号", "bupt login --sso-password", func() { login(true) }),
		}}
	}
	w.push(menu)
}
func (w *workspace) access() content {
	s := w.bar.snapshot.Effective(time.Now())
	p, _ := w.Config.SelectedProfile()
	kind := "本机控制器"
	if p.Controller != "local" && p.Controller != "" {
		kind = "远程控制器"
	}
	facts := []string{"账号配置 " + w.Config.Selected + "  ·  " + kind + "（" + label(w.report.Controller) + "）"}
	if s.Platform == "authenticated" {
		idParts := []string{}
		if s.Name != "" {
			idParts = append(idParts, s.Name)
		}
		if s.CampusID != "" {
			idParts = append(idParts, s.CampusID)
		}
		if s.Balance != nil {
			idParts = append(idParts, "API 积分 "+domain.FormatPoints(s.Balance))
		}
		if compBal, _ := w.effectiveComputeBalance(); compBal != nil {
			idParts = append(idParts, "算力积分 "+domain.FormatPoints(compBal))
		}
		if len(idParts) > 0 {
			facts = append([]string{"当前身份  " + strings.Join(idParts, " · ")}, facts...)
		}
	}
	v := content{facts: facts}
	v.rows = append(v.rows, sectionHeader("acc-auth", "账号与登录"))
	if w.bar.watchProblem != "" && w.bar.watchProblem != w.connection.detail {
		v.rows = append(v.rows, info("状态提示", w.bar.watchProblem))
	}
	if !w.Cached && w.connection.code == "" {
		if !w.needsLogin() && s.Platform != "authenticated" {
			v.rows = append(v.rows, navLink("login", "登录学校账号", "扫码或统一身份认证登录", "bupt login", w.loginMethods))
		}
	}
	v.rows = append(v.rows, navLink("account", "校园账号详情", "查看学工号、姓名、院系、API/算力双积分与协议状态", "bupt account", w.accountDetailPage))
	if !w.Cached && w.connection.code == "" {
		v.rows = append(v.rows, link("password", "设置 SSH 初始化密码", "首次自动配置 SSH 免密公钥时使用，非统一认证密码", "bupt auth access", func() { w.foreground(TerminalAction{Name: "auth access"}) }))
		if s.VPN == "authenticated" || s.Platform == "authenticated" {
			v.rows = append(v.rows, dangerLink("logout", "退出登录", "清除当前账号配置的学校会话与保存口令", "bupt logout", func() {
				w.terminalReview("退出登录", "退出 "+w.Config.Selected+" 的学校会话并清除已保存的平台口令和 SSH 初始化密码。", []string{"logout"}, TerminalAction{Name: "logout"})
			}))
		}
	}

	v.rows = append(v.rows, sectionHeader("acc-platform", "平台与组织"))
	if enabled, known := w.report.ComputeFeatures["projects"]; !known || enabled {
		detail := "查看所属项目、角色与项目成员"
		if !known {
			detail += " · 开放状态待核验"
		}
		v.rows = append(v.rows, navLink("project", "我的项目", detail, "bupt project", func() { w.computeList("project", "我的项目", "project", 1) }))
	}
	v.rows = append(v.rows,
		navLink("news", "平台公告", "查看「人人有算力」门户最新公告", "bupt news", func() { w.portalPage("news", "平台公告", "bupt news", nil) }),
		navLink("notice", "算力站通知", "查看算力服务器站内消息通知", "bupt compute notice", func() { w.computeList("notice", "算力站通知", "notice", 1) }),
		navLink("agreement", "服务协议", "阅读或确认当前学校服务协议", "bupt agreement", func() { w.portalPage("agreement", "服务协议", "bupt agreement", nil) }),
		navLink("features", "服务开放情况", "查看学校已开放的功能模块", "bupt compute features", w.computeFeaturesPage),
	)
	if !w.Cached {
		v.rows = append(v.rows, navLink("admin", "管理员入口", "仅对经学校授权的管理员开放", "bupt admin", func() { w.computeList("admin", "管理员入口", "admin", 1) }))
	}

	v.rows = append(v.rows,
		sectionHeader("acc-tool", "工具设置与帮助"),
		navLink("topbar", prefsTitle, "自定义顶部状态栏信息与自动核验", "", w.topbarSettings),
		navLink("help-home", navigation.HelpTitle, "使用帮助、运行诊断与问题反馈", "bupt feedback", w.helpHome),
	)
	return v
}
func value(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}
func quantity(v any, divisor float64, unit string) string {
	n, e := strconv.ParseFloat(value(v), 64)
	if e != nil {
		return ""
	}
	return strconv.FormatFloat(n/divisor, 'f', -1, 64) + unit
}
func resourceSummary(m map[string]any) string {
	var fields []string
	for _, f := range []struct {
		k string
		d float64
		u string
	}{{"gpu", 100, " GPU"}, {"cpu", 1, " 核"}, {"memory", 1024, " GiB 内存"}, {"blockStorage", 1024, " GiB 磁盘"}} {
		if q := quantity(m[f.k], f.d, f.u); q != "" {
			fields = append(fields, q)
		}
	}
	return strings.Join(fields, " · ")
}
func orderedKeys[V any](m map[string]V) []string {
	r := make([]string, 0, len(m))
	for k := range m {
		r = append(r, k)
	}
	slices.Sort(r)
	return r
}

func (w *workspace) computeFeaturesPage() {
	names := []struct{ key, label string }{
		{"app", "GPU / CPU 算力服务器"},
		{"billing", "服务器账单与流水"},
		{"dataset", "公共数据集"},
		{"projects", "项目协作与共享存储"},
		{"hpc", "集群调度（HPC）"},
		{"remoteApp", "远程算力租用"},
		{"aiModel", "算力站独立模型服务"},
		{"prepayment", "预付费记录"},
		{"pool", "算力资源池"},
		{"paper", "论文与科研模块"},
	}
	w.push(queryPage(w, "服务开放情况", "bupt compute features", "compute.read", map[string]any{"section": "capabilities", "cached": w.Cached}, false, func(raw map[string]any) content {
		v := content{
			facts: []string{"以下为当前账号在学校算力平台的功能开放状态："},
			empty: "学校暂未返回功能开放清单。",
		}
		v.rows = append(v.rows, sectionHeader("feat-list", "模块开放状态"))
		seen := map[string]bool{}
		renderState := func(val any) string {
			if b, ok := val.(bool); ok {
				if b {
					return "✓ 已开放"
				}
				return "— 未开放"
			}
			if s := value(val); s != "" {
				return s
			}
			return "待核验"
		}
		for _, item := range names {
			val, ok := raw[item.key]
			if !ok {
				if enabled, known := w.report.ComputeFeatures[item.key]; known {
					val, ok = enabled, true
				}
			}
			if ok {
				seen[item.key] = true
				v.rows = append(v.rows, info(item.label, renderState(val)))
			}
		}
		for _, k := range orderedKeys(raw) {
			if seen[k] {
				continue
			}
			v.rows = append(v.rows, info(k, renderState(raw[k])))
		}
		return v
	}))
}

func (w *workspace) instanceBills(i domain.Instance) {
	w.scopedInstanceBills(i)
}
