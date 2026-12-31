package engine

import (
	"strconv"
	"testing"
	"time"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/testdata"
)

func TestSettlementEvidenceAndWindow(t *testing.T) {
	m, err := NewMerchantAliases([]string{testdata.MerchantAlias})
	if err != nil {
		t.Fatal(err)
	}
	for _, gap := range []time.Duration{-1, 0, 72 * time.Hour, 72*time.Hour + 1} {
		tx := testdata.MerchantRows(0)
		tx[0].Description = "商户提现"
		tx[1].Time = tx[0].Time.Add(gap)
		tx[1].Merchant = testdata.MerchantAlias
		r := mustClean(t, tx...)
		g, _ := m.Groups(r.Entries)
		if (len(g) == 1) != (gap >= 0 && gap <= 72*time.Hour) {
			t.Fatal("gap", gap)
		}
	}
	for _, tc := range []struct{ party, desc string }{
		{"合成经营乙店", "商户提现"}, {"财付通", "提现"}, {"财付通", "合成经营乙店 商户结算"},
		{testdata.MerchantAlias, "微信转账"}, {testdata.MerchantAlias, "退货退款"}, {testdata.MerchantAlias, "商户结算 工资"},
	} {
		tx := testdata.MerchantRows(100)
		tx[1].Merchant, tx[1].Description = tc.party, tc.desc
		r := mustClean(t, tx...)
		if g, _ := m.Groups(r.Entries); len(g) != 0 || m.Matches(&r.Entries[0], &r.Entries[1]) {
			t.Fatal("false positive", tc)
		}
	}
	tx := testdata.SettlementRows(100, false)
	tx[0].Merchant = "其他经营店"
	r := mustClean(t, tx...)
	if g, _ := m.Groups(r.Entries); len(g) != 0 {
		t.Fatal("cross store sum")
	}
	rule, _ := NewMerchantAliases([]string{testdata.MerchantAlias + "|商户提现|M001"})
	for _, desc := range []string{"商户提现 M001", "商户提现 M0012", "商户结算 M001", "商户提现 M002"} {
		tx = testdata.SettlementRows(100, false)
		tx[3].Merchant, tx[3].Description = "财付通", desc
		r = mustClean(t, tx...)
		if g, _ := rule.Groups(r.Entries); (len(g) == 1) != (desc == "商户提现 M001") {
			t.Fatal("qualifier", desc)
		}
	}
}

func TestSettlementIndependentBusinessEvidence(t *testing.T) {
	m, err := NewMerchantAliases([]string{testdata.MerchantAlias + "|商户提现|M001"})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		out, in, party string
		want           bool
	}{
		{"商户提现 · 商户号：M001", "商户提现 · 商户号：M001", "财付通", true},
		{"商户提现 · 商户号：M002", "商户提现 · 商户号：M001", "财付通", false},
		{"商户提现", "商户提现 · 商户号：M001", "财付通", false},
		{"商户提现 · 商户号：M001", "商户提现 · 商户号：M001", "合成无关店", false},
		{"商户提现 · 商户号：M001", "商户提现 · 商户号：M001 转账", "财付通", false},
	} {
		tx := testdata.MerchantRows(0)
		tx[0].Merchant, tx[0].Description = "财付通", tc.out
		tx[1].Merchant, tx[1].Description = tc.party, tc.in
		r := mustClean(t, tx...)
		g, _ := m.Groups(r.Entries)
		if (len(g) == 1) != tc.want {
			t.Fatalf("business evidence %+v: %d", tc, len(g))
		}
		if tc.want {
			a, b := &r.Entries[0], &r.Entries[1]
			ids := []string{a.Fingerprint}
			a.Pair = &MerchantPair{Peer: b.Fingerprint, Payments: ids}
			b.Pair = &MerchantPair{Peer: a.Fingerprint, Payments: ids, Criterion: "商户提现|m001"}
			if !g[0].Withdrawal || !ValidMerchantGroup([]*Entry{a, b}) || r.Validate() != nil {
				t.Fatal("qualified channel withdrawal did not replay")
			}
		}
	}

	plain, _ := NewMerchantAliases([]string{testdata.MerchantAlias})
	for _, desc := range []string{"转账", "转帐", "微信 转账", "红包", "工资入账", "商户结算 · 商户号：M002"} {
		tx := testdata.MerchantRows(100)
		tx[0].Description += " · 商户号：M001"
		tx[1].Merchant, tx[1].Description = testdata.MerchantAlias, desc
		r := mustClean(t, tx...)
		if g, _ := plain.Groups(r.Entries); len(g) != 0 || plain.Matches(&r.Entries[0], &r.Entries[1]) {
			t.Fatalf("bad settlement %s", desc)
		}
	}
}

func TestSettlementMemoReplayAndFeeSearch(t *testing.T) {
	m, _ := NewMerchantAliases([]string{testdata.MerchantAlias})
	tx := testdata.MerchantRows(-50)
	tx[0].Merchant, tx[0].Description = "财付通", testdata.MerchantAlias+"提现"
	tx[1].Merchant = testdata.MerchantAlias
	r := mustClean(t, tx...)
	a, b := &r.Entries[0], &r.Entries[1]
	if !m.Matches(a, b) {
		t.Fatal("missing named payout")
	}
	a.Pair = &MerchantPair{Peer: b.Fingerprint, DeltaCents: -50}
	b.Pair = &MerchantPair{Peer: a.Fingerprint, DeltaCents: -50}
	if !ValidMerchantPair(a, b) || r.Validate() != nil {
		t.Fatal("named payout did not replay")
	}
	tx = testdata.SettlementRows(0, false)
	tx[2].AmountCents, tx[0].AmountCents = 4900, 24
	r = mustClean(t, tx...)
	g, _ := m.Groups(r.Entries)
	if len(g) != 2 || len(g[1].Payments) != 2 || g[1].Delta != -24 {
		t.Fatal("lost a fee alternative after an exact partial sum")
	}
}

func TestSettlementConflictingPaymentIDs(t *testing.T) {
	m, _ := NewMerchantAliases([]string{testdata.MerchantAlias})
	tx := testdata.SettlementRows(100, false)
	tx[0].Description += " · 商户号：M001"
	tx[2].Description += " · 商户号：M002"
	r := mustClean(t, tx...)
	pay := []*Entry{&r.Entries[0], &r.Entries[2]}
	if groups, _ := m.Groups(r.Entries); len(groups) != 0 {
		t.Fatal("different merchant IDs combined without bank ID")
	}
	if _, _, ok := m.GroupEvidence(pay, &r.Entries[3]); ok {
		t.Fatal("conflicting payment IDs accepted at commit")
	}
	tx[2].Description = "扫码消费 · 商户号：m001"
	r = mustClean(t, tx...)
	if groups, _ := m.Groups(r.Entries); len(groups) != 1 {
		t.Fatal("matching payment IDs rejected")
	}
}

func TestSettlementWalletNames(t *testing.T) {
	for _, name := range []string{"微信零钱", "微信钱包", "支付宝余额", "钱包"} {
		tx := testdata.MerchantRows(100)
		tx[1].Merchant, tx[1].Description = name, "提现到账"
		if mustClean(t, tx...).Entries[1].Kind != model.Transfer {
			t.Fatal("missed wallet withdrawal", name)
		}
		if _, err := NewMerchantAliases([]string{name}); err == nil {
			t.Fatal("wallet alone is not a business", name)
		}
	}
}

func TestSettlementBoundedAndAmbiguous(t *testing.T) {
	tx := testdata.SettlementRows(100, false)
	for i := range 20 {
		a := tx[0]
		a.Reference = "alternative" + strconv.Itoa(i)
		a.AccountLabel = "账户" + strconv.Itoa(i)
		tx = append(tx, a)
	}
	r := mustClean(t, tx...)
	m, _ := NewMerchantAliases([]string{testdata.MerchantAlias})
	groups, limited := m.Groups(r.Entries)
	if !limited || len(groups) < 2 || len(groups) > 32 {
		t.Fatal("bounds", len(groups))
	}
	for _, g := range groups {
		if g.Delta != 100 || len(g.Payments) != 2 || g.Total != 4900 {
			t.Fatal("unexpected solution")
		}
	}
}

func BenchmarkMerchantGroups100K(b *testing.B) {
	m, _ := NewMerchantAliases([]string{testdata.MerchantAlias})
	tx := testdata.MerchantRows(100)
	rows := make([]Entry, 100000)
	for i := range rows {
		rows[i].Transaction = tx[i%2]
		rows[i].Time = tx[0].Time.Add(time.Duration(i) * time.Second)
		rows[i].Fingerprint = strconv.Itoa(i)
		if i%2 == 1 {
			rows[i].Kind = model.Income
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		if g, limited := m.Groups(rows); len(g) == 0 || !limited {
			b.Fatal("empty")
		}
	}
}
