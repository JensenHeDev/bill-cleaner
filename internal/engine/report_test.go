package engine

import (
	"bytes"
	"encoding/json"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/testdata"
)

func TestReadRules(t *testing.T) {
	for _, invalid := range []string{
		"", "null", "{}", "[] true", "[] #", "[null]",
		`[{"keyword":" ","category":"social","confidence":99}]`,
		`[{"keyword":"x","category":"social","confidence":99,"typo":1}]`,
		`[{"keyword":"x","category":"bad","confidence":99}]`,
		`[{"keyword":"x","category":"other"}]`,
		`[{"keyword":"x","category":"other","confidence":0}]`,
		`[{"keyword":"x","category":"other","confidence":101}]`,
		`[{"keyword":"x","category":"other","confidence":69.5}]`,
	} {
		if _, err := ReadRules(strings.NewReader(invalid)); err == nil {
			t.Fatal("accepted malformed rule")
		}
	}
	rules, err := ReadRules(strings.NewReader(`[{"keyword":"合成","category":"social","confidence":100}]`))
	if err != nil || len(rules) != 1 || rules[0].Category != model.Social {
		t.Fatal("valid JSON rules", err)
	}
}

func TestValidateReport(t *testing.T) {
	w := testdata.Expense(model.WeChat, "W", 0, 1000)
	b := testdata.Expense(model.Bank, "B", 1, 1000)
	f := testdata.Expense(model.WeChat, "F", 2, 400)
	f.Kind, f.OriginalReference = model.Refund, w.Reference
	u := testdata.Expense(model.Bank, "", 3, 500)
	u.Merchant = "合成未知"
	x := testdata.Expense(model.Bank, "X", 4, 500)
	x.Description = "理财转入"
	base := mustClean(t, w, b, b, f, u, u, x)
	base.Entries[3].Category = model.Social
	base.Entries[3].Confirmed = true
	data, err := json.Marshal(base)
	if err != nil {
		t.Fatal(err)
	}
	r, err := ReadReport(bytes.NewReader(data))
	if err != nil || r.Entries[3].Pending() || r.Entries[3].Fingerprint != base.Entries[3].Fingerprint {
		t.Fatal("valid reviewed report", err)
	}
	tests := map[string]func(*Report){
		"version":              func(r *Report) { r.Version++ },
		"negative repeated":    func(r *Report) { r.Repeated = -1 },
		"overflow count":       func(r *Report) { r.Repeated = math.MaxInt },
		"null entries":         func(r *Report) { r.Entries = nil },
		"missing ID":           func(r *Report) { r.Entries[0].Fingerprint = "" },
		"stale ID":             func(r *Report) { r.Entries[0].AmountCents++ },
		"noncanonical text":    func(r *Report) { r.Entries[0].Merchant += " " },
		"repeated ID":          func(r *Report) { r.Entries[4].Fingerprint = r.Entries[3].Fingerprint },
		"repeated reference":   func(r *Report) { r.Entries = slices.Insert(r.Entries, 0, r.Entries[0]) },
		"invalid transaction":  func(r *Report) { r.Entries[1].Category = "bad" },
		"unknown reason":       func(r *Report) { r.Entries[1].Reasons = []Reason{"bad"} },
		"self link":            func(r *Report) { r.Entries[1].Candidate = r.Entries[1].Fingerprint },
		"forged exclusion":     func(r *Report) { r.Entries[4].DuplicateOf = r.Entries[3].Fingerprint },
		"hidden expense":       func(r *Report) { r.Entries[0].DuplicateOf = r.Entries[5].Fingerprint },
		"wrong refund":         func(r *Report) { r.Entries[2].RefundOf = r.Entries[1].Fingerprint },
		"excess refund":        func(r *Report) { r.Entries[0].RefundedCents = 1001 },
		"negative refund":      func(r *Report) { r.Entries[0].RefundedCents = -1 },
		"unsorted":             func(r *Report) { slices.Reverse(r.Entries) },
		"source direction":     func(r *Report) { r.Entries[5].OriginalKind = model.Income },
		"invalid confirmation": func(r *Report) { r.Entries[0].Confirmed = true },
		"unknown review kind":  func(r *Report) { r.Entries[0].ReviewKind = "unknown" },
		"excluded review kind": func(r *Report) { r.Entries[1].ReviewKind = model.Income },
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			cp := *base
			cp.Entries = slices.Clone(base.Entries)
			mutate(&cp)
			if cp.Validate() == nil {
				t.Fatal("accepted inconsistent report")
			}
		})
	}
	for _, input := range []string{"", "null", "[]", "{}", string(data) + "{}", `{"version":1,"entries":[],"unexpected":true}`} {
		if _, err := ReadReport(strings.NewReader(input)); err == nil {
			t.Fatal("accepted malformed report")
		}
	}
	if _, err := ReadReport(strings.NewReader(`{"version":1,"repeated":0,"entries":[]}`)); err != nil {
		t.Fatal("empty report", err)
	}
}

func TestTotalOverflowAndBadID(t *testing.T) {
	tx := testdata.Expense(model.Bank, "B", 0, math.MaxInt64)
	small := testdata.Expense(model.Bank, "C", 1, 1)
	r, err := Clean([]model.Transaction{tx, small}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Summary(); err == nil || r.Validate() == nil {
		t.Fatal("wrapped total")
	}
	tx.Fingerprint = "stale"
	if _, err := Clean([]model.Transaction{tx}, nil); err == nil {
		t.Fatal("bad fingerprint")
	}
}
