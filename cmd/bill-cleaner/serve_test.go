//go:build !desktop

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

func TestServeArgumentsAndExternalEdit(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "report.json")
	execute(t, "clean", "-out", path, sample("bank.csv"))
	before := read(t, path)
	for _, args := range [][]string{
		{"serve"}, {"serve", path, path}, {"serve", "-out", path, path},
		{"serve", "-host", "0.0.0.0", path}, {"serve", "-port", "-1", path},
		{"serve", "-port", "65536", path}, {"serve", "-port", "abc", path},
		{"serve", dir}, {"serve", path + ".missing"}, {"serve", sample("wechat.csv")},
	} {
		if err := run(args, io.Discard); err == nil {
			t.Fatal("accepted invalid serve arguments")
		}
	}
	if !bytes.Equal(before, read(t, path)) {
		t.Fatal("startup modified the source")
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	report, err := loadReport(path)
	if err != nil {
		t.Fatal(err)
	}
	save := reportSaver(path, info)
	execute(t, "clean", "-out", path, sample("wechat.xlsx"))
	replaced := read(t, path)
	if save(report) == nil || !bytes.Equal(read(t, path), replaced) {
		t.Fatal("overwrote replaced report")
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 {
		t.Fatal("leftover staging file", err)
	}
}

func buildStandalone(t *testing.T) string {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "bill-cleaner.exe")
	cmd := exec.CommandContext(t.Context(), "go", "build", "-tags", "cli", "-trimpath", "-o", exe, ".")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOPROXY=off", "GOSUMDB=off", "GOVCS=*:off", "GOTOOLCHAIN=local")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("offline build: %v\n%s", err, out)
	}
	return exe
}

type localApp struct {
	url    string
	client *http.Client
}

func startStandalone(t *testing.T, exe, path string) localApp {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, exe, "serve", "-port", "0", path)
	root := t.TempDir()
	cmd.Env = append(os.Environ(), "LOCALAPPDATA="+root, "XDG_CONFIG_HOME="+root, "HOME="+root)
	cmd.Dir = filepath.Dir(exe)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); _ = cmd.Wait() })
	line, err := bufio.NewReader(pipe).ReadString('\n')
	if err != nil {
		t.Fatal("no startup address", err)
	}
	u, err := url.Parse(strings.TrimSpace(line))
	if err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.Path != "/" {
		t.Fatal("unexpected startup address")
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port < 1 || port > 65535 {
		t.Fatal("invalid port")
	}
	app := localApp{url: "http://" + net.JoinHostPort("127.0.0.1", u.Port()), client: &http.Client{
		Timeout:       5 * time.Second,
		Transport:     &http.Transport{DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	html := app.do(t, "/", nil)
	if !bytes.Contains(html, []byte("/app.js")) || !bytes.Contains(html, []byte("/app.css")) {
		t.Fatal("missing embedded references")
	}
	t.Logf("process start to first HTML response: %s", time.Since(start))
	return app
}

func (app localApp) do(t *testing.T, path string, body []byte) []byte {
	t.Helper()
	method, want := "GET", 200
	if body != nil {
		method, want = "POST", 204
	}
	req, err := http.NewRequestWithContext(t.Context(), method, app.url+path, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Origin", app.url)
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != want {
		t.Fatal(path, resp.StatusCode, err)
	}
	if strings.HasPrefix(path, "/api/export/") && !strings.HasPrefix(resp.Header.Get("Content-Disposition"), "attachment;") {
		t.Fatal("not a file download")
	}
	return b
}

func TestSingleFileColdStartReviewExport(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and launches an isolated CGO-free executable")
	}
	exe := buildStandalone(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "report.json")
	args := []string{"clean", "-out", path}
	for _, name := range []string{"wechat.xlsx", "alipay_mixed.csv", "bank.csv"} {
		abs, err := filepath.Abs(sample(name))
		if err != nil {
			t.Fatal(err)
		}
		args = append(args, abs)
	}
	cli := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), exe, args...)
		cmd.Dir = filepath.Dir(exe)
		if err := cmd.Run(); err != nil {
			t.Fatal(args[0], err)
		}
	}
	cli(args...)
	want, err := loadReport(path)
	if err != nil {
		t.Fatal(err)
	}
	app := startStandalone(t, exe, path)
	for _, file := range []string{"/app.js", "/app.css"} {
		data := app.do(t, file, nil)
		if len(data) == 0 || bytes.Contains(data, []byte("https://")) || bytes.Contains(data, []byte("http://")) {
			t.Fatal("missing asset or external dependency", file)
		}
	}
	var p struct {
		Revision                     int64
		Pending, Exported, Confirmed int
		Items                        []struct {
			Fingerprint string
			Category    model.Category
			RefundOf    *struct{ Source model.Source } `json:"refund_of"`
		}
	}
	get := func(filter string) {
		t.Helper()
		if err := json.Unmarshal(app.do(t, "/api/reviews"+filter, nil), &p); err != nil {
			t.Fatal(err)
		}
	}
	get("?reason=refund")
	refund := &want.Entries[2]
	if p.Pending != 4 || p.Exported != 6 || len(p.Items) != 1 || p.Items[0].Fingerprint != refund.Fingerprint ||
		p.Items[0].RefundOf == nil || p.Items[0].RefundOf.Source != model.WeChat {
		t.Fatal("incorrect pending refund")
	}
	for _, confirm := range []bool{false, true} {
		body, err := json.Marshal(map[string]any{"revision": p.Revision, "fingerprint": refund.Fingerprint, "category": model.Shopping, "confirm": confirm})
		if err != nil {
			t.Fatal(err)
		}
		app.do(t, "/api/reviews", body)
		refund.Category, refund.Confirmed, refund.Manual = model.Shopping, confirm, true
		stored, err := loadReport(path)
		if err != nil || !reflect.DeepEqual(stored, want) {
			t.Fatal("unexpected report mutation", err)
		}
		get("?reason=refund")
		if !confirm && (len(p.Items) != 1 || p.Items[0].Category != model.Shopping) {
			t.Fatal("category-only edit confirmed the row")
		}
	}
	if len(p.Items) != 0 || p.Pending != 3 || p.Confirmed != 1 {
		t.Fatal("confirmed refund still pending")
	}
	for _, format := range []string{"ledger", "json", "csv", "beancount"} {
		target := filepath.Join(dir, "export."+format)
		cli("export", "-format", format, "-out", target, path)
		data := app.do(t, "/api/export/"+format, nil)
		if !bytes.Equal(data, read(t, target)) || bytes.Contains(data, []byte(want.Entries[1].Fingerprint)) {
			t.Fatal("HTTP export differs from CLI or includes duplicate", format)
		}
		for _, tx := range want.Transactions() {
			if bytes.Count(data, []byte(tx.Fingerprint)) != 1 {
				t.Fatal("missing or repeated effective record", format)
			}
		}
		if format == "ledger" && !bytes.Equal(data, app.do(t, "/api/export/ledger", nil)) {
			t.Fatal("non-idempotent Ledger output")
		}
	}
	files, err := os.ReadDir(filepath.Dir(exe))
	if err != nil || len(files) != 1 || files[0].Name() != filepath.Base(exe) {
		t.Fatal("unexpected runtime sidecar", err)
	}
}
