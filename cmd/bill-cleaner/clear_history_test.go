//go:build !desktop

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const clearEndpoint = "/api/history/clear"

func importForClear(t *testing.T, h http.Handler) string {
	t.Helper()
	body, typ := form(t, "bank.csv")
	res := localRequest(h, "/api/import", body, typ)
	var result struct{ URL string }
	if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &result) != nil {
		t.Fatal("synthetic import failed", res.Code)
	}
	id := strings.TrimSuffix(strings.TrimPrefix(result.URL, "/review/"), "/")
	if !validBatch(id) {
		t.Fatal("bad batch ID")
	}
	return id
}

func clearPayload(ids ...string) []byte {
	body, _ := json.Marshal(map[string]any{"ids": ids, "confirm": true})
	return body
}

func TestClearHistoryConfirmedScopeAndRestart(t *testing.T) {
	dir := t.TempDir()
	open := func() http.Handler { return newDesktop(localHost, dir, func() {}) }
	h := open()
	var ids []string
	for range 6 {
		ids = append(ids, importForClear(t, h))
	}
	last := ids[len(ids)-1]
	prefix := "/review/" + last + "/"
	keep := []string{"audit-rules.json", "transfer-lists.json", "export.json", "original.csv", "notes.jsonl", "20261201T000000.000000000Z.jsonl", "other.json.backup"}
	sampleContent := func(name string) string {
		if name == "audit-rules.json" {
			return "[]"
		}
		return "anonymous"
	}
	for _, name := range keep {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(sampleContent(name)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "20261202T000000.000000000Z.json"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, ids[0]+".jsonl")); err != nil {
		t.Fatal(err)
	}
	// Simulate a stale confirmation that predates a new upload.
	if out := localRequest(h, clearEndpoint, clearPayload(ids[:5]...), "application/json"); out.Code != 409 {
		t.Fatal("stale list accepted", out.Code)
	}
	if out := localRequest(h, prefix+"api/reviews", nil, ""); out.Code != 200 {
		t.Fatal("stale clear invalidated active report")
	}
	if out := localRequest(h, clearEndpoint, clearPayload(ids...), "application/json; charset=utf-8"); out.Code != 200 || strings.TrimSpace(out.Body.String()) != `{"cleared":6}` {
		t.Fatal("clear failed", out.Code)
	}
	for _, id := range ids {
		for _, ext := range []string{".json", ".jsonl"} {
			if _, err := os.Lstat(filepath.Join(dir, id+ext)); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("batch remained")
			}
		}
	}
	for _, name := range keep {
		if string(read(t, filepath.Join(dir, name))) != sampleContent(name) {
			t.Fatal("unrelated file changed")
		}
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != len(keep)+1 {
		t.Fatal("unexpected directory contents")
	}
	for _, server := range []http.Handler{h, open()} {
		if out := localRequest(server, "/api/history", nil, ""); out.Code != 200 || strings.TrimSpace(out.Body.String()) != "[]" {
			t.Fatal("history is not empty")
		}
		if out := localRequest(server, prefix, nil, ""); out.Code != 303 || out.Header().Get("Location") != "/" {
			t.Fatal("stale page")
		}
		if localRequest(server, prefix+"api/reviews", nil, "").Code != 409 ||
			localRequest(server, prefix+"api/reviews/batch", []byte("{}"), "application/json").Code != 409 ||
			localRequest(server, prefix+"api/export/json", nil, "").Code != 409 ||
			localRequest(server, "/api/open/"+last, []byte{}, "").Code != 422 {
			t.Fatal("old batch still accessible")
		}
	}
	id := importForClear(t, h)
	if localRequest(h, clearEndpoint, clearPayload(ids...), "application/json").Code != 409 ||
		localRequest(h, "/review/"+id+"/api/reviews", nil, "").Code != 200 {
		t.Fatal("replay affected new batch")
	}
}

func TestClearHistoryGuards(t *testing.T) {
	dir := t.TempDir()
	h := newDesktop(localHost, dir, func() {})
	id := importForClear(t, h)
	path := filepath.Join(dir, id+".json")
	original := read(t, path)
	for _, tc := range []struct {
		data   []byte
		media  string
		status int
	}{
		{clearPayload(id), "text/plain", 415},
		{[]byte(`{"ids":["` + id + `"]}`), "application/json", 400},
		{[]byte(`{"confirm":true,"ids":[]}`), "application/json", 400},
		{clearPayload("../" + id), "application/json", 400},
		{clearPayload("transfer-lists"), "application/json", 400},
		{clearPayload(id, id), "application/json", 400},
		{clearPayload("20260404T101010.000000001Z"), "application/json", 409},
		{append(clearPayload(id), []byte("{}")...), "application/json", 400},
	} {
		if res := localRequest(h, clearEndpoint, tc.data, tc.media); res.Code != tc.status {
			t.Fatalf("got %d want %d", res.Code, tc.status)
		}
	}
	for _, foreign := range []bool{false, true} {
		req := httptest.NewRequest("POST", "http://"+localHost+clearEndpoint, bytes.NewReader(clearPayload(id)))
		req.Header.Set("Content-Type", "application/json")
		if foreign {
			req.Header.Set("Origin", "https://example.invalid")
			req.Header.Set("X-Bill-Cleaner", "local")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != 403 {
			t.Fatal("request guard", w.Code)
		}
	}
	if localRequest(h, clearEndpoint, nil, "").Code != 405 || !bytes.Equal(original, read(t, path)) {
		t.Fatal("guard changed file")
	}
}

func TestClearHistoryBusyAndInvalidLog(t *testing.T) {
	dir := t.TempDir()
	h := newDesktop(localHost, dir, func() {})
	a, b := importForClear(t, h), importForClear(t, h)
	app := &desktopApp{root: dir}
	app.mu.RLock()
	blocked := localRequest(http.HandlerFunc(app.clearHistory), clearEndpoint, clearPayload(a, b), "application/json")
	app.mu.RUnlock()
	if blocked.Code != 409 {
		t.Fatal("concurrent review not protected")
	}
	log := filepath.Join(dir, a+".jsonl")
	if err := os.Remove(log); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(log, 0700); err != nil {
		t.Fatal(err)
	}
	if res := localRequest(h, clearEndpoint, clearPayload(a, b), "application/json"); res.Code != 409 {
		t.Fatal("non-file target", res.Code)
	}
	for _, name := range []string{a + ".json", b + ".json", b + ".jsonl"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatal("partial deletion on failed preflight")
		}
	}
	if localRequest(h, "/review/"+b+"/api/reviews", nil, "").Code != 200 {
		t.Fatal("active report invalidated by failed clear")
	}
}
