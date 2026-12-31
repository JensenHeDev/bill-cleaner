//go:build !desktop

package main

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
)

func TestUniversalImport(t *testing.T) {
	const tsv = "日期\t支出\t收入\n20260102\t\t2.50\n"
	const data = `{"date":"20260103","amount_cents":1234,"kind":"expense","source":"wechat"}`
	dir := t.TempDir()
	first, second := filepath.Join(dir, "first"), filepath.Join(dir, "second.xls")
	writeFile(t, first, []byte(tsv))
	writeFile(t, second, []byte(data))
	report := filepath.Join(dir, "report.json")
	var summary engine.Summary
	if json.Unmarshal(execute(t, "clean", "-out", report, first, second), &summary) != nil || summary.Exported != 2 {
		t.Fatal("mixed CLI import")
	}
	root := t.TempDir()
	h := newDesktop(localHost, root, func() {})
	upload := func(last string) (int, string) {
		var buf bytes.Buffer
		form := multipart.NewWriter(&buf)
		for i, s := range []string{tsv, last} {
			w, err := form.CreateFormFile("files", []string{"no-extension", "bank.weird"}[i])
			if err != nil {
				t.Fatal(err)
			}
			if _, err = io.WriteString(w, s); err != nil {
				t.Fatal(err)
			}
		}
		if err := form.Close(); err != nil {
			t.Fatal(err)
		}
		resp := localRequest(h, "/api/import", buf.Bytes(), form.FormDataContentType())
		return resp.Code, resp.Body.String()
	}
	for _, bad := range []string{"%PDF-1.7", "invalid\x00", data + "\n" + `{"date":"SECRET","amount":1}`} {
		code, msg := upload(bad)
		entries, _ := os.ReadDir(root)
		if code != 400 || !strings.Contains(msg, "第 2 个文件") || strings.Contains(msg, "SECRET") || len(entries) != 0 {
			t.Fatal("partial or non-private import", code)
		}
	}
	const card = "250512 250513 0007网上消费 合成\n商户\n13.04/CNY-13.04/CNY\n"
	code, message := upload(card + "250513 250514 0007网上消费 PRIVATE4.05/CNY")
	if entries, _ := os.ReadDir(root); code != 400 || len(entries) != 0 || !strings.Contains(message, "第 4 行") || strings.Contains(message, "PRIVATE") {
		t.Fatal("incomplete card statement not safely rejected")
	}
	if code, _ := upload(card); code != 200 {
		t.Fatal("card text import failed", code)
	}
	if code, _ := upload(data); code != 200 {
		t.Fatal("mixed HTTP import", code)
	}
	for _, asset := range []string{"/statement-pdf.mjs", "/card-pdf.mjs", "/image-import.mjs", "/pdfjs/pdf.min.mjs", "/pdfjs/pdf.worker.min.mjs"} {
		res := localRequest(h, asset, nil, "")
		if res.Code != 200 || !strings.HasPrefix(res.Header().Get("Content-Type"), "text/javascript") {
			t.Fatal("missing offline module", asset)
		}
	}
	res := localRequest(h, "/api/ocr", []byte("not an image"), "image/png")
	if res.Code != 400 && res.Code != 501 {
		t.Fatal("invalid image accepted", res.Code)
	}
}
