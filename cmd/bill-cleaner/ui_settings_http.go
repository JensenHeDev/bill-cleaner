//go:build !desktop

package main

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/JensenHeDev/bill-cleaner/internal/i18n"
	"github.com/JensenHeDev/bill-cleaner/internal/review"
)

func registerUISettings(mux *http.ServeMux, root string) {
	mux.HandleFunc("GET /i18n.js", func(w http.ResponseWriter, r *http.Request) {
		settings, _ := loadUISettings(root)
		review.WriteLanguageScript(w, settings.Language)
	})
	mux.HandleFunc("GET /api/ui-settings", func(w http.ResponseWriter, r *http.Request) {
		settings, err := loadUISettings(root)
		if err != nil {
			http.Error(w, "cannot read UI settings", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(settings)
	})
	mux.HandleFunc("POST /api/ui-settings", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Bill-Cleaner") != "local" {
			http.Error(w, "local access only", http.StatusForbidden)
			return
		}
		var input struct {
			Language string `json:"language"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxUISettings))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&input); err != nil || dec.Decode(new(any)) != io.EOF {
			http.Error(w, "invalid UI settings", http.StatusBadRequest)
			return
		}
		language, ok := i18n.Parse(input.Language)
		if !ok {
			http.Error(w, "invalid UI language", http.StatusBadRequest)
			return
		}
		settings := uiSettings{Language: language}
		if err := saveUISettings(root, settings); err != nil {
			http.Error(w, "cannot save UI settings", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
