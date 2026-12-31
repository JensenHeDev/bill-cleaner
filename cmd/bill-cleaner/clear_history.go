//go:build !desktop

package main

import (
	"encoding/json"
	"io"
	"mime"
	"net/http"
)

func (a *desktopApp) clearHistory(w http.ResponseWriter, r *http.Request) {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		http.Error(w, "请使用 JSON 确认清空范围。", http.StatusUnsupportedMediaType)
		return
	}
	var req struct {
		IDs     []string `json:"ids"`
		Confirm bool     `json:"confirm"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20))
	dec.DisallowUnknownFields()
	if dec.Decode(&req) != nil || dec.Decode(new(any)) != io.EOF || !req.Confirm || len(req.IDs) == 0 {
		http.Error(w, "请先确认要清空的报告。", http.StatusBadRequest)
		return
	}
	confirmed := make(map[string]bool, len(req.IDs))
	for _, id := range req.IDs {
		if !validBatch(id) || confirmed[id] {
			http.Error(w, "报告编号无效或重复。", http.StatusBadRequest)
			return
		}
		confirmed[id] = true
	}
	// Serialize with imports, switches and all in-flight review operations.
	if !a.mu.TryLock() {
		http.Error(w, "正在处理账单，请稍后重试。", http.StatusConflict)
		return
	}
	defer a.mu.Unlock()
	message, status := (reportStore{a.root}).removeConfirmed(confirmed, func() { a.id, a.current = "", nil })
	if status != 0 {
		http.Error(w, message, status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]int{"cleared": len(confirmed)})
}
