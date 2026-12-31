package main

import (
	"fmt"
	"strings"

	"github.com/JensenHeDev/bill-cleaner/internal/review"
)

func (a *surface) settlementName(g review.Settlement) string {
	if g.Withdrawal {
		return a.t("商户提现")
	}
	if len(g.Payments) > 1 {
		return a.t("合并提现")
	}
	return a.t("商户自扫")
}

func (a *surface) settlementText(g review.Settlement) string {
	var b strings.Builder
	fmt.Fprintf(&b, a.t("%s · 命中主体 %s · 每笔均在到账前 0 至 72 小时内\r\n"), a.settlementName(g), g.Merchant)
	if word, mark, ok := strings.Cut(g.Criterion, "|"); ok {
		fmt.Fprintf(&b, a.t("到账条件    关键词「%s」    限定标识「%s」\r\n"), word, mark)
	} else {
		b.WriteString(a.t("匹配依据    商户全名与收款主体或商户结算线索相符，请核对实际归属。\r\n"))
	}
	if g.Conflict {
		b.WriteString(a.t("存在共用流水的其他组合，确认本组后将无法再次使用这些流水。\r\n"))
	}
	leg := func(label string, t review.Item) {
		fmt.Fprintf(&b, a.t("%s %s 元   %s   %s   %s   第 %d 行\r\n%s   %s\r\n"), label, t.Amount, t.Time, a.channel(t.Source), a.language.Badge(t.Badge, t.AccountLabel), t.Line, t.Merchant, t.Description)
	}
	for i, p := range g.Payments {
		leg(fmt.Sprintf(a.t("付款 %d →"), i+1), p)
	}
	leg(a.t("到账 ←"), g.Receipt)
	fmt.Fprintf(&b, a.t("\r\n本组原收支    实付合计 %s 元    到账 %s 元\r\n"), g.Total, g.Receipt.Amount)
	fmt.Fprintf(&b, a.t("确认后    %d 笔本金转内部转账    %s\r\n"), len(g.Payments)+1, a.bookingText(g.Decision.DeltaCents))
	b.WriteString(a.t("整组净结余不变。非零差额在到账日计一次，归入其他分类。"))
	return b.String()
}

func (a *workbench) showSettlements(draft *string, back func()) {
	period := a.period()
	a.work(a.t("正在查找商户提现和合并收款…"), func() func() {
		result, err := a.active.session.Settlements(period, draft)
		return func() {
			if err != nil {
				a.warn("无法预览，请检查日期和商户条件。")
				return
			}
			a.settlementList(result, draft != nil, 0, back)
		}
	})
}

func (a *workbench) settlementList(result review.Settlements, preview bool, selected int, back func()) {
	a.reset(back)
	a.headingText(a.t("可抵消 · 商户组合"))
	returnButton := a.button(a.t("返回"), -130, 20, 106, back)
	a.strong(fmt.Sprintf(a.t("立减金/商户差额候选    %d 组"), len(result.Groups)), 24, 91, -24)
	a.label(a.t("按已应用日期范围查找，每笔付款到入账 0 至 72 小时。共用流水的方案只能选一组，确认后才改账。"), 24, 130, -24, 48)
	list := a.table([]string{"类型", "笔数", "实付金额", "到账金额", "差额与去向", "冲突", "收款主体", "到账时间", "到账账户"}, []int{100, 60, 105, 105, 205, 85, 158, 170, 180}, 24, 180, -24, -147, false)
	for i, g := range result.Groups {
		flag := ""
		if g.Conflict {
			flag = a.t("有多解")
		}
		list.row(i, a.settlementName(g), fmt.Sprint(len(g.Payments)), g.Total, g.Receipt.Amount, a.bookingText(g.Decision.DeltaCents), flag, g.Merchant, g.Receipt.Time, a.channel(g.Receipt.Source)+" "+a.language.Badge(g.Receipt.Badge, g.Receipt.AccountLabel))
	}
	open := func() {
		sel := list.selected()
		if len(sel) != 1 {
			return
		}
		i := sel[0]
		g := result.Groups[i]
		again := func() { a.settlementList(result, preview, i, back) }
		if preview {
			a.reset(again)
			a.headingText(a.t("命中明细预览"))
			info := a.add("EDIT", a.settlementText(g), 0xa11844, 24, 98, -24, -125)
			a.button(a.t("返回"), 24, -90, 120, again)
			a.status.set(a.t("预览未保存条件，也不会修改交易。"))
			a.show(info)
			return
		}
		a.confirmMerchant(g.Decision, a.t("核对商户组合"), a.settlementText(g), again)
	}
	a.enter[list.h] = open
	button := a.button(a.t("查看整组明细"), 24, -92, 164, open)
	if !preview {
		a.button(a.t("编辑商户条件…"), 202, -92, 166, func() {
			if rows := list.selected(); len(rows) == 1 {
				selected = rows[0]
			}
			a.merchantEditor(func() { a.settlementList(result, false, selected, back) }, nil)
		})
	}
	if len(result.Groups) == 0 {
		button.disable()
		a.label(a.t("当前区间没有候选。请核对商户全名、日期、金额与到账条件。"), 24, -136, -24, 32)
	} else {
		list.selectRow(selected)
		a.label(a.t("差额按到账减实付合计计算。正差不超过实付 5% 和 20 元，负差按 0.38% 至 0.60% 估算。"), 24, -136, -24, 32)
	}
	a.status.set(a.t("双击或按 Enter 查看原始明细。最多合并 4 笔，勾选前请核对账户。"))
	if preview {
		a.status.set(a.t("仅预览当前草稿。返回名单保存后，可从交易复核进入组合确认。"))
	}
	if result.Limited {
		a.status.set(a.t("已达候选搜索上限，部分组合未列出。请缩小日期范围再核对。"))
	}
	if len(result.Groups) == 0 {
		a.show(returnButton)
		return
	}
	a.show(list)
}
