package tui

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"bupt.local/cli/internal/domain"
	"bupt.local/cli/internal/navigation"
	"bupt.local/cli/internal/platform"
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

var apiSubViews = []exampleChoice{
	{"keys", "API 密钥"},
	{"guide", "接入代码"},
	{"models", "模型与价格"},
	{"trial", "对话调试"},
	{"leaderboard", "排行榜"},
}

var computeSubViews = []exampleChoice{
	{"instances", "我的服务器"},
	{"pools", "算力池"},
	{"catalog", "机型与报价"},
	{"jobs", "后台任务"},
	{"quota", "配额与配置"},
}

var storageSubViews = []exampleChoice{
	{"stores", "云端网盘"},
	{"transfer", "服务器直传"},
	{"dataset", "公共数据集"},
	{"quota", "存储配额"},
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

// selectTab handles an explicit user tab click or 1–5 key press:
// switching to another tab preserves that tab's stack; tapping the already
// active tab while inside a child page returns straight to that tab's root.
func (w *workspace) selectTab(idx int) {
	if idx < 0 || idx >= len(w.tabs) {
		return
	}
	if idx == w.activeTab && len(w.pages) > 1 {
		w.resetTabToRoot(idx)
		return
	}
	w.switchTab(idx)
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
		if top := w.current(); top.build == nil && top.load != nil && !top.loading {
			w.loadPage(top)
		}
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
		if top := w.current(); !w.resumeProtectedRead(top) && (top.loading || top.stale || top.build == nil && top.load != nil) {
			w.loadPage(top)
		}
	}
	if (tab.id == "compute" || tab.id == "files") && !w.Cached && w.statusGeneration != 0 && !w.refreshing && (!w.hasReport || w.report.Source != "live" || time.Since(w.report.CheckedAt) > 15*time.Second) {
		w.refreshStatus(false)
	}
}

func (w *workspace) resetTabToRoot(idx int) {
	w.switchTab(idx)
	for len(w.pages) > 1 {
		if w.current().submitting {
			break
		}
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

// newAPIRootPage builds Tab 1 (大模型 API) ordered by frequency:
// API 密钥 | 接入代码 | 模型与价格 | 对话调试 | 排行榜.
func (w *workspace) newAPIRootPage() *page {
	sub := "keys"
	taskFilter := exampleChoice{"", "全部任务"}
	modelOrder := exampleChoice{"name", "模型名称"}
	boardMode := "models"
	codeBrowser := &exampleBrowser{format: snippetFormats[0], drafts: make(map[string]*trialForm)}
	var codeConfig bool

	p := &page{
		title:       navigation.APITitle,
		area:        "api",
		command:     "bupt api key",
		queryMethod: "portal.read",
		autoLoad:    true,
	}

	var setSub func(string)
	subTabs := func() *subTabBar {
		hint := "←/→ 切换"
		if sub == "keys" && !w.Cached {
			hint = "←/→ 切换 · n 新建"
		}
		return &subTabBar{
			items:    apiSubViews,
			active:   sub,
			onSelect: setSub,
			right:    hint,
		}
	}
	attachSub := func(v content) content {
		v.subTabs = subTabs()
		return v
	}

	p.readNavigation = func() content {
		v := content{subTabs: subTabs()}
		if sub == "keys" && !w.Cached {
			v.rows = append(v.rows,
				sectionHeader("key-actions", "API 密钥管理"),
				primaryLink("new", "新建 API 密钥", "选择授权模型，生成可调用密钥（快捷键 n）", "bupt api key create NAME --model ID", func() {
					w.keyFormReturning(nil, p, func(result map[string]any) {
						if id, _ := result["id"].(string); id != "" {
							p.filter, p.key = "", id
						}
						w.fetchPage(p, true)
					})
				}),
			)
		}
		return v
	}
	p.acceptDraft = func(d *trialForm) {
		codeBrowser.model = d.model.ID
		codeBrowser.drafts[d.model.ID] = d
	}

	configure := func() {
		p.bench = ""
		p.copyText = ""
		p.onNew = nil
		p.queryMethod = "portal.read"
		switch sub {
		case "keys":
			p.command = "bupt api key"
			if !w.Cached {
				p.onNew = func() {
					w.keyFormReturning(nil, p, func(result map[string]any) {
						if id, _ := result["id"].(string); id != "" {
							p.filter, p.key = "", id
						}
						w.fetchPage(p, true)
					})
				}
			}
			p.load = queryPage(w, p.title, p.command, "portal.read", map[string]any{"section": "key", "cached": w.Cached}, false, func(data domain.PortalPage) content {
				return attachSub(w.portalContent("key", p.command, data))
			}).load
		case "guide":
			p.command = "bupt api guide"
			p.bench = "code"
			p.load = w.integrationExamplesLoader(p, codeBrowser, &codeConfig, attachSub)
		case "models":
			p.command = "bupt api model"
			p.load = queryPage(w, p.title, p.command, "portal.read", map[string]any{"section": "model", "cached": w.Cached}, false, func(data domain.PortalPage) content {
				all := data.Models
				if len(all) > 0 {
					w.cachedModels = slices.Clone(all)
				}
				models := slices.Clone(all)
				if taskFilter.id != "" {
					models = supportedModels(models, taskFilter.id)
				}
				slices.SortStableFunc(models, func(a, b domain.PortalModel) int {
					if modelOrder.id != "name" {
						x, y := a.InputPrice, b.InputPrice
						if modelOrder.id == "latency" {
							x, y = a.LatencyMS, b.LatencyMS
						}
						if x != nil && y != nil {
							if c := cmp.Compare(*x, *y); c != 0 {
								return c
							}
						} else if x != nil {
							return -1
						} else if y != nil {
							return 1
						}
					}
					return cmp.Compare(a.ID, b.ID)
				})
				data.Models = models
				body := w.portalContent("model", p.command, data)
				v := content{
					subTabs: subTabs(),
					facts:   body.facts,
					empty:   body.empty,
				}
				v.rows = append(v.rows,
					sectionHeader("model-filter", "筛选与排序"),
					link("filter-task", "按任务筛选", taskFilter.label, "", func() {
						opts := []exampleChoice{{"", "全部任务"}}
						for _, t := range trialTasks {
							if t.kind != "similarity" && len(supportedModels(all, t.kind)) > 0 {
								opts = append(opts, exampleChoice{t.kind, t.title})
							}
						}
						w.chooseExample("按任务筛选", opts, taskFilter.id, func(c exampleChoice) { taskFilter = c })
					}),
					link("sort", "排序方式", modelOrder.label, "", func() {
						w.chooseExample("模型排序", []exampleChoice{{"name", "模型名称"}, {"price", "输入价格从低到高"}, {"latency", "延迟从低到高"}}, modelOrder.id, func(c exampleChoice) { modelOrder = c })
					}),
					sectionHeader("model-list", fmt.Sprintf("可用模型（%d 个）", len(models))),
				)
				if len(models) == 0 {
					v.rows = append(v.rows, info("模型列表", "当前筛选条件下暂无模型"))
				} else {
					v.rows = append(v.rows, body.rows...)
				}
				return v
			}).load
		case "trial":
			p.command = "bupt help api model invoke --all"
			buildLauncher := func(catalog []domain.PortalModel) content {
				v := content{
					subTabs: subTabs(),
					facts:   []string{"直接调用学校 API 网关并实时展示返回结果（按用量计费）；复制接入代码请切到「接入代码」。"},
					empty:   "当前目录暂无支持在线调试的模型。",
				}
				chatModels := supportedModels(catalog, "chat")
				defaultChat := "首个可用对话模型"
				if len(chatModels) > 0 {
					idx := max(0, slices.IndexFunc(chatModels, func(m domain.PortalModel) bool { return m.Health == "ok" }))
					defaultChat = chatModels[idx].ID
				}
				chatRow := primaryLink("trial-chat", "开始多轮流式对话", "默认模型 "+defaultChat+" · 直接流式对话，支持多轮上下文", "bupt help api model invoke --all", w.openDirectChatTrial)
				chatRow.forward = true
				v.rows = append(v.rows, sectionHeader("trial-quick", "流式对话调用"), chatRow)
				var other []row
				for _, task := range trialTasks {
					if task.kind == "chat" {
						continue
					}
					kind := task.kind
					models := supportedModels(catalog, kind)
					if len(catalog) > 0 && len(models) == 0 {
						continue
					}
					detail := task.detail
					if len(models) > 0 {
						detail += fmt.Sprintf("（%d 个模型）", len(models))
					}
					other = append(other, navLink("trial-"+kind, task.title+"直调", detail, "bupt help api model invoke --all", func() {
						if len(catalog) > 0 {
							w.openTaskTrial(kind, catalog)
						} else {
							w.chooseTrialModel()
						}
					}))
				}
				if len(other) > 0 {
					v.rows = append(v.rows, sectionHeader("trial-other", "向量与重排直接调用"))
					v.rows = append(v.rows, other...)
				}
				return v
			}
			p.load = queryPage(w, p.title, p.command, "portal.read", map[string]any{"section": "model", "cached": w.Cached}, false, func(data domain.PortalPage) content {
				if len(data.Models) > 0 {
					w.cachedModels = slices.Clone(data.Models)
				}
				return buildLauncher(data.Models)
			}).load
			if len(w.cachedModels) > 0 {
				cached := slices.Clone(w.cachedModels)
				p.build = func() content { return buildLauncher(cached) }
			}
		case "leaderboard":
			p.command = "bupt api leaderboard"
			p.load = queryPage(w, p.title, p.command, "portal.read", map[string]any{"section": "leaderboard", "cached": w.Cached}, false, func(page domain.PortalContent[domain.PortalLeaderboard]) content {
				return attachSub(w.leaderboardContent(page, &boardMode, true))
			}).load
		}
	}

	setSub = func(id string) {
		if sub == id {
			return
		}
		if p.cancel != nil {
			p.cancel()
			p.generation++
			p.loading = false
		}
		sub = id
		p.autoLoad = false
		p.filter, p.key, p.scroll, p.focus, p.reading, p.problem, p.problemCode = "", "", 0, 0, false, "", ""
		p.build = nil
		configure()
		if p.build == nil && p.load != nil {
			w.loadPage(p)
		}
	}

	p.setSubView = setSub
	p.stepSubView = func(delta int) {
		idx := slices.IndexFunc(apiSubViews, func(c exampleChoice) bool { return c.id == sub })
		if idx < 0 {
			idx = 0
		}
		next := (idx + delta + len(apiSubViews)) % len(apiSubViews)
		setSub(apiSubViews[next].id)
	}
	configure()
	p.build = func() content {
		v := content{subTabs: subTabs()}
		if len(w.cachedKeys) > 0 {
			return attachSub(w.portalContent("key", p.command, domain.PortalPage{Section: "key", Keys: w.cachedKeys}))
		}
		if !w.Cached {
			v.rows = append(v.rows,
				sectionHeader("key-actions", "API 密钥管理"),
				primaryLink("new", "新建 API 密钥", "选择授权模型，生成可调用密钥（快捷键 n）", "bupt api key create NAME --model ID", func() {
					w.keyFormReturning(nil, p, func(result map[string]any) {
						if id, _ := result["id"].(string); id != "" {
							p.filter, p.key = "", id
						}
						w.fetchPage(p, true)
					})
				}),
				link("reload-keys", "读取我的 API 密钥", "从学校门户拉取当前全部密钥", "bupt api key", func() { w.fetchPage(p, true) }),
			)
		} else {
			v.rows = append(v.rows, link("reload-keys", "读取缓存的 API 密钥", "查看本机已保存的密钥列表", "bupt api key", func() { w.loadPage(p) }))
		}
		return v
	}
	return p
}

// newComputeRootPage builds Tab 2 (算力服务器) with a clickable top sub-tab bar:
// 我的服务器 | 算力池 | 机型与报价 | 后台任务 | 配额与配置.
func (w *workspace) newComputeRootPage() *page {
	sub := "instances"
	var catLoaded, catLoading bool
	var catObservedAt time.Time
	var catData domain.ResourceOverview
	var catErr string
	quotes := map[string]*instanceQuote{}
	var focusedSpec string
	var catCancel context.CancelFunc

	var poolLoaded, poolLoading bool
	var poolObservedAt time.Time
	var poolData domain.ComputePoolsReport
	var poolErr string
	var poolCancel context.CancelFunc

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
		title:    navigation.ComputeTitle,
		area:     "compute",
		command:  "bupt compute instance",
		expanded: map[string]bool{},
	}
	if !w.Cached {
		p.onNew = w.chooseTemplate
	}

	loadPools := func(manual bool) {
		if w.Cached {
			return
		}
		if poolCancel != nil {
			poolCancel()
		}
		ctx, cancel := context.WithTimeout(w.ctx, w.Timeout)
		poolCancel = cancel
		poolLoading = true
		poolErr = ""
		go func() {
			defer cancel()
			var res domain.ComputePoolsReport
			err := w.Backend.Call(ctx, "pools.list", map[string]any{}, &res)
			if ctx.Err() != nil {
				return
			}
			w.post(w.ctx, func() {
				poolLoading = false
				if err != nil {
					poolErr = readProblem(err)
					return
				}
				poolData = res
				poolLoaded = true
				poolObservedAt = time.Now()
				poolErr = ""
				if manual {
					w.notice = "已刷新 · " + time.Now().Format("15:04:05")
				}
			})
		}()
	}

	loadCatalog := func(refresh bool) {
		if catCancel != nil {
			catCancel()
		}
		if refresh {
			cancelFocusedQuote()
			for _, q := range quotes {
				q.cancel()
			}
			clear(quotes)
			focusedSpec = ""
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
				catObservedAt = time.Now()
				catErr = ""
				if res.QuotaSource == "live" && len(res.Capacity) > 0 {
					w.report.Capacity = res.Capacity
				}
			})
		}()
	}

	refreshLiveStatus := func() {
		if !w.Cached && w.statusGeneration != 0 && !w.refreshing && (!w.hasReport || w.report.Source != "live" || time.Since(w.report.CheckedAt) > 15*time.Second) {
			w.refreshStatus(false)
		}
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
			refreshLiveStatus()
		case "pools":
			p.command = "bupt compute pools"
			if !poolLoading && (!poolLoaded || (!w.Cached && time.Since(poolObservedAt) > 15*time.Second)) {
				loadPools(false)
			}
		case "jobs":
			p.command = "bupt compute job ls --filter kind=job"
		case "catalog":
			p.command = "bupt compute catalog"
			if !catLoading && (!catLoaded || (!w.Cached && time.Since(catObservedAt) > 15*time.Second)) {
				loadCatalog(catLoaded)
			}
		case "quota":
			p.command = "bupt compute quota"
			refreshLiveStatus()
			w.refreshPresets()
		}
	}

	p.setSubView = setSub
	p.onLeave = cancelFocusedQuote
	p.onRefresh = func() {
		w.refreshStatusManual()
		if sub == "pools" && !w.Cached {
			loadPools(true)
		} else if sub == "catalog" && !w.Cached {
			loadCatalog(true)
		} else if sub == "quota" {
			w.refreshPresets()
		}
		w.verifyAccount()
	}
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
		rightHint := "←/→ 切换"
		if !w.Cached {
			rightHint = "←/→ 切换 · n 新建"
		}
		switch sub {
		case "pools":
			v = w.computePoolsView(poolLoaded, poolLoading, poolErr, poolData, func() { loadPools(true) })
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
	v := content{empty: "暂无后台任务，可在运行中的服务器里提交。"}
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
		sectionHeader("jobs-records", "记录与日志"),
		navLink("tasks", "操作回执", fmt.Sprintf("%d 条进行中", w.report.PendingTasks), "bupt compute task ls", w.tasks),
		navLink("requests", "审批进度", "提额与资源申请", "bupt compute request", func() { w.computeList("request", "审批进度", "request", 1) }),
		navLink("runs", "历史周期", fmt.Sprintf("%d 条开关机与任务记录", len(w.report.Runs)), "bupt compute job ls", func() { w.runsPage("", false) }),
		navLink("audit", "控制器日志", "本地控制器事件", "bupt compute audit ls", w.audit),
	)
	return v
}

func (w *workspace) computeCatalogView(loaded, loading bool, errMsg string, result domain.ResourceOverview, quotes map[string]*instanceQuote, reload func()) content {
	if loading && !loaded {
		return content{facts: []string{"正在读取机型与报价…"}}
	}
	if errMsg != "" && !loaded {
		v := content{facts: []string{errMsg}}
		v.rows = append(v.rows, link("retry-cat", "重试读取机型", "", "bupt compute catalog", reload))
		return v
	}
	v := content{empty: "暂无可见机型。", facts: slices.Clone(result.Warnings)}
	online := !w.Cached && result.CatalogSource == "live"
	caps := result.Capacity
	if len(caps) == 0 {
		caps = w.report.Capacity
	}
	if result.CatalogSource == "unavailable" {
		v.empty = "暂无机型目录，请先登录学校账号。"
	} else if !online && loaded {
		v.facts = append(v.facts, "缓存目录 · 在线可查实时日价并新建")
	} else if online {
		fresh := "移动光标查日价 · 按 r 刷新"
		if loading {
			fresh = "正在刷新机型目录…"
		} else if result.CatalogAt != nil && !result.CatalogAt.IsZero() {
			fresh = "已同步 " + result.CatalogAt.Local().Format("15:04:05") + " · 移动光标查日价，r 刷新"
		}
		v.facts = append(v.facts, fresh)
	}
	if quotaLine, full, _ := computeQuotaSummary(caps); quotaLine != "" {
		v.facts = append(v.facts, quotaLine)
		if full {
			v.facts = append(v.facts, "实例名额已满（回收站旧机也占名额），需删旧机或提额")
		}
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
		v.rows = append(v.rows, sectionHeader("cat-ops", "操作"), link("refresh-cat", "刷新机型与报价", "同步最新机型目录（r）", "bupt compute catalog", reload))
	}
	return v
}

func (w *workspace) computeQuotaPresetView() content {
	v := content{empty: "暂无配额与常用配置。"}
	v.rows = append(v.rows, sectionHeader("quota-sec", "个人配额（已用 / 上限）"))
	computeCaps := filterCapacity(w.report.Capacity, false)
	if len(computeCaps) == 0 {
		computeCaps = w.report.Capacity
	}
	if len(computeCaps) == 0 {
		v.rows = append(v.rows, navLink("quota-open", "查询配额", "拉取当前算力上限", "bupt compute quota", w.quotas))
	} else {
		if _, full, instTxt := computeQuotaSummary(computeCaps); full {
			v.facts = append(v.facts, "实例名额已满（"+instTxt+"）：回收站旧机也占名额，可删旧机或提额")
		}
		for _, m := range computeCaps {
			v.rows = append(v.rows, info(m.Resource, m.Amounts()+" · "+m.Scope))
		}
		if !w.Cached {
			v.rows = append(v.rows,
				link("quota-refresh", "刷新配额", "同步最新用量与上限（r）", "bupt compute quota", w.refresh),
				link("quota-req", "申请提额", "调整实例或算力上限", "bupt compute quota request", w.quotaRequests),
			)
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
		v.rows = append(v.rows, w.contextAction("新建常用配置", "保存机型或现有服务器配置", []string{"compute", "preset", "set"}))
	}
	v.groups = w.moreComputeGroups()
	return v
}

// newStorageRootPage builds Tab 3 (存储资源) with a unified sub-tab bar:
// 云端网盘 | 服务器直传 | 公共数据集 | 存储配额.
func (w *workspace) newStorageRootPage() *page {
	sub := "stores"
	datasetPage := 1

	p := &page{
		title:       navigation.StorageTitle,
		area:        "files",
		command:     "bupt compute storage stores",
		queryMethod: "data.config",
	}

	var setSub func(string)
	subTabs := func() *subTabBar {
		return &subTabBar{
			items:    storageSubViews,
			active:   sub,
			onSelect: setSub,
			right:    "←/→ 切换",
		}
	}
	attachSub := func(v content) content {
		v.subTabs = subTabs()
		return v
	}

	p.readNavigation = func() content {
		return content{subTabs: subTabs()}
	}

	var configure func()
	configure = func() {
		p.needsSchool = false
		switch sub {
		case "stores":
			p.command = "bupt compute storage stores"
			p.queryMethod = "data.config"
			p.needsSchool = true
			p.load = queryPage(w, p.title, p.command, "data.config", nil, true, func(stores []platform.Storage) content {
				return attachSub(w.storesContent(stores, ""))
			}).load
		case "transfer":
			p.command = "bupt cp --help"
			p.queryMethod = ""
			p.load = nil
			p.build = func() content {
				return attachSub(w.transferTargetsContent())
			}
		case "dataset":
			p.command = "bupt compute dataset"
			p.queryMethod = "compute.read"
			p.needsSchool = true
			pageNum := datasetPage
			p.load = queryPage(w, p.title, p.command, "compute.read", map[string]any{"section": "dataset", "page": pageNum, "limit": 25, "cached": w.Cached}, true, func(doc json.RawMessage) content {
				v := content{
					subTabs: subTabs(),
					split:   true,
					facts:   []string{"学校预置公共数据集：不占个人存储额度，点进详情可查看在服务器内的访问路径。"},
					empty:   "当前账号没有可见的公共数据集。",
				}
				result, err := readComputeJSON(doc)
				if err != nil {
					v.empty = "无法解析数据集列表。"
					return v
				}
				items, _ := result.([]any)
				total := -1
				if m := object(result); m != nil {
					items, _ = m["items"].([]any)
					if n, e := strconv.Atoi(value(m["total"])); e == nil {
						total = n
					}
				}
				if len(items) > 0 {
					v.rows = append(v.rows, sectionHeader("ds-list", fmt.Sprintf("公共数据集（第 %d 页）", pageNum)))
				}
				for idx, it := range items {
					m := object(it)
					if m == nil {
						continue
					}
					id := computeRecordID("dataset", m)
					key := cmp.Or(id, fmt.Sprintf("ds-%d", idx))
					name := cmp.Or(computeValue(m, "title", "subject", "name", "displayName", "id"), "数据集")
					mount := computeValue(m, "path", "storageName")
					detail := computeValue(m, "size", "description", "summary")
					if mount != "" {
						if detail != "" {
							detail = "路径 " + mount + " · " + detail
						} else {
							detail = "路径 " + mount
						}
					}
					r := navLink("dataset/"+key, name, detail, p.command, func() {
						w.computeRecord("dataset", "dataset", name, id, m)
					})
					r.preview = recordSummary(m)
					if mount != "" {
						r.preview = append([]string{"访问路径 " + mount}, r.preview...)
					}
					v.rows = append(v.rows, r)
				}
				if pageNum > 1 || pageNum*25 < total || (total < 0 && len(items) == 25) {
					v.rows = append(v.rows, sectionHeader("ds-page", "翻页"))
					if pageNum > 1 {
						v.rows = append(v.rows, link("prev", "上一页", "", "", func() { datasetPage = pageNum - 1; configure(); w.loadPage(p) }))
					}
					if pageNum*25 < total || (total < 0 && len(items) == 25) {
						v.rows = append(v.rows, link("next", "下一页", "", "", func() { datasetPage = pageNum + 1; configure(); w.loadPage(p) }))
					}
				}
				return v
			}).load
		case "quota":
			p.command = "bupt compute quota"
			p.queryMethod = "quota.get"
			p.needsSchool = !w.Cached
			showQuota := func(capacity []domain.Capacity) content {
				storageCaps := filterCapacity(capacity, true)
				if len(storageCaps) == 0 {
					storageCaps = capacity
				}
				v := content{
					subTabs: subTabs(),
					facts:   []string{"文件存储 = 云端网盘空间（跨卡持久共享）；块存储 = 服务器系统盘与数据盘额度。"},
				}
				v.rows = append(v.rows, sectionHeader("sq-info", "存储配额（已用 / 上限）"))
				if len(storageCaps) == 0 {
					v.rows = append(v.rows, info("存储配额", "尚未读取到存储配额，可按 r 刷新查询"))
				} else {
					for _, m := range storageCaps {
						v.rows = append(v.rows, info(m.Resource, m.Amounts()+" · "+m.Scope))
					}
				}
				if !w.Cached {
					v.rows = append(v.rows,
						sectionHeader("sq-ops", "额度操作"),
						link("request", "申请提高存储额度…", "向学校提交网盘或块存储提额申请", "bupt compute quota request", w.quotaRequests),
					)
				}
				return v
			}
			p.build = func() content { return showQuota(w.report.Capacity) }
			if w.Cached {
				p.load = nil
			} else {
				p.load = queryPage(w, p.title, p.command, "quota.get", nil, true, func(raw map[string]any) content {
					return showQuota(domain.CapacityFromQuota(raw))
				}).load
			}
		}
	}

	setSub = func(id string) {
		if sub == id {
			return
		}
		if p.cancel != nil {
			p.cancel()
			p.generation++
			p.loading = false
		}
		sub = id
		p.filter, p.key, p.scroll, p.focus, p.reading, p.problem, p.problemCode = "", "", 0, 0, false, "", ""
		p.build = nil
		configure()
		if p.load != nil {
			w.loadPage(p)
		}
	}

	p.setSubView = setSub
	p.stepSubView = func(delta int) {
		idx := slices.IndexFunc(storageSubViews, func(c exampleChoice) bool { return c.id == sub })
		if idx < 0 {
			idx = 0
		}
		next := (idx + delta + len(storageSubViews)) % len(storageSubViews)
		setSub(storageSubViews[next].id)
	}
	configure()
	return p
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
			w.selectTab(hit.index)
			return true
		}
	}
	return false
}
