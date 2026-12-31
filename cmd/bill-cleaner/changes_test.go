//go:build !desktop

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/internal/review"
	"github.com/JensenHeDev/bill-cleaner/testdata"
)

func TestDesktopBatchRecovery(t *testing.T) {
	const n = 80
	var txs []model.Transaction
	for i := range n + 1 {
		tx := testdata.Expense(model.Bank, fmt.Sprint(i), i, 123)
		tx.Merchant = "合成商户"
		txs = append(txs, tx)
	}
	path := filepath.Join(t.TempDir(), "synthetic.jsonl")
	fresh := func() *engine.Report {
		r, err := engine.Clean(txs, nil)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	r := fresh()
	legacy, err := json.Marshal(change{ID: r.Entries[0].Fingerprint, Category: model.Dining, Confirmed: true})
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, append(legacy, '\n'))
	save, err := openChanges(path, r)
	if err != nil {
		t.Fatal(err)
	}
	h := review.NewSession(localHost, r, save)
	var page struct {
		Revision int64
		Pending  int
	}
	if json.Unmarshal(localRequest(h, "/api/reviews", nil, "").Body.Bytes(), &page) != nil || page.Pending != n {
		t.Fatal("legacy decision missing")
	}
	body, _ := json.Marshal(map[string]any{"revision": page.Revision, "same_merchant_as": r.Entries[1].Fingerprint, "category": "shopping", "kind": "transfer", "confirm": true})
	if out := localRequest(h, "/api/reviews/batch", body, "application/json"); out.Code != 200 {
		t.Fatal("batch failed", out.Code)
	}
	log := read(t, path)
	if bytes.Count(log, []byte("\n")) != 2 || len(log) < 4096 {
		t.Fatal("batch must be one long log record")
	}
	reopened := fresh()
	if _, err := openChanges(path, reopened); err != nil || reopened.Validate() != nil {
		t.Fatal("reopen", err)
	}
	s, err := reopened.Summary()
	if err != nil || s.Pending != 0 || s.TransferCents != n*123 || s.ExpenseCents != 123 || reopened.Entries[n].Category != model.Shopping {
		t.Fatal("batch did not survive restart")
	}
	writeFile(t, path, log[:len(log)-3])
	partial := fresh()
	if _, err := openChanges(path, partial); err != nil || !bytes.Equal(read(t, path), append(legacy, '\n')) {
		t.Fatal("torn log not repaired", err)
	}
	s, err = partial.Summary()
	if err != nil || s.Pending != n || s.TransferCents != 0 {
		t.Fatal("partial batch replayed")
	}
}
