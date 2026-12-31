//go:build !desktop

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"time"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/review"
)

func serve(path string, port int, out io.Writer) error {
	if port < 0 || port > 65535 {
		return errors.New("port must be between 0 and 65535")
	}
	// Keep editing the report itself even if it was opened via a symlink.
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("expected a regular report file")
	}
	report, err := loadReport(path)
	if err != nil {
		return err
	}

	root, err := reportsDirectory()
	if err != nil {
		return err
	}
	save := reportSaver(path, info)
	session := review.Open(report, func([]*engine.Entry) error {
		if err := report.Validate(); err != nil {
			return err
		}
		return save(report)
	})
	return listen(port, out, func(host string, _ context.CancelFunc) http.Handler {
		mux := http.NewServeMux()
		handler, err := configuredReview(host, root, session)
		if err != nil {
			return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				http.Error(w, "无法读取个人经营商户配置。", 500)
			})
		}
		registerTransferLists(mux, root)
		registerUISettings(mux, root)
		registerAudit(mux, root)
		mux.Handle("/", handler)
		return review.LocalOnly(host, mux)
	}, nil)
}

func listen(port int, out io.Writer, handler func(string, context.CancelFunc) http.Handler, open func(string) error) error {
	ln, err := net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		return err
	}
	defer ln.Close()
	host := ln.Addr().String()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	server := &http.Server{
		Handler:           handler(host, cancel),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 2 * time.Minute,
		WriteTimeout: 2 * time.Minute, IdleTimeout: time.Minute, MaxHeaderBytes: 16 << 10,
	}
	address := "http://" + host + "/"
	if _, err := fmt.Fprintln(out, address); err != nil && open == nil {
		return err
	}
	if open != nil {
		if err := open(address); err != nil {
			fmt.Fprintln(out, "未能自动打开浏览器，请复制上方地址到浏览器。")
		}
	}
	done := make(chan struct{})
	stopShutdown := context.AfterFunc(ctx, func() {
		defer close(done)
		// Let in-flight saves finish before the process exits.
		_ = server.Shutdown(context.Background())
	})
	defer stopShutdown()
	if err := server.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	<-done
	return nil
}

// A review session owns one report. Detect external replacements/edits before
// committing the staged file. This is a guard, not a cross-process lock.
func reportSaver(path string, previous os.FileInfo) func(*engine.Report) error {
	return func(r *engine.Report) error {
		err := publish(path, nil, func(w io.Writer) error {
			if err := r.WriteJSON(w); err != nil {
				return err
			}
			current, err := os.Stat(path)
			if err != nil || previous == nil || !os.SameFile(previous, current) ||
				previous.Size() != current.Size() || !previous.ModTime().Equal(current.ModTime()) {
				return errors.New("report changed on disk")
			}
			return nil
		})
		if err == nil {
			// The rename has committed. If stat fails, fail closed on later saves.
			previous, _ = os.Stat(path)
		}
		return err
	}
}
