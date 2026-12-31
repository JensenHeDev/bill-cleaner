package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/review"
)

func (a *workbench) rules(back func(), seed *engine.AuditRule) {
	rules, err := readAudit(a.store.root)
	if err != nil {
		a.warn("无法读取本机整理规则，请检查配置文件。")
		return
	}
	a.reset(back)
	a.headingText(a.t("整理规则"))
	a.button(a.t("返回"), -120, 20, 96, back)
	a.label(a.t("从上到下采用第一条匹配的规则。保存后对新导入生效，已有报告请在复核窗口点“重跑规则”。"), 24, 88, -24, 28)
	fields := []string{"exact", "merchant", "description", "both"}
	fieldNames := []string{a.t("对方全名"), a.t("对方包含"), a.t("摘要包含"), a.t("对方或摘要包含")}
	kindOptions := append([]string{a.t("保持不变")}, kindText[1:]...)
	catOptions := append([]string{a.t("保持不变")}, categoryText[1:]...)
	list := a.table([]string{"匹配条件", "关键词", "原收支", "新分类", "新收支"}, []int{158, 275, 116, 124, 134}, 24, 127, -24, -264, false)
	for i, r := range rules {
		list.row(i, fieldNames[slices.Index(fields, r.Field)], r.Keyword, a.t(kindText[slices.Index(kinds, r.FromKind)]), a.t(catOptions[slices.Index(categories, r.Category)]), a.t(kindOptions[slices.Index(kinds, r.Kind)]))
	}
	if seed == nil {
		seed = &engine.AuditRule{Field: "exact"}
	}
	editing := -1
	save := func() {
		if !engine.ValidAuditRules(rules) || saveSetting(filepath.Join(a.store.root, "audit-rules.json"), rules) != nil {
			a.warn("请检查规则内容、数量和目录权限。")
			a.rules(back, nil)
			return
		}
		a.rules(back, nil)
		a.status.set(a.t("规则已保存。"))
	}
	for _, v := range []struct {
		x     int
		label string
	}{{24, a.t("匹配条件")}, {204, a.t("关键词")}, {445, a.t("原收支")}, {579, a.t("新分类")}, {724, a.t("新收支")}} {
		a.label(v.label, v.x, -190, 130, 25)
	}
	field := a.combo(fieldNames, slices.Index(fields, seed.Field), 24, -160, 166)
	key := a.edit(seed.Keyword, 204, -160, 226, 32, false)
	from := a.combo(kindText, slices.Index(kinds, seed.FromKind), 445, -160, 121)
	cat := a.combo(catOptions, slices.Index(categories, seed.Category), 579, -160, 136)
	kind := a.combo(kindOptions, slices.Index(kinds, seed.Kind), 724, -160, 123)
	edit := func() {
		if sel := list.selected(); len(sel) > 0 {
			editing = sel[0]
			r := rules[editing]
			field.msg(0x14e, uintptr(slices.Index(fields, r.Field)), 0)
			key.set(r.Keyword)
			from.msg(0x14e, uintptr(slices.Index(kinds, r.FromKind)), 0)
			cat.msg(0x14e, uintptr(slices.Index(categories, r.Category)), 0)
			kind.msg(0x14e, uintptr(slices.Index(kinds, r.Kind)), 0)
			a.status.set(fmt.Sprintf(a.t("正在编辑第 %d 条规则。"), editing+1))
			key.focus()
		}
	}
	a.enter[list.h] = edit
	a.button(a.t("编辑选中项"), 24, -249, 130, edit)
	a.button(a.t("上移"), 166, -249, 92, func() {
		if sel := list.selected(); len(sel) > 0 && sel[0] > 0 {
			i := sel[0]
			rules[i-1], rules[i] = rules[i], rules[i-1]
			save()
		}
	})
	a.button(a.t("删除…"), 270, -249, 96, func() {
		if sel := list.selected(); len(sel) > 0 && a.confirm(a.t("删除选中规则？")) {
			rules = slices.Delete(rules, sel[0], sel[0]+1)
			save()
		}
	})
	a.button(a.t("保存规则"), 24, -95, 126, func() {
		r := engine.AuditRule{Field: fields[field.index()], Keyword: key.text(), FromKind: kinds[from.index()], Category: categories[cat.index()], Kind: kinds[kind.index()]}
		if !engine.ValidAuditRules([]engine.AuditRule{r}) {
			a.warn("请填写关键词并选择要调整的分类或收支。")
			return
		}
		if editing >= 0 {
			rules[editing] = r
		} else {
			rules = slices.DeleteFunc(rules, func(v engine.AuditRule) bool {
				return v.Field == r.Field && strings.EqualFold(v.Keyword, r.Keyword) && v.FromKind == r.FromKind
			})
			if len(rules) >= 128 {
				a.warn("最多保存 128 条规则。")
				return
			}
			rules = append([]engine.AuditRule{r}, rules...)
		}
		save()
	})
	a.button(a.t("新建 / 重置"), 162, -95, 139, func() { a.rules(back, nil) })
	a.status.set(a.t("新规则排在首位，匹配条件相同会替换原规则。最多 128 条。"))
	a.show(key)
}

func (a *workbench) contacts(back func()) {
	path := filepath.Join(a.store.root, "transfer-lists.json")
	lists := transferLists{Self: new(string), Contacts: new(string)}
	f, err := os.Open(path)
	if err == nil {
		defer f.Close()
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) || err == nil && !lists.decode(f) {
		a.warn("无法读取互转名单，请检查配置文件。")
		return
	}
	a.reset(back)
	a.headingText(a.t("互转名单"))
	a.button(a.t("返回"), -120, 20, 96, back)
	a.label(a.t("用换行或逗号分隔姓名。预览涵盖整份报告，重跑规则时按对方全名匹配。"), 24, 91, -24, 26)
	a.label(a.t("本人姓名 /\r\n账户别名"), 24, 136, 140, 60)
	self := a.edit(*lists.Self, 165, 132, -204, 83, true)
	a.strong(a.t("联系人"), 24, 237, 140)
	contacts := a.edit(*lists.Contacts, 165, 232, -204, 90, true)
	a.button(a.t("保存名单"), 24, -87, 136, func() {
		first, second := self.text(), contacts.text()
		if len(review.ContactNames(first)) > 256 || len(review.ContactNames(second)) > 256 || len(first)+len(second) > 60000 {
			a.warn("每组最多 256 个名字，请精简名单。")
			return
		}
		if saveSetting(path, transferLists{Self: &first, Contacts: &second}) != nil {
			a.warn("名单未能保存。")
			return
		}
		a.status.set(a.t("已保存到本机。"))
	})
	if a.active != nil {
		var suggestions []string
		for _, v := range a.active.session.Suggestions() {
			suggestions = append(suggestions, fmt.Sprintf(a.t("%s（收 %d 笔，支 %d 笔）"), v.Name, v.Incoming, v.Outgoing))
		}
		a.strong(a.t("建议核对"), 24, 440, 135)
		a.add("EDIT", strings.Join(suggestions, "    "), 0xa11844, 165, 432, -24, -112)
		for i, c := range []control{self, contacts} {
			a.button(a.t("预览全名"), -185, 132+100*i, 158, func() { a.preview(back, c.text(), true, 1) })
			a.button(a.t("预览包含关键词"), -185, 174+100*i, 158, func() { a.preview(back, c.text(), false, 1) })
		}
	}
	a.button(a.t("个人经营商户…"), 24, 355, 160, func() { a.merchantEditor(func() { a.contacts(back) }, nil) })
	a.label(a.t("个人经营商户 / 收款主体别名只用于抵消提示，单独保存。\r\n商户消费、本人商户结算也可在详情中手动转为内部转账。"), 198, 348, -24, 64)
	a.status.set(a.t("保存名单不会自动修改交易。切换页面前请先保存需要保留的名单。"))
	a.show(self)
}

func (a *workbench) preview(back func(), names string, exact bool, page int) {
	req := review.ContactRequest{Names: names, Page: page, Exact: exact}
	r, err := a.active.session.Contacts(req)
	if err != nil {
		a.warn("请填写 1 至 256 个名字。")
		return
	}
	cancel := func() { a.contacts(back) }
	a.reset(cancel)
	a.headingText(a.t("名单预览"))
	a.button(a.t("返回名单"), -155, 20, 131, cancel)
	a.strong(fmt.Sprintf(a.t("命中 %d 笔    收入 %s    支出 %s    净额 %s"), r.Matched, r.Income, r.Expense, r.NetBalance), 24, 92, -24)
	list := a.table([]string{"时间", "对方", "收支", "金额（元）", "摘要"}, []int{180, 190, 95, 130, 225}, 24, 140, -24, -135, false)
	for i, t := range r.Items {
		list.row(i, t.Time, t.Merchant, a.kindName(t.Kind), t.Amount, t.Description)
	}
	if r.Page > 1 {
		a.button(a.t("上一页"), 24, -104, 100, func() { a.preview(back, names, exact, r.Page-1) })
	}
	if r.Page < r.Pages {
		a.button(a.t("下一页"), 136, -104, 100, func() { a.preview(back, names, exact, r.Page+1) })
	}
	a.label(fmt.Sprintf(a.t("第 %d / %d 页    已是转账 %d 笔"), r.Page, r.Pages, r.Transferred), 260, -98, 314, 27)
	if r.Matched > 0 {
		a.button(a.t("全部改为转账…"), -218, -104, 194, func() {
			if !a.confirm(fmt.Sprintf(a.t("把全部 %d 笔收支改为转账？包含 %d 笔已确认交易。"), r.Matched, r.Confirmed)) {
				return
			}
			req.Revision, req.Expected, req.Apply = r.Revision, r.Matched, true
			a.work(a.t("正在保存…"), func() func() {
				_, err := a.active.session.Contacts(req)
				return func() {
					if err != nil {
						a.warn("未能保存，请重新预览。")
						return
					}
					a.query(a.filter)
				}
			})
		})
	}
	a.show(list)
}
