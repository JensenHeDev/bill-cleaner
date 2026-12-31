//go:build !desktop

package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

func execute(t testing.TB, args ...string) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := run(args, &out); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestThreeChannelCLI(t *testing.T) {
	dir := t.TempDir()
	report := filepath.Join(dir, "report.json")
	dest := filepath.Join(dir, "export")
	stats := execute(t, "clean", "-out", report, sample("wechat.xlsx"), sample("alipay_mixed.csv"), sample("bank.csv"))
	if !bytes.Equal(stats, execute(t, "inspect", report)) {
		t.Fatal("inspect summary differs")
	}
	var summary engine.Summary
	want := engine.Summary{Input: 7, Duplicates: 1, Exported: 6, Pending: 4, MatchedRefunds: 1,
		ExpenseCents: 19000, RefundCents: 500, NetExpenseCents: 18500, IncomeCents: 123456, TransferCents: 20000}
	if err := json.Unmarshal(stats, &summary); err != nil || summary != want {
		t.Fatal("incorrect reconciliation summary", summary, err)
	}
	r, err := loadReport(report)
	if err != nil || len(r.Entries) != 7 || r.Entries[0].RefundedCents != 500 ||
		r.Entries[1].DuplicateOf != r.Entries[0].Fingerprint || r.Entries[2].RefundOf != r.Entries[0].Fingerprint {
		t.Fatal("incorrect report links", err)
	}
	pending := execute(t, "inspect", "-pending", report)
	var reviews []struct {
		Reasons  []engine.Reason `json:"reasons"`
		Excluded bool            `json:"excluded"`
	}
	if err := json.Unmarshal(pending, &reviews); err != nil || len(reviews) != 4 || !reviews[0].Excluded ||
		!slices.Contains(reviews[1].Reasons, engine.RefundPair) || bytes.Contains(pending, []byte("合成")) {
		t.Fatal("review metadata", err)
	}
	var ledger []byte
	for _, format := range []string{"json", "csv", "beancount", "ledger"} {
		got := execute(t, "export", "-o", dest, "-format", format, report)
		if !bytes.Equal(got, stats) {
			t.Fatal("changed summary", format)
		}
		data := read(t, dest)
		if bytes.Contains(data, []byte(r.Entries[1].Fingerprint)) {
			t.Fatal("exported duplicate", format)
		}
		for _, tx := range r.Transactions() {
			if bytes.Count(data, []byte(tx.Fingerprint)) != 1 {
				t.Fatal("missing or repeated ID", format)
			}
		}
		switch format {
		case "json":
			var txs []model.Transaction
			if err := json.Unmarshal(data, &txs); err != nil || !slices.Equal(txs, r.Transactions()) {
				t.Fatal("JSON projection", err)
			}
		case "csv":
			lines, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
			if err != nil || len(lines) != 7 || lines[1][4] != "2500" || lines[2][4] != "500" || lines[4][6] != "购物 文具, 纸张" {
				t.Fatal("CSV projection", err)
			}
		case "beancount":
			if bytes.Count(data, []byte("transaction_id:")) != 6 || !bytes.Contains(data, []byte("Expenses:Dining  -5.00 CNY")) {
				t.Fatal("journal projection")
			}
		case "ledger":
			ledger = data
		}
	}

	// Equivalent file variants and another copy of the bank export produce
	// the same idempotent ledger, while retaining import counts in the report.
	stats = execute(t, "clean", "-out", report, sample("bank.xlsx"), sample("bank.csv"), sample("alipay.csv"), sample("wechat.csv"))
	want.Input, want.Repeated = 9, 2
	if err := json.Unmarshal(stats, &summary); err != nil || summary != want {
		t.Fatal("reimport", err)
	}
	execute(t, "export", "-format", "ledger", "-out", dest, report)
	if !bytes.Equal(read(t, dest), ledger) {
		t.Fatal("ledger changed after reimport")
	}

	execute(t, "clean", "-rules", sample("rules.json"), "-out", report, sample("bank.csv"), sample("wechat.csv"), sample("alipay.csv"))
	execute(t, "export", "-format", "ledger", "-out", dest, report)
	var changed []struct {
		ID       string         `json:"transaction_id"`
		Category model.Category `json:"category"`
	}
	if err := json.Unmarshal(read(t, dest), &changed); err != nil || len(changed) != 6 || changed[5].Category != model.Shopping ||
		changed[3].Category != model.Other || changed[5].ID != r.Entries[6].Fingerprint {
		t.Fatal("rules or stable identity", err)
	}
}

func TestHelpAndUsage(t *testing.T) {
	for _, args := range [][]string{{"--version"}, {"-h"}, {"export", "--help"}} {
		if !strings.Contains(string(execute(t, args...)), "bill-cleaner") {
			t.Fatal("missing help")
		}
	}
	for _, args := range [][]string{{"ui", "extra"}, {"ui", "-host", "anything"}, {"other"}, {"clean"}, {"clean", "-bad", "x"}, {"inspect", "x", "y"}, {"export", "x"}} {
		if err := run(args, io.Discard); err == nil {
			t.Fatal("invalid command accepted")
		}
	}
}
