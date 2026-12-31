//go:build !desktop

package main

import (
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"sync"
)

func registerAudit(mux *http.ServeMux, root string) {
	var mu sync.Mutex
	mux.HandleFunc("/api/audit-rules", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Bill-Cleaner") != "local" {
			http.Error(w, "local access only", 403)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if root == "" {
			http.Error(w, "settings unavailable", 500)
			return
		}
		switch r.Method {
		case "GET":
			rules, err := readAudit(root)
			if err != nil {
				http.Error(w, "cannot read rules", 500)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(rules)
		case "POST":
			media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if media != "application/json" {
				http.Error(w, "expected JSON", 415)
				return
			}
			rules, err := decodeAudit(http.MaxBytesReader(w, r.Body, 256<<10))
			if err != nil {
				http.Error(w, "invalid rules", 400)
				return
			}
			if os.MkdirAll(root, 0700) != nil || publish(filepath.Join(root, "audit-rules.json"), nil, func(w io.Writer) error { return json.NewEncoder(w).Encode(rules) }) != nil {
				http.Error(w, "cannot save rules", 500)
				return
			}
			w.WriteHeader(204)
		default:
			http.Error(w, "method not allowed", 405)
		}
	})
}
