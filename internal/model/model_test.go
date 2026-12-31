package model

import (
	"math"
	"testing"
	"time"
)

func TestParseCents(t *testing.T) {
	for raw, want := range map[string]int64{
		"0": 0, "0.01": 1, "0007.8": 780, "-0.01": -1, "  ￥ 1,234.56元 ": 123456,
		"¥-1,000": -100000, "(¥ 13.20)": -1320, "+3.1": 310,
		"90071992547409.93": 9007199254740993, "92233720368547758.07": math.MaxInt64,
		"-92233720368547758.08": math.MinInt64,
	} {
		n, err := ParseCents(raw)
		if err != nil || n != want {
			t.Errorf("%q => %d, %v, want %d", raw, n, err, want)
		}
		back, err := ParseCents(FormatCents(n))
		if err != nil || back != want {
			t.Errorf("round trip %d => %d (%v)", want, back, err)
		}
	}
	for _, raw := range []string{"", "-", "¥", "1.", "1.001", "1.2.3", "-.5", "1e4", "NaN", "1,23", "12,34,000", "1,0000", "1,,000", ",100", "1.2,3", "￥¥3", "--1", "(-2)", "123 000", "92233720368547758.08", "-92233720368547758.09"} {
		if _, err := ParseCents(raw); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
}

func TestStableIdentity(t *testing.T) {
	tx := Transaction{Time: time.Date(2026, 1, 2, 3, 4, 5, 0, China), Source: WeChat, Kind: Expense, AmountCents: 1, Merchant: "  合成餐厅  ", Reference: "/"}
	if err := tx.Normalize(); err != nil || tx.Category != Other || tx.Merchant != "合成餐厅" || tx.Reference != "" || len(tx.Fingerprint) != 64 {
		t.Fatal("normalize", err)
	}
	other := tx
	other.Line, other.Category, other.Confidence, other.Time = 45, Dining, 100, tx.Time.UTC()
	if err := other.Normalize(); err != nil || tx.Fingerprint != other.Fingerprint {
		t.Fatal("unstable ID", err)
	}
	for _, change := range []func(*Transaction){
		func(t *Transaction) { t.Source = Bank }, func(t *Transaction) { t.Kind = Income },
		func(t *Transaction) { t.AmountCents++ }, func(t *Transaction) { t.Reference = "SYN" },
		func(t *Transaction) { t.Merchant += "b" }, func(t *Transaction) { t.Time = t.Time.Add(time.Second) },
	} {
		copy := tx
		change(&copy)
		if err := copy.Normalize(); err != nil || tx.Fingerprint == copy.Fingerprint {
			t.Error("expected distinct identity", err)
		}
	}
}

func TestDomain(t *testing.T) {
	valid := Transaction{Time: time.Unix(1, 0), Source: Alipay, Kind: Refund, AmountCents: 1, Category: Other}
	if len(Categories()) != 8 {
		t.Fatal("expected eight categories")
	}
	for _, c := range Categories() {
		if !c.Valid() {
			t.Errorf("invalid category %s", c)
		}
	}
	for _, change := range []func(*Transaction){
		func(t *Transaction) { t.Reference = "\xff" },
		func(t *Transaction) { t.Time = t.Time.In(time.FixedZone("bad", 86400)) },
		func(t *Transaction) { t.Time = t.Time.In(time.FixedZone("bad", 15)) },
		func(t *Transaction) { t.Time = time.Time{} }, func(t *Transaction) { t.Source = "x" }, func(t *Transaction) { t.Kind = "x" },
		func(t *Transaction) { t.Category = "x" }, func(t *Transaction) { t.Confidence = -1 }, func(t *Transaction) { t.Confidence = 101 },
		func(t *Transaction) { t.AmountCents = 0 }, func(t *Transaction) { t.AmountCents = -1 }, func(t *Transaction) { t.Line = -1 },
	} {
		copy := valid
		change(&copy)
		if err := copy.Normalize(); err == nil {
			t.Error("invalid transaction accepted")
		}
	}
}

func FuzzCents(f *testing.F) {
	for _, n := range []int64{0, 1, -1, 123456, math.MinInt64, math.MaxInt64} {
		f.Add(n)
	}
	f.Fuzz(func(t *testing.T, n int64) {
		got, err := ParseCents(FormatCents(n))
		if err != nil || got != n {
			t.Fatalf("%d => %d, %v", n, got, err)
		}
	})
}
