// Package integration_test checks interchange across package boundaries.
package integration_test

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/internal/parser"
	"github.com/JensenHeDev/bill-cleaner/testdata"
)

func TestSettlementEvidenceFromColumns(t *testing.T) {
	aliases, err := engine.NewMerchantAliases([]string{testdata.MerchantAlias})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, csv string
		want      bool
	}{
		{"conflicting ids", testdata.SettlementTypeCSV, false},
		{"same id", strings.Replace(testdata.SettlementTypeCSV, "M002", "M001", 1), true},
		{"named payee", testdata.SettlementPayeeCSV, true},
		{"payee withdrawal", strings.ReplaceAll(strings.ReplaceAll(testdata.SettlementPayeeCSV, "商户结算", "提现"), ",M001", ","), true},
		{"different payee", strings.Replace(testdata.SettlementPayeeCSV, testdata.MerchantAlias, "合成经营乙店", 1), false},
		{"memo is not payee", strings.Replace(testdata.SettlementPayeeCSV, "收款主体", "备注", 1), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var rows []model.Transaction
			err := parser.ParseUpload("[合成]流水.csv", strings.NewReader(tc.csv), func(tx model.Transaction) error {
				rows = append(rows, tx)
				return nil
			})
			if err != nil || len(rows) != 2 {
				t.Fatal("import", err)
			}
			r, err := engine.Clean(rows, nil)
			if err != nil {
				t.Fatal(err)
			}
			a, b := &r.Entries[0], &r.Entries[1]
			groups, _ := aliases.Groups(r.Entries)
			_, _, valid := aliases.GroupEvidence([]*engine.Entry{a}, b)
			if aliases.Matches(a, b) != tc.want || (len(groups) == 1) != tc.want || valid != tc.want {
				t.Errorf("pair=%t groups=%d commit=%t, want %t", aliases.Matches(a, b), len(groups), valid, tc.want)
			}
			if tc.want && engine.SettlementParty(b.Merchant, b.Description) != testdata.MerchantAlias {
				t.Error("draft omitted the named payee")
			}
			if word, id := engine.SettlementClues(b.Description); word == "" || !strings.HasSuffix(tc.csv, ","+id+"\n") {
				t.Errorf("missing withdrawal clue: %q %q", word, id)
			}
		})
	}
}

func TestStatementToModelRoundTrip(t *testing.T) {
	totals := map[model.Kind]int64{}
	identities := map[string]bool{}
	for _, name := range []string{"wechat.xlsx", "alipay_mixed.csv", "bank.csv"} {
		err := parser.ParseFile(filepath.Join("..", "..", "testdata", name), func(row model.Transaction) error {
			data, err := json.Marshal(row)
			if err != nil {
				return err
			}
			var decoded model.Transaction
			if err = json.Unmarshal(data, &decoded); err != nil {
				return err
			}
			if err = decoded.Normalize(); err != nil {
				return err
			}
			if decoded.Fingerprint != row.Fingerprint || identities[row.Fingerprint] || !decoded.Time.Equal(row.Time) {
				t.Fatalf("%s row %d: lost or non-unique identity", name, row.Line)
			}
			totals[decoded.Kind] += decoded.AmountCents
			identities[decoded.Fingerprint] = true
			return nil
		})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	// Both the wallet expense and bank debit must survive ingestion.
	// Matching and offsetting belong to the next stage.
	if len(identities) != 7 || totals[model.Expense] != 21500 || totals[model.Refund] != 500 ||
		totals[model.Transfer] != 20000 || totals[model.Income] != 123456 {
		t.Fatalf("unexpected imported totals: %v (%d rows)", totals, len(identities))
	}
}
