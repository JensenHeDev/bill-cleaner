package main

import (
	"unsafe"

	"github.com/JensenHeDev/bill-cleaner/internal/i18n"
)

func (a *workbench) appSettings() {
	a.reset(a.home)
	a.headingText(a.t("应用设置"))
	a.strong(a.t("界面语言"), 24, 100, -24)
	selected := 0
	if a.language == i18n.English {
		selected = 1
	}
	languages := a.combo([]string{"简体中文", "English"}, selected, 24, 145, 280)
	a.label(a.t("仅更改界面语言。账单原文、报告和导出内容保持不变。"), 24, 198, -24, 52)
	save := func() {
		language := i18n.Chinese
		if languages.index() == 1 {
			language = i18n.English
		}
		if err := saveUISettings(a.store.root, uiSettings{Language: language}); err != nil {
			a.warn("无法保存语言设置，请检查本机目录权限。")
			return
		}
		a.language = language
		user32.NewProc("SetWindowTextW").Call(a.hwnd, uintptr(unsafe.Pointer(wide(a.t(title)))))
		a.home()
		a.status.set(a.t("已保存语言设置。"))
	}
	a.button(a.t("保存语言"), 24, 270, 158, save)
	a.button(a.t("取消"), 196, 270, 110, a.home)
	a.show(languages)
}
