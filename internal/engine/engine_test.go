package engine

import (
	"reflect"
	"testing"
	"time"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/testdata"
)

func mustClean(t testing.TB, txs ...model.Transaction) *Report {
	t.Helper()
	r, err := Clean(txs, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = r.Validate(); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestWindow(t *testing.T) {
	w := testdata.Expense(model.WeChat, "w", 0, 1000)
	for _, tc := range []struct {
		delta          int
		cents          int64
		merchant       string
		linked, merged bool
	}{
		{300, 1000, "微信支付", true, true}, {-300, 1000, "财付通", true, true},
		{0, 1000, "支付宝", false, false}, {0, 1000, "其他", true, false},
		{301, 1000, "微信支付", false, false}, {-301, 1000, "微信支付", false, false},
		{0, 999, "微信支付", false, false}, {1, 1000, "合成餐厅", true, true},
	} {
		b := testdata.Expense(model.Bank, "b", tc.delta, tc.cents)
		b.Merchant = tc.merchant
		r := mustClean(t, b, w, w)
		if len(r.Entries) != 2 || r.Repeated != 1 || (len(r.Transactions()) == 1) != tc.merged {
			t.Errorf("wrong count: %+v", tc)
		}
		for _, e := range r.Entries {
			if e.Source == model.Bank && ((e.Candidate != "") != tc.linked || (e.DuplicateOf != "") != tc.merged) {
				t.Errorf("wrong match: %+v", tc)
			}
		}
		if !reflect.DeepEqual(r, mustClean(t, w, w, b)) {
			t.Fatal("file order affected result")
		}
	}
}

func TestAmbiguousAndSameSource(t *testing.T) {
	a, b := testdata.Expense(model.Alipay, "a", 0, 200), testdata.Expense(model.Alipay, "b", 1, 200)
	c, d := testdata.Expense(model.Bank, "c", 10, 200), testdata.Expense(model.Bank, "d", 5, 200)
	for _, txs := range [][]model.Transaction{{a, b, c}, {c, d, b}, {a, b}, {c, d}} {
		if len(mustClean(t, txs...).Transactions()) != len(txs) {
			t.Fatal("ambiguous merge")
		}
	}
}

func TestRefunds(t *testing.T) {
	original := testdata.Expense(model.WeChat, "origin", 0, 500)
	partial := testdata.Expense(model.WeChat, "refund1", 0, 200)
	partial.Kind = model.Refund
	partial.OriginalReference = original.Reference
	rest := partial
	rest.AmountCents = 300
	rest.Reference = "refund2"
	rest.Time = rest.Time.Add(time.Minute)
	excess := rest
	excess.Time = rest.Time.Add(time.Minute)
	excess.Reference = "excess"
	r := mustClean(t, excess, rest, partial, original)
	if r.Entries[0].RefundedCents != 500 || r.Entries[0].AmountCents != 500 || r.Entries[3].RefundOf != "" {
		t.Fatal("incorrect cumulative refund")
	}
	for _, e := range r.Entries[1:3] {
		if e.RefundOf != r.Entries[0].Fingerprint || !e.Pending() || e.Category != model.Dining {
			t.Fatal("missing pair")
		}
	}
	rest.OriginalReference = ""
	rest.AmountCents = 500
	if mustClean(t, rest, original).Entries[1].RefundOf == "" {
		t.Fatal("missing exact-merchant fallback")
	}
	rest.Time = original.Time.AddDate(0, 0, 91)
	if mustClean(t, rest, original).Entries[1].RefundOf != "" {
		t.Fatal("stale merchant match")
	}
	rest.OriginalReference = "missing"
	rest.Time = original.Time
	if mustClean(t, rest, original).Entries[1].RefundOf != "" {
		t.Fatal("invalid reference was ignored")
	}
}

func TestRules(t *testing.T) {
	for _, desc := range []string{"信用卡还款", "银行提现", "理财转入", "理财赎回"} {
		tx := testdata.Expense(model.Bank, "demo", 0, 1)
		tx.Description = desc
		if e := mustClean(t, tx).Entries[0]; e.Kind != model.Transfer || e.Pending() {
			t.Error("transfer", desc)
		}
	}
	tx := testdata.Expense(model.Bank, "demo", 0, 1)
	tx.Merchant = "合成超市"
	rules := []Rule{{"合成", model.Medical, 69}}
	r, err := Clean([]model.Transaction{tx}, rules)
	if err != nil || r.Entries[0].Category != model.Medical || !r.Entries[0].Pending() {
		t.Fatal("custom rules", err)
	}
	if _, err = Clean(nil, []Rule{{"", "x", 101}}); err == nil {
		t.Fatal("bad rule accepted")
	}
	if _, err = Clean([]model.Transaction{{}}, nil); err == nil {
		t.Fatal("invalid input accepted")
	}
}

func BenchmarkClean100K(b *testing.B) {
	for _, tc := range []struct {
		name  string
		dense bool
		want  int
	}{{"unique", false, 50000}, {"dense", true, 100000}} {
		b.Run(tc.name, func(b *testing.B) {
			rows := testdata.Pairs(50000, tc.dense)
			b.ReportAllocs()
			for b.Loop() {
				r, err := Clean(rows, nil)
				if err != nil || len(r.Transactions()) != tc.want {
					b.Fatal("unexpected benchmark result", err)
				}
			}
		})
	}
}
