package engine

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/testdata"
)

func TestMissingReferenceCollisions(t *testing.T) {
	for _, source := range []model.Source{model.WeChat, model.Alipay, model.Bank} {
		a := testdata.Expense(source, "", 0, 1100)
		a.Line = 10
		b, c := a, a
		b.Line, c.Line = 5, 6
		r := mustClean(t, a, b, c)
		if r.Repeated != 0 || len(r.Transactions()) != 3 || !reflect.DeepEqual(r, mustClean(t, c, b, a)) {
			t.Fatal("missing-reference collisions must survive in deterministic order")
		}
		ids := map[string]bool{}
		for i, row := range r.Entries {
			if ids[row.Fingerprint] || row.DuplicateOf != "" || len(row.Fingerprint) != 64 {
				t.Fatal("collision without a distinct ID")
			}
			if i > 0 && (row.Candidate != r.Entries[0].Fingerprint || !slices.Contains(row.Reasons, Duplicate)) {
				t.Fatal("missing review link")
			}
			ids[row.Fingerprint] = true
		}
		a.Account = "合成账户"
		a.Line++
		if r := mustClean(t, a, b); r.Entries[0].Pending() || r.Entries[1].Pending() {
			t.Fatal("different accounts should not collide")
		}
	}
}

func TestChannelFilteringAndReverseAmbiguity(t *testing.T) {
	w := testdata.Expense(model.WeChat, "W", -300, 500)
	a := testdata.Expense(model.Alipay, "A", 1, 500)
	b := testdata.Expense(model.Bank, "B", 0, 500)
	b.Merchant = "财付通"
	c := testdata.Expense(model.Bank, "C", 2, 500)
	c.Merchant = "支付宝"
	r := mustClean(t, w, a, b, c)
	if len(r.Transactions()) != 2 || r.Entries[1].DuplicateOf != r.Entries[0].Fingerprint ||
		r.Entries[3].DuplicateOf != r.Entries[2].Fingerprint {
		t.Fatal("nearest incompatible channel masked a match")
	}
	c.Merchant = w.Merchant
	c.Time = w.Time
	if r := mustClean(t, b, c, w); len(r.Transactions()) != 3 {
		t.Fatal("generic bank debit made the reverse match ambiguous")
	}
	b.Merchant = "微信支付宝"
	if r := mustClean(t, w, a, b); r.Entries[1].Candidate != "" {
		t.Fatal("conflicting hints should not select a wallet")
	}
	b.Merchant = "微信"
	b.Time = w.Time.Add(window + time.Nanosecond)
	if r := mustClean(t, w, b); r.Entries[1].Candidate != "" {
		t.Fatal("subsecond window overflow")
	}
	for _, kind := range []model.Kind{model.Income, model.Refund, model.Transfer} {
		b.Kind, b.Time = kind, w.Time
		if r := mustClean(t, w, b); len(r.Transactions()) != 2 {
			t.Fatal("non-expense matched as debit")
		}
	}
}

func TestRefundAcrossMergedBankAndWallet(t *testing.T) {
	w := testdata.Expense(model.WeChat, "W", 0, 600)
	b := testdata.Expense(model.Bank, "B", 60, 600)
	b.Merchant = "微信"
	f := testdata.Expense(model.Bank, "F", 90, 200)
	f.Kind, f.OriginalReference, f.Merchant = model.Refund, b.Reference, "合成退款"
	g := testdata.Expense(model.WeChat, "G", 100, 400)
	g.Kind, g.OriginalReference = model.Refund, w.Reference
	r := mustClean(t, f, b, g, w)
	if r.Entries[0].RefundedCents != 600 || r.Entries[1].RefundedCents != 0 ||
		r.Entries[2].RefundOf != r.Entries[0].Fingerprint || r.Entries[2].Category != model.Dining {
		t.Fatal("bank and wallet refunds must share the canonical expense")
	}
	stats, err := r.Summary()
	if err != nil || stats.MatchedRefunds != 2 || stats.ExpenseCents != 600 ||
		stats.RefundCents != 600 || stats.NetExpenseCents != 0 || stats.Exported != 3 {
		t.Fatal("incorrect full reversal", err)
	}
	g.AmountCents++
	if r := mustClean(t, f, g, b, w); r.Entries[3].RefundOf != "" || r.Entries[0].RefundedCents != 200 {
		t.Fatal("over-refund silently applied")
	}
	g.OriginalReference = ""
	g.AmountCents = w.AmountCents
	g.Time = w.Time.AddDate(0, 0, 90)
	if r := mustClean(t, g, w); r.Entries[1].RefundOf == "" {
		t.Fatal("90 day boundary")
	}
	other := w
	other.Reference = "W2"
	if r := mustClean(t, g, w, other); r.Entries[2].RefundOf != "" {
		t.Fatal("ambiguous merchant")
	}
	g.OriginalReference = w.Reference
	g.Time = w.Time.Add(-time.Second)
	if r := mustClean(t, g, w); r.Entries[0].RefundOf != "" {
		t.Fatal("future original")
	}
}

func TestTransfersAndRulePriority(t *testing.T) {
	tx := testdata.Expense(model.Bank, "B", 0, 10)
	tx.Description = "理财收益"
	tx.Kind = model.Income
	if e := mustClean(t, tx).Entries[0]; e.Kind != model.Income {
		t.Fatal("interest is not an internal transfer")
	}
	for _, description := range []string{"理财转出", "账户互转", "余额宝转入", "零钱通转出", "信用卡自动还款", "信用卡 还款"} {
		tx.Description = description
		e := mustClean(t, tx).Entries[0]
		if e.OriginalKind != model.Income || e.Kind != model.Transfer || e.Confidence != 100 {
			t.Fatal("did not preserve original income identity")
		}
	}
	tx.Kind = model.Refund
	if e := mustClean(t, tx).Entries[0]; e.Kind != model.Refund {
		t.Fatal("transfer keyword masked refund")
	}
	tx.Kind, tx.Description = model.Expense, "DEMO"
	rules := []Rule{{" Demo ", model.Medical, 70}, {"合成", model.Housing, 95}}
	r, err := Clean([]model.Transaction{tx}, rules)
	if err != nil || r.Entries[0].Pending() || r.Entries[0].Category != model.Medical || rules[0].Keyword != " Demo " {
		t.Fatal("priority, confidence cutoff or rule mutation", err)
	}
	refund := tx
	refund.Reference, refund.OriginalReference, refund.Kind, refund.Description = "F", tx.Reference, model.Refund, "退款"
	r, err = Clean([]model.Transaction{tx, refund}, []Rule{{"退款", model.Other, 81}})
	if err != nil || r.Entries[1].Category != model.Other || r.Entries[1].Confidence != 81 {
		t.Fatal("explicit rule lost during refund inheritance", err)
	}
}
