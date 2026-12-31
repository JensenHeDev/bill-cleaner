package main

import (
	"fmt"
	"strings"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/internal/review"
)

func (a *workbench) merchantEditor(back func(), seed *review.Item) {
	raw, err := readMerchantAliases(a.store.root)
	if err != nil {
		a.warn("无法读取本地商户配置。")
		return
	}
	a.editMerchantDraft(back, seed, raw)
}

func (a *workbench) editMerchantDraft(back func(), seed *review.Item, raw string) {
	a.reset(back)
	a.headingText(a.t("个人经营商户"))
	a.button(a.t("返回"), -124, 20, 100, back)
	a.strong(a.t("个人经营商户 / 收款主体别名"), 24, 94, -24)
	a.label(a.t("每行填一个全名，也可限制到账条件：店名|提现关键词|商户号或备注标识，例如 合成店|商户提现|M001。\r\n条件仅用于当前与今后报告的候选，不加入自动互转名单。清空后保存可停用。"), 24, 130, -24, 52)
	input := a.edit(strings.ReplaceAll(strings.ReplaceAll(raw, "\r\n", "\n"), "\n", "\r\n"), 24, 185, -24, -242, true)
	if seed != nil {
		word, id := engine.SettlementClues(seed.Description)
		party := engine.SettlementParty(seed.Merchant, seed.Description)
		line, label := party, a.t("填入对方全名")
		if party != seed.Merchant {
			label = a.t("填入收款主体")
		}
		if word != "" && id != "" {
			line += "|" + word + "|" + id
			label = a.t("填入提取条件")
		}
		a.add("EDIT", a.t("当前交易    ")+seed.Merchant+"    "+seed.Description, 0xa11844, 24, -230, -215, 58)
		a.button(label, -200, -222, 176, func() {
			if strings.ContainsAny(line, ",，;；、\r\n\t") || strings.Contains(party+word+id, "|") {
				a.status.set(a.t("提取内容含分隔符，请手动填写商户条件。"))
				return
			}
			input.set(strings.TrimSpace(input.text() + "\r\n" + line))
			input.focus()
			input.msg(0xb1, ^uintptr(0), 0)
			input.msg(0xb7, 0, 0)
			a.status.set(a.t("已填入草稿。请核对收款主体和到账条件，渠道名称需改为具体店名。"))
		})
	}
	a.label(a.t("只提示付款后 0 至 72 小时的候选。核对两边账户与金额后，在「可抵消」中逐组确认。"), 24, -164, -24, 50)
	a.button(a.t("保存商户名单"), 24, -90, 165, func() {
		raw := input.text()
		if validateMerchants(raw) != nil {
			a.warn("每行填商户全名，或全名|关键词|标识。名称最多 64 字，标识为 2 至 64 字。同名条件须一致，最多 256 项。")
			return
		}
		if saveMerchantAliases(a.store.root, raw) != nil {
			a.warn("商户名单未保存，请检查写入权限。")
			return
		}
		msg := a.t("商户名单已保存到本机，未修改交易。")
		if a.active != nil {
			if a.active.session.SetMerchants(review.ContactNames(raw)) != nil {
				a.warn("请重新打开报告。")
				return
			}
			a.feedback = msg
			a.query(a.filter)
		} else {
			a.home()
			a.status.set(msg)
		}
	})
	if a.active != nil {
		a.button(a.t("预览命中"), 205, -90, 136, func() {
			draft := input.text()
			if validateMerchants(draft) != nil {
				a.warn("请核对商户全名及限定条件。")
				return
			}
			a.showSettlements(&draft, func() { a.editMerchantDraft(back, seed, draft) })
		})
	}
	a.status.set(a.t("商户收款和消费也可在详情中单独转为内部转账。"))
	a.show(input)
}

func (a *workbench) merchantAction(t review.Item, undo bool) {
	d := review.MerchantDecision{Revision: a.page.Revision, From: a.filter.Get("from"), To: a.filter.Get("to"), Undo: undo}
	if undo {
		d.ExpenseID, d.IncomeID, d.DeltaCents = t.ID, t.Pair.Peer, t.Pair.DeltaCents
		if t.BaseKind == model.Income {
			d.ExpenseID, d.IncomeID = d.IncomeID, d.ExpenseID
		}
		if len(t.Pair.Payments) > 0 {
			d.ExpenseID = ""
			d.ExpenseIDs = t.Pair.Payments
		}
		a.confirmMerchant(d, a.t("撤销商户抵消"), a.t("恢复本组原始收支与复核状态，取消 ")+a.bookingText(d.DeltaCents)+a.t("。"), func() { a.detail(t) })
		return
	}
	o := t.Offset
	d.ExpenseID, d.IncomeID, d.DeltaCents = o.ExpenseID, o.IncomeID, o.DeltaCents
	a.confirmMerchant(d, a.t("核对商户差额"), a.t("立减金/商户差额候选\r\n")+a.offsetText(t)+a.t("\r\n\r\n确认后原金额均记为内部转账，差额在到账日仅计一次。"), func() { a.detail(t) })
}

func (a *workbench) confirmMerchant(d review.MerchantDecision, title, details string, back func()) {
	a.reset(back)
	a.headingText(title)
	a.strong(a.bookingText(d.DeltaCents), 24, 90, -24)
	info := a.add("EDIT", details, 0xa11844, 24, 136, -24, -190)
	check := a.add("BUTTON", a.t("我已核对整组流水、账户和差额"), 0x10003, 24, -165, 420, 38)
	action := a.t("确认抵消")
	if d.Undo {
		action = a.t("确认撤销")
	}
	a.button(action, 24, -95, 158, func() {
		if check.msg(0xf0, 0, 0) != 1 {
			a.status.set(a.t("请先勾选已核对，再确认。"))
			check.focus()
			return
		}
		d.Confirm = true
		a.work(a.t("正在保存整组复核记录…"), func() func() {
			err := a.active.session.DecideMerchant(d)
			return func() {
				if err != nil {
					a.warn("整组未保存。请检查报告版本、候选是否已占用及目录写入权限。")
					return
				}
				a.selectedID = d.IncomeID
				a.feedback = a.t("已确认商户抵消 · ") + a.bookingText(d.DeltaCents) + a.t("。可在全部明细中撤销。")
				if d.Undo {
					a.feedback = a.t("已撤销商户抵消，原始收支和复核状态已恢复。")
				}
				a.query(a.filter)
			}
		})
	})
	a.button(a.t("取消"), 195, -95, 106, back)
	a.status.set(a.t("仅在勾选并确认后更新本地报告、统计与导出。取消不修改交易。"))
	a.show(info)
}

func (a *surface) bookingText(delta int64) string {
	if delta == 0 {
		return a.t("无差额 0.00 元")
	}
	if delta > 0 {
		return a.t("立减金优惠净收益 +") + model.FormatCents(delta) + a.t(" 元")
	}
	return a.t("手续费 ") + model.FormatCents(delta) + a.t(" 元")
}

func (a *surface) offsetText(t review.Item) string {
	o := t.Offset
	line := func(src model.Source, badge, at, name, amount, desc string) string {
		return strings.Join([]string{a.channel(src), badge, at, name, amount + a.t(" 元"), desc}, "  ")
	}
	out, in := line(t.Source, a.language.Badge(t.Badge, t.AccountLabel), t.Time, t.Merchant, t.Amount, t.Description), line(o.Source, a.language.Badge(o.Badge, o.AccountLabel), o.Time, o.Merchant, o.Amount, o.Description)
	if t.Kind == model.Income {
		out, in = in, out
	}
	diff := a.t("到账减实付 ") + o.Difference + a.t(" 元")
	if o.Type == review.OffsetMerchant {
		diff += " · " + a.bookingText(o.DeltaCents)
	}
	return fmt.Sprintf(a.t("%s\r\n付款 → %s\r\n到账 ← %s\r\n%s"), a.t(o.Hint), out, in, diff)
}
