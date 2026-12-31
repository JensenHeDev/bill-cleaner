package main

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/internal/review"
)

func (a *workbench) detail(t review.Item) {
	d, ok := a.active.session.Detail(t.ID)
	if !ok {
		a.warn("未找到这笔交易。")
		return
	}
	a.reset(a.transactions)
	a.headingText(a.t("交易详情"))
	a.button(a.t("近额对照"), -266, 20, 125, func() {
		date, _ := time.Parse(time.DateOnly, t.Time[:10])
		if a.filter.Get("anchor") == "" {
			a.previous = a.filter
		}
		a.query(url.Values{"view": {"nearby"}, "anchor": {t.ID}, "sort": {"closest"}, "from": {date.AddDate(0, 0, -1).Format(time.DateOnly)}, "to": {date.AddDate(0, 0, 1).Format(time.DateOnly)}})
	})
	a.button(a.t("返回列表"), -130, 20, 106, a.transactions)
	a.strong(fmt.Sprintf(a.t("%s    %s 元    %s    %s    %s"), a.kindName(t.Kind), t.Amount, t.Time, a.stateOf(t), t.Merchant), 24, 86, -24)
	var info strings.Builder
	fmt.Fprintf(&info, a.t("%s · 第 %d 行    %s    置信度 %d%%    %s    %s\r\n"), a.channel(t.Source), t.Line, a.language.Badge(t.Badge, t.AccountLabel), t.Confidence, a.language.Message(d.RuleLabel), a.language.Message(t.Auto))
	if t.Locked {
		info.WriteString(a.t("手工锁定，重跑规则时保留。\r\n"))
	}
	for _, reason := range t.Reasons {
		info.WriteString(map[engine.Reason]string{engine.Duplicate: a.t("疑似重复    "), engine.LowConfidence: a.t("分类待核实    "), engine.RefundPair: a.t("关联退款    ")}[reason])
	}
	if len(t.Reasons) > 0 {
		info.WriteString("\r\n")
	}
	for _, pair := range [][2]string{{a.t("交易对方"), d.Merchant}, {a.t("账户标签"), d.AccountLabel}, {a.t("摘要"), d.Description}, {a.t("场所"), d.Venue}, {a.t("账号"), d.Account}, {a.t("账单"), d.Statement}, {a.t("流水号"), d.Reference}, {a.t("商户单号"), d.MerchantReference}, {a.t("原单号"), d.OriginalReference}, {a.t("已退款"), d.Refunded}, {a.t("金额差"), t.Difference}} {
		if pair[1] != "" {
			fmt.Fprintf(&info, "%s    %s\r\n", pair[0], pair[1])
		}
	}
	if t.Difference != "" {
		fmt.Fprintf(&info, a.t("时间差    %d 秒\r\n"), t.Gap)
	}
	if t.Pair != nil {
		fmt.Fprintf(&info, a.t("已确认商户抵消 · 原%s · %s\r\n"), a.kindName(t.BaseKind), a.bookingText(t.Pair.DeltaCents))
	}
	links := append(d.Related, d.RefundHints...)
	links = append(links, d.Candidate, d.RefundOf, d.PairedWith)
	links = append(links, d.GroupPayments...)
	for _, r := range links {
		if r != nil {
			fmt.Fprintf(&info, a.t("%s    %s  %s %s 元  %s  %s  %s  %s  %s    相差 %s 元 / %d 秒\r\n"), a.t(r.Relation), r.Time, a.kindName(r.Kind), r.Amount, r.Merchant, a.language.Badge(r.Badge, r.AccountLabel), r.Account, r.Reference, r.Description, r.Difference, r.Gap)
		}
	}
	if o := t.Offset; o != nil {
		info.WriteString(a.offsetText(t))
	}
	if t.Pair != nil {
		if t.Note != "" || t.Tags != "" {
			fmt.Fprintf(&info, a.t("备注    %s\r\n标签    %s\r\n"), t.Note, t.Tags.Display())
		}
		a.add("EDIT", info.String(), 0xa11844, 24, 122, -24, -120)
		undo := a.button(a.t("撤销商户抵消…"), 24, -90, 176, func() { a.merchantAction(t, true) })
		a.status.set(a.t("整组已锁定。撤销后恢复原始收支与复核状态，可再单独修改。"))
		a.show(undo)
		return
	}
	a.add("EDIT", info.String(), 0xa11844, 24, 122, -24, -338)
	a.label(a.t("分类"), 24, -315, 78, 26)
	cat := a.combo(categoryText[1:], slices.Index(categories, t.Category)-1, 104, -320, 136)
	a.label(a.t("收支"), 244, -315, 74, 26)
	kind := a.combo(kindText[1:], slices.Index(kinds, t.Kind)-1, 318, -320, 130)
	if t.Excluded {
		kind.disable()
	}
	a.label(a.t("标签"), 458, -315, 60, 26)
	tags := a.edit(t.Tags.Display(), 510, -320, -24, 32, false)
	a.label(a.t("备注"), 24, -261, 58, 26)
	note := a.edit(strings.ReplaceAll(strings.ReplaceAll(t.Note, "\r\n", "\n"), "\n", "\r\n"), 82, -266, -24, 81, true)
	choice := func() review.Batch {
		b := review.Batch{IDs: []string{t.ID}, Category: categories[cat.index()+1], Kind: kinds[kind.index()+1]}
		if t.Excluded {
			b.Kind = ""
		}
		return b
	}
	save := func(confirm bool) {
		b := choice()
		var labels []string
		for _, v := range strings.FieldsFunc(tags.text(), func(r rune) bool { return strings.ContainsRune("、,，;；\n", r) }) {
			if label := strings.TrimSpace(v); label != "" && !slices.Contains(labels, label) {
				labels = append(labels, label)
			}
		}
		b.Annotation = &model.Annotation{Note: strings.ReplaceAll(note.text(), "\r\n", "\n"), Tags: model.Tags(strings.Join(labels, "\n"))}
		if !b.Annotation.Valid() {
			a.warn("备注最多 1000 字。标签最多 16 个，每个最多 32 字。")
			return
		}
		b.Confirm = confirm
		a.saveBatch(b)
	}
	a.button(a.t("保存修改"), 24, -148, 114, func() { save(false) })
	confirm := a.button(a.t("确认此笔"), 148, -148, 114, func() { save(true) })
	if !t.Pending {
		confirm.disable()
	}
	same := a.button(a.t("确认并应用到同商户"), 272, -148, 186, func() {
		if a.confirm(fmt.Sprintf(a.t("确认将整份报告中同商户、同分类与收支类型的 %d 笔未确认交易一起修改？本次不修改备注与标签。"), t.SameMerchant)) {
			b := choice()
			b.IDs = nil
			b.Anchor = t.ID
			b.Confirm = true
			a.saveBatch(b)
		}
	})
	if t.SameMerchant < 2 || t.Excluded || t.Confirmed {
		same.disable()
	}
	a.button(a.t("存为整理规则"), 468, -148, 152, func() {
		b := choice()
		a.rules(func() { a.detail(t) }, &engine.AuditRule{Keyword: t.Merchant, Field: "exact", FromKind: t.BaseKind, Category: b.Category, Kind: b.Kind})
	})
	if t.Kept || t.Excluded {
		label := a.t("恢复此扣款")
		if t.Kept {
			label = a.t("重新排除")
		}
		a.button(label, 630, -148, 138, func() {
			if !a.confirm(label + a.t("并更新统计和导出？")) {
				return
			}
			if a.active.session.Duplicate(d.Revision, t.ID, t.Excluded) != nil {
				a.warn("无法保存重复项修改。")
				return
			}
			a.query(a.filter)
		})
	}
	if o := t.Offset; o != nil && o.Type == review.OffsetMerchant {
		a.button(a.t("核对商户差额…"), 24, -94, 174, func() { a.merchantAction(t, false) })
	} else if o != nil {
		a.button(a.t("两笔都改为转账"), 24, -94, 165, func() {
			if a.confirm(a.t("将当前交易和对照交易一起改为转账？")) {
				a.saveBatch(review.Batch{IDs: []string{t.ID, o.ID}, Kind: model.Transfer, Confirm: true})
			}
		})
		a.button(a.t("将收入改为退款"), 200, -94, 165, func() {
			id, category := o.ID, t.Category
			if t.Kind == model.Income {
				id, category = t.ID, o.Category
			}
			if a.confirm(a.t("仅将收入改为退款，并采用这笔支出的分类？")) {
				a.saveBatch(review.Batch{IDs: []string{id}, Category: category, Kind: model.Refund, Confirm: true})
			}
		})
	}
	if !t.Excluded && (t.Kind == model.Expense || t.Kind == model.Income) {
		a.button(a.t("此笔转内部转账…"), 377, -94, 180, func() {
			if a.confirm(fmt.Sprintf(a.t("只把 %s 的这笔%s %s 元改为内部转账？\n不会配对、记入差额或保存其余编辑。"), t.Merchant, a.kindName(t.Kind), t.Amount)) {
				a.saveBatch(review.Batch{IDs: []string{t.ID}, Kind: model.Transfer, Confirm: true})
			}
		})
		a.button(a.t("我的商户提现…"), 570, -94, 170, func() { a.merchantEditor(func() { a.detail(t) }, &t) })
	}
	a.status.set(a.t("保存后会锁定此笔。抵消和转账是独立操作，不保存标签、备注等未提交的修改。"))
	if t.Offset != nil && t.Offset.Type == review.OffsetMerchant {
		a.status.set(a.t("立减金/商户差额候选 · ") + a.bookingText(t.Offset.DeltaCents) + a.t("。请先核对双方账户与金额。"))
	}
	a.show(cat)
}
