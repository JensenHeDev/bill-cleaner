//go:build !desktop

package main

import (
	"encoding/json"
	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/testdata"
	"net/http"
	"path/filepath"
	"testing"
)

func TestAuditConfigAndLogRecovery(t *testing.T) {
	root := t.TempDir()
	mux := http.NewServeMux()
	registerAudit(mux, root)
	registerTransferLists(mux, root)
	post := func(path, body string, want int) {
		t.Helper()
		if got := localRequest(mux, path, []byte(body), "application/json"); got.Code != want {
			t.Fatal("config", got.Code)
		}
	}
	post("/api/audit-rules", `[{"field":"exact","keyword":"张三","from_kind":"expense","kind":"transfer","category":"social"}]`, 204)
	post("/api/audit-rules", `[{"field":"merchant","keyword":" ","kind":"transfer"}]`, 400)
	post("/api/audit-rules", `[{"field":"merchant","keyword":"合成","kind":"invalid"}]`, 400)
	post("/api/transfer-lists", `{"self":"李四","contacts":""}`, 204)
	cfg, err := auditLoader(root)()
	if err != nil || len(cfg.Rules) != 1 || len(cfg.Names) != 1 {
		t.Fatal("invalid settings")
	}
	fresh := func() *engine.Report {
		rows := []model.Transaction{testdata.Expense(model.Bank, "A", 0, 500), testdata.Expense(model.Bank, "B", 30, 800), testdata.Expense(model.Bank, "C", 60, 500)}
		rows[0].Merchant = "张三"
		rows[1].Merchant = "李四"
		rows[2].Merchant = "张三"
		rows[2].Kind = model.Refund
		r, err := engine.Clean(rows, nil)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	path := filepath.Join(root, "synthetic.jsonl")
	r := fresh()
	save, err := openChanges(path, r)
	if err != nil {
		t.Fatal(err)
	}
	if stats, err := r.Reaudit(cfg, save); err != nil || stats.Updated != 2 || r.Entries[2].EffectiveKind() != model.Refund {
		t.Fatal("direction match", stats, err)
	}
	e := &r.Entries[0]
	e.Note = "合成备注"
	e.Tags = "会员\n软件"
	e.Manual = true
	if err := save([]*engine.Entry{e}); err != nil {
		t.Fatal(err)
	}
	again := fresh()
	if _, err := openChanges(path, again); err != nil || again.Validate() != nil {
		t.Fatal("reload", err)
	}
	if _, err := again.Reaudit(engine.AuditConfig{}, nil); err != nil || again.Entries[0].Tags != e.Tags || again.Entries[0].Note != e.Note || again.Entries[0].EffectiveKind() != model.Transfer || again.Entries[1].EffectiveKind() != model.Expense {
		t.Fatal("lock/recompute")
	}
	var rules []engine.AuditRule
	if json.Unmarshal(localRequest(mux, "/api/audit-rules", nil, "").Body.Bytes(), &rules) != nil || len(rules) != 1 {
		t.Fatal("rules API")
	}
}
