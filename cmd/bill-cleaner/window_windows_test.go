package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/internal/parser"
	"github.com/JensenHeDev/bill-cleaner/internal/review"
	"github.com/JensenHeDev/bill-cleaner/testdata"
)

func TestNativeWindow(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	ready := make(chan uintptr, 1)
	done := make(chan error, 1)
	go func() { done <- runDesktop([]string{sample("bank.csv")}, ready) }()
	select {
	case hwnd := <-ready:
		if hwnd == 0 {
			t.Fatal("no window")
		}
		// Drive native controls through their real notification stack.
		// A screen change must not tear down the button during BM_CLICK.
		click := func(label string) {
			t.Helper()
			deadline := time.Now().Add(4 * time.Second)
			for time.Now().Before(deadline) {
				button, _, _ := user32.NewProc("FindWindowExW").Call(hwnd, 0, uintptr(unsafe.Pointer(wide("Button"))), uintptr(unsafe.Pointer(wide(label))))
				if button != 0 {
					user32.NewProc("PostMessageW").Call(button, 0xf5, 0, 0)
					return
				}
				time.Sleep(10 * time.Millisecond)
			}
			user32.NewProc("PostMessageW").Call(hwnd, 0x10, 0, 0)
			t.Fatal("native control not ready", label)
		}
		click("开始清洗")
		for range 3 {
			click("分类统计")
			click("返回")
		}
		click("本地报告")
		// Let the posted action finish before asking the UI thread to quit.
		deadline := time.Now().Add(4 * time.Second)
		for {
			button, _, _ := user32.NewProc("FindWindowExW").Call(hwnd, 0, uintptr(unsafe.Pointer(wide("Button"))), uintptr(unsafe.Pointer(wide("选择文件…"))))
			if button != 0 {
				break
			}
			if time.Now().After(deadline) {
				t.Error("home navigation timeout")
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		user32.NewProc("PostMessageW").Call(hwnd, 0x10, 0, 0)
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(4 * time.Second):
			t.Fatal("shutdown timeout")
		}
	case err := <-done:
		t.Fatal("startup", err)
	case <-time.After(8 * time.Second):
		t.Fatal("startup timeout")
	}
}

func TestNativeRoundTrip(t *testing.T) {
	root := t.TempDir()
	paths := []string{sample("wechat.xlsx"), sample("bank.csv"), sample("alipay_mixed.csv")}
	files, err := selectStatements(paths)
	if err != nil {
		t.Fatal(err)
	}
	current, err := readStatements(files)
	if err != nil {
		t.Fatal(err)
	}
	var txs []model.Transaction
	for _, path := range paths {
		if err := parser.ParseFile(path, func(tx model.Transaction) error { txs = append(txs, tx); return nil }); err != nil {
			t.Fatal(err)
		}
	}
	want, err := engine.Clean(txs, nil)
	if err != nil || !reflect.DeepEqual(current, want) {
		t.Fatal("desktop import differs from checked pipeline", err)
	}
	r, err := openLocal(root, "", files)
	if err != nil {
		t.Fatal(err)
	}
	p, err := r.session.Query(url.Values{"view": {"all_valid"}})
	if err != nil || p.Input != 7 || p.Exported != 6 || p.Pending != 4 {
		t.Fatal("totals", err)
	}
	row := p.Items[0]
	_, err = r.session.Apply(review.Batch{IDs: []string{row.ID}, Revision: p.Revision, Annotation: &model.Annotation{Note: "合成备注", Tags: "测试"}, Category: model.Dining, Confirm: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = r.session.Apply(review.Batch{IDs: []string{row.ID}, Revision: p.Revision, Category: model.Other}); err == nil {
		t.Fatal("stale edit accepted")
	}
	tmp := t.TempDir()
	copyPath := filepath.Join(tmp, "original.csv")
	if err := os.WriteFile(copyPath, []byte("synthetic"), 0600); err != nil {
		t.Fatal(err)
	}
	r.inputs = append(r.inputs, copyPath)
	if r.export(root, copyPath, "csv", nil) == nil || string(read(t, copyPath)) != "synthetic" {
		t.Fatal("input overwritten")
	}
	if r.export(root, filepath.Join(root, r.id+".json"), "json", nil) == nil {
		t.Fatal("report overwritten")
	}
	reopened, err := openLocal(root, r.id, nil)
	if err != nil {
		t.Fatal(err)
	}
	d, ok := reopened.session.Detail(row.ID)
	if !ok || d.Note != "合成备注" || d.Tags != "测试" || !d.Locked {
		t.Fatal("missing saved edit")
	}
	for _, format := range []string{"json", "csv", "ledger", "xlsx", "beancount"} {
		path := filepath.Join(tmp, format)
		if err := reopened.export(root, path, format, nil); err != nil {
			t.Fatal(format, err)
		}
		if data := read(t, path); len(data) == 0 || format == "ledger" && bytes.Count(data, []byte("transaction_id")) != 6 {
			t.Fatal(format)
		}
	}
	if _, err := reopened.session.Query(url.Values{"from": {"2026-02-31"}}); err == nil {
		t.Fatal("invalid dates")
	}
	bad, err := selectStatements([]string{sample("bank.csv"), sample("rules.json")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = openLocal(root, "", bad); err == nil {
		t.Fatal("partial batch saved")
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 2 {
		t.Fatal("unexpected files")
	}
}

func TestNativeScan(t *testing.T) {
	raw := "2026-02-18 11:01:22    -12.30\r\n2026-02-19  10.00  520.00\r\n"
	draft := scanDraft(raw)
	if !strings.Contains(scanDraft("2026 一02 ·03\t一12\t．50\r\n"), "2026-02-03,12.50,支出,") {
		t.Fatal("split OCR punctuation")
	}
	if !strings.Contains(draft, "12.30,支出") || strings.Count(draft, "\n") != 1 {
		t.Fatal("unsafe candidates")
	}
	f := statement{path: "demo.png", scan: true, size: 1}
	if _, err := readStatements([]statement{f}); err == nil {
		t.Fatal("unchecked image")
	}
	f.checked = scanHeader + draft
	if r, err := readStatements([]statement{f}); err != nil || r.Entries[0].AmountCents != 1230 {
		t.Fatal("invalid scan data", err)
	}
	if os.Getenv("BILL_CLEANER_TEST_OCR") != "1" {
		return
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 240, 120))); err != nil {
		t.Fatal(err)
	}
	f.path = filepath.Join(t.TempDir(), "scan.png")
	if err := os.WriteFile(f.path, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	f.size = int64(buf.Len())
	p, err := recognizePage(f, 0)
	if err != nil || p.Pages != 1 || !bytes.HasPrefix(p.Preview, []byte("BM")) {
		t.Fatal("native image reader", err)
	}
}

func BenchmarkNative100K(b *testing.B) {
	root := b.TempDir()
	path := filepath.Join(root, "bank.csv")
	f, err := os.Create(path)
	if err != nil {
		b.Fatal(err)
	}
	out := bufio.NewWriter(f)
	if err = testdata.BankRows(out, 100000); err != nil {
		b.Fatal(err)
	}
	if err = out.Flush(); err != nil {
		b.Fatal(err)
	}
	f.Close()
	files, err := selectStatements([]string{path})
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		app, err := openLocal(root, "", files)
		if err != nil {
			b.Fatal(err)
		}
		p, err := app.session.Query(url.Values{"view": {"all_valid"}})
		if err != nil || p.Input != 100000 {
			b.Fatal("unexpected batch")
		}
	}
}

func TestNativeLists(t *testing.T) {
	root := t.TempDir()
	if err := saveSetting(filepath.Join(root, "audit-rules.json"), []engine.AuditRule{{Field: "merchant", Keyword: "合成", Category: model.Dining}}); err != nil {
		t.Fatal(err)
	}
	one, two := "合成", "样本"
	if err := saveSetting(filepath.Join(root, "transfer-lists.json"), transferLists{&one, &two}); err != nil {
		t.Fatal(err)
	}
	v, err := auditLoader(root)()
	if err != nil || len(v.Rules) != 1 || len(v.Names) != 2 {
		t.Fatal("settings", err)
	}
	if !json.Valid(read(t, filepath.Join(root, "transfer-lists.json"))) {
		t.Fatal("invalid settings")
	}
}
