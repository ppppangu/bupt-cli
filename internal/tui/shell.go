package tui

import (
	"fmt"
	"slices"

	"bupt.local/cli/internal/navigation"
	"github.com/rivo/uniseg"
)

const (
	tabAPI = iota
	tabCompute
	tabResources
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
	{"instances", "我的实例"},
	{"jobs", "后台作业"},
	{"activity", "运行与回执"},
}

func (w *workspace) initShell() {
	w.tabs = []workspaceTab{
		{id: "api", key: '1', label: "1 模型", compactLabel: "1模型", initRoot: w.newAPIRootPage},
		{id: "compute", key: '2', label: "2 实例与作业", compactLabel: "2实例", initRoot: w.newComputeRootPage},
		{id: "resources", key: '3', label: "3 存储与资源", compactLabel: "3资源", initRoot: w.newResourcesRootPage},
		{id: "usage", key: '4', label: "4 账单", compactLabel: "4账单", initRoot: w.newUsageRootPage},
		{id: "access", key: '5', label: "5 账户", compactLabel: "5账户", initRoot: w.newAccountRootPage},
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
	if (tab.id == "compute" || tab.id == "resources") && !w.Cached && w.statusGeneration != 0 && (!w.hasReport || w.report.Source != "live") {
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
// terminal is wide enough (>=72 usable columns) and records mouse hitboxes.
func (w *workspace) drawTabBar(margin, width int, c palette) bool {
	w.tabHits = nil
	if len(w.tabs) == 0 || width < 72 {
		return false
	}
	compact := width+2*margin < 100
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
	rightText := "Ctrl+K 跳转"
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

// newAPIRootPage builds Tab 1 (模型 API).
func (w *workspace) newAPIRootPage() *page {
	return &page{
		title:   navigation.APITitle,
		area:    "api",
		command: "bupt api",
		build: func() content {
			return content{rows: []row{
				sectionHeader("api-main", "模型与调用"),
				withHotkey(navLink("trial", "在线调试", "对话流式调试、向量与重排序", "bupt help api model invoke --all", w.chooseTrialModel), 'd'),
				withHotkey(navLink("model", "模型与价格", "按用途选模型，查看输入和输出单价", "bupt api model", func() { w.portalPage("model", "模型与价格", "bupt api model", nil) }), 'm'),
				withHotkey(navLink("guide", "在我的程序中调用", "生成 Python 或 curl 代码", "bupt api guide", func() { w.integrationExamples(nil) }), 'g'),
				sectionHeader("api-manage", "密钥与榜单"),
				withHotkey(navLink("key", "API 密钥", "创建密钥、查看授权、启用或停用", "bupt api key", func() { w.portalPage("key", "API 密钥", "bupt api key", nil) }), 'a'),
				navLink("leaderboard", "排行榜", "查看模型热度和用户用量榜", "bupt api leaderboard", w.leaderboardPage),
			}}
		},
	}
}

// newComputeRootPage builds Tab 2 (实例与作业) with flat sub-views:
// 我的实例 | 后台作业 | 运行与回执.
func (w *workspace) newComputeRootPage() *page {
	sub := "instances"
	p := &page{
		title:     "实例与作业",
		area:      "compute",
		command:   "bupt compute instance",
		shortcuts: map[rune]string{'n': "new"},
	}
	setSub := func(id string) {
		if sub == id {
			return
		}
		sub = id
		p.filter, p.key, p.scroll, p.focus, p.reading = "", "", 0, 0, false
		switch id {
		case "instances":
			p.command = "bupt compute instance"
		case "jobs":
			p.command = "bupt compute job ls --filter kind=job"
		default:
			p.command = "bupt compute job ls"
		}
	}
	p.setComputeSub = setSub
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
		switch sub {
		case "jobs":
			v = w.jobsView()
		case "activity":
			v = w.work()
		default:
			v = w.instances()
		}
		v.facts = append([]string{subViewBanner(computeSubViews, sub)}, v.facts...)
		if sub != "instances" && !w.Cached {
			v.rows = append(v.rows, navLink("new", "创建实例", "选择模板，核对资源和时限", "bupt compute catalog", w.chooseTemplate))
		}
		v.rows = append(v.rows, sectionHeader("compute-views", "切换视图（[ / ]）"))
		for _, item := range computeSubViews {
			title := item.label
			detail := ""
			switch item.id {
			case "instances":
				if w.report.SnapshotAvailable || w.report.Source == "live" {
					detail = fmt.Sprintf("%d 台", len(w.report.Instances))
				}
			case "jobs":
				jobs := 0
				for _, r := range w.report.Runs {
					if r.Kind == "job" {
						jobs++
					}
				}
				detail = fmt.Sprintf("%d 个", jobs)
			case "activity":
				detail = fmt.Sprintf("%d 条运行 · %d 待核对", len(w.report.Runs), w.report.PendingTasks)
			}
			if item.id == sub {
				title += " · 当前"
			}
			id := item.id
			v.rows = append(v.rows, link("sub/"+id, title, detail, "", func() { setSub(id) }))
		}
		return v
	}
	return p
}

func (w *workspace) jobsView() content {
	v := content{empty: "当前没有托管后台作业。可在运行中实例按 t 提交作业。"}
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
		v.rows = append(v.rows, navLink(r.ID, name, detail, cmdline("compute", "job", "show", r.ID), func() { w.runPage(r.ID) }))
	}
	return v
}

// newResourcesRootPage builds Tab 3 (存储与资源) with high-frequency items flat
// and low-frequency tools folded into 「更多算力工具」.
func (w *workspace) newResourcesRootPage() *page {
	p := &page{
		title:     "存储与资源",
		area:      "resources",
		command:   "bupt compute catalog",
		expanded:  map[string]bool{},
		shortcuts: map[rune]string{'n': "new"},
	}
	p.build = func() content {
		v := content{empty: "未找到匹配项，按退格清除筛选。"}
		v.rows = append(v.rows,
			sectionHeader("res-catalog", "资源与模板"),
			navLink("catalog", "资源与价格", "查看可用规格、实时估价与创建", "bupt compute catalog", w.catalog),
			navLink("quota", "我的配额", "查看算力与存储上限，申请调整额度", "bupt compute quota", w.quotas),
			navLink("presets", "资源预设", fmt.Sprintf("%d 个 · 默认 %s", len(w.Config.Presets), label(w.Config.DefaultPreset)), "bupt compute preset ls", w.presets),
		)
		if !w.Cached {
			v.rows = append(v.rows, navLink("new", "创建实例", "选用模板镜像，核对规格、价格与期限", "bupt compute catalog", w.chooseTemplate))
		}
		v.rows = append(v.rows,
			sectionHeader("res-storage", "存储与文件"),
			navLink("stores", "平台持久存储", "浏览学校存储空间，上传或下载文件", "bupt compute storage stores", w.stores),
			navLink("transfer", "实例文件传输", "在本机和运行中实例之间上传或下载", "bupt cp --help", w.transferTargets),
		)
		if enabled, known := w.report.ComputeFeatures["dataset"]; !known || enabled {
			detail := "学校发布的公共数据集"
			if !known {
				detail += " · 开放状态待核验"
			}
			v.rows = append(v.rows, navLink("dataset", "公共数据集", detail, "bupt compute dataset", func() { w.computeList("dataset", "公共数据集", "dataset", 1) }))
		}
		v.groups = w.moreComputeGroups()
		return v
	}
	return p
}

// newUsageRootPage builds Tab 4 (账单).
func (w *workspace) newUsageRootPage() *page {
	return w.buildUsagePage(7, false, "")
}

// newAccountRootPage builds Tab 5 (账户).
func (w *workspace) newAccountRootPage() *page {
	return &page{
		title:   navigation.AccountTitle,
		area:    "access",
		command: "bupt status",
		build: func() content {
			v := w.access()
			v.rows = append(v.rows,
				sectionHeader("account-help", "帮助与诊断"),
				navLink("help-home", navigation.HelpTitle, "使用帮助、运行诊断和问题反馈", "bupt feedback", w.helpHome),
			)
			return v
		},
	}
}

func subViewBanner(items []exampleChoice, active string) string {
	out := "视图  "
	for i, item := range items {
		if i > 0 {
			out += "  "
		}
		if item.id == active {
			out += "[" + item.label + "]"
		} else {
			out += item.label
		}
	}
	return out + "   ([ / ] 切换)"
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
