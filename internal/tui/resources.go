package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"bupt.local/cli/internal/domain"
)

func (w *workspace) resources() content {
	v := content{}
	v.rows = append(v.rows, navLink("quota", "算力配额", "已用量、上限与提额申请", "bupt compute quota", w.quotas),
		navLink("spec", "机型与报价", "比较 GPU、CPU、内存规格与实时日价", "bupt compute catalog", w.catalog),
		navLink("preset", "常用配置", fmt.Sprintf("%d 个 · 默认 %s", len(w.Config.Presets), label(w.Config.DefaultPreset)), "bupt compute preset ls", w.presets))
	return v
}
func (w *workspace) storageQuotas() {
	var p *page
	show := func(capacity []domain.Capacity) content {
		storageCaps := filterCapacity(capacity, true)
		if len(storageCaps) == 0 {
			storageCaps = capacity
		}
		v := content{facts: []string{"存储资源                   已用 / 上限"}}
		if len(storageCaps) == 0 {
			v.facts = []string{"尚未取得当前账号的存储配额。"}
			if !w.Cached {
				v.rows = append(v.rows, link("retry-quota", "重新查询配额", "从学校读取当前用量和上限", "bupt compute quota", func() { w.fetchPage(p, true) }))
			} else {
				v.empty = "在线打开即可重新查询。"
			}
		}
		for _, m := range storageCaps {
			v.rows = append(v.rows, row{key: m.Scope + "/" + m.Resource, title: m.Resource, detail: m.Amounts() + " · " + m.Scope})
		}
		if !w.Cached {
			v.rows = append(v.rows, link("request", "申请调整存储额度…", "提交存储空间提额申请", "bupt compute quota request", w.quotaRequests))
		}
		return v
	}
	p = queryPage(w, "存储配额", "bupt compute quota", "quota.get", nil, true, func(raw map[string]any) content { return show(domain.CapacityFromQuota(raw)) })
	p.build = func() content { return show(w.report.Capacity) }
	if w.Cached {
		p.load = nil
	}
	w.push(p)
}
func (w *workspace) quotas() {
	var p *page
	show := func(capacity []domain.Capacity) content {
		v := content{facts: []string{"资源                       已用 / 上限"}}
		if len(capacity) == 0 {
			v.facts = []string{"尚未取得当前账号的配额。"}
			if !w.Cached {
				v.rows = append(v.rows, link("retry-quota", "重新查询配额", "从学校读取当前用量和上限", "bupt compute quota", func() { w.fetchPage(p, true) }))
			} else {
				v.empty = "在线打开算力服务可重新查询。"
			}
		}
		for _, m := range capacity {
			v.rows = append(v.rows, row{key: m.Scope + "/" + m.Resource, title: m.Resource, detail: m.Amounts() + " · " + m.Scope})
		}
		if !w.Cached {
			v.rows = append(v.rows, link("request", "申请提高配额…", "选择个人算力或存储额度", "bupt compute quota request", w.quotaRequests))
		}
		return v
	}
	p = queryPage(w, "算力配额", "bupt compute quota", "quota.get", nil, true, func(raw map[string]any) content { return show(domain.CapacityFromQuota(raw)) })
	p.build = func() content { return show(w.report.Capacity) }
	if w.Cached {
		p.load = nil
	}
	w.push(p)
}

func (w *workspace) quotaRequests() {
	w.push(queryPage(w, "选择申请额度", "bupt compute quota", "quota.get", nil, true, func(quotas map[string]any) content {
		v := content{empty: "没有可申请调整的额度。"}
		for _, key := range orderedKeys(quotas) {
			kind, id, ok := strings.Cut(key, ":")
			quota, valid := quotas[key].(map[string]any)
			if !ok || !valid || (kind != "UserQuota" && kind != "UserStorageQuota") {
				continue
			}
			if _, err := strconv.ParseUint(id, 10, 64); err != nil {
				continue
			}
			title, detail := "算力额度", "CPU、GPU、内存和实例数量"
			scope, _ := quota["domain"].(string)
			if kind == "UserStorageQuota" {
				title, detail = "存储额度", "块存储与文件空间"
				scope, _ = quota["storageName"].(string)
			}
			if scope != "" {
				title += " · " + scope
			}
			v.rows = append(v.rows, navLink(key, title, detail, cmdline("compute", "quota", "request", id), func() {
				w.quotaForm(key, title, quota)
			}))
		}
		return v
	}))
}
func (w *workspace) catalog()        { w.templateList(false) }
func (w *workspace) chooseTemplate() { w.templateList(true) }

func (w *workspace) templateList(create bool) {
	title := "机型与报价"
	if create {
		title = "选择服务器机型"
	}
	var p *page
	quotes := map[string]*instanceQuote{}
	live := false
	p = queryPage(w, title, "bupt compute catalog", "resources.overview", map[string]any{"cached": w.Cached}, false, func(result domain.ResourceOverview) content {
		v := content{empty: "此账号暂无可见模板。", facts: slices.Clone(result.Warnings)}
		online := !w.Cached && result.CatalogSource == "live"
		if result.QuotaSource == "live" && len(result.Capacity) > 0 {
			w.report.Capacity = result.Capacity
		}
		caps := result.Capacity
		if len(caps) == 0 {
			caps = w.report.Capacity
		}
		if result.CatalogSource == "unavailable" {
			v.empty = "还没有可用的模板目录。"
		} else if !online {
			v.facts = append(v.facts, "已保存的模板目录 · 完整规格和创建需要在线读取")
		}
		live = online
		if online {
			fresh := "移动光标查日价 · 按 r 刷新"
			if result.CatalogAt != nil && !result.CatalogAt.IsZero() {
				fresh = "已同步 " + result.CatalogAt.Local().Format("15:04:05") + " · 移动光标查日价，r 刷新"
			}
			v.facts = append(v.facts, fresh)
		}
		quotaLine, instanceFull, instTxt := computeQuotaSummary(caps)
		if quotaLine != "" {
			v.facts = append(v.facts, quotaLine)
		}
		if create && online && instanceFull {
			v.facts = append(v.facts, "实例名额已满（"+instTxt+"），回收站旧机也占名额")
			v.rows = append(v.rows,
				sectionHeader("quota-full", "名额已满"),
				navLink("quota-back-instances", "返回我的服务器", "恢复旧机或永久删除腾出名额", "bupt compute instance", w.back),
				navLink("quota-request-up", "申请提额", "提高实例数量上限", "bupt compute quota request", w.quotaRequests),
			)
		}
		for _, pool := range result.Pools {
			if len(pool.Templates) != 0 {
				v.rows = append(v.rows, row{kind: rowSection, key: "pool/" + pool.ID, title: pool.Name})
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
					switch {
					case !online:
						w.textPage(name, cmd, strings.Join([]string{poolName, name, summary, "模板 ID " + string(tmpl.ID)}, "\n"))
					case create:
						w.createFromTemplate(tmpl, poolName, caps)
					default:
						w.specPage(domain.Spec{ID: tmpl.ID, Name: tmpl.Name, Version: tmpl.Version})
					}
				})
				if create && online {
					r.verb = "填写申请"
				}
				v.rows = append(v.rows, r)
			}
		}
		if !create && len(v.rows) == 0 {
			v.facts = append(v.facts, v.empty)
		}
		if !create && len(result.Capacity) > 0 {
			v.rows = append(v.rows, link("quota", "查看我的配额", "已用数量与上限", "bupt compute quota", func() {
				w.picker("我的配额 · 已用 / 上限", func() content {
					view := content{}
					for _, c := range result.Capacity {
						view.rows = append(view.rows, info(c.Resource, c.Amounts()+" · "+c.Scope))
					}
					return view
				})
			}))
		}
		return v
	})
	if !w.Cached {
		var selected string
		generation := -1
		cancelPending := func() {
			if q := quotes[selected]; q != nil {
				select {
				case <-q.ready:
				default:
					q.cancel()
					delete(quotes, selected)
				}
			}
		}
		p.onLeave = cancelPending
		p.onFocus = func(key string) {
			if !live {
				return
			}
			if p.generation != generation {
				cancelPending()
				clear(quotes)
				selected = ""
				generation = p.generation
			}
			id, ok := strings.CutPrefix(key, "spec/")
			if !ok {
				id = ""
			}
			if id == selected {
				return
			}
			cancelPending()
			selected = id
			if id != "" && quotes[id] == nil {
				d := &draft{spec: domain.Spec{ID: domain.ID(id)}}
				w.loadDraftQuote(d)
				quotes[id] = d.quote
			}
		}
	}
	p.createStep = create
	w.push(p)
}
func object(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	var m map[string]any
	if text, ok := v.(string); ok {
		d := json.NewDecoder(strings.NewReader(text))
		d.UseNumber()
		_ = d.Decode(&m)
	}
	return m
}

type specGroup struct {
	NodeName    string `json:"nodeName"`
	Role        string `json:"role"`
	Constraints []struct{ Type, Value, Options string }
}

func constraintGroups(v any) map[string]specGroup {
	var b []byte
	if s, ok := v.(string); ok {
		b = []byte(s)
	} else {
		b, _ = json.Marshal(v)
	}
	var groups map[string]specGroup
	if json.Unmarshal(b, &groups) != nil {
		return nil
	}
	return groups
}
func constraintRows(v any) []row {
	schema := parseSpecSchema(domain.Spec{Options: map[string]any{"resourceConstraints": v}})
	if schema.HasGroups && !schema.MultiGroup {
		var rows []row
		for i, b := range schema.Bundles {
			detail := b.Label
			if b.IsDefault {
				detail += "（模板默认）"
			}
			rows = append(rows, info(fmt.Sprintf("可选档位 %d", i+1), detail))
		}
		for _, ch := range schema.Choices {
			formatted := make([]string, 0, len(ch.Options))
			for _, o := range ch.Options {
				formatted = append(formatted, formatConstraintValue(ch.Type, o))
			}
			detail := formatConstraintValue(ch.Type, ch.Default) + " · 可选 " + strings.Join(formatted, " / ")
			rows = append(rows, info(ch.Label, detail))
		}
		for _, fx := range schema.Fixed {
			rows = append(rows, info(fx.Label, fx.Value+"（固定）"))
		}
		return rows
	}
	groups := constraintGroups(v)
	var rows []row
	for _, k := range orderedKeys(groups) {
		g := groups[k]
		for _, f := range g.Constraints {
			detail := formatConstraintValue(f.Type, f.Value)
			if opts := splitConstraintOptions(f.Options); len(opts) > 0 {
				formatted := make([]string, 0, len(opts))
				for _, o := range opts {
					formatted = append(formatted, formatConstraintValue(f.Type, o))
				}
				detail += " · 可选 " + strings.Join(formatted, " / ")
			}
			name := constraintFieldLabel(f.Type)
			if len(groups) > 1 && g.NodeName != "" {
				name = g.NodeName + " " + name
			}
			rows = append(rows, row{kind: rowInfo, key: k + "/" + f.Type, title: name, detail: detail})
		}
	}
	return rows
}
func (w *workspace) specPage(s domain.Spec) {
	cmd := cmdline("compute", "catalog", "show", string(s.ID))
	selectedID := s.ID
	quote := &draft{spec: s}
	p := queryPage(w, s.Name, cmd, "spec.show", map[string]any{"target": s.ID}, true, func(s domain.Spec) content {
		if s.ID != selectedID {
			return content{empty: "模板已变更，请返回资源目录重新选择。"}
		}
		v := content{facts: []string{strings.TrimSpace(s.Name+" "+s.Version) + "   ·   " + value(s.Options["poolDisplayName"]), resourceSummary(object(s.Options["resourceSummary"]))}}
		if quote.quote != nil {
			v.facts = append(v.facts, quote.quote.label())
		}
		v.rows = append(v.rows, sectionHeader("spec-info", "规格与可选档位"))
		v.rows = append(v.rows, constraintRows(s.Options["resourceConstraints"])...)
		if imgs := templateImages(s.Options); len(imgs) > 0 {
			v.rows = append(v.rows, info("预装镜像", strings.Join(imgs, "、")))
		}
		if d := seconds(s.Options["expDuration"]); d != "" {
			v.rows = append(v.rows, info("平台默认时长", d))
		}
		v.rows = append(v.rows, info("模板 ID", string(s.ID)))
		v.rows = append(v.rows,
			sectionHeader("spec-actions", "操作"),
			primaryLink("create", "用此机型新建服务器", "选规格档位与时长", cmdline("instance", "create", "NAME", "--spec-id", string(s.ID)), func() { w.createForm(s, nil) }),
			navLink("estimate-pick", "按档位查日价", "切换各档位实时比价", cmdline("compute", "catalog", "estimate", "--spec-id", string(s.ID)), func() { w.specEstimatePicker(s) }),
			link("estimate", "刷新日价", "", cmdline("compute", "catalog", "estimate", "--spec-id", string(s.ID)), func() { w.loadDraftQuote(quote) }),
			w.contextAction("保存为常用配置", "下次开卡直接复用", []string{"compute", "preset", "set"}, "--spec-id="+string(s.ID)),
		)
		if s.Description != "" {
			v.rows = append(v.rows, navLink("desc", "查看机型说明", s.Description, cmd, func() { w.textPage("模板说明", cmd, s.Description) }))
		}
		return v
	})
	w.push(p)
	w.attachDraftQuote(p, quote)
}
func seconds(v any) string {
	d, e := time.ParseDuration(value(v) + "s")
	if e != nil {
		return ""
	}
	return d.String()
}
func (d *draft) estimateRequest() (map[string]any, []string) {
	params := map[string]any{"spec_id": d.spec.ID}
	args := []string{"compute", "catalog", "estimate", "--spec-id", string(d.spec.ID)}
	if d.preset != nil {
		params["preset"] = d.preset.Name
		params["preset_snapshot"] = *d.preset
		args = []string{"compute", "catalog", "estimate", "--preset", d.preset.Name}
	}
	if len(d.resources) > 0 {
		params["resources"] = maps.Clone(d.resources)
		for _, k := range orderedKeys(d.resources) {
			args = append(args, "--"+k, d.resources[k])
		}
	}
	return params, args
}

func dailyRate(data map[string]any) string {
	raw := value(data["points_per_day"])
	n, err := strconv.ParseFloat(raw, 64)
	if err != nil || n < 0 || math.IsNaN(n) || math.IsInf(n, 0) {
		return ""
	}
	return raw
}

func formatDailyRate(rate string) string {
	rate = strings.TrimSpace(rate)
	if rate == "" {
		return ""
	}
	if n, err := strconv.ParseFloat(rate, 64); err == nil && n == 0 {
		return rate + " 积分/天（平台免费）"
	}
	return rate + " 积分/天"
}

// All readers of one resource selection share its read-only quote, including
// the confirmation screen. The response is immutable once ready is closed.
type instanceQuote struct {
	ready  chan struct{}
	cancel context.CancelFunc
	rate   string
}

func (q *instanceQuote) label() string {
	select {
	case <-q.ready:
		if q.rate != "" {
			return "学校估价  " + formatDailyRate(q.rate)
		}
		return "学校估价暂不可用，实际费用以学校账单为准。"
	default:
		return "正在查询当前配置的学校估价…"
	}
}

func (w *workspace) attachDraftQuote(p *page, d *draft) {
	if w.Cached || d.instance != nil {
		return
	}
	w.loadDraftQuote(d)
	p.priceDraft = d
}

func (w *workspace) loadDraftQuote(d *draft) {
	if w.Cached || d.instance != nil {
		return
	}
	if d.quote != nil {
		d.quote.cancel()
	}
	params, _ := d.estimateRequest()
	ctx, cancel := context.WithTimeout(w.ctx, w.Timeout)
	q := &instanceQuote{ready: make(chan struct{}), cancel: cancel}
	d.quote = q
	go func() {
		defer cancel()
		var raw json.RawMessage
		if err := w.Backend.Call(ctx, "spec.estimate", params, &raw); err == nil {
			if data, err := readComputeJSON(raw); err == nil {
				q.rate = dailyRate(object(data))
			}
		}
		close(q.ready)
		w.post(w.ctx, func() {}) // Repaint the form if the user is still viewing it.
	}()
}

func (w *workspace) estimate(d *draft) {
	params, args := d.estimateRequest()
	w.push(queryPage(w, "学校估价", cmdline(args...), "spec.estimate", params, true, func(raw json.RawMessage) content {
		result, err := readComputeJSON(raw)
		if err != nil || object(result) == nil {
			return content{empty: "学校尚未返回可读的估价。"}
		}
		data := object(result)
		v := content{empty: "学校尚未返回估价。"}
		for _, k := range orderedKeys(data) {
			name, val := k, value(data[k])
			if k == "points_per_day" {
				name = "日价"
				val = formatDailyRate(dailyRate(data))
				if val == "" {
					val = "待学校确认"
				}
			}
			v.rows = append(v.rows, info(name, val))
		}
		return v
	}))
}
func (w *workspace) refreshPresets() {
	if w.ReloadPresets == nil {
		return
	}
	fresh, err := w.ReloadPresets()
	if err != nil {
		w.notice = "读取预设失败 · " + err.Error()
		return
	}
	current := *w.Config
	current.Presets = fresh.Presets
	current.DefaultPreset = fresh.DefaultPreset
	w.Config = &current
}

func (w *workspace) presets() {
	w.local("常用配置", "bupt compute preset ls", func() content {
		v := content{empty: "还没有常用配置。可用 bupt compute preset set NAME --from INSTANCE 保存。"}
		if !w.Cached {
			v.rows = append(v.rows, w.contextAction("新建常用配置", "选择机型或现有服务器作为来源", []string{"compute", "preset", "set"}))
		}
		for _, name := range orderedKeys(w.Config.Presets) {
			presetName := name
			p := w.Config.Presets[presetName]
			title := presetName
			if presetName == w.Config.DefaultPreset {
				title += " · 默认"
			}
			v.rows = append(v.rows, navLink(presetName, title, policyText(p.Policy), cmdline("compute", "preset", "show", presetName), func() {
				w.presetDetailPage(presetName)
			}))
		}
		return v
	})
	w.refreshPresets()
}

func (w *workspace) presetDetailPage(name string) {
	w.local(name, cmdline("compute", "preset", "show", name), func() content {
		p, exists := w.Config.Presets[name]
		if !exists {
			return content{empty: "此常用配置已移除。"}
		}
		c := content{facts: []string{"机型模板 " + string(p.SpecID), policyText(p.Policy)}}
		c.rows = append(c.rows, sectionHeader("preset-info", "配置详情"), info("机型模板", string(p.SpecID)), info("托管策略", policyText(p.Policy)))
		for _, group := range orderedKeys(p.Constraints) {
			b, _ := json.Marshal(p.Constraints[group])
			var fields []struct{ Type, Value string }
			if json.Unmarshal(b, &fields) == nil {
				for _, f := range fields {
					c.rows = append(c.rows, info(f.Type, f.Value))
				}
			}
		}
		if !w.Cached {
			c.rows = append(c.rows,
				sectionHeader("preset-actions", "配置操作"),
				primaryLink("create", "按此配置新建服务器…", "预览日价后提交", cmdline("instance", "create", "NAME", "--preset", name), func() { w.createForm(domain.Spec{ID: p.SpecID}, &p) }),
				link("estimate", "查询日价估算", "读取该配置的实时日价", cmdline("compute", "catalog", "estimate", "--preset", name), func() { w.estimate(&draft{spec: domain.Spec{ID: p.SpecID}, preset: &p}) }),
				w.contextAction("修改配置", "调整规格与到期策略", []string{"compute", "preset", "set"}, name),
			)
			if w.Config.DefaultPreset == name {
				unset := link("action/compute/preset/use", "取消设为默认", "新建服务器时不再自动带入此配置", cmdline("compute", "preset", "use", "-"), func() {
					w.reviewForm(formRequest{method: "preset.use", params: map[string]any{"target": "-"}, command: []string{"compute", "preset", "use", "-"}}, true, "取消默认配置", "原默认配置  "+name, "取消后，新建服务器将使用系统默认策略。")
				})
				c.rows = append(c.rows, unset)
			} else {
				setDef := link("action/compute/preset/use", "设为默认配置", "新建服务器优先使用此配置", cmdline("compute", "preset", "use", name), func() {
					w.reviewForm(formRequest{method: "preset.use", params: map[string]any{"target": name}, command: []string{"compute", "preset", "use", name}}, true, "设为默认配置", "配置名称  "+name, "设置后，新建服务器将优先带入此配置。")
				})
				rmRow := dangerLink("action/compute/preset/rm", "删除此配置", "从本机配置文件中移除", cmdline("compute", "preset", "rm", name), func() {
					w.reviewForm(formRequest{method: "preset.rm", params: map[string]any{"target": name}, command: []string{"compute", "preset", "rm", name}}, true, "删除常用配置", "配置名称  "+name, "将从本机配置文件中删除此常用配置（不影响已有服务器）。")
				})
				c.rows = append(c.rows, setDef, rmRow)
			}
		}
		return c
	})
}
func policyText(p domain.RunPolicy) string {
	limit := p.MaxRuntime
	if !p.Until.IsZero() {
		limit = moment(p.Until)
	}
	if limit == "" {
		limit = "待指定"
	}
	return limit + " · " + label(p.Cleanup) + " · 自动续期 " + yes(p.AutoRenew)
}

func newestFirst(runs []domain.Run) []domain.Run {
	ordered := slices.Clone(runs)
	slices.SortStableFunc(ordered, func(a, b domain.Run) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return ordered
}
