//go:build !desktop

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/review"
)

func desktop(out io.Writer, open func(string) error) error {
	root, err := reportsDirectory()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return err
	}
	return listen(0, out, func(host string, stop context.CancelFunc) http.Handler {
		return newDesktop(host, root, stop)
	}, open)
}

// The URL is constructed from the bound IPv4 socket, never from user input.
var openDesktop = openBrowser

func openBrowser(address string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "rundll32.exe"), "url.dll,FileProtocolHandler", address)
	case "darwin":
		cmd = exec.Command("open", address)
	default:
		cmd = exec.Command("xdg-open", address)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}

type desktopApp struct {
	host, root string
	mu         sync.RWMutex
	id         string
	current    http.Handler
}

func newDesktop(host, root string, stop context.CancelFunc) http.Handler {
	app := &desktopApp{host: host, root: root}
	mux := http.NewServeMux()
	review.RegisterHome(mux)
	registerUISettings(mux, root)
	registerTransferLists(mux, root)
	registerAudit(mux, root)
	mux.HandleFunc("GET /api/history", app.history)
	mux.HandleFunc("POST /api/history/clear", app.clearHistory)
	mux.HandleFunc("POST /api/import", app.change)
	mux.HandleFunc("POST /api/ocr", imageText)
	mux.HandleFunc("POST /api/open/{id}", app.change)
	mux.HandleFunc("POST /api/quit", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
		stop()
	})
	mux.HandleFunc("/review/{id}/", app.active)
	return review.LocalOnly(host, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Multipart form submissions need an explicit same-origin client header.
		if r.Method == "POST" && strings.HasPrefix(r.URL.Path, "/api/") && r.Header.Get("X-Bill-Cleaner") != "local" {
			http.Error(w, "local access only", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	}))
}

func (a *desktopApp) history(w http.ResponseWriter, r *http.Request) {
	a.mu.RLock()
	items, err := (reportStore{a.root}).listHistory()
	a.mu.RUnlock()
	if err != nil {
		http.Error(w, "无法打开本地报告目录。", 500)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(items)
}

func (a *desktopApp) active(w http.ResponseWriter, r *http.Request) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.current == nil || r.PathValue("id") != a.id {
		if r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/") {
			http.Redirect(w, r, "/", http.StatusSeeOther)
		} else {
			http.Error(w, "请从首页重新打开此批账单。", http.StatusConflict)
		}
		return
	}
	a.current.ServeHTTP(w, r)
}

func (a *desktopApp) change(w http.ResponseWriter, r *http.Request) {
	if !a.mu.TryLock() {
		http.Error(w, "正在处理另一项操作，请稍后重试。", 409)
		return
	}
	defer a.mu.Unlock()
	id := r.PathValue("id")
	if id != "" && !validBatch(id) {
		http.Error(w, "无效的报告编号。", 400)
		return
	}
	if id == "" || id != a.id {
		var report *engine.Report
		var err error
		if id == "" {
			report, err = importStatements(w, r)
			if err != nil {
				var limit *http.MaxBytesError
				if errors.As(err, &limit) {
					http.Error(w, "文件合计过大，请分批导入。", 413)
				} else {
					http.Error(w, err.Error(), 400)
				}
				return
			}
			id, err = storeBatch(a.root, report)
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
		} else {
			report, err = loadReport(filepath.Join(a.root, id+".json"))
			if err != nil {
				http.Error(w, "无法读取这份报告，请检查文件是否完整。", 422)
				return
			}
		}
		save, err := openChanges(filepath.Join(a.root, id+".jsonl"), report)
		if err != nil {
			http.Error(w, "无法读取复核记录，请检查文件是否完整。", 422)
			return
		}
		prefix := "/review/" + id
		handler, err := configuredReview(a.host, a.root, review.Open(report, save))
		if err != nil {
			http.Error(w, "无法读取个人经营商户配置。", 500)
			return
		}
		a.id = id
		a.current = http.StripPrefix(prefix, handler)
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = fmt.Fprintf(w, `{"url":"/review/%s/"}`, a.id)
}
