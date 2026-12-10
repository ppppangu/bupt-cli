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
	"github.com/google/uuid"
)

func (w *workspace) objectPage(title, cmd string, obj any) {
	raw, _ := json.MarshalIndent(obj, "", "  ")
	w.textPage(title, cmd, string(raw))
}
func ntext(n *float64) string {
	if n == nil {
		return "—"
	}
	return strconv.FormatFloat(*n, 'f', -1, 64)
}
func (w *workspace) apiHome() {
	if len(w.tabs) > 0 {
		w.switchTab(tabAPI)
		return
	}
	w.push(w.newAPIRootPage())
}
func (w *workspace) portalPage(section, title, cmd string, extra map[string]any) {
	if section == "guide" {
		w.integrationExamples(nil)
		return
	}
	switch section {
	case "account":
		w.accountDetailPage()
		return
	case "usage":
		days, _ := extra["days"].(int)
		if days == 0 {
			days = 30
		}
		w.usagePage(days)
		return
	case "leaderboard":
		w.leaderboardPage()
		return
	case "preference":
		w.leaderboardPreference()
		return
	case "news":
		w.newsList()
		return
	case "agreement", "news.show":
		w.portalDocument(section, title, cmd, extra)
		return
	}
	params := map[string]any{"section": section, "cached": w.Cached}
	for k, v := range extra {
		params[k] = v
	}
	p := queryPage(w, title, cmd, "portal.read", params, false, func(v domain.PortalPage) content { return w.portalContent(section, cmd, v) })

	if section == "model" {
		w.cataloguePage(p, cmd, params)
	}

	if section == "key" && !w.Cached {
		p.shortcuts = map[rune]string{'n': "new"}
		p.nextKey = "new"
	}
	w.push(p)
}
func (w *workspace) cataloguePage(p *page, cmd string, params map[string]any) {
	task, order := exampleChoice{"", "全部任务"}, exampleChoice{"name", "模型名称"}
	p.load = queryPage(w, p.title, cmd, "portal.read", params, false, func(data domain.PortalPage) content {
		all := data.Models
		if len(all) > 0 {
			w.cachedModels = slices.Clone(all)
		}
		models := slices.Clone(all)
		if task.id != "" {
			models = supportedModels(models, task.id)
		}
		slices.SortStableFunc(models, func(a, b domain.PortalModel) int {
			if order.id != "name" {
				x, y := a.InputPrice, b.InputPrice
				if order.id == "latency" {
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
		v := w.portalContent("model", cmd, data)
		v.rows = append([]row{link("filter-task", "按任务筛选", task.label, "", func() {
			opts := []exampleChoice{{"", "全部任务"}}
			for _, t := range trialTasks {
				if t.kind != "similarity" && len(supportedModels(all, t.kind)) > 0 {
					opts = append(opts, exampleChoice{t.kind, t.title})
				}
			}
			w.chooseExample("按任务筛选", opts, task.id, func(c exampleChoice) { task = c })
		}), link("sort", "排序", order.label, "", func() {
			w.chooseExample("模型排序", []exampleChoice{{"name", "模型名称"}, {"price", "输入价格从低到高"}, {"latency", "延迟从低到高"}}, order.id, func(c exampleChoice) { order = c })
		})}, v.rows...)
		if len(models) == 0 {
			v.rows = append(v.rows, info("模型", "此任务暂无模型"))
		}
		return v
	}).load
}
func (w *workspace) portalContent(section, cmd string, page domain.PortalPage) content {
	v := content{empty: "当前账号没有可显示的记录。", facts: portalNotes(domain.PortalObservation{
		Source: page.Source, ObservedAt: page.ObservedAt, Warnings: page.Warnings,
	})}
	switch section {
	case "model":
		if len(page.Models) > 0 && len(w.cachedModels) == 0 {
			w.cachedModels = slices.Clone(page.Models)
		}
		v.empty = "当前目录没有可见模型。可按 r 重新读取。"
		for _, m := range page.Models {
			capability, health := modelLabels(m)
			fields := []string{capability}
			fields = append(fields, "入 "+ntext(m.InputPrice)+" / 出 "+ntext(m.OutputPrice)+" 积分/百万 Token", health)
			if m.Context != "" {
				fields = append(fields, "上下文 "+m.Context)
			}
			detail := strings.Join(fields, " · ")
			show := cmdline("api", "model", "show", m.ID)
			r := navLink(m.ID, m.ID, detail, show, func() { w.modelDetail(m) })
			r.aliases = m.Name + " " + m.Vendor
			v.rows = append(v.rows, r)
		}
	case "key":
		w.cachedKeys = slices.Clone(page.Keys)
		v.empty = "当前账号还没有 API 密钥。点击「新建 API 密钥」选择授权模型即可创建。"
		if len(page.Keys) > 0 {
			v.rows = append(v.rows, sectionHeader("key-list", fmt.Sprintf("我的 API 密钥（%d 把）", len(page.Keys))))
			for _, k := range page.Keys {
				show := cmdline("api", "key", "show", k.ID)
				v.rows = append(v.rows, navLink(k.ID, cmp.Or(k.Name, k.ID), portalKeySummary(k), show, func() { w.portalKey(k) }))
			}
		} else if !w.Cached {
			v.facts = append(v.facts, "当前还没有 API 密钥，先创建一把即可在代码或对话中使用。")
		}
		if !w.Cached {
			title := "新建 API 密钥"
			if len(page.Keys) == 0 {
				title = "创建第一把 API 密钥"
			}
			v.rows = append(v.rows, sectionHeader("key-actions", "密钥操作"), primaryLink("new", title, "选择授权模型，生成可调用密钥（快捷键 n）", "bupt api key create NAME --model ID", func() {
				listPage := w.current()
				w.keyFormReturning(nil, listPage, func(result map[string]any) {
					if id, _ := result["id"].(string); id != "" {
						listPage.filter, listPage.key = "", id
					}
					w.fetchPage(listPage, true)
				})
			}))
		}
	case "account":
		a := page.Account
		if a == nil {
			v.empty = "门户尚未返回账号信息。"
			break
		}
		idLabel, id := "账号标识", a.SID
		if number := domain.CampusNumber(a.SID); number != "" {
			idLabel, id = "学工号", number
		}
		v.rows = append(v.rows,
			sectionHeader("acc-info", "校园身份"),
			info(idLabel, id), info("姓名", a.Name),
		)
		if a.College != "" {
			v.rows = append(v.rows, info("院系", a.College))
		}
		apiDetail := domain.FormatPoints(a.Balance) + " 积分"
		if a.FreeQuota != nil {
			apiDetail += "（免费额度 " + domain.FormatPoints(a.FreeQuota) + " 积分 · 用于大模型 API 调用）"
		} else {
			apiDetail += "（用于大模型 API 调用）"
		}
		compBal, compAt := w.effectiveComputeBalance()
		compDetail := "暂未读取（进入算力服务器或按 r 刷新）"
		if compBal != nil {
			compDetail = domain.FormatPoints(compBal) + " 积分（用于 GPU/CPU 服务器计费"
			if compAt != "" {
				compDetail += " · 截至 " + compAt
			}
			compDetail += "）"
		}
		v.rows = append(v.rows,
			sectionHeader("acc-points", "两类积分余额（独立账户、不互通）"),
			info("大模型 API 积分", apiDetail),
			info("算力服务器积分", compDetail),
		)
		if a.ConsentRequired && (w.Cached || !w.bar.snapshot.Effective(time.Now()).ConsentRequired) {
			v.rows = append(v.rows, sectionHeader("acc-todo", "待处理"), navLink("agreement", "阅读待确认的服务协议", "", "bupt agreement", func() {
				w.reviewRequiredAgreement(w.current())
			}))
		}
	default:
		for _, k := range orderedKeys(page.Data) {
			data := page.Data[k]
			v.rows = append(v.rows, navLink(k, k, value(data), cmd, func() { w.objectPage(k, cmd, data) }))
		}
	}
	return v
}
func modelLabels(m domain.PortalModel) (string, string) {
	capability := m.Kind
	if t, err := domain.TrialFor(m); err == nil {
		capability = trialTitle(t.Kind)
	}
	health := m.Health
	switch health {
	case "ok":
		health = "正常"
	case "", "unknown":
		health = "待核验"
	}
	return capability, health
}
func (w *workspace) modelDetail(initial domain.PortalModel) {
	id := initial.ID
	cmd := cmdline("api", "model", "show", id)
	createdKey := ""
	expanded := false
	p := &page{title: cmp.Or(initial.Name, id), command: cmd, queryMethod: "portal.read"}
	render := func(m domain.PortalModel) content {
		if m.ID != id {
			return content{empty: "当前目录已没有此模型。"}
		}
		capability, health := modelLabels(m)
		v := content{facts: []string{id}}
		if m.Description != "" {
			v.facts = append(v.facts, m.Description)
		}
		v.rows = append(v.rows,
			sectionHeader("model-info", "模型规格与价格"),
			info("能力", capability),
			info("上下文", label(m.Context)),
			info("输入 / 输出价", ntext(m.InputPrice)+" / "+ntext(m.OutputPrice)+" 积分/百万 Token"),
			info("健康状态", health),
			info("监测范围", label(m.Coverage)),
			info("最近采样", label(m.SampledAt)),
			info("延迟", ntext(m.LatencyMS)+" ms"),
		)
		var actions []row
		if t, err := domain.TrialFor(m); err == nil {
			tryTitle := "开始对话与调试"
			tryDetail := capability + " · 进入多轮流式对话台"
			if t.Kind != "chat" {
				tryTitle = "直接在线调用"
				tryDetail = capability + " · 直接请求网关并查看返回结果"
			}
			tryRow := primaryLink("try", tryTitle, tryDetail, "bupt help api model invoke --all", func() {
				f := w.modelPlayground(m, t)
				if createdKey != "" {
					f.key = createdKey
				}
			})
			tryRow.forward = true
			actions = append(actions, tryRow,
				navLink("guide", "生成接入代码", "带入当前模型与调用密钥", "bupt api guide", func() {
					f := &trialForm{model: m, template: t, input: copyTrial(t.Sample)}
					if stored, ok := w.trialDrafts[w.draftSlot(f)]; ok {
						f = stored.draft.clone()
						f.model = m
						f.template = t
					}
					if createdKey != "" {
						f.key = createdKey
						f.keyName = ""
						f.keyModels = []string{id}
					}
					w.integrationExamples(f)
				}))
		}
		if !w.Cached {
			actions = append(actions, navLink("create", "为此模型创建密钥", "仅授权当前模型，完成后返回", cmdline("api", "key", "create", "NAME", "--model", id), func() {
				w.keyFormReturning([]string{id}, p, func(receipt map[string]any) { createdKey, _ = receipt["id"].(string) })
			}))
		}
		if len(m.History) > 0 {
			actions = append(actions, link("history", "查看历史监测", fmt.Sprintf("%d 个采样时段", len(m.History)), cmd, func() { expanded = !expanded }))
		}
		if len(actions) > 0 {
			v.rows = append(v.rows, sectionHeader("model-actions", "可用操作"))
			v.rows = append(v.rows, actions...)
		}
		if len(m.History) > 0 && expanded {
			v.rows = append(v.rows, link("export-history", "导出监测 JSON", "保存学校返回的采样记录", cmd, func() { raw, _ := json.MarshalIndent(m.History, "", "  "); w.saveSnippet(string(raw)) }))
			for _, sample := range m.History {
				v.rows = append(v.rows, info(portalTime(value(sample["hourStart"])), fmt.Sprintf("%s · 成功 %s / 失败 %s / 缺测 %s", label(value(sample["state"])), label(value(sample["ok"])), label(value(sample["failed"])), label(value(sample["missing"])))))
			}
		}
		return v
	}
	p.build = func() content { return render(initial) }
	p.load = queryPage(w, p.title, cmd, "portal.read", map[string]any{"section": "model", "cached": w.Cached}, false, func(data domain.PortalPage) content {
		for _, m := range data.Models {
			if m.ID == id {
				p.title = cmp.Or(m.Name, id)
				return render(m)
			}
		}
		return content{empty: "当前目录已没有此模型。"}
	}).load
	w.push(p)
}
func portalKeySummary(k domain.PortalKey) string {
	status := label(k.Status)
	switch k.Status {
	case "active":
		status = "已启用"
	case "disabled":
		status = "已停用"
	}
	detail := fmt.Sprintf("%s · %d 个授权模型", status, len(k.Models))
	if k.CreatedAt != "" {
		detail += " · " + portalTime(k.CreatedAt)
	}
	return detail
}

func (w *workspace) portalKey(k domain.PortalKey) {
	listPage := w.current()
	show := cmdline("api", "key", "show", k.ID)
	id := k.ID
	p := &page{title: cmp.Or(k.Name, id), command: show, queryMethod: "portal.read"}
	p.build = func() content {
		usage := "当前控制器未保管完整密钥（网页端创建的密钥无法直接复制，请在工作台新建一把）"
		if k.Stored {
			usage = "已保存在当前控制器（可直接复制或导出）"
			if k.Status == "active" && len(k.Models) > 0 {
				usage += " · 可用于授权模型"
			}
		}
		v := content{facts: []string{portalKeySummary(k)}, rows: []row{
			sectionHeader("key-info", "密钥信息"),
			info("密钥编号（Key ID）", k.ID), info("累计用量（积分）", domain.FormatPoints(k.Used)), info("密钥保管", usage),
		}}
		if k.CreatedAt != "" {
			v.rows = append(v.rows, info("创建时间", portalTime(k.CreatedAt)))
		}
		var actions []row
		if !w.Cached && k.Stored {
			copyRow := withHotkey(primaryLink("copy-key", "复制 API 密钥", "直接复制到剪贴板，供程序或客户端使用（切勿提交到 Git）", cmdline("api", "key", "export", k.ID, "--file", "-"), func() {
				w.copyStoredKey(k)
			}), 'c')
			copyRow.verb = "复制"
			revealRow := navLink("reveal-key", "查看完整密钥", "临时弹窗明文查看与复制（关闭即隐藏）", cmdline("api", "key", "export", k.ID, "--file", "-"), func() {
				w.revealStoredKey(k)
			})
			revealRow.verb = "查看"
			actions = append(actions, copyRow, revealRow)
		}
		if len(k.Models) > 0 {
			actions = append(actions, navLink("models", "查看授权模型", "模型 ID、价格和状态", "bupt api model", func() {
				p := queryPage(w, "授权模型", "bupt api model", "portal.read", map[string]any{"section": "model", "cached": w.Cached}, false, func(page domain.PortalPage) content {
					page.Models = slices.DeleteFunc(slices.Clone(page.Models), func(m domain.PortalModel) bool { return !slices.Contains(k.Models, m.ID) })
					models := w.portalContent("model", "bupt api model", page)
					for _, id := range k.Models {
						if !slices.ContainsFunc(page.Models, func(m domain.PortalModel) bool { return m.ID == id }) {
							models.rows = append(models.rows, info(id, "已授权，当前目录未列出"))
						}
					}
					return models
				})
				p.readNavigation = func() content { return w.textContent(strings.Join(k.Models, "\n")) }
				w.push(p)
			}))
		}
		if !w.Cached {
			if k.Stored {
				actions = append(actions, link("export", "导出密钥到私有文件…", "保存到本机新文件（0600 权限）", cmdline("api", "key", "export", k.ID, "--file", "FILE"), func() {
					w.edit("新文件路径", "", func(path string) error {
						if strings.TrimSpace(path) == "" || path == "-" {
							return fmt.Errorf("请输入新文件路径")
						}
						w.terminalReview("导出 API Key", path, []string{"api", "key", "export", k.ID, "--file", path}, TerminalAction{Name: "api key export", Args: []string{k.ID}, Options: map[string]string{"file": path}})
						return nil
					})
				}))
			}
			for _, op := range []struct {
				id, title, effect string
				danger            bool
			}{
				{"enable", "启用密钥", "立即恢复此密钥的模型调用权限", false},
				{"disable", "停用密钥", "立即暂停调用，后续可重新启用", false},
				{"delete", "删除密钥…", "永久删除此密钥（需二次确认）", true},
			} {
				if op.id == "enable" && k.Status == "active" || op.id == "disable" && k.Status == "disabled" {
					continue
				}
				args := []string{"api", "key", op.id, k.ID}
				p := map[string]any{"action": "key." + op.id, "target": k.ID}
				if op.id == "delete" {
					args = append(args, "--confirm", k.ID)
					p["confirm"] = k.ID
				}
				makeRow := link
				if op.danger {
					makeRow = dangerLink
				}
				actions = append(actions, makeRow(op.id, op.title, op.effect, cmdline(args...), func() {
					if op.id == "delete" {
						w.confirmPortalChange("删除 "+k.Name, args, p, listPage, func(map[string]any) { w.fetchPage(listPage, true) })
						return
					}
					detail := w.current()
					w.applyPortalChange(detail, p, func(map[string]any) {
						if op.id == "enable" {
							k.Status = "active"
						} else {
							k.Status = "disabled"
						}
						listPage.stale = true
						w.notice = "已" + strings.TrimSuffix(op.title, "密钥") + "密钥"
					})
				}))
			}
		}
		if len(actions) > 0 {
			v.rows = append(v.rows, sectionHeader("key-ops", "密钥操作"))
			v.rows = append(v.rows, actions...)
		}
		return v
	}
	draw := p.build
	p.load = func(ctx context.Context) (func() content, error) {
		data, e := w.readTrialPage(ctx, "key")
		if e != nil {
			return nil, e
		}
		for _, fresh := range data.Keys {
			if fresh.ID == id {
				applied := false
				return func() content {
					if !applied {
						k = fresh
						p.title = cmp.Or(k.Name, id)
						applied = true
					}
					return draw()
				}, nil
			}
		}
		return func() content { return content{empty: "这把密钥已不在当前账号的列表中。"} }, nil
	}
	w.push(p)
}
func (w *workspace) keyFormReturning(initial []string, returnTo *page, done func(map[string]any)) {
	selected := slices.Clone(initial)
	name := ""
	fixedScope := len(initial) == 1
	var models []domain.PortalModel
	var form *page
	var submit func()
	submit = func() {
		if strings.TrimSpace(name) == "" {
			form.filter, form.key = "", "name"
			w.edit("用途名称", name, func(v string) error {
				v = strings.TrimSpace(v)
				if v == "" {
					return fmt.Errorf("请先填写用途名称，例如课程实验")
				}
				name = v
				if len(selected) > 0 {
					submit()
				} else if !fixedScope && len(models) > 0 {
					form.key = models[0].ID
				}
				return nil
			})
			w.notice = "请先填写用途名称，例如课程实验"
			return
		}
		if len(selected) == 0 {
			w.notice = "请先按 Space 勾选至少一个授权模型"
			return
		}
		for _, id := range selected {
			if !slices.ContainsFunc(models, func(m domain.PortalModel) bool { return m.ID == id }) {
				w.notice = "授权范围中有模型已离开目录，请返回重新选择。"
				return
			}
		}
		args := []string{"api", "key", "create", name}
		for _, id := range selected {
			args = append(args, "--model", id)
		}
		w.confirmPortalChange("创建调用密钥", args, map[string]any{"action": "key.create", "name": name, "models": slices.Clone(selected)}, returnTo, done, "用途  "+name, "授权模型  "+strings.Join(selected, "、"), "完整密钥将保存在当前控制器。")
	}
	form = queryPage(w, "创建调用密钥", "bupt api key create NAME --model ID", "portal.read", map[string]any{"section": "model"}, true, func(p domain.PortalPage) content {
		// Launching from a model pins that scope and returns to the calling page.
		models = p.Models
		v := content{}
		if len(p.Models) == 0 {
			v.empty = "当前目录没有可授权的模型。按 r 重新读取。"
			return v
		}
		if fixedScope {
			if !slices.ContainsFunc(p.Models, func(m domain.PortalModel) bool { return m.ID == initial[0] }) {
				v.empty = "该模型已不在当前目录。请返回选择其他模型。"
				return v
			}
			v.facts = append(v.facts, "授权模型  "+initial[0]+" · 创建后返回「"+returnTo.title+"」")
		} else {
			v.facts = append(v.facts, fmt.Sprintf("已选 %d 个模型（Space 勾选 · Enter 提交）", len(selected)))
		}
		nameDetail := cmp.Or(name, "必填，例如课程实验")
		nameRow := link("name", "用途名称", nameDetail, "", func() {
			w.edit("用途名称", name, func(v string) error {
				v = strings.TrimSpace(v)
				if v == "" {
					return fmt.Errorf("请填写用途名称，例如课程实验")
				}
				name = v
				if fixedScope || len(selected) > 0 {
					submit()
				} else if len(models) > 0 {
					form.key = models[0].ID
				}
				return nil
			})
		})
		nameRow.verb = "编辑"
		if fixedScope {
			nameRow.verb = "输入并提交"
		}
		v.rows = append(v.rows, nameRow)
		if !fixedScope {
			for _, m := range p.Models {
				id := m.ID
				mark := "□ "
				if slices.Contains(selected, id) {
					mark = "■ "
				}
				option := link(id, mark+id, m.Name, "", submit)
				option.toggle = func() {
					if n := slices.Index(selected, id); n >= 0 {
						selected = slices.Delete(selected, n, n+1)
					} else {
						selected = append(selected, id)
					}
				}
				option.verb = "提交"
				v.rows = append(v.rows, option)
			}
		}
		return v
	})
	form.onSubmit = submit
	form.dirty = func() bool { return strings.TrimSpace(name) != "" || !slices.Equal(selected, initial) }
	w.popup(form)
}
func (w *workspace) confirmPortalChange(title string, args []string, params map[string]any, returnTo *page, done func(map[string]any), summary ...string) {
	if w.Cached {
		return
	}
	params["idempotency_key"] = uuid.NewString()
	cmd := cmdline(args...)
	switch params["action"] {
	case "key.enable":
		summary = append(summary, "启用后，持有这把 Key 的程序可以调用授权模型。")
	case "key.disable":
		summary = append(summary, "停用后，使用这把 Key 的调用将被拒绝。以后可以重新启用。")
	case "key.delete":
		summary = append(summary, "这把 Key 将被永久删除。使用它的程序需要换用其他 Key。")
	}
	asOverlay := len(w.pages) > 0 && w.current().overlay
	confirmPage := &page{
		title:   "核对" + title,
		command: cmd,
		overlay: asOverlay,
		nextKey: "submit",
		build: func() content {
			makeSubmit := primaryLink
			if params["action"] == "key.delete" {
				makeSubmit = dangerLink
			}
			submit := makeSubmit("submit", "确认"+title, "", cmd, func() {
				p := w.current()
				w.applyPortalChange(p, params, func(result map[string]any) {
					for len(w.pages) > 1 && w.current() != returnTo {
						w.back()
					}
					if params["action"] == "key.create" {
						id, _ := result["id"].(string)
						if item := object(result["item"]); id != "" && item["id"] == id && item["stored_in_controller"] == true {
							returnTo.newKeyID = id
						}
					}
					done(result)
					w.notice = "已完成 · " + title
				})
			})
			submit.verb = "确认"
			backRow := link("back", "返回", "", "", w.back)
			rows := []row{submit, backRow}
			if params["action"] == "key.delete" {
				rows = []row{backRow, submit}
			}
			return content{facts: summary, rows: rows}
		},
	}
	w.push(confirmPage)
}

func (w *workspace) applyPortalChange(p *page, params map[string]any, done func(map[string]any)) {
	if w.Cached || p.submitting {
		return
	}
	if params["idempotency_key"] == nil {
		params["idempotency_key"] = uuid.NewString()
	}
	p.submitting = true
	go func() {
		ctx, cancel := context.WithTimeout(w.ctx, w.Timeout)
		defer cancel()
		var result map[string]any
		err := w.Backend.Call(ctx, "portal.change", params, &result)
		w.post(w.ctx, func() {
			p.submitting = false
			if err != nil {
				w.notice = whenError(err)
				return
			}
			done(result)
		})
	}()
}
func (w *workspace) revealCreatedKey(origin *page, id string) {
	// Freshly created keys are exported only on explicit reveal. Plaintext lives
	// in this transient frame and is never copied into status, help or a command.
	var p *page
	p = queryPage(w, "新密钥 · 关闭后隐藏", "", "portal.export", map[string]any{"target": id}, true, func(data map[string]string) content {
		secret := data["secret"]
		if secret == "" {
			return content{empty: "控制器没有返回完整密钥。"}
		}
		origin.newKeyID = ""
		p.load = nil
		cols, _ := w.screen.Size()
		lines := panelPreview([]string{secret}, min(76, cols-2)-4, 100)
		return content{facts: lines, rows: []row{link("copy", "复制密钥", "", "", func() { w.copyToClipboard(secret); w.notice = "已向终端请求复制密钥" }), link("done", "完成", "", "", w.back)}}
	})
	w.popup(p)
}

func (w *workspace) copyStoredKey(k domain.PortalKey) {
	if w.Cached {
		w.notice = "离线缓存模式无法读取完整密钥"
		return
	}
	if !k.Stored {
		w.notice = "当前控制器未保管该密钥完整值（网页端创建的密钥无法直接复制）"
		return
	}
	w.notice = "正在读取密钥…"
	backend := w.Backend
	timeout := w.Timeout
	id, name := k.ID, cmp.Or(k.Name, k.ID)
	go func() {
		ctx, cancel := context.WithTimeout(w.ctx, timeout)
		defer cancel()
		var data map[string]string
		err := backend.Call(ctx, "portal.export", map[string]any{"target": id}, &data)
		w.post(w.ctx, func() {
			if err != nil {
				w.notice = "复制密钥失败：" + err.Error()
				return
			}
			secret := data["secret"]
			if secret == "" {
				w.notice = "控制器未返回完整密钥"
				return
			}
			w.copyToClipboard(secret)
			w.notice = fmt.Sprintf("已复制密钥「%s」到剪贴板（切勿粘贴到公开处或提交到 Git）", name)
		})
	}()
}

func (w *workspace) revealStoredKey(k domain.PortalKey) {
	if w.Cached || !k.Stored {
		return
	}
	name := cmp.Or(k.Name, k.ID)
	var p *page
	p = queryPage(w, "完整密钥 · "+name+"（关闭后隐藏）", "", "portal.export", map[string]any{"target": k.ID}, true, func(data map[string]string) content {
		secret := data["secret"]
		if secret == "" {
			return content{empty: "控制器没有返回完整密钥。"}
		}
		p.load = nil
		cols, _ := w.screen.Size()
		lines := panelPreview([]string{secret}, min(76, cols-2)-4, 100)
		copyRow := primaryLink("copy", "复制完整密钥", "复制到剪贴板（切勿提交到 Git）", "", func() {
			w.copyToClipboard(secret)
			w.notice = fmt.Sprintf("已复制密钥「%s」到剪贴板", name)
		})
		copyRow.verb = "复制"
		return content{facts: lines, rows: []row{copyRow, link("done", "关闭", "返回并隐藏明文", "", w.back)}}
	})
	w.popup(p)
}

func (w *workspace) effectiveComputeBalance() (*float64, string) {
	s := w.bar.snapshot.Effective(time.Now())
	if s.Platform == "authenticated" && s.ComputeBalance != nil {
		return s.ComputeBalance, s.ComputeBalanceAt
	}
	if w.report.ComputeBalance != nil {
		return w.report.ComputeBalance, w.report.ComputeBalanceAt
	}
	return nil, ""
}

func parseComputeBalanceFromJSON(raw json.RawMessage) (*float64, string) {
	var doc struct {
		Items []map[string]any `json:"items"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return nil, ""
	}
	for _, item := range doc.Items {
		val, ok := item["balance"]
		if !ok || val == nil {
			continue
		}
		n, err := strconv.ParseFloat(strings.TrimSpace(fmt.Sprint(val)), 64)
		if err != nil {
			continue
		}
		at, _ := item["createdAt"].(string)
		return &n, strings.TrimSpace(at)
	}
	return nil, ""
}

func (w *workspace) accountDetailPage() {
	p := &page{title: "校园账号详情", command: "bupt account", queryMethod: "portal.read"}
	p.load = func(ctx context.Context) (func() content, error) {
		fresh := ctx.Value(manualRefresh{}) == true && !w.Cached
		var data domain.PortalPage
		err := w.Backend.Call(ctx, "portal.read", map[string]any{"section": "account", "cached": w.Cached, "refresh": fresh}, &data)
		if err != nil {
			return nil, err
		}
		var compBal *float64
		var compAt string
		if !w.Cached {
			if enabled, known := w.report.ComputeFeatures["billing"]; !known || enabled {
				var raw json.RawMessage
				bctx, cancel := context.WithTimeout(ctx, 4*time.Second)
				berr := w.Backend.Call(bctx, "compute.read", map[string]any{"section": "billing.history", "page": 1, "limit": 1, "cached": false}, &raw)
				cancel()
				if berr == nil {
					compBal, compAt = parseComputeBalanceFromJSON(raw)
				}
			}
		}
		return func() content {
			if compBal != nil {
				w.report.ComputeBalance = compBal
				w.report.ComputeBalanceAt = compAt
			}
			v := w.portalContent("account", "bupt account", data)
			v.rows = append(v.rows,
				sectionHeader("acc-links", "相关入口"),
				navLink("open-billing", "查看两类积分账单与消费明细", "分别核对大模型 Token 消耗与算力服务器流水", "bupt api usage", func() {
					if len(w.tabs) > 0 {
						w.switchTab(tabUsage)
					} else {
						w.usagePage(7)
					}
				}),
			)
			return v
		}, nil
	}
	w.push(p)
}
