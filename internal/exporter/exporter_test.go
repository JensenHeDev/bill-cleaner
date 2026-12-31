package exporter

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/testdata"
)

var formats = []string{"json", "ledger", "csv", "xlsx", "beancount"}

func synthetic(t *testing.T) model.Transaction {
	t.Helper()
	tx := testdata.ExportRow()
	if err := tx.Normalize(); err != nil {
		t.Fatal(err)
	}
	return tx
}

func output(t *testing.T, format string, txs ...model.Transaction) string {
	t.Helper()
	var buf bytes.Buffer
	if err := Write(&buf, format, txs); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func TestJSON(t *testing.T) {
	tx := synthetic(t)
	tx.AmountCents = math.MaxInt64
	tx.Fingerprint = ""
	input := []model.Transaction{synthetic(t), tx}
	original := slices.Clone(input)
	got := output(t, "json", input...)
	if !slices.Equal(input, original) {
		t.Fatal("input mutated")
	}
	if err := original[1].Normalize(); err != nil {
		t.Fatal(err)
	}
	var rows []model.Transaction
	if err := json.Unmarshal([]byte(got), &rows); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(rows, original) {
		t.Fatalf("bad JSON roundtrip: %s", got)
	}
}

func TestLedger(t *testing.T) {
	var txs []model.Transaction
	for i, c := range model.Categories() {
		tx := synthetic(t)
		tx.Reference = "SYN-" + strconv.Itoa(i)
		tx.Category = c
		tx.AmountCents = math.MaxInt64
		if err := tx.Normalize(); err != nil {
			t.Fatal(err)
		}
		tx.Kind = model.Transfer // post-ingestion review must preserve the identity
		txs = append(txs, tx)
	}
	data := output(t, "ledger", txs...)
	if data != output(t, "ledger", txs...) {
		t.Fatal("unstable output")
	}
	var rows []ledgerRow
	dec := json.NewDecoder(strings.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != len(txs) || strings.Count(data, `"transaction_id":`) != len(txs) {
		t.Fatalf("bad ledger: %s", data)
	}
	for i, r := range rows {
		tx := txs[i]
		if r.TransactionID != tx.Fingerprint || r.Currency != "CNY" || r.AmountCents != tx.AmountCents ||
			r.Category != tx.Category || r.Kind != tx.Kind || r.Merchant != tx.Merchant ||
			r.Description != tx.Description || r.Source != tx.Source || !r.Time.Equal(tx.Time) {
			t.Fatalf("bad ledger row: %+v", r)
		}
	}
}

func TestCSV(t *testing.T) {
	tx := synthetic(t)
	tx.Account = " =1+1"
	tx.Reference = "+SYN"
	tx.OriginalReference = "@SYN"
	rows, err := csv.NewReader(strings.NewReader(output(t, "csv", tx))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || len(rows[0]) != 24 || rows[0][4] != "amount_cents" ||
		!slices.Equal(rows[1], []string{
			"2025-02-01T16:00:01Z", "wechat", "expense", "dining", "101", tx.Merchant, tx.Description,
			"' =1+1", "'+SYN", "'@SYN", "3", tx.Fingerprint, "93", "", "", "", "", "", "", "", "", "", "", "",
		}) {
		t.Fatalf("bad CSV rows: %q", rows)
	}
}

func TestBeancount(t *testing.T) {
	for _, tt := range []struct {
		source   model.Source
		kind     model.Kind
		postings string
	}{
		{model.WeChat, model.Expense, "Assets:WeChat  -1.01 CNY\n  Expenses:Dining  1.01 CNY"},
		{model.Bank, model.Refund, "Assets:Bank  1.01 CNY\n  Expenses:Dining  -1.01 CNY"},
		{model.Alipay, model.Income, "Assets:Alipay  1.01 CNY\n  Income:Dining  -1.01 CNY"},
		{model.Bank, model.Transfer, "Assets:Bank  -1.01 CNY\n  Assets:Transfers  1.01 CNY"},
	} {
		tx := synthetic(t)
		tx.Source, tx.Kind = tt.source, tt.kind
		tx.Merchant = "合成\\店"
		earlier := tx
		earlier.Time = earlier.Time.Add(-24 * time.Hour)
		data := output(t, "beancount", tx, earlier)
		if strings.Count(data, "2025-02-01 open ") != 2 ||
			!strings.Contains(data, `2025-02-02 * "合成\\店" "合成商品\"甲\" 第二行"`) ||
			strings.Count(data, tt.postings) != 2 ||
			!strings.Contains(data, `transaction_id: "`+tx.Fingerprint+`"`) {
			t.Fatalf("bad journal for %s: %s", tt.kind, data)
		}
	}
}

func TestEmptyAndInvalid(t *testing.T) {
	for _, format := range formats {
		data := output(t, format)
		switch format {
		case "json", "ledger":
			if data != "[]\n" {
				t.Fatal(data)
			}
		case "csv":
			if strings.Count(data, "\n") != 1 {
				t.Fatal(data)
			}
		case "beancount":
			if data != "" {
				t.Fatal(data)
			}
		}
		tx := synthetic(t)
		tx.Category = "bad"
		var out bytes.Buffer
		if err := Write(&out, format, []model.Transaction{synthetic(t), tx}); err == nil || out.Len() != 0 {
			t.Fatalf("%s failed to reject invalid input before writing", format)
		}
		tx.Fingerprint = ""
		if err := Write(&out, format, []model.Transaction{tx}); err == nil {
			t.Fatal("accepted invalid unnormalized row")
		}
	}
	if err := Write(io.Discard, "bogus", nil); err == nil {
		t.Fatal("accepted bad format")
	}
}

type failingWriter struct{ err error }

func (w failingWriter) Write([]byte) (int, error) { return 0, w.err }

func TestWriterErrors(t *testing.T) {
	tx := synthetic(t)
	for _, length := range []int{1, 10000} {
		tx.Description = strings.Repeat("X", length)
		for _, format := range formats {
			for _, failure := range []error{io.ErrClosedPipe, nil} {
				got := Write(failingWriter{failure}, format, []model.Transaction{tx})
				want := failure
				if want == nil {
					want = io.ErrShortWrite
				}
				if !errors.Is(got, want) {
					t.Errorf("%s length %d: got %v, want %v", format, length, got, want)
				}
			}
		}
	}
}

func TestLedgerIdentityAndDates(t *testing.T) {
	tx := synthetic(t)
	changed := tx
	changed.Category = model.Medical
	changed.Confidence = 100
	var data []ledgerRow
	if err := json.Unmarshal([]byte(output(t, "ledger", changed)), &data); err != nil || len(data) != 1 ||
		data[0].TransactionID != tx.Fingerprint || data[0].Category != changed.Category {
		t.Fatal("review changed ledger identity")
	}
	var out bytes.Buffer
	if err := Write(&out, "ledger", []model.Transaction{tx, changed}); err == nil || out.Len() != 0 {
		t.Fatal("duplicate ID in the same ledger batch")
	}
	for _, id := range []string{"bad", strings.Repeat("fZ", 32), strings.Repeat("g", 64)} {
		changed.Fingerprint = id
		if err := Write(&out, "ledger", []model.Transaction{tx, changed}); err == nil || out.Len() != 0 {
			t.Fatal("invalid ledger ID")
		}
	}
	tx.Time = time.Date(9999, 12, 31, 20, 0, 0, 0, time.UTC)
	if err := Write(&out, "beancount", []model.Transaction{tx}); err == nil || out.Len() != 0 {
		t.Fatal("out-of-range date in UTC+8")
	}
}
