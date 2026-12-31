//go:build !desktop

package main

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
)

func registerTransferLists(mux *http.ServeMux, root string) {
	path := filepath.Join(root, "transfer-lists.json")
	handler := func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Bill-Cleaner") != "local" {
			http.Error(w, "local access only", http.StatusForbidden)
			return
		}
		if root == "" {
			http.Error(w, "local configuration unavailable", http.StatusInternalServerError)
			return
		}
		var lists transferLists
		if r.Method == http.MethodPost {
			media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if err != nil || media != "application/json" {
				http.Error(w, "expected JSON", http.StatusUnsupportedMediaType)
				return
			}
			if !lists.decode(http.MaxBytesReader(w, r.Body, 64<<10)) {
				http.Error(w, "invalid transfer lists", http.StatusBadRequest)
				return
			}
			if os.MkdirAll(root, 0700) != nil || publish(path, nil, func(out io.Writer) error {
				return json.NewEncoder(out).Encode(lists)
			}) != nil {
				http.Error(w, "cannot save transfer lists", http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		file, err := os.Open(path)
		switch {
		case errors.Is(err, os.ErrNotExist):
			lists.Self, lists.Contacts = new(string), new(string)
		case err != nil:
			http.Error(w, "cannot open transfer lists", http.StatusInternalServerError)
			return
		default:
			defer file.Close()
			if !lists.decode(file) {
				http.Error(w, "cannot read transfer lists", http.StatusInternalServerError)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(lists)
	}
	mux.HandleFunc("GET /api/transfer-lists", handler)
	mux.HandleFunc("POST /api/transfer-lists", handler)
}
