//go:build !desktop

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/internal/review"
	"github.com/JensenHeDev/bill-cleaner/testdata"
)

func form(t testing.TB, names ...string) ([]byte, string) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for _, name := range names {
		part, err := writer.CreateFormFile("files", name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = part.Write(read(t, sample(name))); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return body.Bytes(), writer.FormDataContentType()
}

const localHost = "127.0.0.1:8421"

func localRequest(h http.Handler, path string, data []byte, media string) *httptest.ResponseRecorder {
	method := "GET"
	if data != nil {
		method = "POST"
	}
	req := httptest.NewRequest(method, "http://"+localHost+path, bytes.NewReader(data))
	req.Header.Set("Origin", "http://"+localHost)
	req.Header.Set("Content-Type", media)
	req.Header.Set("X-Bill-Cleaner", "local")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func TestImportAtomicAndPrivate(t *testing.T) {
	dir := t.TempDir()
	h := newDesktop(localHost, dir, func() { t.Fatal("unexpected shutdown") })
	body, typ := form(t, "wechat.xlsx", "rules.json")
	tooMany := make([]string, maxFiles+1)
	for i := range tooMany {
		tooMany[i] = "bank.csv"
	}
	many, manyType := form(t, tooMany...)
	broken := bytes.Replace(body, []byte("rules.json"), []byte("rules.csv"), 1)
	for _, tc := range []struct {
		body []byte
		typ  string
	}{
		{body, typ}, {broken, typ}, {body[:len(body)-20], typ}, {many, manyType}, {[]byte(""), "application/json"},
	} {
		res := localRequest(h, "/api/import", tc.body, tc.typ)
		if res.Code != 400 || strings.Contains(res.Body.String(), "合成") || strings.Contains(res.Body.String(), "rules") {
			t.Fatal("invalid batch accepted or data echoed", res.Code)
		}
	}
	for _, path := range []string{"/api/import", "/api/open/bad", "/api/quit"} {
		req := httptest.NewRequest("POST", "http://"+localHost+path, bytes.NewReader(body))
		req.Header.Set("Content-Type", typ)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != 403 {
			t.Fatal("missing local header accepted")
		}
	}
	if localRequest(h, "/api/open/invalid", []byte{}, "").Code != 400 {
		t.Fatal("invalid report ID accepted")
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 0 {
		t.Fatal("partial report persisted", err)
	}
}

func TestDesktopRestoreAndIsolation(t *testing.T) {
	dir := t.TempDir()
	open := func() http.Handler { return newDesktop(localHost, dir, func() {}) }
	h := open()
	body, typ := form(t, "wechat.xlsx", "alipay_mixed.csv", "bank.csv")
	importBatch := func() string {
		t.Helper()
		result := localRequest(h, "/api/import", body, typ)
		var batch struct{ URL string }
		if result.Code != 200 || json.Unmarshal(result.Body.Bytes(), &batch) != nil || !strings.HasPrefix(batch.URL, "/review/") {
			t.Fatal("import", result.Code)
		}
		return batch.URL
	}
	first := importBatch()
	id := strings.TrimSuffix(strings.TrimPrefix(first, "/review/"), "/")
	base := filepath.Join(dir, id+".json")
	original := read(t, base)
	var p struct {
		Revision                     int64
		Pending, Exported, Confirmed int
		Items                        []struct {
			Fingerprint string
			Category    model.Category
			Kind        model.Kind
		}
	}
	load := func() {
		t.Helper()
		w := localRequest(h, first+"api/reviews", nil, "")
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &p) != nil {
			t.Fatal("review page", w.Code)
		}
	}
	load()
	if p.Pending != 4 || p.Exported != 6 || len(p.Items) != 4 {
		t.Fatal("incorrect desktop queue")
	}
	refundIndex := -1
	for i, item := range p.Items {
		if item.Kind == model.Refund {
			refundIndex = i
		}
	}
	if refundIndex < 0 {
		t.Fatal("missing refund")
	}
	refund := p.Items[refundIndex].Fingerprint
	for _, confirm := range []bool{false, true} {
		data, _ := json.Marshal(map[string]any{"revision": p.Revision, "fingerprint": refund, "category": "shopping", "confirm": confirm})
		if w := localRequest(h, first+"api/reviews", data, "application/json"); w.Code != 204 {
			t.Fatal("edit", w.Code)
		}
		load()
		if !confirm && (p.Pending != 4 || p.Items[refundIndex].Category != model.Shopping) {
			t.Fatal("category was not saved independently")
		}
	}
	if p.Pending != 3 || p.Confirmed != 1 || !bytes.Equal(original, read(t, base)) {
		t.Fatal("unexpected snapshot changes")
	}
	before := localRequest(h, first+"api/export/ledger", nil, "").Body.Bytes()
	var ledger []struct {
		ID       string `json:"transaction_id"`
		Category model.Category
	}
	if json.Unmarshal(before, &ledger) != nil || len(ledger) != 6 || ledger[1].ID != refund || ledger[1].Category != model.Shopping {
		t.Fatal("wrong edited ledger")
	}
	second := importBatch()
	if first == second || localRequest(h, first+"api/export/ledger", nil, "").Code != 409 {
		t.Fatal("stale tab crossed batches")
	}
	h = open()
	history := localRequest(h, "/api/history", nil, "")
	if history.Code != 200 || !strings.Contains(history.Body.String(), id) || strings.Contains(history.Body.String(), refund) {
		t.Fatal("history")
	}
	logPath := base + "l"
	valid := read(t, logPath)
	writeFile(t, logPath, append(valid, []byte(`{"partial"`)...))
	if localRequest(h, "/api/open/"+id, []byte{}, "").Code != 200 || !bytes.Equal(valid, read(t, logPath)) {
		t.Fatal("incomplete tail not recovered")
	}
	load()
	if p.Pending != 3 || p.Confirmed != 1 || !bytes.Equal(before, localRequest(h, first+"api/export/ledger", nil, "").Body.Bytes()) {
		t.Fatal("changes lost on restart")
	}
	writeFile(t, logPath, append(valid, []byte("{}\n")...))
	if localRequest(open(), "/api/open/"+id, []byte{}, "").Code != 422 {
		t.Fatal("accepted corrupt completed log entry")
	}
}

func TestDoubleClickOpensLoopback(t *testing.T) {
	root := t.TempDir()
	for _, key := range []string{"LOCALAPPDATA", "XDG_CONFIG_HOME", "HOME"} {
		t.Setenv(key, root)
	}
	opened := make(chan string, 1)
	done := make(chan error, 1)
	go func() {
		done <- runWithBrowser(nil, io.Discard, func(address string) error { opened <- address; return nil })
	}()
	select {
	case address := <-opened:
		if !strings.HasPrefix(address, "http://127.0.0.1:") {
			t.Fatal("unexpected browser address")
		}
		client := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		res, err := client.Get(address)
		if err != nil {
			t.Fatal(err)
		}
		html, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil || !bytes.Contains(html, []byte("拖入账单文件")) {
			t.Fatal("missing drop target")
		}
		req, err := http.NewRequest("POST", address+"api/quit", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-Bill-Cleaner", "local")
		res, err = client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 204 {
			t.Fatal("quit", res.StatusCode)
		}
	case err := <-done:
		t.Fatal("no browser request", err)
	case <-time.After(5 * time.Second):
		t.Fatal("startup timeout")
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("quit timeout")
	}
}

func TestDesktopProcess(t *testing.T) {
	if testing.Short() {
		t.Skip("launches a standalone program")
	}
	exe := buildStandalone(t)
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	for pass := 0; pass < 2; pass++ {
		cmd := exec.CommandContext(ctx, exe, "ui", "-no-open")
		cmd.Dir = filepath.Dir(exe)
		cmd.Env = append(os.Environ(), "LOCALAPPDATA="+dir, "XDG_CONFIG_HOME="+dir, "HOME="+dir)
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err = cmd.Start(); err != nil {
			t.Fatal(err)
		}
		line, err := bufio.NewReader(stdout).ReadString('\n')
		if err != nil || !strings.HasPrefix(line, "http://127.0.0.1:") {
			t.Fatal("startup", err)
		}
		address := strings.TrimSpace(line)
		client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		call := func(path string, data []byte, typ string) []byte {
			t.Helper()
			method := "GET"
			if data != nil {
				method = "POST"
			}
			req, err := http.NewRequestWithContext(ctx, method, address+path, bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("X-Bill-Cleaner", "local")
			req.Header.Set("Content-Type", typ)
			req.Header.Set("Origin", strings.TrimSuffix(address, "/"))
			res, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			b, err := io.ReadAll(res.Body)
			if err != nil || res.StatusCode/100 != 2 {
				t.Fatal(path, res.StatusCode, err)
			}
			return b
		}
		if !bytes.Contains(call("", nil, ""), []byte("/home.js")) || len(call("home.css", nil, "")) == 0 || len(call("home.js", nil, "")) == 0 {
			t.Fatal("missing embedded import page")
		}
		if pass == 0 {
			body, typ := form(t, "bank.csv", "wechat.xlsx", "alipay_mixed.csv")
			call("api/import", body, typ)
		}
		var history []struct{ ID string }
		if json.Unmarshal(call("api/history", nil, ""), &history) != nil || len(history) != 1 || !validBatch(history[0].ID) {
			t.Fatal("no saved report")
		}
		call("api/open/"+history[0].ID, []byte{}, "")
		prefix := "review/" + history[0].ID + "/"
		if !bytes.Contains(call(prefix+"api/reviews", nil, ""), []byte(`"pending":4`)) || bytes.Count(call(prefix+"api/export/ledger", nil, ""), []byte("transaction_id")) != 6 {
			t.Fatal("desktop projection")
		}
		call("api/quit", []byte{}, "")
		if err = cmd.Wait(); err != nil {
			t.Fatal("did not exit gracefully", err)
		}
	}
}

func BenchmarkDesktop100K(b *testing.B) {
	var csv bytes.Buffer
	if err := testdata.BankRows(&csv, 100000); err != nil {
		b.Fatal(err)
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	file, err := form.CreateFormFile("files", "bank.csv")
	if err != nil {
		b.Fatal(err)
	}
	_, _ = file.Write(csv.Bytes())
	_ = form.Close()
	b.Run("import", func(b *testing.B) {
		h := newDesktop(localHost, b.TempDir(), func() {})
		for b.Loop() {
			if r := localRequest(h, "/api/import", body.Bytes(), form.FormDataContentType()); r.Code != 200 {
				b.Fatal("import", r.Code)
			}
		}
	})
	b.Run("syncedEdit", func(b *testing.B) {
		r, err := engine.Clean(testdata.Pairs(50000, false), nil)
		if err != nil {
			b.Fatal(err)
		}
		save, err := openChanges(filepath.Join(b.TempDir(), "decisions.jsonl"), r)
		if err != nil {
			b.Fatal(err)
		}
		h := review.NewSession(localHost, r, save)
		var p struct {
			Revision int64
			Items    []struct{ Fingerprint string }
		}
		for b.Loop() {
			if err := json.Unmarshal(localRequest(h, "/api/reviews", nil, "").Body.Bytes(), &p); err != nil {
				b.Fatal(err)
			}
			body, _ := json.Marshal(map[string]any{"revision": p.Revision, "fingerprint": p.Items[0].Fingerprint, "category": "shopping", "confirm": false})
			if localRequest(h, "/api/reviews", body, "application/json").Code != 204 {
				b.Fatal("edit")
			}
		}
	})
}
