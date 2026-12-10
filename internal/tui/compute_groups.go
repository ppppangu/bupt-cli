package tui

import (
	"strings"

	"bupt.local/cli/internal/domain"
)

type navGroup struct {
	key, title, summary string
	items               []row
}

// Filtering reveals matches without writing to the user's expansion state.
func (w *workspace) groupRows(p *page, groups []navGroup) []row {
	var out []row
	q := strings.ToLower(p.filter)
	for _, g := range groups {
		key := "group/" + g.key
		matchesGroup := strings.Contains(strings.ToLower(g.title+" "+g.key), q)
		var children []row
		for _, r := range g.items {
			if !matchesGroup && !r.matches(q) {
				continue
			}
			r.group = key
			r.title = "  " + r.title
			children = append(children, r)
		}
		if len(children) == 0 {
			continue
		}
		if q != "" {
			out = append(out, row{key: key, title: g.title, detail: g.summary})
			out = append(out, children...)
			continue
		}
		open := p.expanded[key]
		mark := "▸ "
		if open {
			mark = "▾ "
		}
		header := link(key, mark+g.title, g.summary, "", func() {
			p.expanded[key] = !p.expanded[key]
		})
		header.group = key
		header.verb = "展开"
		if open {
			header.verb = "收起"
		}
		out = append(out, header)
		if open {
			out = append(out, children...)
		}
	}
	return out
}

func (w *workspace) disclose(right bool) bool {
	p := w.current()
	if p.expanded == nil {
		return false
	}
	v := w.view(p)
	if !right && p.filter != "" {
		w.clearFilter(p)
		return true
	}
	if len(v.rows) == 0 {
		return false
	}
	r := v.rows[p.focus]
	if r.group == "" {
		return false
	}
	if right {
		if r.key != r.group {
			return false
		}
		if p.expanded[r.key] {
			w.move(p.focus + 1)
		} else {
			p.expanded[r.key] = true
		}
		return true
	}
	if r.key != r.group {
		p.key = r.group
		return true
	}
	if !p.expanded[r.group] {
		return false
	}
	delete(p.expanded, r.group)
	return true
}

func (w *workspace) computeHome() {
	if len(w.tabs) > 0 {
		w.switchTab(tabCompute)
		return
	}
	p := w.newComputeRootPage()
	w.push(p)
	if !w.Cached && w.statusGeneration != 0 && (!w.hasReport || w.report.Source != "live") {
		w.refreshStatus(false)
	}
}

func awaitingInstance(r domain.Run) bool {
	return r.ID != "" && r.InstanceID == "" && r.State != "" && active(r) && (r.Kind == "allocation" || r.Kind == "session")
}

func (w *workspace) openHPCMenu() {
	list := func(key, title, detail, cmd string) row {
		return navLink(key, title, detail, "bupt compute "+cmd, func() { w.computeList(key, title, cmd, 1) })
	}
	w.local("集群调度（HPC）", "bupt compute scheduler job", func() content {
		return content{rows: []row{
			list("job", "调度作业", "状态与日志", "job"),
			list("job.request", "提交记录", "查看任务请求", "job request"),
			list("job.template", "作业模板", "查看模板和参数", "job template"),
			list("cluster", "计算集群", "集群与分区", "cluster"),
		}}
	})
}

func (w *workspace) openRemoteMenu() {
	list := func(key, title, detail, cmd string) row {
		return navLink(key, title, detail, "bupt compute "+cmd, func() { w.computeList(key, title, cmd, 1) })
	}
	w.local("远程算力租用", "bupt remote", func() content {
		return content{rows: []row{
			list("remote.catalog", "可租资源", "规格和报价", "remote catalog"),
			list("remote.instance", "远程实例", "查看详情和续期", "remote instance"),
			list("remote.order", "我的订单", "查看订单和支付状态", "remote order"),
		}}
	})
}

// moreComputeGroups collects low-frequency compute-only services (approvals,
// HPC scheduler, remote compute) under Tab 2's quota/preset sub-view.
func (w *workspace) moreComputeGroups() []navGroup {
	list := func(key, title, detail, cmd string) row {
		return navLink(key, title, detail, "bupt compute "+cmd, func() { w.computeList(key, title, cmd, 1) })
	}
	optional := func(items *[]row, feature string, item row) {
		enabled, known := w.report.ComputeFeatures[feature]
		if known && !enabled {
			return
		}
		if !known {
			item.detail += " · 开放状态待核验"
		}
		*items = append(*items, item)
	}
	var items []row
	items = append(items, list("request", "平台审批申请", "查看我的算力或额度申请批到哪一步", "request"))
	optional(&items, "hpc", navLink("scheduler", "集群调度（HPC）", "查询学校集群队列、模板与调度作业", "bupt compute scheduler job", w.openHPCMenu))
	optional(&items, "remoteApp", navLink("remote", "远程算力租用", "按订单报价租用或续期远程算力", "bupt remote", w.openRemoteMenu))
	return []navGroup{{key: "more", title: "更多算力服务", summary: "平台审批申请、集群调度（HPC）、远程算力", items: items}}
}
