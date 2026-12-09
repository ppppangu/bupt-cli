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
		title:   "全局命令面板（Ctrl+K）",
		overlay: true,
		palette: true,
	}
	p.build = func() content {
		v := content{
			facts: []string{"输入关键词模糊搜索功能、实例、作业或模型，↑↓ 选择，Enter 直达，Esc 关闭"},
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

	// 1. Live instances & quick instance actions
	for _, inst := range w.report.Instances {
		i := inst
		name := cmp.Or(w.instanceName(i), i.Name, string(i.ID))
		sshState := w.instanceSSHState(i)
		add("inst/"+string(i.ID), "实例", name, label(i.State)+" · SSH "+label(sshState)+" · "+string(i.ID),
			i.Name+" "+string(i.ID)+" instance gpu ssh", cmdline("compute", "instance", "show", string(i.ID)),
			func() { w.switchTab(tabCompute); w.instancePage(i.ID) })
		if !w.Cached && (i.State == "running" || sshState == "ready") {
			if sshList := w.sshRows(i, w.report.Routes, ""); len(sshList) > 0 {
				sshAct := sshList[0]
				add("inst-ssh/"+string(i.ID), "连接", "SSH · "+name, sshAct.detail,
					"ssh connect 终端 连接 "+i.Name+" "+string(i.ID), sshAct.command, sshAct.open)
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

	// 2. Runs & background jobs
	for _, run := range newestFirst(w.report.Runs) {
		r := run
		name := cmp.Or(r.JobName, r.Name, r.ID)
		cat := "运行"
		aliases := "run lease 进度 " + r.ID + " " + r.Name
		if r.Kind == "job" {
			cat = "作业"
			aliases = "job 作业 日志 logs " + r.ID + " " + r.JobName + " " + r.Name
		}
		add("run/"+r.ID, cat, name, label(r.State)+" · "+moment(r.CreatedAt), aliases,
			cmdline("compute", "job", "show", r.ID),
			func() { w.switchTab(tabCompute); w.runPage(r.ID) })
	}

	// 3. Cached portal models & keys (populated lazily when portal pages are viewed)
	for _, model := range w.cachedModels {
		m := model
		capLabel, health := modelLabels(m)
		add("model/"+m.ID, "模型", m.ID, cmp.Or(m.Name, capLabel)+" · "+health,
			m.Name+" "+m.Vendor+" "+capLabel+" model 模型", cmdline("api", "model", "show", m.ID),
			func() { w.switchTab(tabAPI); w.modelDetail(m) })
		if t, err := domain.TrialFor(m); err == nil {
			add("trial-model/"+m.ID, "调试", "调试 "+m.ID, capLabel+" · 打开在线调试",
				"trial chat 对话 调试 "+m.Name+" "+m.Vendor, "bupt help api model invoke --all",
				func() { w.switchTab(tabAPI); w.modelPlayground(m, t, w.cachedModels...) })
		}
	}
	for _, key := range w.cachedKeys {
		k := key
		add("key/"+k.ID, "密钥", cmp.Or(k.Name, k.ID), portalKeySummary(k),
			"api key 密钥 "+k.ID+" "+strings.Join(k.Models, " "), cmdline("api", "key", "show", k.ID),
			func() { w.switchTab(tabAPI); w.portalKey(k) })
	}

	// 4. Static workspace & feature commands
	add("nav/trial", "模型", "在线调试", "对话、向量与重排序调试台", "trial chat playground 对话 调试", "bupt help api model invoke --all",
		func() { w.switchTab(tabAPI); w.chooseTrialModel() })
	add("nav/models", "模型", "模型与价格", "查询可用模型与 Token 单价", "model price 价格 模型目录", "bupt api model",
		func() { w.switchTab(tabAPI); w.portalPage("model", "模型与价格", "bupt api model", nil) })
	add("nav/guide", "模型", "代码工作台（在我的程序中调用）", "生成 Python / curl / JSON 示例", "guide code python curl 代码 导出", "bupt api guide",
		func() { w.switchTab(tabAPI); w.integrationExamples(nil) })
	add("nav/keys", "模型", "API 密钥", "查看、启用或停用模型调用密钥", "key apikey 密钥", "bupt api key",
		func() { w.switchTab(tabAPI); w.portalPage("key", "API 密钥", "bupt api key", nil) })
	if !w.Cached {
		add("nav/new-key", "模型", "新建 API Key", "选择授权模型并创建调用密钥", "new create key 新建 密钥", "bupt api key create",
			func() {
				w.switchTab(tabAPI)
				w.keyFormReturning(nil, w.current(), func(map[string]any) {})
			})
	}
	add("nav/leaderboard", "模型", "排行榜", "模型热度榜与用户用量榜", "leaderboard rank 排行", "bupt api leaderboard",
		func() { w.switchTab(tabAPI); w.leaderboardPage() })

	add("nav/instances", "算力", "我的实例", "查看实例状态、SSH 与到期时间", "instance server 实例 服务器", "bupt compute instance",
		func() {
			w.resetTabToRoot(tabCompute)
			if w.current().setComputeSub != nil {
				w.current().setComputeSub("instances")
			}
		})
	add("nav/jobs", "算力", "后台作业与日志", "查看托管作业状态、stdout 与 stderr", "job logs 作业 日志", "bupt compute job ls",
		func() {
			w.resetTabToRoot(tabCompute)
			if w.current().setComputeSub != nil {
				w.current().setComputeSub("jobs")
			}
		})
	if !w.Cached {
		add("nav/create-instance", "算力", "创建实例", "选择模板，核对规格、价格与清理策略", "new create instance 创建 新建 实例 gpu", "bupt compute catalog",
			func() { w.switchTab(tabCompute); w.chooseTemplate() })
	}
	add("nav/catalog", "资源", "资源与价格目录", "浏览资源池、模板规格和实时估价", "catalog spec template 模板 规格 价格", "bupt compute catalog",
		func() { w.switchTab(tabResources); w.catalog() })
	add("nav/quota", "资源", "我的配额", "查看算力与存储上限，申请提额", "quota limit 配额 额度", "bupt compute quota",
		func() { w.switchTab(tabResources); w.quotas() })
	add("nav/presets", "资源", "资源预设", "查看或复用已保存的实例配置", "preset 预设", "bupt compute preset ls",
		func() { w.switchTab(tabResources); w.presets() })
	add("nav/stores", "存储", "平台持久存储", "浏览、上传和下载持久存储文件", "storage store files 存储 文件", "bupt compute storage stores",
		func() { w.switchTab(tabResources); w.stores() })
	add("nav/transfer", "存储", "实例文件传输", "在本机与运行中实例之间传文件", "cp upload download transfer 传输 上传 下载", "bupt cp --help",
		func() { w.switchTab(tabResources); w.transferTargets() })
	if featureEnabled("dataset") {
		add("nav/dataset", "存储", "公共数据集", "查看学校发布的公共数据集", "dataset 数据集", "bupt compute dataset",
			func() { w.switchTab(tabResources); w.computeList("dataset", "公共数据集", "dataset", 1) })
	}
	if featureEnabled("hpc") {
		add("nav/hpc", "工具", "学校调度（HPC 作业与集群）", "查询学校集群、队列和调度作业", "hpc slurm scheduler cluster 调度 集群", "bupt compute job",
			func() { w.switchTab(tabResources); w.computeList("job", "调度作业", "job", 1) })
	}
	if featureEnabled("remoteApp") {
		add("nav/remote", "工具", "远程算力", "浏览远程可租资源与订单", "remote order 远程 订单", "bupt remote",
			func() {
				w.switchTab(tabResources)
				w.computeList("remote.catalog", "可租资源", "remote catalog", 1)
			})
	}
	if featureEnabled("projects") {
		add("nav/projects", "工具", "我的项目", "查看项目成员、角色和项目存储", "project 项目", "bupt project",
			func() { w.switchTab(tabResources); w.computeList("project", "我的项目", "project", 1) })
	}
	add("nav/usage", "账单", "余额与用量总览", "查看模型积分余额与近期用量", "usage billing balance 余额 账单 费用", "bupt api usage",
		func() { w.resetTabToRoot(tabUsage) })
	if featureEnabled("billing") {
		add("nav/compute-billing", "账单", "裸算力账单", "查看实例计费、存储详单与流水", "compute billing ledger 裸算力 账单 流水", "bupt compute usage",
			func() { w.switchTab(tabUsage); w.usageWorkspace(30, true, "") })
	}
	add("nav/account", "账户", navigation.AccountTitle, "学校登录、顶栏设置、协议与 SSH 路由", "account login logout topbar 账户 登录 顶栏", "bupt status",
		func() { w.resetTabToRoot(tabAccount) })
	if !w.Cached {
		add("nav/login", "账户", "登录学校账号", "扫码或统一身份认证登录", "login sso webvpn 登录 认证", "bupt login",
			func() { w.switchTab(tabAccount); w.loginMethods() })
	}
	add("nav/topbar", "账户", prefsTitle, "自定义顶栏显示项与自动核验", "topbar prefs 顶栏 设置", "",
		func() { w.switchTab(tabAccount); w.topbarSettings() })
	add("nav/help", "帮助", navigation.HelpTitle, "教程、诊断报告与问题反馈", "help tutorial doctor feedback 帮助 诊断 反馈", "bupt feedback",
		func() { w.helpHome() })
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
