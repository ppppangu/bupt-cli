package tui

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"bupt.local/cli/internal/client"
	"bupt.local/cli/internal/domain"
	"bupt.local/cli/internal/navigation"
)

var usageViews = []exampleChoice{
	{"overview", "总览"},
	{"api", "大模型明细"},
	{"compute", "服务器账单"},
}

// Views share their loaded period and resource scope, switching via the top
// sub-tab bar ([ / ] or mouse click) without duplicating tabs as list rows.
type usageScreen struct {
	w               *workspace
	page            *page
	days, billPage  int
	view, section   string
	ledger, byModel bool
	instance        domain.ID
}

func (w *workspace) usagePage(days int) { w.usageWorkspace(days, false, "") }

func (w *workspace) buildUsagePage(days int, ledger bool, instance domain.ID) *page {
	p := &page{
		title:     navigation.BillingTitle,
		area:      "usage",
		shortcuts: map[rune]string{'p': "period"},
	}
	u := &usageScreen{w: w, page: p, days: days, ledger: ledger, instance: instance, view: "overview", section: "billing"}
	if ledger {
		u.view = "compute"
	}
	p.setSubView = u.selectView
	p.stepSubView = func(delta int) {
		idx := slices.IndexFunc(usageViews, func(c exampleChoice) bool { return c.id == u.view })
		if idx < 0 {
			idx = 0
		}
		next := (idx + delta + len(usageViews)) % len(usageViews)
		u.selectView(usageViews[next].id)
	}
	u.configure()
	return p
}

func (w *workspace) scopedInstanceBills(i domain.Instance) {
	p := &page{
		title:     i.Name + " · 费用账单",
		area:      "compute",
		shortcuts: map[rune]string{'p': "period"},
	}
	u := &usageScreen{w: w, page: p, days: 30, ledger: true, instance: i.ID, view: "compute", section: "billing"}
	u.configure()
	w.push(p)
}

func (w *workspace) usageWorkspace(days int, ledger bool, instance domain.ID) {
	w.push(w.buildUsagePage(days, ledger, instance))
}

func (u *usageScreen) selectView(id string) {
	if u.view == id {
		return
	}
	oldSource := u.ledger
	u.ledger = id == "compute"
	u.view, u.billPage = id, 0
	u.page.filter, u.page.key, u.page.reading, u.page.scroll = "", "", false, 0
	if oldSource != u.ledger {
		u.reload()
	}
}

func (u *usageScreen) subTabs() *subTabBar {
	if u.instance != "" {
		return nil
	}
	return &subTabBar{
		items:    usageViews,
		active:   u.view,
		onSelect: u.selectView,
		right:    fmt.Sprintf("近 %d 天 · ←/→ 切换", u.days),
	}
}

func (u *usageScreen) periodRow() row {
	return withHotkey(link("period", fmt.Sprintf("统计周期  近 %d 天", u.days), "切换近 7 天、30 天或自定义天数", "", u.pickPeriod), 'p')
}

func (u *usageScreen) controls() content {
	return content{
		fullWidth: true,
		subTabs:   u.subTabs(),
		rows:      []row{u.periodRow()},
	}
}

func (u *usageScreen) pickPeriod() {
	w := u.w
	apply := func(n int) {
		if u.days != n {
			u.days = n
			u.reload()
		}
	}
	selected := strconv.Itoa(u.days)
	if u.days != 7 && u.days != 30 {
		selected = "custom"
	}
	w.chooseExample("选择统计周期", []exampleChoice{{"7", "近 7 天"}, {"30", "近 30 天"}, {"custom", "自定义最近天数（1 至 30 天）"}}, selected, func(c exampleChoice) {
		if c.id == "custom" {
			w.edit("统计最近多少天（1 至 30）", strconv.Itoa(u.days), func(raw string) error {
				n, err := strconv.Atoi(strings.TrimSpace(raw))
				if err != nil || n < 1 || n > 30 {
					return fmt.Errorf("请填写 1 至 30 的整数")
				}
				apply(n)
				return nil
			})
			return
		}
		n, _ := strconv.Atoi(c.id)
		apply(n)
	})
}

func (u *usageScreen) reload() {
	u.page.filter, u.billPage = "", 0
	u.configure()
	u.w.fetchPage(u.page, false)
}

func (u *usageScreen) turnBillPage(page int, label string) {
	p := u.page
	if p.filter != "" && strings.Contains(label, p.filter) {
		u.w.clearFilter(p)
	}
	u.billPage, p.scroll, p.reading = page, 0, false
}

func (u *usageScreen) configure() {
	p, w := u.page, u.w
	p.readNavigation = u.controls
	p.needsSchool = u.ledger
	if u.ledger {
		p.command, p.queryMethod = "bupt compute usage", "compute.read"
		if enabled, known := w.report.ComputeFeatures["billing"]; known && !enabled {
			p.needsSchool = false
			p.load = func(context.Context) (func() content, error) {
				return func() content {
					v := u.controls()
					v.facts = []string{"学校尚未开放服务器账单查询。"}
					return v
				}, nil
			}
		} else {
			p.load = u.ledgerLoader()
		}
		return
	}
	p.command, p.queryMethod = fmt.Sprintf("bupt api usage --days %d", u.days), "portal.read"
	p.load = queryPage(w, p.title, p.command, p.queryMethod, map[string]any{"section": "usage", "days": u.days, "cached": w.Cached}, false, u.portalContent).load
}

func (u *usageScreen) serverBillingSummary() string {
	instances := u.w.report.Instances
	if len(instances) == 0 {
		return "暂无服务器"
	}
	var running, billing, recycle int
	for _, i := range instances {
		if i.State == "running" {
			running++
		}
		if i.Reserved || i.ReserveType == "no" && i.State == "running" {
			billing++
		} else if i.State == "stopped" && !i.Reserved {
			recycle++
		}
	}
	return fmt.Sprintf("运行 %d 台 · 占卡计费 %d 台 · 回收站 %d 台", running, billing, recycle)
}

func (u *usageScreen) portalContent(reply domain.PortalContent[domain.PortalUsage]) content {
	w, data := u.w, reply.Data
	v := content{
		fullWidth: true,
		subTabs:   u.subTabs(),
		facts:     portalNotes(reply.PortalObservation),
	}
	window := client.SchoolUsageWindow(time.Now(), u.days)
	aligned := window.MatchesPortal(data)
	if aligned {
		v.facts = append(v.facts, window.Start+" 至 "+window.End+" · 模型积分与裸算力积分独立扣减、不互通")
	} else {
		v.facts = append(v.facts, "学校门户统计日期未能与账单窗口完全对齐 · 两类积分独立扣减、不互通")
	}

	balance := "—"
	if reply.Account != nil {
		balance = domain.FormatPoints(reply.Account.Balance)
	}
	fee := "门户未提供"
	if data.CostPoints != nil && (data.Available == nil || *data.Available) {
		fee = domain.FormatPoints(data.CostPoints) + " 积分"
	}
	feeLabel := fmt.Sprintf("近 %d 天实扣", u.days)
	if !aligned {
		feeLabel = "门户报告扣费（日期待核对）"
	}

	if u.view == "overview" {
		v.rows = append(v.rows, u.periodRow())
		v.rows = append(v.rows, sectionHeader("bill-api", "大模型积分（API 门户）"))
		v.rows = append(v.rows, w.staticMetric("balance", "模型积分余额", balance+" 积分")...)
		if reply.Account != nil && reply.Account.FreeQuota != nil {
			v.rows = append(v.rows, w.staticMetric("quota", "免费额度", domain.FormatPoints(reply.Account.FreeQuota)+" 积分")...)
		}
		v.rows = append(v.rows, w.staticMetric("fees", feeLabel, fee)...)
		if data.Available != nil && !*data.Available {
			v.rows = append(v.rows, row{kind: rowInfo, key: "unavailable", title: "本期模型用量暂不可用。"})
		} else {
			v.rows = append(v.rows, w.staticMetric("calls", "调用次数", countText(data.Calls))...)
			v.rows = append(v.rows, w.staticMetric("tokens", "Token 用量", countText(data.Tokens))...)
			v.rows = append(v.rows, w.staticMetric("success", "成功率", percent(data.SuccessRate))...)
		}

		v.rows = append(v.rows, sectionHeader("bill-compute", "裸算力积分（算力服务器）"))
		compBal, compAt := w.effectiveComputeBalance()
		compText := "按 → 切至「服务器账单」刷新"
		if compBal != nil {
			compText = domain.FormatPoints(compBal) + " 积分"
			if compAt != "" {
				compText += "（截至 " + compAt + "）"
			}
		}
		v.rows = append(v.rows, w.staticMetric("compute-balance", "算力积分余额", compText)...)
		v.rows = append(v.rows, w.staticMetric("servers", "当前服务器", u.serverBillingSummary())...)
		v.rows = append(v.rows, w.staticMetric("compute-note", "账单核对", "按 → 切至「服务器账单」查扣费与账户流水")...)
		return v
	}

	// u.view == "api": unified Model API billing (controls at top + metrics + trend + breakdown)
	group, by := "按日期", "date"
	if u.byModel {
		group, by = "按模型", "model"
	}
	v.rows = append(v.rows,
		u.periodRow(),
		link("group", "明细分组  "+group, "切换按日期或按模型查看", "", func() {
			w.chooseExample("明细分组", []exampleChoice{{"date", "按日期"}, {"model", "按模型"}}, by, func(c exampleChoice) { u.byModel = c.id == "model"; u.page.filter = "" })
		}),
	)
	v.rows = append(v.rows, sectionHeader("api-summary", "模型积分汇总"))
	v.rows = append(v.rows, w.staticMetric("balance", "模型积分余额", balance+" 积分")...)
	v.rows = append(v.rows, w.staticMetric("fees", feeLabel, fee)...)
	if data.Available != nil && !*data.Available {
		v.rows = append(v.rows, row{kind: rowInfo, key: "unavailable", title: "本期模型用量暂不可用。"})
		return v
	}
	v.rows = append(v.rows,
		w.staticMetric("calls", "调用次数", countText(data.Calls))...,
	)
	v.rows = append(v.rows,
		w.staticMetric("input-total", "输入 Token", countText(periodSum(data.Input, u.days)))...,
	)
	v.rows = append(v.rows,
		w.staticMetric("output-total", "输出 Token", countText(periodSum(data.Output, u.days)))...,
	)
	if in, out, span := trendLines(data, max(1, w.metricWidth()-5)); span > 0 {
		v.rows = append(v.rows,
			sectionHeader("api-trend", fmt.Sprintf("每日 Token 趋势（每格 %d 日 · ? 缺测）", span)),
			row{kind: rowInfo, key: "in", title: "入  " + in},
			row{kind: rowInfo, key: "out", title: "出  " + out},
		)
	}
	v.rows = append(v.rows, sectionHeader("api-detail", "消耗明细（/ 筛选）"))
	var table content
	if u.byModel {
		table = w.usageModelRows(data.Models, u.page.command)
	} else {
		table = w.usageDayRows(data)
	}
	if len(table.rows) == 0 {
		v.rows = append(v.rows, row{kind: rowInfo, key: "empty", title: table.empty})
	} else {
		v.rows = append(v.rows, table.rows...)
	}
	return v
}
