package main

import (
	"fmt"
	"net/url"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/internal/parser"
	"github.com/JensenHeDev/bill-cleaner/internal/review"
)

type workbench struct {
	*surface
	store                reportStore
	files                []statement
	active               *localReport
	filter, previous     url.Values
	page                 review.Page
	feedback, selectedID string
}

func (a *workbench) home() {
	if a.active != nil {
		a.active = nil
		a.page = review.Page{}
		a.filter, a.previous = nil, nil
		// Explicitly release the old report at a user-initiated session
		// boundary. Do not force a GC on each query or edit.
		go debug.FreeOSMemory()
	}
	a.reset(nil)
	a.headingText(a.t("账单整理"))
	a.button(a.t("应用设置"), -378, 20, 122, a.appSettings)
	a.button(a.t("整理规则"), -244, 20, 104, func() { a.rules(a.home, nil) })
	a.button(a.t("互转名单"), -128, 20, 104, func() { a.contacts(a.home) })
	a.strong(a.t("导入账单"), 24, 91, 110)
	a.label(a.t("拖入文件或多选添加。每批最多 32 份、64 MiB 和 50 万笔。"), 140, 94, -24, 25)
	selectButton := a.button(a.t("选择文件…"), 24, 132, 132, func() {
		if paths := a.surface.files(""); len(paths) > 0 {
			a.choose(paths)
		}
	})
	clear := a.button(a.t("移除全部"), 166, 132, 110, func() { a.files = nil; a.home() })
	start := a.button(a.t("开始清洗"), -160, 132, 136, a.start)
	a.drop = a.choose
	if len(a.files) == 0 {
		clear.disable()
		start.disable()
		a.strong(a.t("还没有选择文件"), 24, 194, -24)
		a.label(a.t("支持微信、支付宝、银行和平台订单，可混合导入表格、文本、压缩包、PDF 和图片。"), 24, 232, -24, 26)
		a.label(a.t("账单仅在本机处理。PDF 和图片请逐笔核对识别结果。"), 24, 266, -24, 26)
	} else {
		list := a.table([]string{"已选文件", "账户标签（选填）", "大小", "处理方式"}, []int{325, 202, 122, 154}, 24, 180, -24, 122, false)
		for i, f := range a.files {
			mode := a.t("按内容识别")
			if f.scan {
				mode = a.t("需要核对文字")
				if f.checked != "" {
					mode = a.t("已核对")
				}
			}
			label := f.label
			if label == "" {
				label = parser.AccountLabelFromFilename(f.path)
				if label == "" {
					label = a.t("按账单识别")
				} else {
					label += a.t("（文件名）")
				}
			}
			list.row(i, filepath.Base(f.path), label, fmt.Sprintf("%.1f KiB", float64(f.size)/1024), mode)
		}
		a.enter[list.h] = func() {
			if rows := list.selected(); len(rows) > 0 {
				i := rows[0]
				a.files = append(a.files[:i], a.files[i+1:]...)
				a.home()
			}
		}
		list.selectRow(0)
		a.button(a.t("账户标签…"), 288, 132, 134, func() {
			if rows := list.selected(); len(rows) == 1 {
				a.accountEditor(rows[0])
			} else {
				a.status.set(a.t("请先选择一份文件。"))
			}
		})
		a.label(a.t("双击文件可移除"), 428, 139, 270, 24)
	}
	a.add("STATIC", "", 0x10, 24, 319, -24, 2)
	history, err := a.store.listHistory()
	a.strong(fmt.Sprintf(a.t("本地报告   %d"), len(history)), 24, 343, 238)
	list := a.table([]string{"导入时间", "批次编号"}, []int{260, 470}, 24, 390, -24, -55, false)
	for i, item := range history {
		list.row(i, item.Time, item.ID)
	}
	open := func() {
		if selected := list.selected(); len(selected) > 0 && selected[0] < len(history) {
			a.open(history[selected[0]].ID)
		}
	}
	a.enter[list.h] = open
	openBtn := a.button(a.t("打开报告"), -160, 337, 136, open)
	clearBtn := a.button(a.t("清空账单…"), -294, 337, 120, func() {
		if !a.confirm(fmt.Sprintf(a.t("永久清空全部 %d 批报告及复核记录？\n\n此操作无法撤销。原件、导出文件、整理规则和互转名单会保留。"), len(history))) {
			return
		}
		ids := map[string]bool{}
		for _, item := range history {
			ids[item.ID] = true
		}
		a.work(a.t("正在清空本地报告…"), func() func() {
			msg, _ := a.store.removeConfirmed(ids, func() {})
			return func() {
				a.home()
				if msg != "" {
					a.warn(msg)
				}
			}
		})
	})
	if len(history) == 0 {
		openBtn.disable()
		clearBtn.disable()
		list.row(0, a.t("暂无报告"), a.t("清洗完成后，可以在这里继续复核。"))
		list.disable()
	} else {
		list.selectRow(0)
	}
	a.status.set(a.t("双击报告可继续复核。原始账单不会被修改。"))
	if err != nil {
		a.status.set(a.t("无法读取报告目录，请检查权限。"))
	}
	a.show(selectButton)
}

func (a *workbench) choose(paths []string) {
	if len(paths) > maxFiles {
		a.warn("每批最多 32 份账单。")
		return
	}
	var all []string
	for _, f := range a.files {
		all = append(all, f.path)
	}
	for _, p := range paths {
		if strings.HasPrefix(p, "-") {
			a.status.set(a.t("此版本只提供桌面窗口。请在窗口中选择账单。"))
			return
		}
		full, err := filepath.Abs(p)
		if err != nil {
			a.warn("无法识别文件路径。")
			return
		}
		found := false
		for _, old := range all {
			if strings.EqualFold(old, full) {
				found = true
				break
			}
		}
		if !found {
			all = append(all, full)
		}
	}
	files, err := selectStatements(all)
	if err != nil {
		a.warn(err.Error())
		return
	}
	for i, old := range a.files {
		files[i].label = old.label
	}
	a.files = files
	a.home()
}
func (a *workbench) accountEditor(i int) {
	a.reset(a.home)
	a.headingText(a.t("账户标签"))
	f := &a.files[i]
	a.strong(filepath.Base(f.path), 24, 100, -24)
	a.label(a.t("为这一份文件的所有交易指定账户，例如微信主号、支付宝小号或经营卡。不同账户请使用不同标签。"), 24, 154, -24, 50)
	a.label(a.t("手填优先。留空沿用账单或文件名中 [方括号] 的标签，保留原支付方式和卡尾。"), 24, 209, -24, 48)
	a.label(a.t("账户标签（选填）"), 24, 272, 165, 26)
	input := a.edit(f.label, 190, 266, -154, 34, false)
	save := func() {
		label := input.text()
		if !model.ValidAccountLabel(label) {
			a.warn("请使用 32 字以内的简称，避免斜杠、冒号和方括号。")
			input.focus()
			return
		}
		f.label = label
		a.home()
		a.status.set(a.t("已更新所选文件的账户标签。开始清洗后可在交易详情中核对。"))
	}
	a.enter[input.h] = save
	a.button(a.t("应用到此文件"), 24, 340, 150, save)
	a.button(a.t("取消"), 186, 340, 100, a.home)
	a.show(input)
}

func (a *workbench) start() {
	for i, f := range a.files {
		if f.scan && f.checked == "" {
			a.checkScan(i)
			return
		}
	}
	a.open("")
}

func (a *workbench) open(id string) {
	label := a.t("正在读取报告和复核记录…")
	if id == "" {
		label = a.t("正在识别、核对并保存账单…")
	}
	a.work(label, func() func() {
		r, err := openLocal(a.store.root, id, a.files)
		if err != nil {
			return func() { a.warn(err.Error()) }
		}
		values := url.Values{"view": {"all_valid"}}
		page, err := r.session.Query(values)
		return func() {
			if err != nil {
				a.warn(err.Error())
				return
			}
			a.active, a.filter, a.page = r, values, page
			if id == "" {
				a.files = nil
			}
			a.transactions()
		}
	})
}
func (a *workbench) query(v url.Values) {
	a.work(a.t("正在更新明细…"), func() func() {
		page, err := a.active.session.Query(v)
		return func() {
			if err != nil {
				a.warn(err.Error())
				return
			}
			a.filter, a.page = v, page
			a.transactions()
		}
	})
}
func (a *workbench) turn(n int) {
	v, _ := url.ParseQuery(a.filter.Encode())
	v.Set("page", strconv.Itoa(n))
	a.query(v)
}
