//go:build !desktop

package main

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTransferListsRestartAndReplay(t *testing.T) {
	root := t.TempDir()
	open := func() http.Handler { return newDesktop(localHost, root, func() {}) }
	h := open()
	const lists = "/api/transfer-lists"
	const media = "application/json"
	const config = `{"self":"张三","contacts":"李四"}`
	if initial := localRequest(h, lists, nil, ""); initial.Code != 200 || strings.TrimSpace(initial.Body.String()) != `{"self":"","contacts":""}` {
		t.Fatal("empty initial settings")
	}
	if localRequest(h, lists, []byte(config), media).Code != 204 ||
		localRequest(h, lists, []byte(`null`), media).Code != 400 ||
		localRequest(h, lists, []byte(`{"self":""}`), media).Code != 400 ||
		localRequest(h, lists, []byte(`{"extra":true}`), media).Code != 400 ||
		localRequest(h, lists, []byte(config), "text/plain").Code != 415 {
		t.Fatal("list settings")
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("files", "anonymous.csv")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte("交易时间,交易对方,收支,金额\n2026-01-01 00:00:00,张三,支出,80.00\n2026-01-02 00:00:00,李四,收入,80.00\n"))
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	out := localRequest(h, "/api/import", body.Bytes(), form.FormDataContentType())
	var importResult struct{ URL string }
	if out.Code != 200 || json.Unmarshal(out.Body.Bytes(), &importResult) != nil || importResult.URL == "" {
		t.Fatal("synthetic import", out.Code)
	}
	path := importResult.URL + "api/reviews/contacts"
	var preview struct {
		Revision int64
		Count    int `json:"matched_count"`
	}
	if json.Unmarshal(localRequest(h, path, []byte(`{"names":"张三,李四"}`), media).Body.Bytes(), &preview) != nil || preview.Count != 2 {
		t.Fatal("preview")
	}
	apply, _ := json.Marshal(map[string]any{"revision": preview.Revision, "expected": 2, "apply": true, "names": "张三,李四"})
	if localRequest(h, path, apply, media).Code != 200 {
		t.Fatal("apply")
	}
	h = open()
	if out := localRequest(h, lists, nil, ""); out.Code != 200 || strings.TrimSpace(out.Body.String()) != config {
		t.Fatal("lists not restored")
	}
	var history []struct{ ID string }
	if json.Unmarshal(localRequest(h, "/api/history", nil, "").Body.Bytes(), &history) != nil || len(history) != 1 ||
		localRequest(h, "/api/open/"+history[0].ID, []byte{}, "").Code != 200 {
		t.Fatal("report history")
	}
	log, err := os.ReadFile(filepath.Join(root, history[0].ID+".jsonl"))
	if err != nil || bytes.Contains(log, []byte("张三")) || bytes.Contains(log, []byte("李四")) || bytes.Count(log, []byte("\n")) != 1 {
		t.Fatal("list or multiple writes in log")
	}
	page := localRequest(h, importResult.URL+"api/reviews?view=all_valid&kind=transfer", nil, "")
	if page.Code != 200 || !strings.Contains(page.Body.String(), `"matched_count":2`) || !strings.Contains(page.Body.String(), `"transfer":"160.00"`) {
		t.Fatal("transfer log replay")
	}
}
