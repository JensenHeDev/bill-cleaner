package engine

import (
	"bytes"
	"testing"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/testdata"
)

func TestAccountScopes(t *testing.T) {
	for _, source := range []model.Source{model.WeChat, model.Alipay, model.Bank} {
		for _, ref := range []string{"SAME", "合成流水", ""} {
			a := testdata.Expense(source, ref, 0, 1000)
			a.MerchantReference = "ORDER"
			b := a
			a.AccountLabel, b.AccountLabel = "甲", "乙"
			for _, original := range []string{"ORDER", ref, ""} {
				f := testdata.Expense(source, "R", 1, 100)
				f.Kind, f.AccountLabel, f.OriginalReference = model.Refund, "乙", original
				r := mustClean(t, a, b, f)
				if len(r.Entries) != 3 || r.Repeated != 0 || r.Entries[0].Fingerprint == r.Entries[1].Fingerprint {
					t.Fatal("cross-account collapse")
				}
				for _, e := range r.Entries[:2] {
					if e.Candidate != "" || (e.AccountLabel == "乙") != (e.Fingerprint == r.Entries[2].RefundOf) {
						t.Fatal("wrong refund or duplicate", source, ref)
					}
				}
				if mustClean(t, a, f).Entries[1].RefundOf != "" {
					t.Fatal("refund crossed into another account")
				}
				var out bytes.Buffer
				if r.WriteJSON(&out) != nil {
					t.Fatal("write")
				}
				if _, err := ReadReport(&out); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	a := testdata.Expense(model.WeChat, "W", 0, 1000)
	b := testdata.Expense(model.Bank, "B", 1, 1000)
	b.Description = "微信"
	a.AccountLabel = "甲"
	for _, label := range []string{"乙", "", "甲"} {
		b.AccountLabel = label
		r := mustClean(t, a, b)
		if (r.Entries[1].DuplicateOf != "") != (label == "甲") {
			t.Fatal("cross-label bank link")
		}
	}
}
