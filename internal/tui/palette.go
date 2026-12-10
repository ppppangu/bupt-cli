package tui

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"bupt.local/cli/internal/domain"
	"bupt.local/cli/internal/navigation"
)

type paletteEntry struct {
	key      string
	category string
	title    string
	detail   string
	aliases  string
	command  string
	open     func()
}

// openCommandPalette opens the global Ctrl+K fuzzy-search command palette.
// It reads only local workspace/controller state and never triggers network I/O.
func (w *workspace) openCommandPalette() {
	if p := w.current(); p.palette {
		w.filtering = false
		w.back()
		return
	}
	entries := w.buildPaletteEntries()
	p := &page{
		title:   "全局搜索（Ctrl+K）",
		overlay: true,
		palette: true,
	}
	p.build = func() content {
		v := content{
			facts: []string{"输入关键词模糊搜索功能、服务器、任务或模型，↑↓ 选择，Enter 直达，Esc 关闭"},
			empty: "没有匹配的功能或对象，按 Ctrl+U 清空重搜。",
		}
		ranked := rankPaletteEntries(entries, p.filter)
		for _, item := range ranked {
			e := item
			v.rows = append(v.rows, link(e.key, e.category+" · "+e.title, e.detail, e.command, func() {
				w.filtering = false
				w.back()
				e.open()
			}))
		}
		return v
	}
	w.push(p)
	p.filterPos = 0
	w.filtering = true
}

func (w *workspace) buildPaletteEntries() []paletteEntry {
	var out []paletteEntry
	add := func(key, cat, title, detail, aliases, cmd string, open func()) {
		out = append(out, paletteEntry{
			key: key, category: cat, title: title, detail: detail, aliases: aliases, command: cmd, open: open,
		})
	}
	featureEnabled := func(name string) bool {
		enabled, known := w.report.ComputeFeatures[name]
		return !known || enabled
	}

	jumpSub := func(tab int, sub string) func() {
		return func() {
			w.resetTabToRoot(tab)
			if w.current().setSubView != nil {
				w.current().setSubView(sub)
			}
		}
	}

	// 1. Live servers & quick actions
	for _, inst := range w.report.Instances {
		i := inst
		name := cmp.Or(w.instanceName(i), i.Name, string(i.ID))
		sshState := w.instanceSSHState(i)
		add("inst/"+string(i.ID), "服务器", name, label(i.State)+" · "+instanceComputeState(i)+" · SSH "+label(sshState),
			i.Name+" "+string(i.ID)+" instance server gpu ssh 实例 服务器", cmdline("compute", "instance", "show", string(i.ID)),
			func() { w.resetTabToRoot(tabCompute); w.instancePage(i.ID) })
		if !w.Cached && (i.State == "running" || sshState == "ready") {
			if sshList := w.sshRows(i, w.report.Routes, ""); len(sshList) > 0 {
				sshAct := sshList[0]
				add("inst-ssh/"+string(i.ID), "连接", "SSH · "+name, sshAct.detail,
					"ssh connect 终端 连接 "+i.Name+" "+string(i.ID), sshAct.command, sshAct.open)
			}
			if i.State == "running" {
				add("inst-hub/"+string(i.ID), "连接", "VS Code / tmux / 学校终端 · "+name,
					"更多连接方式与远程开发配置", "vscode remote-ssh ssh-config tmux console 终端 "+i.Name+" "+string(i.ID),
					cmdline("ssh-config", "install", name), func() { w.resetTabToRoot(tabCompute); w.connectHubPage(i) })
			}
			for _, n := range i.Nodes {
				if i.State != "running" || n.State == "stopped" || !readyRoute(w.report.Routes, i.ID, n.ID) {
					continue
				}
				for _, svc := range n.Services {
					if svc.Healthy && svc.InnerPort > 0 && svc.InnerPort <= 65535 &&
						slices.Contains([]string{"jupyter", "jupyterhub", "code-server", "vscode", "webide"}, strings.ToLower(svc.Name)) {
						nodeID, port, svcName := string(n.ID), strconv.Itoa(svc.InnerPort), svc.Name
						add("inst-fwd/"+string(i.ID)+"/"+nodeID+"/"+string(svc.ID), "转发", "转发 "+svcName+" · "+name,
							n.Name+" · 端口 "+port, "forward 转发 ide jupyter vscode "+i.Name,
							cmdline("forward", "--node", nodeID, "--", string(i.ID), port),
							func() {
								w.foreground(TerminalAction{Name: "forward", Args: []string{string(i.ID), port}, Options: map[string]string{"node": nodeID}})
							})
					}
				}
			}
		}
	}

	// 2. Runs & background tasks
	for _, run := range newestFirst(w.report.Runs) {
		r := run
		name := cmp.Or(r.JobName, r.Name, r.ID)
		cat := "记录"
		aliases := "run lease 进度 记录 " + r.ID + " " + r.Name
		if r.Kind == "job" {
			cat = "任务"
			aliases = "job 作业 任务 日志 logs " + r.ID + " " + r.JobName + " " + r.Name
		}
		add("run/"+r.ID, cat, name, label(r.State)+" · "+moment(r.CreatedAt), aliases,
			cmdline("compute", "job", "show", r.ID),
			func() { w.resetTabToRoot(tabCompute); w.runPage(r.ID) })
	}

	// 3. Cached portal models & keys
	for _, model := range w.cachedModels {
		m := model
		capLabel, health := modelLabels(m)
		add("model/"+m.ID, "大模型", m.ID, cmp.Or(m.Name, capLabel)+" · "+health,
			m.Name+" "+m.Vendor+" "+capLabel+" model 模型", cmdline("api", "model", "show", m.ID),
			func() { w.resetTabToRoot(tabAPI); w.modelDetail(m) })
		if t, err := domain.TrialFor(m); err == nil {
			add("trial-model/"+m.ID, "对话", "调试 "+m.ID, capLabel+" · 打开对话与调试台",
				"trial chat 对话 调试 "+m.Name+" "+m.Vendor, "bupt help api model invoke --all",
				func() { w.resetTabToRoot(tabAPI); w.modelPlayground(m, t, w.cachedModels...) })
		}
	}
	for _, key := range w.cachedKeys {
		k := key
		add("key/"+k.ID, "密钥", cmp.Or(k.Name, k.ID), portalKeySummary(k),
			"api key 密钥 "+k.ID+" "+strings.Join(k.Models, " "), cmdline("api", "key", "show", k.ID),
			func() { w.resetTabToRoot(tabAPI); w.portalKey(k) })
	}

	// 4. Static workspace & feature commands aligned with the 5 top-level tabs
	add("nav/keys", "大模型 API", "API 密钥", "查看、创建、启停或删除调用密钥", "key apikey 密钥", "bupt api key",
		jumpSub(tabAPI, "keys"))
	if !w.Cached {
		add("nav/new-key", "大模型 API", "新建 API 密钥", "选择授权模型并创建调用密钥", "new create key 新建 密钥", "bupt api key create",
			func() {
				w.resetTabToRoot(tabAPI)
				if w.current().setSubView != nil {
					w.current().setSubView("keys")
				}
				root := w.current()
				w.keyFormReturning(nil, root, func(result map[string]any) {
					if id, _ := result["id"].(string); id != "" {
						root.filter, root.key = "", id
					}
					w.fetchPage(root, true)
				})
			})
	}
	add("nav/guide", "大模型 API", "接入代码", "复制 Base URL，生成 Python / curl 示例与环境变量配置", "guide code python curl base url 代码 导出", "bupt api guide",
		jumpSub(tabAPI, "guide"))
	add("nav/models", "大模型 API", "模型与价格", "查询可用模型、积分单价与上下文", "model price 价格 模型目录", "bupt api model",
		jumpSub(tabAPI, "models"))
	add("nav/trial", "大模型 API", "对话调试", "直接进入多轮对话台，或切换向量与重排序", "trial chat playground 对话 调试 在线调试", "bupt help api model invoke --all",
		func() { w.resetTabToRoot(tabAPI); w.openDirectChatTrial() })
	add("nav/leaderboard", "大模型 API", "排行榜", "模型热度榜与用户用量榜", "leaderboard rank 排行", "bupt api leaderboard",
		jumpSub(tabAPI, "leaderboard"))

	add("nav/instances", "算力服务器", "我的服务器", "查看服务器状态、SSH、计费与到期时间", "instance server 实例 服务器 裸算力", "bupt compute instance",
		jumpSub(tabCompute, "instances"))
	add("nav/pools", "算力服务器", "算力池", "查看学校各算力池实时空闲 GPU/CPU 与排队情况", "pool gpu queue 算力池 资源池 空闲 排队", "bupt compute pools",
		jumpSub(tabCompute, "pools"))
	add("nav/jobs", "算力服务器", "后台任务与记录", "查看后台训练任务日志、运行周期与操作回执", "job logs 作业 任务 日志 回执", "bupt compute job ls",
		jumpSub(tabCompute, "jobs"))
	if !w.Cached {
		add("nav/create-instance", "算力服务器", "新建服务器", "选机型看实时日价，设置时长与到期自动释放", "new create instance 创建 新建 实例 服务器 gpu", "bupt compute catalog",
			func() { w.resetTabToRoot(tabCompute); w.chooseTemplate() })
	}
	add("nav/catalog", "算力服务器", "机型与报价", "浏览 GPU/CPU 机型规格与实时日价", "catalog spec template 模板 规格 机型 价格 资源", "bupt compute catalog",
		jumpSub(tabCompute, "catalog"))
	add("nav/quota", "算力服务器", "算力配额与常用配置", "查看 GPU/CPU 配额、提额与常用配置预设", "quota limit preset 配额 额度 预设 常用配置", "bupt compute quota",
		jumpSub(tabCompute, "quota"))
	add("nav/presets", "算力服务器", "常用配置（预设）", "管理并复用已保存的服务器配置", "preset 预设 常用配置", "bupt compute preset ls",
		func() { w.resetTabToRoot(tabCompute); w.presets() })
	if featureEnabled("hpc") {
		add("nav/hpc", "算力服务器", "集群调度（HPC）", "查询学校集群队列、模板与调度作业", "hpc slurm scheduler cluster 调度 集群", "bupt compute scheduler job",
			func() { w.resetTabToRoot(tabCompute); w.openHPCMenu() })
	}
	if featureEnabled("remoteApp") {
		add("nav/remote", "算力服务器", "远程算力租用", "浏览远程可租资源、实例与订单", "remote order 远程 订单", "bupt remote",
			func() { w.resetTabToRoot(tabCompute); w.openRemoteMenu() })
	}

	add("nav/stores", "存储资源", "云端网盘（持久存储）", "独立持久共享存储，开卡自动挂载，关机不丢", "storage store files 存储 网盘 文件 持久存储", "bupt compute storage stores",
		jumpSub(tabStorage, "stores"))
	add("nav/transfer", "存储资源", "服务器直传", "通过 SSH 在本机与运行中服务器间传文件", "cp upload download transfer 传输 上传 下载", "bupt cp --help",
		jumpSub(tabStorage, "transfer"))
	if featureEnabled("dataset") {
		add("nav/dataset", "存储资源", "公共数据集", "查看学校预置公共数据集与访问路径", "dataset 数据集", "bupt compute dataset",
			jumpSub(tabStorage, "dataset"))
	}
	add("nav/storage-quota", "存储资源", "存储配额", "查看云端网盘与服务器块存储已用量及上限", "storage quota 存储 配额", "bupt compute quota",
		jumpSub(tabStorage, "quota"))

	add("nav/usage", "账单", "账单总览", "查看大模型积分余额、近期消耗与服务器概况", "usage billing balance 余额 账单 费用 积分", "bupt usage",
		jumpSub(tabUsage, "overview"))
	add("nav/api-usage", "账单", "大模型明细", "查看大模型每日 Token 走势与按模型消耗", "api usage token 大模型 明细", "bupt api usage",
		jumpSub(tabUsage, "api"))
	if featureEnabled("billing") {
		add("nav/compute-billing", "账单", "服务器账单", "查看服务器计费、存储详单与账户流水", "compute billing ledger 裸算力 服务器 账单 流水", "bupt compute usage",
			jumpSub(tabUsage, "compute"))
	}

	add("nav/account", "账户管理", navigation.AccountTitle, "校园登录、项目、公告协议与工具设置", "account login logout topbar 账户 登录 顶栏", "bupt status",
		func() { w.resetTabToRoot(tabAccount) })
	if !w.Cached {
		add("nav/login", "账户管理", "登录学校账号", "扫码或统一身份认证登录", "login sso webvpn 登录 认证", "bupt login",
			func() { w.resetTabToRoot(tabAccount); w.loginMethods() })
	}
	if featureEnabled("projects") {
		add("nav/projects", "账户管理", "我的项目", "查看项目成员、角色和项目资源", "project 项目", "bupt project",
			func() { w.resetTabToRoot(tabAccount); w.computeList("project", "我的项目", "project", 1) })
	}
	add("nav/news", "账户管理", "平台公告", "查看「人人有算力」门户最新公告", "news 公告 动态", "bupt news",
		func() { w.resetTabToRoot(tabAccount); w.portalPage("news", "平台公告", "bupt news", nil) })
	add("nav/features", "账户管理", "服务开放情况", "查看学校已开放的功能模块", "features capabilities 开放", "bupt compute features",
		func() { w.resetTabToRoot(tabAccount); w.computeFeaturesPage() })
	add("nav/topbar", "账户管理", prefsTitle, "自定义顶部状态栏信息与自动核验", "topbar prefs 顶栏 界面 设置", "",
		func() { w.resetTabToRoot(tabAccount); w.topbarSettings() })
	add("nav/help", "账户管理", navigation.HelpTitle, "使用帮助、运行诊断与问题反馈", "help tutorial doctor feedback 帮助 诊断 反馈", "bupt feedback",
		func() { w.resetTabToRoot(tabAccount); w.helpHome() })
	return out
}

func rankPaletteEntries(entries []paletteEntry, rawQuery string) []paletteEntry {
	tokens := strings.Fields(strings.ToLower(strings.TrimSpace(rawQuery)))
	if len(tokens) == 0 {
		return entries
	}
	type scored struct {
		entry paletteEntry
		score int
	}
	var hits []scored
	for _, e := range entries {
		title := strings.ToLower(e.title)
		hay := strings.ToLower(strings.Join([]string{e.category, e.title, e.detail, e.aliases, e.command}, " "))
		total := 0
		matched := true
		for _, tok := range tokens {
			s := matchTokenScore(title, hay, tok)
			if s == 0 {
				matched = false
				break
			}
			total += s
		}
		if matched {
			hits = append(hits, scored{entry: e, score: total})
		}
	}
	slices.SortStableFunc(hits, func(a, b scored) int {
		return cmp.Compare(b.score, a.score)
	})
	out := make([]paletteEntry, len(hits))
	for i, h := range hits {
		out[i] = h.entry
	}
	return out
}

func matchTokenScore(title, haystack, token string) int {
	if strings.HasPrefix(title, token) {
		return 100
	}
	if strings.Contains(title, token) {
		return 70
	}
	if strings.Contains(haystack, token) {
		return 40
	}
	if isSubsequence(haystack, token) {
		return 15
	}
	return 0
}

func isSubsequence(text, needle string) bool {
	nr := []rune(needle)
	if len(nr) == 0 {
		return true
	}
	i := 0
	for _, r := range text {
		if unicode.ToLower(r) == nr[i] {
			i++
			if i == len(nr) {
				return true
			}
		}
	}
	return false
}
