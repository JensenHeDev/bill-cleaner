//go:build !desktop

package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/testdata"
)

// BenchmarkPipeline100K includes CSV import, cleaning, publishing and reloading
// a report, validation and Ledger file export. Fixture generation is untimed.
func BenchmarkPipeline100K(b *testing.B) {
	dir := b.TempDir()
	input, report, ledger := filepath.Join(dir, "bank.csv"), filepath.Join(dir, "report.json"), filepath.Join(dir, "ledger.json")
	f, err := os.Create(input)
	if err != nil {
		b.Fatal(err)
	}
	buf := bufio.NewWriter(f)
	if err := testdata.BankRows(buf, 100000); err != nil {
		b.Fatal(err)
	}
	if err := buf.Flush(); err != nil {
		b.Fatal(err)
	}
	if err := f.Close(); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		stats := execute(b, "clean", "-out", report, input)
		exported := execute(b, "export", "-format", "ledger", "-out", ledger, report)
		var summary engine.Summary
		if err := json.Unmarshal(stats, &summary); err != nil || !bytes.Equal(stats, exported) ||
			summary.Input != 100000 || summary.Exported != 100000 || summary.ExpenseCents != 110200000 {
			b.Fatal("inconsistent pipeline result", err)
		}
	}
}
