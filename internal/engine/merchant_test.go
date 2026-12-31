package engine

import (
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/testdata"
)

func aliases(t testing.TB) MerchantAliases {
	t.Helper()
	m, err := NewMerchantAliases([]string{testdata.MerchantAlias, "合成经营乙店"})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestMerchantEvidence(t *testing.T) {
	m := aliases(t)
	for _, tc := range []struct {
		name, party, memo string
		want              bool
	}{
		{"explicit", "合成收单方", "商户结算", true},
		{"cash out", "收单方", "商家提现", true},
		{"merchant", testdata.MerchantAlias, "收款", true},
		{"named withdrawal", testdata.MerchantAlias, "提现", true},
		{"attributed memo", "收单方", testdata.MerchantAlias + "结算款", true},
		{"attributed withdrawal", "财付通", testdata.MerchantAlias + " · 提现到账", true},
		{"other configured", "合成经营乙店", "商户结算", false},
		{"salary", testdata.MerchantAlias, "商户结算 工资", false},
		{"refund", testdata.MerchantAlias, "普通退款", false},
		{"reversed", "收单方", "商户结算冲正", false},
		{"generic", "财付通", "提现", false},
		{"bare settlement", "收单方", "结算", false},
		{"amount only", "匿名方", "转入", false},
		{"unattributed memo", "收单方", "备注 · " + testdata.MerchantAlias + " · 红包", false},
		{"substring", "收单方", "非" + testdata.MerchantAlias + "结算", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx := testdata.MerchantRows(-50)
			tx[1].Merchant, tx[1].Description = tc.party, tc.memo
			r := mustClean(t, tx...)
			a, b := &r.Entries[0], &r.Entries[1]
			if m.Matches(a, b) != tc.want || (MerchantAliases{}).Matches(a, b) {
				t.Fatal("merchant evidence")
			}
			if tc.want {
				if p, n := m.OffsetPeers(r.Entries); n != 2 || !slices.Equal(p, []int{1, 0}) || a.EffectiveKind() != model.Expense || b.EffectiveKind() != model.Income {
					t.Fatal("missing hint or booked without a decision")
				}
			}
			a.Merchant = "其他商户"
			if m.Matches(a, b) {
				t.Fatal("unconfigured payment")
			}
		})
	}
	r := mustClean(t, testdata.MerchantRows(100)...)
	for _, mutate := range []func(*Entry, *Entry){
		func(a, b *Entry) { a.RefundedCents = 1 }, func(a, b *Entry) { b.Kind = model.Refund },
		func(a, b *Entry) { b.ReviewKind = model.Transfer }, func(a, b *Entry) { a.DuplicateOf = "excluded" },
		func(a, b *Entry) { a.Pair = &MerchantPair{} }, func(a, b *Entry) { a.Kind = model.Transfer },
	} {
		x, y := r.Entries[0], r.Entries[1]
		mutate(&x, &y)
		if m.Matches(&x, &y) {
			t.Fatal("ineligible payment or receipt")
		}
	}
}

func TestLegacyMerchantWithdrawal(t *testing.T) {
	for _, desc := range []string{"提现", "零钱提现", "钱包余额提现到账", "银行提现"} {
		tx := testdata.MerchantRows(-40)
		tx[1].Merchant, tx[1].Description = "财付通", desc
		if mustClean(t, tx...).Entries[1].Kind != model.Transfer {
			t.Fatal("lost ordinary cash-out rule", desc)
		}
	}
	tx := testdata.MerchantRows(-40)
	tx[1].Description = "商户提现"
	r := mustClean(t, tx...)
	e := &r.Entries[1]
	if e.Kind != model.Income {
		t.Fatal("new settlement must await review")
	}
	// Old v1 imports classified any cash-out as a transfer. Reopening
	// their reports must not turn old transfer amounts into new income.
	e.Kind, e.OriginalKind, e.Confidence, e.Reasons = model.Transfer, model.Income, 100, nil
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	if _, n := aliases(t).OffsetPeers(r.Entries); n != 0 {
		t.Fatal("old transfer re-used")
	}
}

func TestMerchantBandsAndPriority(t *testing.T) {
	m := aliases(t)
	for _, tc := range []struct {
		pay, delta int64
		want       bool
	}{
		{10000, -38, true}, {10000, -60, true}, {10000, -37, false}, {10000, -61, false},
		{10000, 500, true}, {10000, 501, false}, {100000, 2000, true}, {100000, 2001, false},
		{10000, 2, true}, {10000, 1, false}, {10000, -1, false}, {10000, 0, false},
		{250, -2, true}, {249, -2, false}, {39, 2, false}, {40, 2, true},
		{math.MaxInt64, -55340232221128655, true}, {math.MaxInt64, -55340232221128656, false},
		{math.MaxInt64 - 2, 2, true},
	} {
		x := testdata.MerchantRows(0)
		x[0].AmountCents, x[1].AmountCents = tc.pay, tc.pay+tc.delta
		r := mustClean(t, x...)
		if m.Matches(&r.Entries[0], &r.Entries[1]) != tc.want {
			t.Fatal("rate bounds", tc)
		}
		p, n := m.OffsetPeers(r.Entries)
		if near := tc.delta >= -1 && tc.delta <= 1; (n == 2 && p[0] == 1 && p[1] == 0) != (tc.want || near) {
			t.Fatal("index bounds", tc, p)
		}
	}
	for _, gap := range []time.Duration{-1, 0, merchantWindow, merchantWindow + 1} {
		x := testdata.MerchantRows(-45)
		x[1].Time = x[0].Time.Add(gap)
		r := mustClean(t, x...)
		if _, n := m.OffsetPeers(r.Entries); (n == 2) != (gap >= 0 && gap <= merchantWindow) {
			t.Fatal("time window", gap)
		}
	}
	for _, d := range []int64{-1, 0, 1} {
		tx := testdata.MerchantRows(120)
		c := testdata.Expense(model.Bank, "NEAR", 14*86400, 10000+d)
		c.Kind = model.Income
		r := mustClean(t, append(tx, c)...)
		if p, n := m.OffsetPeers(r.Entries); n != 2 || !slices.Equal(p, []int{2, -1, 0}) {
			t.Fatal("legacy priority", p)
		}
	}
}

func TestMerchantIndexAgainstAllPairs(t *testing.T) {
	m := aliases(t)
	gen := rand.New(rand.NewPCG(5, 7))
	var rows []Entry
	for i := range 400 {
		x := testdata.MerchantRows(0)
		tx := x[gen.IntN(2)]
		tx.Time = x[0].Time.Add(time.Duration(i/3) * time.Hour)
		tx.AmountCents = 9600 + gen.Int64N(1100)
		if gen.IntN(4) == 0 {
			tx.Merchant = "合成经营乙店"
		}
		rows = append(rows, Entry{Transaction: tx})
	}
	base, _ := OffsetPeers(rows)
	p, n := m.OffsetPeers(rows)
	count := 0
	near := func(i int) bool { return base[i] >= 0 && NearOffset(&rows[i], &rows[base[i]]) }
	for i := range rows {
		best := base[i]
		gap := merchantWindow + 1
		if !near(i) {
			for j := range rows {
				if near(j) {
					continue
				}
				x, y := &rows[i], &rows[j]
				if x.Kind == model.Income {
					x, y = y, x
				}
				if d := y.Time.Sub(x.Time); d < gap && m.Matches(x, y) {
					best, gap = j, d
				}
			}
		}
		if best >= 0 {
			count++
		}
		if p[i] != best && (best < 0 || p[i] < 0 || !rows[p[i]].Time.Equal(rows[best].Time)) {
			t.Fatal("wrong peer", i, p[i], best)
		}
	}
	if n != count {
		t.Fatal("wrong count", n, count)
	}
}

func BenchmarkMerchant100K(b *testing.B) {
	m := aliases(b)
	rows := make([]Entry, 100000)
	for i := range rows {
		t := testdata.MerchantRows(-50)[i%2]
		t.Reference = strconv.Itoa(i)
		rows[i].Transaction = t
	}
	slices.SortFunc(rows, func(a, b Entry) int { return a.Time.Compare(b.Time) })
	b.ReportAllocs()
	for b.Loop() {
		if _, n := m.OffsetPeers(rows); n != len(rows) {
			b.Fatal(n)
		}
	}
}
