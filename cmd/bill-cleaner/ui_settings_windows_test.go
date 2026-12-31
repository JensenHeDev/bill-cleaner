package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
	"unsafe"
)

func TestNativeLanguageSwitchAndRestart(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	for step := range 3 {
		func() {
			ready := make(chan uintptr, 1)
			done := make(chan error, 1)
			go func() { done <- runDesktop([]string{sample("bank.csv")}, ready) }()
			var hwnd uintptr
			select {
			case hwnd = <-ready:
			case err := <-done:
				t.Fatal(err)
			case <-time.After(6 * time.Second):
				t.Fatal("window timeout")
			}
			defer func() {
				user32.NewProc("PostMessageW").Call(hwnd, 0x10, 0, 0)
				select {
				case err := <-done:
					if err != nil {
						t.Error(err)
					}
				case <-time.After(6 * time.Second):
					t.Error("shutdown timeout")
				}
			}()
			find := func(class, label string) control {
				t.Helper()
				until := time.Now().Add(5 * time.Second)
				for time.Now().Before(until) {
					var name *uint16
					if label != "" {
						name = wide(label)
					}
					h, _, _ := user32.NewProc("FindWindowExW").Call(hwnd, 0, uintptr(unsafe.Pointer(wide(class))), uintptr(unsafe.Pointer(name)))
					if h != 0 {
						return control{h: h}
					}
					time.Sleep(10 * time.Millisecond)
				}
				t.Fatal("missing control", class, label)
				return control{}
			}
			click := func(label string) { t.Helper(); find("Button", label).msg(0xf5, 0, 0) }
			if step == 0 {
				click("应用设置")
				find("ComboBox", "").msg(0x14e, 1, 0)
				click("保存语言")
				find("Button", "App settings")
				click("Start cleaning")
				click("Categories")
				click("Back")
				click("Reports")
				find("Button", "Open report")
			} else if step == 1 {
				click("Open report")
				click("View and edit")
				click("Back to list")
				click("Reports")
				click("App settings")
				find("ComboBox", "").msg(0x14e, 0, 0)
				click("Save language")
				find("Button", "应用设置")
			} else {
				find("Button", "选择文件…")
				root, _ := reportsDirectory()
				if _, err := os.Stat(filepath.Join(root, uiSettingsFile)); err != nil {
					t.Fatal(err)
				}
			}
		}()
	}
}

func TestEnglishScanDraft(t *testing.T) {
	const draft = "2026-01-01,12.00,支出,收入商户\r\n"
	if got := englishScanDraft(draft); got != "2026-01-01,12.00,expense,收入商户\r\n" || !validScanKind("expense") || validScanKind("Check") {
		t.Fatal(got)
	}
	f := statement{path: "test.png", scan: true, size: 1, checked: scanHeader + englishScanDraft(draft)}
	r, err := readStatements([]statement{f})
	if err != nil || len(r.Entries) != 1 || r.Entries[0].Kind != "expense" || r.Entries[0].Merchant != "收入商户" {
		t.Fatal("English scan did not preserve the transaction", err)
	}
}
