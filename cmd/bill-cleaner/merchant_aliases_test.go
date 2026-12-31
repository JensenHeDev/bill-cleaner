package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/review"
	"github.com/JensenHeDev/bill-cleaner/testdata"
)

func TestMerchantSettingsIsolated(t *testing.T) {
	root := t.TempDir()
	other := filepath.Join(root, "transfer-lists.json")
	if err := os.WriteFile(other, []byte(`{"self":"合成本人","contacts":""}`), 0600); err != nil {
		t.Fatal(err)
	}
	if raw, err := readMerchantAliases(root); err != nil || raw != "" {
		t.Fatal("legacy settings")
	}
	raw := testdata.MerchantAlias + "\n合成收款方"
	if err := saveMerchantAliases(root, raw); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"支付宝", "\x00", "，,;", strings.Repeat("a", 65)} {
		if saveMerchantAliases(root, bad) == nil {
			t.Fatal("invalid alias accepted")
		}
	}
	if got, err := readMerchantAliases(root); err != nil || raw != got {
		t.Fatal("lost settings")
	}
	cfg, err := auditLoader(root)()
	if err != nil || !reflect.DeepEqual(cfg.Names, []string{"合成本人"}) {
		t.Fatal("merchant leaked into transfer rules")
	}
	if err = saveMerchantAliases(root, ""); err != nil {
		t.Fatal(err)
	}
	if got, err := readMerchantAliases(root); err != nil || got != "" {
		t.Fatal("cannot clear aliases")
	}
	if err = os.WriteFile(filepath.Join(root, merchantFile), []byte(`{"merchants":null}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = readMerchantAliases(root); err == nil {
		t.Fatal("malformed config")
	}
}

func TestMerchantJournal(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "demo.jsonl")
	fresh := func() *engine.Report {
		r, err := engine.Clean(testdata.MerchantRows(-50), nil)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	open := func(r *engine.Report) *review.Session {
		save, err := openChanges(path, r)
		if err != nil {
			t.Fatal(err)
		}
		return review.Open(r, save)
	}
	r := fresh()
	s := open(r)
	if err := s.SetMerchants([]string{testdata.MerchantAlias}); err != nil {
		t.Fatal(err)
	}
	p, err := s.Query(nil)
	if err != nil {
		t.Fatal(err)
	}
	d := review.MerchantDecision{ExpenseID: r.Entries[0].Fingerprint, IncomeID: r.Entries[1].Fingerprint, DeltaCents: -50, Revision: p.Revision, Confirm: true}
	if err = s.DecideMerchant(d); err != nil {
		t.Fatal(err)
	}
	line, err := os.ReadFile(path)
	if err != nil || bytes.Count(line, []byte("\n")) != 1 || bytes.Contains(line, []byte(testdata.MerchantAlias)) {
		t.Fatal("journal shape/privacy")
	}
	again := fresh()
	s = open(again)
	if !reflect.DeepEqual(r, again) || again.Validate() != nil || len(again.Transactions()) != 3 {
		t.Fatal("pair did not replay")
	}
	p, err = s.Query(nil)
	if err != nil || p.PeriodSummary.Fee != "0.50" {
		t.Fatal("replayed fee")
	}
	d.Revision, d.Undo = p.Revision, true
	if err = s.DecideMerchant(d); err != nil {
		t.Fatal(err)
	}
	undone := fresh()
	open(undone)
	if !reflect.DeepEqual(undone, fresh()) {
		t.Fatal("undo did not persist")
	}
	var batch []change
	if err = json.Unmarshal(line, &batch); err != nil || len(batch) != 2 {
		t.Fatal("pair record")
	}
	encode := func(v []change) []byte {
		x, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return append(x, '\n')
	}
	bad := [][]byte{encode(batch[:1]), append(encode(batch[:1]), encode(batch[1:])...), bytes.Repeat(line, 2)}
	batch[0].Pair.DeltaCents++
	batch[1].Pair.DeltaCents++
	bad = append(bad, encode(batch))
	for i, data := range bad {
		if err = os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err = openChanges(path, fresh()); err == nil {
			t.Fatal("replayed invalid pair", i)
		}
	}
	if err = os.WriteFile(path, line[:len(line)-1], 0600); err != nil {
		t.Fatal(err)
	}
	torn := fresh()
	open(torn)
	if !reflect.DeepEqual(torn, fresh()) {
		t.Fatal("torn pair applied")
	}
}
