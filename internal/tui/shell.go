package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"bupt.local/cli/internal/domain"
	"bupt.local/cli/internal/navigation"
	"github.com/rivo/uniseg"
)

const (
	tabAPI = iota
	tabCompute
	tabStorage
	tabUsage
	tabAccount
)

type workspaceTab struct {
	id           string
	key          rune
	label        string
	compactLabel string
	pages        []*page
	initRoot     func() *page
}

type tabHit struct {
	index int
	left  int
	right int
}

var computeSubViews = []exampleChoice{
	{"instances", "我的服务器"},
	{"jobs", "后台任务"},
	{"catalog", "机型与报价"},
	{"quota", "配额与配置"},
}

func (w *workspace) initShell() {
	w.tabs = []workspaceTab{
		{id: "api", key: '1', label: "1 " + navigation.APITitle, compactLabel: "1大模型", initRoot: w.newAPIRootPage},
		{id: "compute", key: '2', label: "2 " + navigation.ComputeTitle, compactLabel: "2服务器", initRoot: w.newComputeRootPage},
		{id: "files", key: '3', label: "3 " + navigation.StorageTitle, compactLabel: "3存储", initRoot: w.newStorageRootPage},
		{id: "usage", key: '4', label: "4 " + navigation.BillingTitle, compactLabel: "4账单", initRoot: w.newUsageRootPage},
		{id: "access", key: '5', label: "5 " + navigation.AccountTitle, compactLabel: "5账户", initRoot: w.newAccountRootPage},
	}
	w.activeTab = tabAPI
	root := w.tabs[tabAPI].initRoot()
	w.tabs[tabAPI].pages = []*page{root}
	w.pages = w.tabs[tabAPI].pages
}

func (w *workspace) syncActiveTab() {
	if w.activeTab >= 0 && w.activeTab < len(w.tabs) {
		w.tabs[w.activeTab].pages = w.pages
	}
}

func (w *workspace) allPages() []*page {
	if len(w.tabs) == 0 {
		return w.pages
	}
	w.syncActiveTab()
	var out []*page
	for _, tab := range w.tabs {
		out = append(out, tab.pages...)
	}
	return out
}

func (w *workspace) switchTab(idx int) {
	if idx < 0 || idx >= len(w.tabs) {
		return
	}
	w.syncActiveTab()
	w.input = nil
	w.filtering = false
	w.notice = ""
	if idx == w.activeTab && len(w.pages) > 0 {
		return
	}
	w.activeTab = idx
	tab := &w.tabs[idx]
	if len(tab.pages) == 0 {
		root := tab.initRoot()
		tab.pages = []*page{root}
		w.pages = tab.pages
		if root.build == nil && root.load != nil {
			w.loadPage(root)
		}
	} else {
		w.pages = tab.pages
		if top := w.current(); !w.resumeProtectedRead(top) && (top.loading || top.stale) {
			w.loadPage(top)
		}
	}
	if (tab.id == "compute" || tab.id == "files") && !w.Cached && w.statusGeneration != 0 && (!w.hasReport || w.report.Source != "live") {
		w.refreshStatus(false)
	}
}

func (w *workspace) resetTabToRoot(idx int) {
	w.switchTab(idx)
	for len(w.pages) > 1 {
		w.back()
	}
}

func (w *workspace) tabIndexByID(id string) int {
	for i, tab := range w.tabs {
		if tab.id == id {
			return i
		}
	}
	return -1
}

// drawTabBar paints the persistent top workspace tabs on row 0 when the
// terminal is wide enough (>=60 usable columns) and records mouse hitboxes.
func (w *workspace) drawTabBar(margin, width int, c palette) bool {
	w.tabHits = nil
	if len(w.tabs) == 0 || width < 60 {
		return false
	}
	compact := width+2*margin < 80
	x := margin
	for i, tab := range w.tabs {
		text := " " + tab.label + " "
		if compact {
			text = " " + tab.compactLabel + " "
		}
		style := c.muted
		if i == w.activeTab {
			style = c.selected
		}
		tw := uniseg.StringWidth(text)
		if x+tw > margin+width {
			break
		}
		put(w.screen, x, 0, tw, text, style)
		w.tabHits = append(w.tabHits, tabHit{index: i, left: x, right: x + tw})
		x += tw + 1
	}
	rightText := "Ctrl+K 搜索"
	profile := w.profileLabel()
	if !compact && profile != "" && x+2+uniseg.StringWidth(rightText+"  ·  "+profile) <= margin+width {
		rightText = rightText + "  ·  " + profile
	}
	rw := uniseg.StringWidth(rightText)
	if x+1+rw <= margin+width {
		put(w.screen, margin+width-rw, 0, rw, rightText, c.muted)
	}
	return true
}

func (w *workspace) drawSubTabBar(margin, y, width int, bar *subTabBar, c palette) {
	w.subTabHits = nil
	w.subTabY = y
	x := margin
	for _, item := range bar.items {
		text := " " + item.label + " "
		style := c.muted
		if item.id == bar.active {
			if w.NoColor {
				text = "[" + item.label + "]"
			}
			style = c.selected
		}
		tw := uniseg.StringWidth(text)
		if x+tw > margin+width {
			break
		}
		put(w.screen, x, y, tw, text, style)
		if bar.onSelect != nil {
			w.subTabHits = append(w.subTabHits, subTabHit{id: item.id, left: x, right: x + tw, onSelect: bar.onSelect})
		}
		x += tw + 1
	}
	if bar.right != "" {
		rw := uniseg.StringWidth(bar.right)
		if x+1+rw <= margin+width {
			put(w.screen, margin+width-rw, y, rw, bar.right, c.muted)
		}
	}
}

func (w *workspace) handleSubTabClick(x, y int) bool {
	if y != w.subTabY {
		return false
	}
	for _, hit := range w.subTabHits {
		if x >= hit.left && x < hit.right {
			hit.onSelect(hit.id)
			return true
		}
	}
	return false
}

func (w *workspace) profileLabel() string {
	profile := w.Config.Selected
	if cfg, err := w.Config.SelectedProfile(); err == nil {
		if cfg.Controller == "" || cfg.Controller == "local" {
			profile += " · 本机控制器"
		} else {
			profile += " · 远程控制器"
		}
	}
	return profile
}

// newAPIRootPage builds Tab 1 (大模型 API).
func (w *workspace) newAPIRootPage() *page {
	return &page{
		title:   navigation.APITitle,
		area:    "api",
		command: "bupt api",
		build: func() content {
			return content{rows: []row{
				sectionHeader("api-main", "模型与调用"),
				withHotkey(navLink("trial", "对话与调试", "直接进入对话台，可切换向量与重排序", "bupt help api model invoke --all", w.openDirectChatTrial), 'd'),
				withHotkey(navLink("model", "模型与价格", "按用途查模型，看输入输出单价与上下文", "bupt api model", func() { w.portalPage("model", "模型与价格", "bupt api model", nil) }), 'm'),
				withHotkey(navLink("guide", "接入代码", "查看 Base URL，生成 Python / curl 代码与配置", "bupt api guide", func() { w.integrationExamples(nil) }), 'g'),
				sectionHeader("api-manage", "密钥与排行"),
				withHotkey(navLink("key", "API 密钥", "创建、查看授权模型、启用或停用密钥", "bupt api key", func() { w.portalPage("key", "API 密钥", "bupt api key", nil) }), 'a'),
				navLink("leaderboard", "使用排行榜", "查看模型热度榜与用户用量榜", "bupt api leaderboard", w.leaderboardPage),
			}}
		},
	}
}

// newComputeRootPage builds Tab 2 (算力服务器) with a clickable top sub-tab bar:
// 我的服务器 | 后台任务 | 机型与报价 | 配额与配置.
func (w *workspace) newComputeRootPage() *page {
	sub := "instances"
	var catLoaded, catLoading bool
	var catData domain.ResourceOverview
	var catErr string
	quotes := map[string]*instanceQuote{}
	var focusedSpec string
	var catCancel context.CancelFunc

	cancelFocusedQuote := func() {
		if q := quotes[focusedSpec]; q != nil {
			select {
			case <-q.ready:
			default:
				q.cancel()
				delete(quotes, focusedSpec)
			}
		}
	}

	p := &page{
		title:     navigation.ComputeTitle,
		area:      "compute",
		command:   "bupt compute instance",
		expanded:  map[string]bool{},
		shortcuts: map[rune]string{'n': "new"},
	}

	loadCatalog := func(refresh bool) {
		if catCancel != nil {
			catCancel()
		}
		ctx, cancel := context.WithTimeout(w.ctx, w.Timeout)
		catCancel = cancel
		catLoading = true
		catErr = ""
		go func() {
			defer cancel()
			var res domain.ResourceOverview
			params := map[string]any{"cached": w.Cached}
			if refresh && !w.Cached {
				params["refresh"] = true
			}
			err := w.Backend.Call(ctx, "resources.overview", params, &res)
			if ctx.Err() != nil {
				return
			}
			w.post(w.ctx, func() {
				catLoading = false
				if err != nil {
					catErr = readProblem(err)
					return
				}
				catData = res
				catLoaded = true
				catErr = ""
			})
		}()
	}

	setSub := func(id string) {
		if sub == id {
			return
		}
		cancelFocusedQuote()
		focusedSpec = ""
		sub = id
		p.filter, p.key, p.scroll, p.focus, p.reading = "", "", 0, 0, false
		switch id {
		case "instances":
			p.command = "bupt compute instance"
		case "jobs":
			p.command = "bupt compute job ls --filter kind=job"
		case "catalog":
			p.command = "bupt compute catalog"
			if !catLoaded && !catLoading {
				loadCatalog(false)
			}
		case "quota":
			p.command = "bupt compute quota"
			w.refreshPresets()
		}
	}

	p.setComputeSub = setSub
	p.onLeave = cancelFocusedQuote
	p.onFocus = func(key string) {
		if sub != "catalog" || w.Cached || catData.CatalogSource != "live" {
			return
		}
		id, ok := strings.CutPrefix(key, "spec/")
		if !ok {
			id = ""
		}
		if id == focusedSpec {
			return
		}
		cancelFocusedQuote()
		focusedSpec = id
		if id != "" && quotes[id] == nil {
			d := &draft{spec: domain.Spec{ID: domain.ID(id)}}
			w.loadDraftQuote(d)
			quotes[id] = d.quote
		}
	}
	p.stepSubView = func(delta int) {
		idx := slices.IndexFunc(computeSubViews, func(c exampleChoice) bool { return c.id == sub })
		if idx < 0 {
			idx = 0
		}
		next := (idx + delta + len(computeSubViews)) % len(computeSubViews)
		setSub(computeSubViews[next].id)
	}

	p.build = func() content {
		var v content
		rightHint := "[ / ] 切换"
		if !w.Cached {
			rightHint = "[ / ] 切换 · n 新建"
		}
		switch sub {
		case "jobs":
			v = w.jobsView()
		case "catalog":
			v = w.computeCatalogView(catLoaded, catLoading, catErr, catData, quotes, func() { loadCatalog(true) })
		case "quota":
			v = w.computeQuotaPresetView()
		default:
			v = w.instances()
		}
		v.subTabs = &subTabBar{
			items:    computeSubViews,
			active:   sub,
			onSelect: setSub,
			right:    rightHint,
		}
		return v
	}
	return p
}

func (w *workspace) jobsView() content {
	v := content{empty: "当前没有后台任务。可在运行中的服务器详情按 t 提交后台任务。"}
	var jobRows []row
	for _, r := range newestFirst(w.report.Runs) {
		if r.Kind != "job" {
			continue
		}
		name := r.Name
		if r.JobName != "" {
			name = r.JobName
		}
		detail := moment(r.CreatedAt) + " · " + label(r.State)
		if r.ExitCode != nil {
			detail += fmt.Sprintf(" · 退出码 %d", *r.ExitCode)
		}
		jobRows = append(jobRows, navLink(r.ID, name, detail, cmdline("compute", "job", "show", r.ID), func() { w.runPage(r.ID) }))
	}
	if len(jobRows) > 0 {
		v.rows = append(v.rows, sectionHeader("jobs-list", fmt.Sprintf("后台任务（%d）", len(jobRows))))
		v.rows = append(v.rows, jobRows...)
	} else {
		v.facts = append(v.facts, v.empty)
	}
	v.rows = append(v.rows,
		sectionHeader("jobs-records", "审批与执行记录"),
		navLink("runs", "全部运行周期", fmt.Sprintf("%d 条 · 服务器生命周期与后台任务", len(w.report.Runs)), "bupt compute job ls", func() { w.runsPage("", false) }),
		navLink("tasks", "平台操作记录", fmt.Sprintf("%d 个待确认 · 申请、启动与释放回执", w.report.PendingTasks), "bupt compute task ls", w.tasks),
		navLink("audit", "控制器事件日志", "按时间排查本地或远程控制器记录", "bupt compute audit ls", w.audit),
	)
	if !w.Cached {
		v.rows = append(v.rows, navLink("new", "新建服务器", "选机型镜像，核对日价与到期动作", "bupt compute catalog", w.chooseTemplate))
	}
	return v
}

func (w *workspace) computeCatalogView(loaded, loading bool, errMsg string, result domain.ResourceOverview, quotes map[string]*instanceQuote, reload func()) content {
	if loading && !loaded {
		return content{facts: []string{"正在读取可用机型与报价…"}}
	}
	if errMsg != "" && !loaded {
		v := content{facts: []string{errMsg}}
		v.rows = append(v.rows, link("retry-cat", "重新读取机型目录", "从学校平台查询可用机型", "bupt compute catalog", reload))
		return v
	}
	v := content{empty: "当前账号暂无可见机型。", facts: slices.Clone(result.Warnings)}
	online := !w.Cached && result.CatalogSource == "live"
	if result.CatalogSource == "unavailable" {
		v.empty = "暂无可用机型目录，请先登录学校账号。"
	} else if !online && loaded {
		v.facts = append(v.facts, "缓存目录 · 实时报价与新建服务器需在线读取")
	} else if online {
		v.facts = append(v.facts, "移动光标自动查询默认日价，回车查看详情或直接新建服务器")
	}
	for _, pool := range result.Pools {
		if len(pool.Templates) > 0 {
			v.rows = append(v.rows, sectionHeader("pool/"+pool.ID, pool.Name))
		}
		for _, t := range pool.Templates {
			tmpl := t
			poolName := pool.Name
			name := strings.TrimSpace(tmpl.Name + " " + tmpl.Version)
			summary := resourceSummary(tmpl.Resources)
			if q := quotes[string(tmpl.ID)]; q != nil {
				summary = strings.TrimSpace(q.label() + " · " + summary)
			}
			cmd := cmdline("compute", "catalog", "show", string(tmpl.ID))
			r := navLink("spec/"+string(tmpl.ID), name, summary, cmd, func() {
				if !online {
					w.textPage(name, cmd, strings.Join([]string{poolName, name, summary, "模板 ID " + string(tmpl.ID)}, "\n"))
					return
				}
				w.specPage(domain.Spec{ID: tmpl.ID, Name: tmpl.Name, Version: tmpl.Version})
			})
			v.rows = append(v.rows, r)
		}
	}
	if !w.Cached {
		v.rows = append(v.rows, link("refresh-cat", "刷新机型与报价", "重新拉取学校最新机型目录", "bupt compute catalog", reload))
	}
	return v
}

func (w *workspace) computeQuotaPresetView() content {
	v := content{empty: "暂无配额与常用配置。"}
	v.rows = append(v.rows, sectionHeader("quota-sec", "算力配额（已用 / 上限）"))
	computeCaps := filterCapacity(w.report.Capacity, false)
	if len(computeCaps) == 0 {
		computeCaps = w.report.Capacity
	}
	if len(computeCaps) == 0 {
		v.rows = append(v.rows, navLink("quota-open", "查询我的配额", "从学校读取当前算力上限", "bupt compute quota", w.quotas))
	} else {
		for _, m := range computeCaps {
			v.rows = append(v.rows, info(m.Resource, m.Amounts()+" · "+m.Scope))
		}
		if !w.Cached {
			v.rows = append(v.rows, link("quota-req", "申请提高算力配额…", "提交配额调整申请", "bupt compute quota request", w.quotaRequests))
		}
	}
	v.rows = append(v.rows, sectionHeader("preset-sec", fmt.Sprintf("常用配置（%d 个 · 默认 %s）", len(w.Config.Presets), label(w.Config.DefaultPreset))))
	for _, name := range orderedKeys(w.Config.Presets) {
		presetName := name
		pr := w.Config.Presets[presetName]
		title := presetName
		if presetName == w.Config.DefaultPreset {
			title += " · 默认"
		}
		v.rows = append(v.rows, navLink("preset/"+presetName, title, policyText(pr.Policy), cmdline("compute", "preset", "show", presetName), func() {
			w.presetDetailPage(presetName)
		}))
	}
	if !w.Cached {
		v.rows = append(v.rows,
			w.contextAction("新建常用配置", "保存模板或现有服务器的配置供下次复用", []string{"compute", "preset", "set"}),
			navLink("new", "新建服务器", "选机型镜像，核对日价与到期动作", "bupt compute catalog", w.chooseTemplate),
		)
	}
	v.groups = w.moreComputeGroups()
	return v
}

// newStorageRootPage builds Tab 3 (存储资源) focused purely on data, files, and storage quota.
func (w *workspace) newStorageRootPage() *page {
	return &page{
		title:   navigation.StorageTitle,
		area:    "files",
		command: "bupt compute storage stores",
		build: func() content {
			v := content{empty: "未找到匹配项，按退格清除筛选。"}
			v.rows = append(v.rows,
				sectionHeader("storage-files", "网盘与传文件"),
				withHotkey(navLink("stores", "持久存储（网盘）", "浏览学校存储空间，上传、下载和管理大文件", "bupt compute storage stores", w.stores), 's'),
				withHotkey(navLink("transfer", "服务器传文件", "在本机与运行中服务器之间上传或下载文件", "bupt cp --help", w.transferTargets), 't'),
				sectionHeader("storage-data", "数据集与存储配额"),
			)
			if enabled, known := w.report.ComputeFeatures["dataset"]; !known || enabled {
				detail := "浏览学校发布的公共数据集"
				if !known {
					detail += " · 开放状态待核验"
				}
				v.rows = append(v.rows, navLink("dataset", "公共数据集", detail, "bupt compute dataset", func() { w.computeList("dataset", "公共数据集", "dataset", 1) }))
			}
			v.rows = append(v.rows, navLink("storage-quota", "存储配额", "查看持久存储与块存储已用量及上限", "bupt compute quota", w.storageQuotas))
			return v
		},
	}
}

// newUsageRootPage builds Tab 4 (账单).
func (w *workspace) newUsageRootPage() *page {
	return w.buildUsagePage(7, false, "")
}

// newAccountRootPage builds Tab 5 (账户管理).
func (w *workspace) newAccountRootPage() *page {
	return &page{
		title:   navigation.AccountTitle,
		area:    "access",
		command: "bupt status",
		build:   w.access,
	}
}

func filterCapacity(all []domain.Capacity, storageOnly bool) []domain.Capacity {
	var out []domain.Capacity
	for _, c := range all {
		res := strings.ToLower(c.Resource + " " + c.Scope)
		isStorage := strings.Contains(res, "存储") || strings.Contains(res, "磁盘") || strings.Contains(res, "disk") || strings.Contains(res, "storage")
		if isStorage == storageOnly {
			out = append(out, c)
		}
	}
	return out
}

func (w *workspace) handleTabClick(x, y int) bool {
	if y != 0 {
		return false
	}
	for _, hit := range w.tabHits {
		if x >= hit.left && x < hit.right {
			w.switchTab(hit.index)
			return true
		}
	}
	return false
}
