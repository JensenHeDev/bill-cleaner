//go:build !desktop

package review

import (
	"encoding/json"
	"net/http"
)

func (q *queue) rerun(w http.ResponseWriter, r *http.Request, load LoadAudit) {
	var d struct {
		Revision int64 `json:"revision"`
	}
	if !decodeDecision(w, r, &d, 2048) {
		return
	}
	stats, err := q.reaudit(d.Revision, load)
	if err != nil {
		decisionError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(stats)
}

func (q *queue) contacts(w http.ResponseWriter, r *http.Request) {
	var d contactRequest
	if !decodeDecision(w, r, &d, 64<<10) {
		return
	}
	result, err := q.matchContacts(d)
	if err != nil {
		decisionError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if d.Apply {
		_ = json.NewEncoder(w).Encode(map[string]int{"updated": result.Updated})
		return
	}
	_ = json.NewEncoder(w).Encode(result)
}

func (q *queue) detail(w http.ResponseWriter, r *http.Request) {
	d, ok := q.lookup(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(d)
}

func (q *queue) duplicate(w http.ResponseWriter, r *http.Request) {
	var d duplicateDecision
	if !decodeDecision(w, r, &d, 2048) {
		return
	}
	if err := q.setDuplicate(d); err != nil {
		decisionError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (q *queue) contactSuggestions(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(q.suggestNames())
}
