//go:build !desktop

package main

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"sync"

	"github.com/JensenHeDev/bill-cleaner/internal/review"
)

// Use the active report's prefix, so a stale tab can't change a newer
// session's settings. A write invalidates every outstanding preview.
func configuredReview(host, root string, s *review.Session) (http.Handler, error) {
	raw, err := readMerchantAliases(root)
	if err != nil {
		return nil, err
	}
	if err = s.SetMerchants(review.ContactNames(raw)); err != nil {
		return nil, err
	}
	var mu sync.Mutex
	settings := func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Bill-Cleaner") != "local" {
			http.Error(w, "local access only", 403)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(merchantSettings{Merchants: &raw})
			return
		}
		media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || media != "application/json" {
			http.Error(w, "expected JSON", 415)
			return
		}
		var v merchantSettings
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, aliasLimit))
		dec.DisallowUnknownFields()
		if dec.Decode(&v) != nil || !errors.Is(dec.Decode(new(any)), io.EOF) || v.Merchants == nil || validateMerchants(*v.Merchants) != nil {
			http.Error(w, "请输入具体商户全名，每项最多 64 字，最多 256 项。", 400)
			return
		}
		if saveMerchantAliases(root, *v.Merchants) != nil || s.SetMerchants(review.ContactNames(*v.Merchants)) != nil {
			http.Error(w, "未能保存商户名单，请检查写入权限。", 500)
			return
		}
		raw = *v.Merchants
		w.WriteHeader(http.StatusNoContent)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/merchant-aliases", settings)
	mux.HandleFunc("POST /api/merchant-aliases", settings)
	mux.Handle("/", s.Handler(host, auditLoader(root)))
	return review.LocalOnly(host, mux), nil
}
