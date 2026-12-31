//go:build !desktop

package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLanguageSettingsAPI(t *testing.T) {
	root := t.TempDir()
	const host = "127.0.0.1:4567"
	call := func(method, path, body, origin string, local bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "http://"+host+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if local {
			req.Header.Set("X-Bill-Cleaner", "local")
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		rr := httptest.NewRecorder()
		newDesktop(host, root, func() {}).ServeHTTP(rr, req)
		return rr
	}
	const path = "/api/ui-settings"
	const en = `{"language":"en-US"}`
	if r := call("GET", path, "", "", false); r.Code != 200 || !strings.Contains(r.Body.String(), "zh-CN") || r.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("default", r.Code)
	}
	for _, tc := range []struct {
		body, origin string
		local        bool
		code         int
	}{
		{en, "", false, 403}, {en, "https://example.invalid", true, 403}, {en, "", true, 204},
		{`{}`, "", true, 400}, {`{"language":"zz"}`, "", true, 400}, {en + "{}", "", true, 400}, {en + strings.Repeat(" ", maxUISettings), "", true, 400},
	} {
		if r := call("POST", path, tc.body, tc.origin, tc.local); r.Code != tc.code {
			t.Errorf("got %d, want %d", r.Code, tc.code)
		}
	}
	if r := call("GET", path, "", "", false); r.Code != 200 || !strings.Contains(r.Body.String(), "en-US") {
		t.Fatal("setting lost")
	}
	if r := call("GET", "/i18n.js", "", "", false); r.Code != 200 || !strings.HasPrefix(r.Body.String(), `document.documentElement.lang = "en-US";`) {
		t.Fatal("language not applied")
	}
	// A broken settings file must not prevent opening the interface to repair it.
	if err := os.WriteFile(filepath.Join(root, uiSettingsFile), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if r := call("GET", path, "", "", false); r.Code != 500 {
		t.Fatal("expected a settings error", r.Code)
	}
	if r := call("GET", "/i18n.js", "", "", false); r.Code != 200 || !strings.Contains(r.Body.String(), "function tr(") || strings.HasPrefix(r.Body.String(), "document.documentElement.lang =") {
		t.Fatal("default language script unavailable", r.Code)
	}
	if r := call("POST", path, en, "", true); r.Code != 204 {
		t.Fatal("could not repair settings", r.Code)
	}
	if r := call(http.MethodDelete, path, "", "", true); r.Code != 405 {
		t.Fatal(r.Code)
	}
}
