package exporter

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"io"
	"strconv"
	"strings"
	"testing"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/internal/parser"
	"github.com/JensenHeDev/bill-cleaner/testdata"
)

func TestMerchantExport(t *testing.T) {
	for _, delta := range []int64{100, -50} {
		r, err := engine.Clean(testdata.MerchantRows(delta), nil)
		if err != nil {
			t.Fatal(err)
		}
		a, b := &r.Entries[0], &r.Entries[1]
		a.Pair = &engine.MerchantPair{Peer: b.Fingerprint, DeltaCents: delta}
		b.Pair = &engine.MerchantPair{Peer: a.Fingerprint, DeltaCents: delta}
		if err = r.Validate(); err != nil {
			t.Fatal(err)
		}
		rows := r.Transactions()
		if len(rows) != 3 || rows[0].AmountCents != 10000 || rows[1].AmountCents != 10000+delta || rows[2].PairPeer != rows[1].Fingerprint ||
			rows[0].Kind != model.Transfer || rows[1].Kind != model.Transfer || rows[2].Fingerprint != r.Transactions()[2].Fingerprint {
			t.Fatal("posting identity")
		}
		role, bean, amount := model.PairBenefit, "Assets:Transfers  1.00 CNY\n  Income:MerchantBenefit  -1.00 CNY", "101.00"
		if delta < 0 {
			role, bean, amount = model.PairFee, "Assets:Transfers  -0.50 CNY\n  Expenses:MerchantFee  0.50 CNY", "99.50"
		}
		for _, format := range formats {
			data := output(t, format, rows...)
			switch format {
			case "ledger", "json":
				var out []struct {
					Kind   model.Kind `json:"kind"`
					Amount int64      `json:"amount_cents"`
					Delta  int64      `json:"pair_delta_cents"`
				}
				if json.Unmarshal([]byte(data), &out) != nil || len(out) != 3 || out[2].Delta != delta || out[2].Kind != rows[2].Kind || out[2].Amount != rows[2].AmountCents {
					t.Fatal("JSON amounts", format)
				}
			case "csv":
				table, err := csv.NewReader(strings.NewReader(data)).ReadAll()
				if err != nil || len(table) != 4 || table[3][23] != strconv.FormatInt(delta, 10) || table[3][21] != role {
					t.Fatal("spreadsheet delta")
				}
			case "xlsx":
				z, err := zip.NewReader(bytes.NewReader([]byte(data)), int64(len(data)))
				if err != nil {
					t.Fatal(err)
				}
				f, err := z.Open("xl/worksheets/sheet1.xml")
				if err != nil {
					t.Fatal(err)
				}
				content, err := io.ReadAll(f)
				f.Close()
				if err != nil {
					t.Fatal(err)
				}
				data = string(content)
			case "beancount":
				for _, line := range []string{bean, "Assets:WeChat  -100.00 CNY", "Assets:Bank  " + amount + " CNY", "Assets:Transfers  -" + amount + " CNY"} {
					if strings.Count(data, line) != 1 {
						t.Fatal("journal imbalance", line)
					}
				}
			}
			for _, value := range []string{"主号", "经营户", "account_label", "pair_role", "pair_delta_cents", role, rows[0].Fingerprint, rows[1].Fingerprint, rows[2].Fingerprint} {
				if !strings.Contains(data, value) {
					t.Fatal(format, "missing account or pair metadata")
				}
			}
		}
	}
}

func TestAccountLabelReimport(t *testing.T) {
	tx := testdata.ExportRow()
	tx.AccountLabel = "合成副号"
	for _, format := range []string{"json", "ledger", "csv", "xlsx"} {
		var row model.Transaction
		if err := parser.ParseUpload("out."+format, strings.NewReader(output(t, format, tx)), func(v model.Transaction) error { row = v; return nil }); err != nil || row.AccountLabel != tx.AccountLabel || row.Account != tx.Account {
			t.Fatal("label reimport", format, err)
		}
	}
}
