package review

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/testdata"
)

func TestSettlementDecision(t *testing.T) {
	for _, delta := range []int64{100, 0, -24} {
		r, err := engine.Clean(testdata.SettlementRows(delta, true), nil)
		if err != nil {
			t.Fatal(err)
		}
		before := slices.Clone(r.Entries)
		fail, writes := true, 0
		s := Open(r, func(changed []*engine.Entry) error {
			if len(changed) != 3 || r.Validate() != nil {
				t.Fatal("incomplete batch")
			}
			if fail {
				return errors.New("synthetic journal failure")
			}
			writes++
			return nil
		})
		raw := testdata.MerchantAlias + "|商户提现|M001"
		draft, err := s.Settlements(nil, &raw)
		if err != nil || len(draft.Groups) != 2 || !draft.Groups[0].Conflict || !draft.Groups[1].Conflict {
			t.Fatal("conflict preview", len(draft.Groups), err)
		}
		if p, _ := s.Settlements(nil, nil); len(p.Groups) != 0 || !reflect.DeepEqual(before, r.Entries) {
			t.Fatal("preview mutated report")
		}
		if err = s.SetMerchants(ContactNames(raw)); err != nil {
			t.Fatal(err)
		}
		both, _ := s.Settlements(nil, nil)
		one, many := both.Groups[0], both.Groups[1]
		if !one.Withdrawal {
			one, many = many, one
		}
		if !one.Withdrawal || len(many.Payments) != 2 || many.Total != "49.00" || many.Decision.DeltaCents != delta {
			t.Fatal("group totals")
		}
		d := many.Decision
		if s.DecideMerchant(d) == nil {
			t.Fatal("missing consent")
		}
		d.Confirm = true
		for _, fn := range []func(*MerchantDecision){
			func(v *MerchantDecision) { v.DeltaCents++ }, func(v *MerchantDecision) { v.Revision-- },
			func(v *MerchantDecision) { v.ExpenseIDs = []string{v.ExpenseIDs[0], v.ExpenseIDs[0]} },
			func(v *MerchantDecision) { v.From = "2026-01-02" }, func(v *MerchantDecision) { v.ExpenseIDs = []string{before[1].Fingerprint, v.ExpenseIDs[1]} },
		} {
			x := d
			fn(&x)
			if err = s.DecideMerchant(x); err != errConflict {
				t.Fatal("invalid group reached journal", err)
			}
		}
		if s.DecideMerchant(d) == nil || !reflect.DeepEqual(before, r.Entries) {
			t.Fatal("partial save")
		}
		fail = false
		p, _ := s.Query(url.Values{"view": {"all_valid"}})
		if err = s.DecideMerchant(d); err != nil || writes != 1 {
			t.Fatal("commit", err)
		}
		after, _ := s.Query(url.Values{"view": {"all_valid"}})
		if after.PeriodSummary.NetBalance != p.PeriodSummary.NetBalance || after.Confirmed != 3 || after.Exported != len(r.Transactions()) || after.PeriodSummary.Adjustments != map[bool]int{true: 1}[delta != 0] {
			t.Fatal("stats")
		}
		if delta < 0 && after.PeriodSummary.FeeCount != 1 {
			t.Fatal("fee count")
		}
		if err = s.DecideMerchant(d); err != errConflict {
			t.Fatal("repeat")
		}
		x := one.Decision
		x.Revision, x.Confirm = after.Revision, true
		if s.DecideMerchant(x) != errConflict {
			t.Fatal("reused receipt")
		}
		if rest, _ := s.Settlements(nil, nil); len(rest.Groups) != 0 {
			t.Fatal("occupied group offered")
		}
		detail, ok := s.Detail(d.IncomeID)
		if !ok || len(detail.GroupPayments) != 1 || detail.PairedWith == nil {
			t.Fatal("detail links")
		}
		detail.Pair.Payments[0] = "tamper"
		var buf bytes.Buffer
		if err = r.WriteJSON(&buf); err != nil {
			t.Fatal(err)
		}
		replay, err := engine.ReadReport(&buf)
		if err != nil || len(replay.Transactions()) != after.Exported {
			t.Fatal("read report", err)
		}
		if err = s.SetMerchants(nil); err != nil {
			t.Fatal(err)
		}
		d.Revision, d.Undo = merchantPage(t, s, "all_valid").Revision, true
		if s.DecideMerchant(d) != nil || !reflect.DeepEqual(before, r.Entries) || writes != 2 {
			t.Fatal("group undo")
		}
		if before[3].Kind != model.Expense {
			t.Fatal("merchant payout swallowed by transfer rule")
		}
	}
}

func TestSettlementGroupLengthsRoundTrip(t *testing.T) {
	for n := 1; n <= engine.MaxMerchantPayments; n++ {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			const amount int64 = 10000
			base := testdata.Expense(model.WeChat, "GROUP-PAY-0", 0, amount)
			txs := make([]model.Transaction, n+1)
			var total int64
			for i := 0; i < n; i++ {
				tx := base
				tx.Reference = fmt.Sprintf("GROUP-PAY-%d", i)
				tx.Time = base.Time.Add(time.Duration(i) * time.Minute)
				tx.Merchant, tx.Description = testdata.MerchantAlias, "扫码消费"
				txs[i], total = tx, total+amount
			}
			receipt := base
			receipt.Reference = "GROUP-RECEIPT"
			receipt.Source, receipt.Kind = model.Bank, model.Income
			receipt.Time = base.Time.Add(2 * time.Hour)
			receipt.AmountCents = total + 100
			receipt.Merchant, receipt.Description = testdata.MerchantAlias, "商户提现 M001"
			txs[n] = receipt

			r, err := engine.Clean(txs, nil)
			if err != nil {
				t.Fatal(err)
			}
			writes := 0
			s := Open(r, func(changed []*engine.Entry) error {
				writes++
				if len(changed) != n+1 {
					return errors.New("incomplete group")
				}
				return r.Validate()
			})
			if err := s.SetMerchants([]string{testdata.MerchantAlias + "|商户提现|M001"}); err != nil {
				t.Fatal(err)
			}
			preview, err := s.Settlements(nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			var decision MerchantDecision
			for _, group := range preview.Groups {
				if len(group.Payments) == n && !group.Withdrawal {
					decision = group.Decision
					break
				}
			}
			if len(decision.ExpenseIDs) != n || decision.DeltaCents != 100 {
				t.Fatalf("missing %d-payment group: %+v", n, preview.Groups)
			}
			decision.Confirm = true
			if err := s.DecideMerchant(decision); err != nil {
				t.Fatal(err)
			}
			stats, err := r.Summary()
			if err != nil || stats.BenefitCents != 100 || stats.Adjustments != 1 || writes != 1 {
				t.Fatalf("confirmed group mismatch: %+v, %v", stats, err)
			}
			if groups, err := s.Settlements(nil, nil); err != nil || len(groups.Groups) != 0 {
				t.Fatalf("confirmed group still suggested: %+v, %v", groups, err)
			}
			page, err := s.Query(nil)
			if err != nil {
				t.Fatal(err)
			}
			decision.Revision, decision.Undo = page.Revision, true
			if err := s.DecideMerchant(decision); err != nil {
				t.Fatal(err)
			}
			if err := r.Validate(); err != nil || writes != 2 {
				t.Fatalf("undo mismatch: %v, writes=%d", err, writes)
			}
			if stats, err := r.Summary(); err != nil || stats.Adjustments != 0 || len(r.Transactions()) != n+1 {
				t.Fatalf("undo accounting mismatch: %+v, %v", stats, err)
			}
		})
	}
}
