package tui

import (
	"context"
	"fmt"
	"math"
	"math/big"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"bupt.local/cli/internal/client"
	"bupt.local/cli/internal/domain"
	"github.com/rivo/uniseg"
)

func countText(value *int64) string {
	if value == nil {
		return "—"
	}
	s := strconv.FormatInt(*value, 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
func percent(v *float64) string {
	if v == nil {
		return "—"
	}
	if *v > 0 && *v < 0.01 {
		return "<0.01%"
	}
	return strconv.FormatFloat(*v, 'f', 2, 64) + "%"
}
func metricLine(width int, name, amount string) string {
	if uniseg.StringWidth(name)+2+uniseg.StringWidth(amount) > width {
		amount = fit(amount, max(6, width/2))
		name = fit(name, max(1, width-uniseg.StringWidth(amount)-2))
	}
	return name + strings.Repeat(" ", max(1, width-uniseg.StringWidth(amount)-uniseg.StringWidth(name))) + amount
}

// Data records render right-aligned values directly in place and can still open
// full details on narrow terminals when needed.
func (w *workspace) metricRow(key, name, amount, cmd string) row {
	r := link(key, name, amount, cmd, func() { w.textPage(name, cmd, name+"\n"+amount) })
	r.metric = true
	return r
}
func (w *workspace) metricWidth() int { cols, _ := w.screen.Size(); return max(18, cols-6) }

// Summary values are readable in place, including exact counts on narrow terminals.
func (w *workspace) staticMetric(key, name, amount string) []row {
	width := w.metricWidth()
	if uniseg.StringWidth(name)+2+uniseg.StringWidth(amount) <= width {
		return []row{{kind: rowInfo, metric: true, key: key, title: name, detail: amount}}
	}
	rows := w.textContent(name + "  " + amount).rows
	for i := range rows {
		rows[i].kind = rowInfo
		rows[i].key = fmt.Sprintf("%s/%d", key, i)
	}
	rows[0].key = key
	return rows
}

func formatSecondsHuman(secs *big.Int) string {
	if secs == nil || secs.Sign() <= 0 {
		return "0 秒"
	}
	if !secs.IsInt64() {
		return secs.String() + " 秒"
	}
	total := secs.Int64()
	h := total / 3600
	m := (total % 3600) / 60
	s := total % 60
	switch {
	case h > 0 && m > 0:
		return fmt.Sprintf("%d 小时 %d 分", h, m)
	case h > 0:
		return fmt.Sprintf("%d 小时", h)
	case m > 0 && s > 0:
		return fmt.Sprintf("%d 分 %d 秒", m, s)
	case m > 0:
		return fmt.Sprintf("%d 分钟", m)
	default:
		return fmt.Sprintf("%d 秒", s)
	}
}

func (w *workspace) leaderboardContent(page domain.PortalContent[domain.PortalLeaderboard], tab *string, embedded bool) content {
	const cmd = "bupt api leaderboard"
	d := page.Data
	v := content{
		fullWidth: true,
		facts:     portalNotes(page.PortalObservation),
	}
	if !embedded {
		tabs := []exampleChoice{{"models", "模型热度榜"}, {"users", "用户用量榜"}}
		v.subTabs = &subTabBar{
			items:    tabs,
			active:   *tab,
			onSelect: func(id string) { *tab = id },
			right:    "←/→ 切换",
		}
	}
	if d.Days > 0 {
		v.facts = append(v.facts, fmt.Sprintf("统计周期：近 %d 天（低频参考榜）", d.Days))
	}
	if embedded {
		modeLabel := "模型热度榜"
		nextLabel := "切换到用户用量榜"
		if *tab == "users" {
			modeLabel = "用户用量榜"
			nextLabel = "切换到模型热度榜"
		}
		v.rows = append(v.rows, link("board-mode", "榜单切换  "+modeLabel, nextLabel, "", func() {
			if *tab == "models" {
				*tab = "users"
			} else {
				*tab = "models"
			}
		}))
	}
	if *tab == "models" {
		v.rows = append(v.rows, row{kind: rowInfo, metric: true, key: "heading", title: "名次  模型", detail: "调用量占比"})
		for i, r := range d.Models {
			v.rows = append(v.rows, row{
				kind:   rowInfo,
				metric: true,
				key:    fmt.Sprintf("model/%d", i),
				title:  fmt.Sprintf("%2d    %s", r.Rank, r.Model),
				detail: percent(r.Share),
			})
		}
		if len(d.Models) == 0 {
			v.rows = append(v.rows, row{kind: rowInfo, key: "empty", title: "暂无模型排行。"})
		}
	} else {
		mine := "暂无数据"
		if m := d.Me; m != nil {
			switch {
			case m.Ranked:
				mine = fmt.Sprintf("第 %d 名 · %s Token", m.Rank, countText(m.Tokens))
			case m.Reason == "beyond_top_100":
				mine = "前 100 名以外"
			default:
				mine = "本期未上榜"
			}
		}
		v.rows = append(v.rows, w.staticMetric("me", "我的位置", mine)...)
		if d.Me != nil && d.Me.Ranked {
			if i := slices.IndexFunc(d.Users, func(r domain.UserRank) bool { return r.Rank == d.Me.Rank }); i >= 0 {
				v.rows = append(v.rows, link("locate", "定位我的排名", "跳到你在榜单中的位置", "", func() { w.current().key = fmt.Sprintf("user/%d", i); w.current().filter = "" }))
			}
		}
		if d.Unlocked {
			v.rows = append(v.rows, navLink("preference", "我的榜单展示方式", "设置匿名、脱敏或实名展示", cmd+" display", w.leaderboardPreference))
		}
		v.rows = append(v.rows, row{kind: rowInfo, metric: true, key: "heading", title: "名次  用户", detail: "Token"})
		for i, r := range d.Users {
			v.rows = append(v.rows, w.metricRow(fmt.Sprintf("user/%d", i), fmt.Sprintf("%2d    %s", r.Rank, r.Label), countText(r.Tokens), cmd))
		}
		if len(d.Users) == 0 {
			v.rows = append(v.rows, row{kind: rowInfo, key: "empty", title: "暂无用户排行。"})
		}
	}
	return v
}

func (w *workspace) leaderboardPage() {
	const cmd = "bupt api leaderboard"
	tab := "models"
	p := queryPage(w, "使用排行榜", cmd, "portal.read", map[string]any{"section": "leaderboard", "cached": w.Cached}, false, func(page domain.PortalContent[domain.PortalLeaderboard]) content {
		return w.leaderboardContent(page, &tab, false)
	})
	p.stepSubView = func(int) {
		if tab == "models" {
			tab = "users"
		} else {
			tab = "models"
		}
	}
	w.push(p)
}

func (w *workspace) leaderboardPreference() {
	const cmd = "bupt api leaderboard display"
	var page *page
	page = queryPage(w, "我的榜单展示方式", cmd, "portal.read", map[string]any{"section": "preference", "cached": w.Cached}, false, func(r domain.PortalContent[domain.LeaderboardPreference]) content {
		d := r.Data
		v := content{facts: portalNotes(r.PortalObservation)}
		for _, m := range []struct{ id, title string }{{"anonymous", "匿名"}, {"partial", "脱敏"}, {"real", "实名"}} {
			opt, published := d.Options[m.id]
			desc := opt.Preview
			if m.id == d.Mode {
				v.rows = append(v.rows, info(m.title, "当前 · "+desc))
				continue
			}
			if w.Cached || published && !opt.Available || m.id != "anonymous" && (!d.Unlocked || !published) {
				v.rows = append(v.rows, info(m.title, "不可选"))
				continue
			}
			args := []string{"api", "leaderboard", "display", "set", m.id}
			v.rows = append(v.rows, link(m.id, m.title, desc, cmdline(args...), func() {
				params := map[string]any{"action": "preference.set", "mode": m.id}
				done := func(map[string]any) { w.fetchPage(page, true); w.notice = "已更新为" + m.title }
				if m.id == "real" {
					w.confirmPortalChange("在榜单显示实名", args, params, page, done, "公开范围  用户用量排行榜")
					return
				}
				w.applyPortalChange(page, params, done)
			}))
		}
		return v
	})
	w.popup(page)
}
func at(series []*int64, i int) *int64 {
	if i < len(series) {
		return series[i]
	}
	return nil
}
func bucketLabel(u domain.PortalUsage, i int) string {
	if i < len(u.Dates) && u.Dates[i] != "" {
		return u.Dates[i]
	}
	return fmt.Sprintf("第%d日", i+1)
}
func combined(a, b *int64) *int64 {
	if a == nil || b == nil || *a > math.MaxInt64-*b {
		return nil
	}
	n := *a + *b
	return &n
}

func periodSum(series []*int64, days int) *int64 {
	if len(series) != days {
		return nil
	}
	var n int64
	for _, v := range series {
		if v == nil || n > math.MaxInt64-*v {
			return nil
		}
		n += *v
	}
	return &n
}

// Use one linear scale for both series. A dot means a known zero and a
// question mark means the school supplied no measurement for that bucket.
func trendLines(u domain.PortalUsage, width int) (string, string, int) {
	n := max(len(u.Input), len(u.Output), len(u.Dates))
	if n == 0 {
		return "", "", 0
	}
	span := (n + width - 1) / width
	buckets := func(series []*int64) []*int64 {
		var out []*int64
		for i := 0; i < n; i += span {
			var sum int64
			valid := true
			for j := i; j < min(i+span, n); j++ {
				v := at(series, j)
				if v == nil {
					valid = false
					break
				}
				if *v < 0 || sum > math.MaxInt64-*v {
					valid = false
					break
				}
				sum += *v
			}
			if valid {
				out = append(out, &sum)
			} else {
				out = append(out, nil)
			}
		}
		return out
	}
	a, b := buckets(u.Input), buckets(u.Output)
	var peak int64
	for _, set := range [][]*int64{a, b} {
		for _, v := range set {
			if v != nil {
				peak = max(peak, *v)
			}
		}
	}
	draw := func(values []*int64) string {
		var s strings.Builder
		levels := []rune("▁▂▃▄▅▆▇█")
		for _, v := range values {
			switch {
			case v == nil:
				s.WriteByte('?')
			case *v <= 0:
				s.WriteRune('·')
			default:
				i := int(math.Ceil(float64(*v)/float64(peak)*8)) - 1
				s.WriteRune(levels[min(7, max(0, i))])
			}
		}
		return s.String()
	}
	return draw(a), draw(b), span
}

// The billing service paginates per verified school account. Keep unknown dates
// visible and separate from the selected period's arithmetic.
func (u *usageScreen) ledgerLoader() func(context.Context) (func() content, error) {
	w := u.w
	section, days, instance := u.section, u.days, u.instance
	return func(ctx context.Context) (func() content, error) {
		window := client.SchoolUsageWindow(time.Now(), days)
		ledger, err := client.ReadComputeLedger(ctx, w.Backend.Call, section, window, instance)
		if err != nil {
			return nil, err
		}
		start, end := window.Start, window.End
		var details, undated []row
		missing := 0
		totals := map[string]*big.Rat{}
		precision := 0
		var runtimeSeconds big.Int
		runtimeKnown := true
		complete := ledger.Complete && len(ledger.Undated) == 0
		count := 0
		for i, bill := range append(ledger.Items, ledger.Undated...) {
			m, date := bill.Source, bill.Date
			dated := date != ""
			if !dated {
				date = "日期待核实"
				missing++
			} else if bill.Category == "bill" || bill.Category == "settled" {
				count++
				if seconds, ok := new(big.Int).SetString(value(m["runningSeconds"]), 10); ok && seconds.Sign() >= 0 {
					runtimeSeconds.Add(&runtimeSeconds, seconds)
				} else {
					runtimeKnown = false
				}
				points, digits := client.BillingPoints(bill.Points)
				if points == nil {
					complete = false
				} else {
					if totals[date] == nil {
						totals[date] = new(big.Rat)
					}
					totals[date].Add(totals[date], points)
					precision = max(precision, digits)
				}
			}
			name := computeValue(m, "appName", "name", "nodeName", "appId", "id")
			lines := recordSummary(m)
			summary := strings.Join(lines, " · ")
			amount := bill.DisplayAmount()
			if bill.Category == "estimate" {
				amount += "（估价）"
			} else if bill.Category == "unsettled" {
				amount += "（未结算）"
			}
			r := link(fmt.Sprintf("bill/%d", i), strings.TrimSpace(date+"  "+name), amount, "bupt compute usage", func() {
				w.local(name, "bupt compute usage", func() content { return w.textContent(strings.Join(lines, "\n")) })
			})
			r.metric = true
			r.aliases = name + " " + computeValue(m, "appId") + " " + summary
			if dated {
				details = append(details, r)
			} else {
				undated = append(undated, r)
			}
		}
		if len(undated) > 0 {
			details = append(details, info("结算日期待核实", ""))
			details = append(details, undated...)
		}
		return func() content {
			v := content{fullWidth: true, subTabs: u.subTabs()}
			opts := []exampleChoice{{"billing", "服务器费用"}, {"billing.storage", "存储详单"}, {"billing.account", "账户管理账单"}, {"billing.history", "账户流水"}}
			if enabled, known := w.report.ComputeFeatures["hpc"]; !known || enabled {
				opts = append(opts, exampleChoice{"billing.hpc", "集群调度账单"})
			}
			if enabled, known := w.report.ComputeFeatures["prepayment"]; !known || enabled {
				opts = append(opts, exampleChoice{"billing.prepayment", "预付费记录"})
			}
			which := ""
			for _, o := range opts {
				if o.id == section {
					which = o.label
				}
			}
			v.rows = append(v.rows,
				u.periodRow(),
				link("category", "账单类型  "+which, "切换服务器费用、存储详单或账户流水", "", func() {
					w.chooseExample("账单类型", opts, section, func(c exampleChoice) {
						if u.section != c.id {
							u.section = c.id
							u.reload()
						}
					})
				}),
			)
			v.facts = []string{fmt.Sprintf("%s 至 %s · %d 条%s（裸算力积分独立扣减）", start, end, len(ledger.Items), which)}
			if ledger.Code != "" {
				v.facts = append(v.facts, "账单范围或金额待核查  "+ledger.Code)
			}
			if ledger.NextPage != 0 {
				v.facts = append(v.facts, fmt.Sprintf("学校分页未读取完整，从第 %d 页待查", ledger.NextPage))
			}
			if instance != "" {
				v.facts = append(v.facts, "筛选服务器 "+string(instance))
			}
			if missing > 0 {
				v.facts = append(v.facts, fmt.Sprintf("另有 %d 条缺少结算日期，单列展示。", missing))
			}
			if count > 0 && (complete || section == "billing") {
				v.rows = append(v.rows, sectionHeader("bill-summary", "裸算力汇总"))
			}
			if count > 0 && complete {
				sum := new(big.Rat)
				for _, d := range orderedKeys(totals) {
					sum.Add(sum, totals[d])
				}
				v.rows = append(v.rows, w.staticMetric("total", "本期计量（裸算力积分）", sum.FloatString(precision)+" 积分")...)
			}
			if count > 0 && section == "billing" {
				elapsed := "账单未提供完整时长"
				if runtimeKnown {
					elapsed = formatSecondsHuman(&runtimeSeconds)
				}
				v.rows = append(v.rows, w.staticMetric("runtime", "已结算运行时长", elapsed)...)
			}
			v.rows = append(v.rows, sectionHeader("bill-records", "账单明细（回车查详情 · / 筛选）"))
			if len(details) == 0 {
				v.rows = append(v.rows, info("本期没有账单记录", ""))
			} else {
				const pageSize = 10
				lastPage := (len(details) - 1) / pageSize
				u.billPage = min(max(0, u.billPage), lastPage)
				page := u.billPage
				if lastPage > 0 {
					v.rows = append(v.rows, info(fmt.Sprintf("第 %d / %d 页", page+1, lastPage+1), ""))
					if page > 0 {
						v.rows = append(v.rows, link("bill-prev", "上一页账单", "", "", func() { u.turnBillPage(page-1, "上一页账单") }))
					}
					if page < lastPage {
						v.rows = append(v.rows, link("bill-next", "下一页账单", "", "", func() { u.turnBillPage(page+1, "下一页账单") }))
					}
				}
				v.rows = append(v.rows, details[page*pageSize:min(len(details), (page+1)*pageSize)]...)
			}
			if enabled, known := w.report.ComputeFeatures["aiModel"]; !known || enabled {
				v.rows = append(v.rows, sectionHeader("bill-extra", "其他账目"), navLink("llm", "算力站独立模型账目", "算力站内模型单独计量", "bupt compute llm", func() {
					list := func(key, title, cmd string) row {
						return navLink(key, title, "", "bupt compute "+cmd, func() { w.computeList(key, title, cmd, 1) })
					}
					w.local("算力站独立模型账目", "bupt compute llm", func() content {
						return content{rows: []row{
							list("llm.account", "账户余额", "llm"), list("llm.model", "站内模型", "llm model"), list("llm.key", "站内调用密钥", "llm key"), list("llm.spend", "消费明细", "llm spend"),
						}}
					})
				}))
			}
			return v
		}, nil
	}
}
func (w *workspace) usageDayRows(u domain.PortalUsage) content {
	v := content{fullWidth: true, empty: "暂无每日记录。"}
	width := w.metricWidth()
	lines := [][4]string{{"日期/序号", "输入", "输出", "合计"}}
	var widths [4]int
	for i := max(len(u.Input), len(u.Output), len(u.Dates)) - 1; i >= 0; i-- {
		in, out := at(u.Input, i), at(u.Output, i)
		lines = append(lines, [4]string{bucketLabel(u, i), countText(in), countText(out), countText(combined(in, out))})
	}
	if len(lines) == 1 {
		return v
	}
	for _, line := range lines {
		for i, cell := range line {
			widths[i] = max(widths[i], uniseg.StringWidth(cell))
		}
	}
	wide := widths[0]+widths[1]+widths[2]+widths[3]+6 <= width
	for i, line := range lines {
		key := fmt.Sprintf("day/%d", i)
		if wide {
			var text strings.Builder
			for col, cell := range line {
				pad := strings.Repeat(" ", widths[col]-uniseg.StringWidth(cell))
				if col == 0 {
					text.WriteString(cell + pad)
				} else {
					text.WriteString("  " + pad + cell)
				}
			}
			v.rows = append(v.rows, row{kind: rowInfo, key: key, title: text.String()})
		} else if i > 0 {
			for j, r := range w.textContent(line[0]).rows {
				r.key = fmt.Sprintf("%s/date/%d", key, j)
				r.aliases = line[0]
				v.rows = append(v.rows, r)
			}
			for col, header := range []string{"输入", "输出", "合计"} {
				cells := w.staticMetric(key+"/"+header, header, line[col+1])
				for j := range cells {
					cells[j].aliases = line[0]
				}
				v.rows = append(v.rows, cells...)
			}
		}
	}
	return v
}
func (w *workspace) usageModelRows(records []domain.ModelConsumption, cmd string) content {
	models := slices.Clone(records)
	sort.SliceStable(models, func(i, j int) bool {
		if models[j].Value == nil {
			return models[i].Value != nil
		}
		return models[i].Value != nil && *models[i].Value > *models[j].Value
	})
	total := float64(0)
	complete := true
	for _, m := range models {
		if m.Value == nil {
			complete = false
		} else {
			total += float64(*m.Value)
		}
	}

	v := content{fullWidth: true, empty: "暂无按模型划分的用量。"}
	for i, m := range models {
		share := "—"
		if complete && total > 0 {
			p := float64(*m.Value) * 100 / total
			share = percent(&p)
		}
		measure := countText(m.Value) + " Token · " + share
		r := link(fmt.Sprintf("model/%d", i), m.Name, measure, cmd, func() {
			w.textPage(m.Name, cmd, "模型  "+m.Name+"\nToken  "+countText(m.Value)+"\nToken 用量占比  "+share)
		})
		r.metric = true
		r.aliases = m.Name
		v.rows = append(v.rows, r)
	}
	return v
}
