package tui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"bupt.local/cli/internal/domain"
)

func formatPoolGPUCount(hundredths int) string {
	return strconv.FormatFloat(float64(hundredths)/100.0, 'f', -1, 64)
}

func formatPoolGiB(mib int64) string {
	if mib <= 0 {
		return "0 GiB"
	}
	gib := float64(mib) / 1024.0
	if gib >= 100 {
		return fmt.Sprintf("%.0f GiB", gib)
	}
	if gib >= 10 {
		return fmt.Sprintf("%.1f GiB", gib)
	}
	return strconv.FormatFloat(gib, 'f', 1, 64) + " GiB"
}

func formatPoolReleaseETA(unixSec int64, now time.Time) string {
	if unixSec <= 0 {
		return ""
	}
	d := time.Unix(unixSec, 0).Sub(now)
	if d <= 0 {
		return "即将释放"
	}
	if d > 24*time.Hour {
		return "> 24 小时"
	}
	mins := int((d + time.Minute - 1) / time.Minute)
	if mins < 60 {
		return fmt.Sprintf("%d 分钟后", mins)
	}
	h, m := mins/60, mins%60
	if m == 0 {
		return fmt.Sprintf("%d 小时后", h)
	}
	return fmt.Sprintf("%d小时%d分后", h, m)
}

func formatPoolAllocSpec(gpu, cpu int, memMiB int64) string {
	var parts []string
	if gpu > 0 {
		parts = append(parts, formatPoolGPUCount(gpu)+" GPU")
	}
	if cpu > 0 {
		parts = append(parts, fmt.Sprintf("%d 核", cpu))
	}
	if memMiB > 0 {
		parts = append(parts, formatPoolGiB(memMiB))
	}
	return strings.Join(parts, " · ")
}

func (w *workspace) myInstanceIDs() map[domain.ID]string {
	ids := make(map[domain.ID]string, len(w.report.Instances))
	for _, i := range w.report.Instances {
		if i.ID != "" {
			ids[i.ID] = i.Name
		}
	}
	return ids
}

func (w *workspace) computePoolsView(loaded, loading bool, errMsg string, report domain.ComputePoolsReport, reload func()) content {
	if w.Cached {
		return content{empty: "离线缓存模式无法查看实时算力池，请在线运行 bupt tui。"}
	}
	if loading && !loaded {
		return content{facts: []string{"正在读取学校算力池…"}}
	}
	if errMsg != "" && !loaded {
		v := content{facts: []string{errMsg}}
		v.rows = append(v.rows, link("retry-pools", "重试读取算力池", "", "bupt compute pools", reload))
		return v
	}
	v := content{split: true, empty: "当前账号暂无可见算力池。"}
	now := time.Now()
	if loading {
		v.facts = append(v.facts, "正在刷新算力池…")
	} else if !report.ObservedAt.IsZero() {
		v.facts = append(v.facts, "实时算力池 · 同步于 "+report.ObservedAt.Local().Format("15:04:05")+" · 按 r 刷新")
	}
	if errMsg != "" {
		v.facts = append(v.facts, errMsg)
	}

	myIDs := w.myInstanceIDs()
	for _, p := range report.Pools {
		for idx, qa := range p.QueuingApps {
			if _, mine := myIDs[qa.ID]; mine {
				v.facts = append(v.facts, fmt.Sprintf("★ 我的排队：%s 在「%s」排第 #%d / %d 位", qa.Name, p.DisplayName, idx+1, len(p.QueuingApps)))
			}
		}
	}

	if len(report.Pools) > 0 {
		v.rows = append(v.rows, sectionHeader("pools-list", fmt.Sprintf("学校算力池（%d 个）", len(report.Pools))))
	}
	for _, pool := range report.Pools {
		p := pool
		s := p.Summary
		var parts []string
		if s.TotalGPU > 0 {
			usedGPU := max(0, s.SchedulableGPU-s.IdleGPU)
			if s.IdleGPU == 0 {
				parts = append(parts, fmt.Sprintf("GPU 已满（%s/%s 卡）", formatPoolGPUCount(usedGPU), formatPoolGPUCount(s.SchedulableGPU)))
			} else {
				parts = append(parts, fmt.Sprintf("GPU 剩 %s 卡（已用 %s/%s）", formatPoolGPUCount(s.IdleGPU), formatPoolGPUCount(usedGPU), formatPoolGPUCount(s.SchedulableGPU)))
			}
			if s.IdleCPU == 0 {
				parts = append(parts, "CPU 已满")
			} else {
				parts = append(parts, fmt.Sprintf("CPU 剩 %d 核", s.IdleCPU))
			}
		} else {
			usedCPU := max(0, s.SchedulableCPU-s.IdleCPU)
			if s.IdleCPU == 0 {
				parts = append(parts, fmt.Sprintf("CPU 已满（%d/%d 核）", usedCPU, s.SchedulableCPU))
			} else {
				parts = append(parts, fmt.Sprintf("CPU 剩 %d 核（已用 %d/%d）", s.IdleCPU, usedCPU, s.SchedulableCPU))
			}
			parts = append(parts, fmt.Sprintf("内存剩 %s", formatPoolGiB(s.IdleMemMiB)))
		}
		parts = append(parts, fmt.Sprintf("排队 %d", s.QueuingCount))
		if s.TotalGPU > 0 && s.IdleGPU == 0 && s.NextReleaseAt > 0 {
			if eta := formatPoolReleaseETA(s.NextReleaseAt, now); eta != "" {
				parts = append(parts, "最快 "+eta+"释放")
			}
		}
		r := navLink("pool/"+p.Name, p.DisplayName, strings.Join(parts, " · "), "bupt compute pools", func() {
			w.poolDetailPage(p.Name, p.DisplayName)
		})

		preview := []string{fmt.Sprintf("宿主机  %d 台（可调度 %d", s.TotalHosts, max(0, s.OnlineHosts-s.DrainedHosts))}
		if s.DrainedHosts > 0 {
			preview[0] += fmt.Sprintf(" · 维护 %d", s.DrainedHosts)
		}
		preview[0] += "）"
		usedCPU := max(0, s.SchedulableCPU-s.IdleCPU)
		usedMem := max(int64(0), s.SchedulableMemMiB-s.IdleMemMiB)
		if s.TotalGPU > 0 {
			usedGPU := max(0, s.SchedulableGPU-s.IdleGPU)
			preview = append(preview, fmt.Sprintf("GPU  已用 %s / %s 卡（剩 %s 卡，总 %s 卡）", formatPoolGPUCount(usedGPU), formatPoolGPUCount(s.SchedulableGPU), formatPoolGPUCount(s.IdleGPU), formatPoolGPUCount(s.TotalGPU)))
		}
		preview = append(preview,
			fmt.Sprintf("CPU  已用 %d / %d 核（剩 %d 核）", usedCPU, s.SchedulableCPU, s.IdleCPU),
			fmt.Sprintf("内存  已用 %s / %s（剩 %s）", formatPoolGiB(usedMem), formatPoolGiB(s.SchedulableMemMiB), formatPoolGiB(s.IdleMemMiB)),
			fmt.Sprintf("实例  运行中 %d · 排队中 %d", s.AllocatedCount, s.QueuingCount),
		)
		if s.NextReleaseAt > 0 {
			if eta := formatPoolReleaseETA(s.NextReleaseAt, now); eta != "" {
				preview = append(preview, "最快释放  "+eta)
			}
		}
		for idx, qa := range p.QueuingApps {
			if _, mine := myIDs[qa.ID]; mine {
				preview = append(preview, fmt.Sprintf("★ 我的排队  #%d %s（%s）", idx+1, qa.Name, formatPoolAllocSpec(qa.GPU, qa.CPU, qa.MemoryMiB)))
			}
		}
		if len(p.QueuingApps) > 0 {
			limit := min(3, len(p.QueuingApps))
			preview = append(preview, "排队前列：")
			for i := 0; i < limit; i++ {
				qa := p.QueuingApps[i]
				preview = append(preview, fmt.Sprintf("  #%d %s · %s", i+1, qa.Name, formatPoolAllocSpec(qa.GPU, qa.CPU, qa.MemoryMiB)))
			}
		}
		r.preview = preview
		v.rows = append(v.rows, r)
	}
	v.rows = append(v.rows,
		sectionHeader("pools-ops", "操作"),
		link("refresh-pools", "刷新算力池", "同步最新余量与排队（r）", "bupt compute pools", reload),
		primaryLink("new-from-pool", "新建服务器", "选机型与规格（n）", "bupt compute catalog", w.chooseTemplate),
	)
	return v
}

func (w *workspace) poolDetailPage(poolName, displayName string) {
	title := displayName
	if title == "" {
		title = "算力池详情"
	}
	w.push(queryPage(w, title, "bupt compute pools", "pools.list", map[string]any{}, true, func(report domain.ComputePoolsReport) content {
		var target *domain.ComputePool
		for idx := range report.Pools {
			p := &report.Pools[idx]
			if poolName == "" || p.Name == poolName || p.DisplayName == displayName {
				target = p
				break
			}
		}
		if target == nil && len(report.Pools) > 0 {
			target = &report.Pools[0]
		}
		if target == nil {
			return content{empty: "暂未找到该算力池。"}
		}
		p := *target
		s := p.Summary
		now := time.Now()
		var facts []string
		head := p.DisplayName
		if !report.ObservedAt.IsZero() {
			head += " · 同步于 " + report.ObservedAt.Local().Format("15:04:05")
		}
		facts = append(facts, head)

		var statParts []string
		usedCPU := max(0, s.SchedulableCPU-s.IdleCPU)
		usedMem := max(int64(0), s.SchedulableMemMiB-s.IdleMemMiB)
		if s.TotalGPU > 0 {
			usedGPU := max(0, s.SchedulableGPU-s.IdleGPU)
			statParts = append(statParts, fmt.Sprintf("GPU 已用 %s/%s 卡（剩 %s）", formatPoolGPUCount(usedGPU), formatPoolGPUCount(s.SchedulableGPU), formatPoolGPUCount(s.IdleGPU)))
			statParts = append(statParts, fmt.Sprintf("CPU %d/%d 核", usedCPU, s.SchedulableCPU))
		} else {
			statParts = append(statParts, fmt.Sprintf("CPU 已用 %d/%d 核（剩 %d）", usedCPU, s.SchedulableCPU, s.IdleCPU))
		}
		statParts = append(statParts,
			fmt.Sprintf("内存 %s/%s", formatPoolGiB(usedMem), formatPoolGiB(s.SchedulableMemMiB)),
			fmt.Sprintf("运行 %d · 排队 %d", s.AllocatedCount, s.QueuingCount),
		)
		facts = append(facts, strings.Join(statParts, " · "))
		if s.NextReleaseAt > 0 {
			if eta := formatPoolReleaseETA(s.NextReleaseAt, now); eta != "" {
				facts = append(facts, "最快预计释放  "+eta)
			}
		}

		myIDs := w.myInstanceIDs()
		for idx, qa := range p.QueuingApps {
			if _, mine := myIDs[qa.ID]; mine {
				facts = append(facts, fmt.Sprintf("★ 我的服务器 %s 当前排第 #%d / %d 位（%s）", qa.Name, idx+1, len(p.QueuingApps), formatPoolAllocSpec(qa.GPU, qa.CPU, qa.MemoryMiB)))
			}
		}

		v := content{facts: facts}
		v.rows = append(v.rows,
			sectionHeader("pool-actions", "操作"),
			link("pool-refresh", "刷新算力池", "同步最新余量与排队（r）", "bupt compute pools", w.refresh),
			primaryLink("pool-new", "新建服务器", "选机型与规格", "bupt compute catalog", w.chooseTemplate),
		)

		if len(p.HostNodes) > 0 {
			v.rows = append(v.rows, sectionHeader("pool-hosts", fmt.Sprintf("宿主机（%d 台 · 已用 / 总量）", len(p.HostNodes))))
			for _, h := range p.HostNodes {
				name := h.Hostname
				usedGPU := max(0, h.TotalGPU()-h.IdleGPU())
				usedCPU := max(0, h.CPU-h.CPUIdle)
				usedMem := max(int64(0), h.UsableMemMiB()-h.IdleMemMiB())
				var desc []string
				switch {
				case h.State != "online":
					desc = append(desc, "离线")
				case h.Drained:
					name += "（维护）"
					desc = append(desc, "暂停分配")
				case h.TotalGPU() > 0 && h.IdleGPU() == 0:
					desc = append(desc, "已满")
				case h.TotalGPU() > 0:
					desc = append(desc, "剩 "+formatPoolGPUCount(h.IdleGPU())+" 卡")
				case h.CPUIdle == 0:
					desc = append(desc, "已满")
				default:
					desc = append(desc, fmt.Sprintf("剩 %d 核", h.CPUIdle))
				}
				if h.TotalGPU() > 0 {
					desc = append(desc, fmt.Sprintf("GPU %s/%s 卡", formatPoolGPUCount(usedGPU), formatPoolGPUCount(h.TotalGPU())))
				}
				desc = append(desc,
					fmt.Sprintf("CPU %d/%d 核", usedCPU, h.CPU),
					fmt.Sprintf("内存 %s/%s", formatPoolGiB(usedMem), formatPoolGiB(h.UsableMemMiB())),
				)
				v.rows = append(v.rows, info(name, strings.Join(desc, " · ")))
			}
		}

		if len(p.QueuingApps) > 0 {
			v.rows = append(v.rows, sectionHeader("pool-queue", fmt.Sprintf("排队队列（%d 台）", len(p.QueuingApps))))
			for idx, qa := range p.QueuingApps {
				label := fmt.Sprintf("#%d  %s", idx+1, qa.Name)
				if _, mine := myIDs[qa.ID]; mine {
					label = fmt.Sprintf("★ #%d  %s（我的）", idx+1, qa.Name)
				}
				v.rows = append(v.rows, info(label, formatPoolAllocSpec(qa.GPU, qa.CPU, qa.MemoryMiB)))
			}
		}

		if len(p.AllocatedNodes) > 0 {
			shown := min(15, len(p.AllocatedNodes))
			secTitle := fmt.Sprintf("即将到期释放（共 %d 个运行中，显示前 %d）", len(p.AllocatedNodes), shown)
			if len(p.AllocatedNodes) <= shown {
				secTitle = fmt.Sprintf("运行中实例（%d 个）", len(p.AllocatedNodes))
			}
			v.rows = append(v.rows, sectionHeader("pool-alloc", secTitle))
			for i := 0; i < shown; i++ {
				n := p.AllocatedNodes[i]
				label := n.AppName
				if n.Hostname != "" {
					label += " · " + n.Hostname
				}
				if _, mine := myIDs[n.AppID]; mine {
					label = "★ " + label + "（我的）"
				}
				spec := formatPoolAllocSpec(n.GPU, n.CPU, n.MemoryMiB)
				if eta := formatPoolReleaseETA(n.ExpStopAt, now); eta != "" {
					spec += " · " + eta + "到期"
				}
				v.rows = append(v.rows, info(label, spec))
			}
		}
		return v
	}))
}
