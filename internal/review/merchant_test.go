package review

import (
	"bytes"
	"errors"
	"math"
	"net/url"
	"reflect"
	"slices"
	"testing"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/testdata"
)

func merchantPage(t *testing.T, s *Session, view string) Page {
	t.Helper()
	p, err := s.Query(url.Values{"view": {view}})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestMerchantDecision(t *testing.T) {
	for _, delta := range []int64{200, -60} {
		r, err := engine.Clean(testdata.MerchantRows(delta), nil)
		if err != nil {
			t.Fatal(err)
		}
		old := slices.Clone(r.Entries)
		writes, fail := 0, true
		s := Open(r, func(changed []*engine.Entry) error {
			if len(changed) != 2 || r.Validate() != nil {
				t.Fatal("inconsistent snapshot")
			}
			if fail {
				return errors.New("synthetic write failure")
			}
			writes++
			return nil
		})
		if p := merchantPage(t, s, "offsettable"); p.MatchedCount != 0 {
			t.Fatal("merchant found without settings")
		}
		if err = s.SetMerchants([]string{testdata.MerchantAlias}); err != nil {
			t.Fatal(err)
		}
		before := merchantPage(t, s, "offsettable")
		if before.MatchedCount != 2 || before.Exported != 2 || before.PeriodSummary.Expense != "100.00" || before.PeriodSummary.Transfer != "0.00" {
			t.Fatal("premature booking")
		}
		for _, row := range before.Items {
			o := row.Offset
			if o == nil || o.Type != OffsetMerchant || o.DeltaCents != delta || o.Difference[0] != '+' && delta > 0 || o.Difference[0] != '-' && delta < 0 ||
				o.ExpenseID != old[0].Fingerprint || o.IncomeID != old[1].Fingerprint || row.AccountLabel == o.AccountLabel || o.AccountLabel == "" {
				t.Fatal("pair projection")
			}
		}
		h := before.Items[0].Offset
		d := MerchantDecision{Revision: before.Revision, ExpenseID: h.ExpenseID, IncomeID: h.IncomeID, DeltaCents: h.DeltaCents, Confirm: true}
		for _, mutate := range []func(*MerchantDecision){
			func(v *MerchantDecision) { v.Confirm = false }, func(v *MerchantDecision) { v.DeltaCents++ }, func(v *MerchantDecision) { v.Revision-- },
			func(v *MerchantDecision) { v.To = "2026-01-01" }, func(v *MerchantDecision) { v.IncomeID = v.ExpenseID },
			func(v *MerchantDecision) { v.ExpenseID, v.IncomeID = v.IncomeID, v.ExpenseID; v.DeltaCents *= -1 },
		} {
			v := d
			mutate(&v)
			if e := s.DecideMerchant(v); e != errInvalid && e != errConflict {
				t.Fatal("invalid decision reached persistence", e)
			}
		}
		if s.DecideMerchant(d) == nil || !reflect.DeepEqual(before, merchantPage(t, s, "offsettable")) || !reflect.DeepEqual(old, r.Entries) {
			t.Fatal("write failure rollback")
		}
		fail = false
		if err = s.DecideMerchant(d); err != nil || writes != 1 {
			t.Fatal("booking", err)
		}
		p := merchantPage(t, s, "all_valid")
		stats, err := r.Summary()
		wantBenefit, wantFee := max(delta, 0), max(-delta, 0)
		if err != nil || stats.IncomeCents != wantBenefit || stats.ExpenseCents != wantFee || stats.FeeCents != wantFee || stats.BenefitCents != wantBenefit ||
			stats.TransferCents != 20000+delta || stats.Adjustments != 1 || stats.Exported != 3 || stats.Pending != 0 ||
			p.PeriodSummary.NetBalance != before.PeriodSummary.NetBalance || p.PeriodSummary.Income != model.FormatCents(wantBenefit) ||
			p.PeriodSummary.Expense != model.FormatCents(wantFee) || p.PeriodSummary.ValidCount != 3 || p.MatchedCount != 2 || p.Exported != 3 ||
			p.Pending != 0 || p.Confirmed != 2 || p.Counts[engine.Offsettable] != 0 {
			t.Fatal("accounting mismatch", stats, p.PeriodSummary)
		}
		if delta < 0 && (len(p.PeriodSummary.Categories) != 1 || p.PeriodSummary.Categories[0].NetExpense != "0.60") {
			t.Fatal("missing fee in category")
		}
		for i, e := range r.Entries {
			if e.Transaction != old[i].Transaction || e.EffectiveKind() != model.Transfer || !e.Locked() {
				t.Fatal("raw entry changed")
			}
			detail, ok := s.Detail(e.Fingerprint)
			if !ok || detail.Pair == nil || detail.PairedWith.ID != r.Entries[1-i].Fingerprint || detail.AccountLabel != e.AccountLabel {
				t.Fatal("detail link")
			}
			detail.Pair.DeltaCents = 0
			if e.Pair.DeltaCents != delta {
				t.Fatal("mutable projection")
			}
		}
		for _, day := range []string{"2026-01-01", "2026-01-02"} {
			v := url.Values{"from": {day}, "to": {day}, "view": {"all_valid"}}
			q, err := s.Query(v)
			rows, e := s.Rows(v)
			if err != nil || e != nil || len(rows) != q.PeriodSummary.ValidCount || (len(rows) == 2) != (day == "2026-01-02") ||
				(len(rows) == 2 && q.PeriodSummary.NetBalance != model.FormatCents(delta)) || (len(rows) == 1 && q.PeriodSummary.NetBalance != "0.00") {
				t.Fatal("period split")
			}
		}
		var buf bytes.Buffer
		if err = r.WriteJSON(&buf); err != nil {
			t.Fatal(err)
		}
		reopened, err := engine.ReadReport(&buf)
		if err != nil {
			t.Fatal("report round trip", err)
		}
		got, want := reopened.Transactions(), r.Transactions()
		// JSON preserves the instant and offset, not Go's time.Location name.
		if !slices.EqualFunc(got, want, func(a, b model.Transaction) bool {
			a.Time, b.Time = a.Time.UTC(), b.Time.UTC()
			return a == b
		}) {
			t.Fatal("report postings changed on reload")
		}
		reopened.Entries[0].Pair.DeltaCents++
		if reopened.Validate() == nil {
			t.Fatal("tampered delta")
		}
		if err = s.DecideMerchant(d); err != errConflict {
			t.Fatal("stale revision")
		}
		d.Revision = p.Revision
		if s.DecideMerchant(d) == nil {
			t.Fatal("duplicate booking")
		}
		if _, err = s.Apply(Batch{IDs: []string{d.ExpenseID}, Kind: model.Expense, Revision: p.Revision}); err == nil {
			t.Fatal("single leg edit")
		}
		if stats, e := r.Reaudit(engine.AuditConfig{Names: []string{testdata.MerchantAlias}}, nil); e != nil || stats.Locked != 2 {
			t.Fatal("lost booking on rerun")
		}
		if err = s.SetMerchants(nil); err != nil {
			t.Fatal(err)
		}
		d.Undo = true
		if s.DecideMerchant(d) != errConflict {
			t.Fatal("settings change should expire previews")
		}
		d.Revision = merchantPage(t, s, "all_valid").Revision
		if err = s.DecideMerchant(d); err != nil || writes != 2 || !reflect.DeepEqual(old, r.Entries) || len(r.Transactions()) != 2 {
			t.Fatal("undo", err)
		}
	}
}

func TestMerchantAlternativesAndManualReview(t *testing.T) {
	tx := testdata.MerchantRows(100)
	second := tx[0]
	second.Reference = "PAY2"
	second.Time = tx[1].Time
	second.AccountLabel = "副号"
	r, err := engine.Clean(append(tx, second), nil)
	if err != nil {
		t.Fatal(err)
	}
	writes := 0
	s := Open(r, func([]*engine.Entry) error { writes++; return nil })
	if err = s.SetMerchants([]string{testdata.MerchantAlias}); err != nil {
		t.Fatal(err)
	}
	p := merchantPage(t, s, "offsettable")
	if p.MatchedCount != 3 {
		t.Fatal("expected two alternatives")
	}
	var choices []MerchantDecision
	for _, item := range p.Items {
		if item.Kind == model.Expense {
			if item.MerchantRole != model.PairPayment || item.Offset.Type != OffsetMerchant {
				t.Fatal("merchant hint")
			}
			choices = append(choices, MerchantDecision{Revision: p.Revision, ExpenseID: item.ID, IncomeID: item.Offset.ID, DeltaCents: 100, Confirm: true})
		}
	}
	if len(choices) != 2 || s.DecideMerchant(choices[0]) != nil {
		t.Fatal("could not select alternative")
	}
	p = merchantPage(t, s, "offsettable")
	choices[1].Revision = p.Revision
	if p.MatchedCount != 0 || s.DecideMerchant(choices[1]) == nil || writes != 1 || len(r.Transactions()) != 4 {
		t.Fatal("reused settlement")
	}
	found, err := s.Query(url.Values{"view": {"all_valid"}, "q": {"副号"}})
	if err != nil || found.MatchedCount != 1 || found.Items[0].AccountLabel != "副号" {
		t.Fatal("label search")
	}
	if _, err = s.Apply(Batch{Revision: p.Revision, IDs: []string{choices[1].ExpenseID}, Kind: model.Transfer, Confirm: true}); err != nil {
		t.Fatal("manual transfer", err)
	}
	stats, err := r.Summary()
	if err != nil || stats.Adjustments != 1 || stats.TransferCents != 30100 || stats.IncomeCents != 100 || stats.ExpenseCents != 0 {
		t.Fatal("manual transfer created a second adjustment")
	}
}

func TestMerchantLegacyHintTypes(t *testing.T) {
	for _, delta := range []int64{0, -1, 1, 250} {
		tx := testdata.MerchantRows(delta)
		tx[1].Merchant = tx[0].Merchant
		tx[1].Description = "工资"
		r, err := engine.Clean(tx, nil)
		if err != nil {
			t.Fatal(err)
		}
		s := Open(r, func([]*engine.Entry) error { t.Fatal("legacy hint booked as merchant"); return nil })
		if err = s.SetMerchants([]string{testdata.MerchantAlias}); err != nil {
			t.Fatal(err)
		}
		p := merchantPage(t, s, "offsettable")
		want := OffsetNear
		if delta == 250 {
			want = OffsetParty
		}
		if len(p.Items) != 2 || p.Items[0].Offset.Type != want || p.Items[0].Offset.DeltaCents != delta {
			t.Fatal("legacy hint suppressed or mislabeled")
		}
		if s.DecideMerchant(MerchantDecision{Revision: p.Revision, ExpenseID: r.Entries[0].Fingerprint, IncomeID: r.Entries[1].Fingerprint, DeltaCents: delta, Confirm: true}) == nil {
			t.Fatal("legacy hint accepted")
		}
	}
}

func TestMerchantTransferOverflow(t *testing.T) {
	tx := testdata.MerchantRows(25)
	tx[0].AmountCents = math.MaxInt64 - 25
	tx[1].AmountCents = math.MaxInt64
	r, err := engine.Clean(tx, nil)
	if err != nil {
		t.Fatal(err)
	}
	s := Open(r, func([]*engine.Entry) error { t.Fatal("saved overflow"); return nil })
	if err = s.SetMerchants([]string{testdata.MerchantAlias}); err != nil {
		t.Fatal(err)
	}
	p := merchantPage(t, s, "offsettable")
	d := MerchantDecision{Revision: p.Revision, ExpenseID: r.Entries[0].Fingerprint, IncomeID: r.Entries[1].Fingerprint, DeltaCents: 25, Confirm: true}
	if s.DecideMerchant(d) == nil || !reflect.DeepEqual(p, merchantPage(t, s, "offsettable")) {
		t.Fatal("overflow should roll back")
	}
}
