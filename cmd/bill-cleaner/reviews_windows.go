package main

import (
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/internal/review"
)

var categories = append([]model.Category{""}, model.Categories()...)
var categoryText = []string{"全部分类", "餐饮", "购物", "交通", "居住", "娱乐", "医疗", "人情", "其他"}
var kinds = []model.Kind{"", model.Expense, model.Income, model.Transfer, model.Refund}
var kindText = []string{"全部收支", "支出", "收入", "转账", "退款"}
var views = []string{"all_valid", "pending", "duplicate", "low_confidence", "refund", "large", "offsettable", "duplicates", "nearby"}
var sorts = []string{"time_desc", "amount_desc", "amount_asc", "closest"}

func (a *surface) catName(c model.Category) string {
	return a.t(categoryText[max(0, slices.Index(categories, c))])
}
func (a *surface) kindName(k model.Kind) string { return a.t(kindText[max(0, slices.Index(kinds, k))]) }
func (a *surface) channel(s model.Source) string {
	return map[model.Source]string{model.Bank: a.t("银行"), model.WeChat: a.t("微信"), model.Alipay: a.t("支付宝")}[s]
}
func (a *surface) stateOf(t review.Item) string {
	if t.Pair != nil {
		return a.t("已抵消")
	}
	if t.Offset != nil && t.Offset.Type == review.OffsetMerchant {
		return a.t("商户差额")
	}
	if t.Excluded {
		if t.Pending {
			return a.t("排除待核")
		}
		return a.t("已排除")
	}
	if t.Confirmed {
		return a.t("已确认")
	}
	if t.Pending {
		return a.t("待复核")
	}
	if t.Locked {
		return a.t("已锁定")
	}
	return a.t("有效")
}
func (a *workbench) transactions() {
	p, v := a.page, a.filter
	a.reset(a.home)
	a.headingText(a.t("交易复核"))
	a.button(a.t("本地报告"), -596, 20, 108, a.home)
	a.button(a.t("整理规则"), -478, 20, 106, func() { a.rules(a.transactions, nil) })
	a.button(a.t("互转名单"), -362, 20, 106, func() { a.contacts(a.transactions) })
	a.button(a.t("重跑规则"), -246, 20, 106, a.rerun)
	a.button(a.t("导出…"), -130, 20, 106, a.exportPage)
	s := p.PeriodSummary
	a.strong(fmt.Sprintf(a.t("净消费  %s 元     收入  %s 元     净结余  %s 元"), s.NetExpense, s.Income, s.NetBalance), 24, 87, -24)
	a.label(fmt.Sprintf(a.t("支出 %s    退款 %s    转账 %s    源记录 %d    差额 %d    待复核 %d    可抵消 %d"), s.Expense, s.Refund, s.Transfer, s.ValidCount-s.Adjustments, s.Adjustments, p.Pending, p.Counts[engine.Offsettable]), 24, 123, -24, 24)
	a.label(a.t("日期"), 24, 163, 44, 25)
	from := a.edit(v.Get("from"), 70, 158, 120, 32, false)
	a.label(a.t("至"), 196, 163, 20, 25)
	to := a.edit(v.Get("to"), 222, 158, 120, 32, false)
	for i, n := range []int{1, 3, 6} {
		a.button(fmt.Sprintf(a.t("近 %d 月"), n), 352+80*i, 157, 72, func() {
			end, err := time.Parse(time.DateOnly, p.DateBounds.MaxDate)
			if err == nil {
				start := time.Date(end.Year(), end.Month()-time.Month(n), 1, 0, 0, 0, 0, time.UTC)
				last := start.AddDate(0, 1, -1).Day()
				from.set(start.AddDate(0, 0, min(last, end.Day())-1).Format(time.DateOnly))
				to.set(end.Format(time.DateOnly))
			}
		})
	}
	a.label(a.t("大额门槛（元）"), 608, 163, 122, 24)
	minimum := v.Get("min_amount")
	if minimum == "" {
		minimum = "500"
	}
	amount := a.edit(minimum, 736, 158, 105, 32, false)
	idx := slices.Index(views, v.Get("view"))
	if v.Get("reason") != "" {
		idx = slices.Index(views, v.Get("reason"))
	}
	names := []string{a.t("全部明细"), a.t("待复核"), a.t("疑似重复"), a.t("低置信度"), a.t("关联退款"), a.t("大额消费"), a.t("可抵消"), a.t("全部重复项")}
	order := []string{a.t("时间倒序"), a.t("金额降序"), a.t("金额升序")}
	if idx == 8 {
		names = append(names, a.t("近额对照"))
		order = append(order, a.t("差额优先"))
	}
	view := a.combo(names, idx, 24, 205, 148)
	cat := a.combo(categoryText, slices.Index(categories, model.Category(v.Get("category"))), 180, 205, 136)
	kind := a.combo(kindText, slices.Index(kinds, model.Kind(v.Get("kind"))), 324, 205, 108)
	sortBy := a.combo(order, slices.Index(sorts, v.Get("sort")), 440, 205, 113)
	a.label(a.t("搜索"), 562, 210, 58, 25)
	search := a.edit(v.Get("q"), 622, 205, -210, 32, false)
	apply := func() {
		name := views[view.index()]
		q := url.Values{}
		for key, value := range map[string]string{"from": from.text(), "to": to.text(), "kind": string(kinds[kind.index()]), "category": string(categories[cat.index()]), "q": search.text()} {
			if value != "" {
				q.Set(key, value)
			}
		}
		if idx := view.index(); idx >= 2 && idx <= 4 {
			q.Set("reason", name)
			name = "pending"
		}
		q.Set("view", name)
		if name == "large" {
			q.Set("min_amount", amount.text())
		}
		if name == "nearby" {
			q.Set("anchor", v.Get("anchor"))
		}
		if sortBy.index() != 3 || name == "nearby" {
			q.Set("sort", sorts[sortBy.index()])
		}
		a.query(q)
	}
	a.enter[search.h] = apply
	a.button(a.t("筛选"), -198, 204, 80, apply)
	a.button(a.t("重置"), -108, 204, 84, func() { a.query(url.Values{"view": {"all_valid"}}) })
	list := a.table([]string{"交易时间", "交易对方", "金额（元）", "收支", "分类", "状态", "来源", "账户 / 卡尾", "金额差", "摘要"}, []int{170, 156, 130, 92, 130, 137, 88, 152, 108, 225}, 24, 253, -24, -144, true)
	selected := 0
	for i, t := range p.Items {
		if t.ID == a.selectedID {
			selected = i
		}
		if t.Offset != nil {
			t.Difference = t.Offset.Difference
		}
		list.row(i, t.Time, t.Merchant, t.Amount, a.kindName(t.Kind), a.catName(t.Category), a.stateOf(t), a.channel(t.Source), a.language.Badge(t.Badge, t.AccountLabel), t.Difference, t.Description)
	}
	if len(p.Items) > 0 {
		list.selectRow(selected)
	}
	show := func() {
		if rows := list.selected(); len(rows) == 1 {
			a.selectedID = p.Items[rows[0]].ID
			a.detail(p.Items[rows[0]])
		} else {
			a.status.set(a.t("请先选择一笔交易。"))
		}
	}
	a.enter[list.h] = show
	a.label(fmt.Sprintf(a.t("共 %d 笔    金额合计 %s 元    第 %d / %d 页"), p.MatchedCount, p.TotalAmount, p.Page, p.Pages), 24, -128, -235, 28)
	prev := a.button(a.t("上一页"), -220, -134, 94, func() { a.turn(p.Page - 1) })
	if p.Page <= 1 {
		prev.disable()
	}
	next := a.button(a.t("下一页"), -118, -134, 94, func() { a.turn(p.Page + 1) })
	if p.Page >= p.Pages {
		next.disable()
	}
	detail := a.button(a.t("查看与编辑"), 24, -87, 132, show)
	batch := a.button(a.t("批量修改…"), 168, -87, 124, func() {
		var ids []string
		for _, i := range list.selected() {
			if p.Items[i].Pair != nil || p.Items[i].Offset != nil && p.Items[i].Offset.Type == review.OffsetMerchant {
				a.warn("商户差额请在详情中单独核对或撤销，避免遗漏差额。")
				return
			}
			if p.Items[i].Excluded {
				a.warn("请取消选择已排除项。")
				return
			}
			ids = append(ids, p.Items[i].ID)
		}
		if len(ids) > 0 {
			a.batch(ids)
		} else {
			a.status.set(a.t("请先选择交易。"))
		}
	})
	a.button(a.t("分类统计"), 304, -87, 119, a.categoriesPage)
	groups := a.button(a.t("可抵消 · 商户组合…"), -234, -87, 210, func() { a.showSettlements(nil, a.transactions) })
	if v.Get("anchor") != "" && a.previous != nil {
		a.button(a.t("返回原列表"), 436, -87, 128, func() { a.query(a.previous) })
	}
	a.status.set(a.t("双击或按 Enter 查看交易。按住 Ctrl 或 Shift 可在本页多选。日期格式为 YYYY-MM-DD。"))
	if len(p.Items) == 0 {
		a.status.set(a.t("没有符合当前条件的交易，请调整日期或重置筛选。"))
	}
	if idx == 6 {
		a.status.set(a.t("可抵消按源记录列出。打开商户差额查看两边账户、实付与到账，确认前不会改账。"))
	}
	if a.feedback != "" {
		a.status.set(a.feedback)
		a.feedback = ""
	}
	if len(p.Items) == 0 {
		detail.disable()
		batch.disable()
		if idx == 6 {
			a.status.set(a.t("当前筛选下没有单笔候选。可查看商户组合，或调整日期与筛选。"))
			a.show(groups)
		} else {
			a.show(view)
		}
		return
	}
	a.show(list)
}

func (a *workbench) categoriesPage() {
	a.reset(a.transactions)
	a.headingText(a.t("分类统计"))
	a.label(a.t("按当前日期区间统计净消费。选择分类可以查看该类别的全部有效交易。"), 24, 99, -24, 28)
	table := a.table([]string{"分类", "支出与退款笔数", "净消费金额（元）"}, []int{240, 220, 230}, 24, 152, -24, -114, false)
	rows := a.page.PeriodSummary.Categories
	for i, r := range rows {
		table.row(i, a.catName(r.Category), strconv.Itoa(r.Count), r.NetExpense)
	}
	if len(rows) > 0 {
		table.selectRow(0)
	}
	open := func() {
		if sel := table.selected(); len(sel) > 0 {
			v := a.period()
			v.Set("view", "all_valid")
			v.Set("category", string(rows[sel[0]].Category))
			v.Set("sort", "amount_desc")
			a.query(v)
		}
	}
	a.enter[table.h] = open
	a.button(a.t("查看明细"), 24, -88, 120, open)
	a.button(a.t("返回"), 156, -88, 94, a.transactions)
	a.show(table)
}

func (a *workbench) period() url.Values {
	v := url.Values{}
	for _, k := range []string{"from", "to"} {
		if value := a.filter.Get(k); value != "" {
			v.Set(k, value)
		}
	}
	return v
}
func (a *workbench) exportPage() {
	a.reset(a.transactions)
	a.headingText(a.t("导出交易"))
	a.label(a.t("导出有效交易，包含尚未确认的记录。搜索、分类和分页不影响导出范围。"), 24, 105, -24, 28)
	if s := a.page.PeriodSummary; s.Adjustments > 0 {
		a.label(fmt.Sprintf(a.t("区间含 %d 笔差额，优惠净收益 %s 元，手续费 %s 元。"), s.Adjustments, s.Benefit, s.Fee), 24, 133, -24, 24)
	}
	a.strong(a.t("导出范围"), 24, 161, 160)
	scope := a.combo([]string{fmt.Sprintf(a.t("当前区间    %d 笔"), a.page.PeriodSummary.ValidCount), fmt.Sprintf(a.t("整份报告    %d 笔"), a.page.Exported)}, 0, 24, 201, 360)
	a.strong(a.t("文件格式"), 24, 272, 160)
	format := a.combo([]string{a.t("Excel 工作簿（.xlsx）"), a.t("CSV 表格（.csv）"), a.t("JSON 明细（.json）"), "Beancount（.bean）", "Personal Ledger（.json）"}, 0, 24, 312, 360)
	a.button(a.t("选择保存位置…"), 24, 397, 165, func() {
		i := format.index()
		paths := a.surface.files([]string{"xlsx", "csv", "json", "bean", "json"}[i])
		if len(paths) == 0 {
			return
		}
		var period url.Values
		if scope.index() == 0 {
			period = a.period()
		}
		a.work(a.t("正在写入文件…"), func() func() {
			err := a.active.export(a.store.root, paths[0], []string{"xlsx", "csv", "json", "beancount", "ledger"}[i], period)
			return func() {
				if err != nil {
					a.warn("导出失败，请选择其他位置，避免覆盖原始账单或本地报告。")
					return
				}
				a.transactions()
				a.status.set(a.t("已导出到 ") + paths[0])
			}
		})
	})
	a.button(a.t("返回"), 201, 397, 100, a.transactions)
	a.status.set(a.t("导出文件包含明文账单信息，请妥善保管。"))
	a.show(scope)
}

func (a *workbench) rerun() {
	if !a.confirm(a.t("对整份报告重跑整理规则和互转名单？手工锁定和已排除项会保留。")) {
		return
	}
	a.work(a.t("正在重跑规则和名单…"), func() func() {
		stats, err := a.active.session.Rerun(a.page.Revision, auditLoader(a.store.root))
		return func() {
			if err != nil {
				a.warn("无法读取配置或保存结果。")
				return
			}
			notice(a.hwnd, fmt.Sprintf(a.t("命中 %d 笔，更新 %d 笔，保留锁定 %d 笔。"), stats.Matched, stats.Updated, stats.Locked), 0x40)
			a.query(a.filter)
		}
	})
}

func (a *workbench) saveBatch(d review.Batch) {
	d.Revision = a.page.Revision
	a.work(a.t("正在保存复核记录…"), func() func() {
		_, err := a.active.session.Apply(d)
		return func() {
			if err != nil {
				a.warn("无法保存，请核对分类、标签、金额和报告目录权限。")
				return
			}
			a.query(a.filter)
		}
	})
}
func (a *workbench) batch(ids []string) {
	a.reset(a.transactions)
	a.headingText(a.t("批量修改"))
	a.label(fmt.Sprintf(a.t("将修改选中的 %d 笔有效交易并确认待复核项。备注和标签保持不变。"), len(ids)), 24, 110, -24, 30)
	a.strong(a.t("分类"), 24, 168, 100)
	a.strong(a.t("收支类型"), 258, 168, 180)
	cat := a.combo(append([]string{a.t("保持原分类")}, categoryText[1:]...), 0, 24, 210, 210)
	kind := a.combo(append([]string{a.t("保持原收支")}, kindText[1:]...), 0, 258, 210, 210)
	a.button(a.t("保存并确认"), 24, 300, 144, func() {
		if cat.index() == 0 && kind.index() == 0 {
			a.warn("请先选择要修改的分类或收支类型。")
			return
		}
		if a.confirm(fmt.Sprintf(a.t("确认修改选中的 %d 笔？"), len(ids))) {
			a.saveBatch(review.Batch{IDs: ids, Category: categories[cat.index()], Kind: kinds[kind.index()], Confirm: true})
		}
	})
	a.button(a.t("返回"), 180, 300, 100, a.transactions)
	a.show(cat)
}
