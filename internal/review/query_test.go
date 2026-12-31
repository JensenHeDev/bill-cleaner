//go:build !desktop

package review

import (
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/testdata"
)

func analysisReport(t *testing.T) *engine.Report {
	t.Helper()
	var rows []model.Transaction
	for i, tc := range []struct {
		name  string
		kind  model.Kind
		cents int64
	}{
		{"合成甲", model.Expense, 49999},
		{"合成甲", model.Expense, 50000},
		{"合成甲分店", model.Expense, 50001},
		{"合成甲", model.Income, 90000},
		{"支付宝，上海拉扎斯信息科技有限公司", model.Expense, 300000},
		{"美团支付，美团极速优鲜", model.Expense, 100000},
		{"合成甲", model.Transfer, 80000},
		{"合成退款", model.Refund, 100001},
		{"合成甲", model.Expense, 50000},
	} {
		tx := testdata.Expense(model.Bank, fmt.Sprint(i), i*86400, tc.cents)
		tx.Line, tx.Merchant, tx.Kind = i+1, tc.name, tc.kind
		if i == 1 {
			tx.Account, tx.Description = "Demo-Card", "Alpha样本"
		}
		rows = append(rows, tx)
	}
	r, err := engine.Clean(rows, nil)
	if err != nil || r.Validate() != nil {
		t.Fatal("invalid fixture", err)
	}
	return r
}

func TestReviewQuery(t *testing.T) {
	h := New(host, analysisReport(t), nil)
	for _, tc := range []struct {
		query, lines, total string
	}{
		{"view=all_valid", "987654321", "8700.01"},
		{"view=large", "96532", "5500.01"},
		{"view=large&sort=amount_desc", "56392", "5500.01"},
		{"view=large&sort=amount_asc&min_amount=499.99", "192365", "6000.00"},
		{"view=large&sort=amount_desc&min_amount=500.01&to=2026-01-05", "53", "3500.01"},
		{"view=large&min_amount=3000", "5", "3000.00"},
		{"view=all_valid&category=shopping", "6", "1000.00"},
		{"view=all_valid&category=dining&q=" + url.QueryEscape("拉扎斯"), "5", "3000.00"},
		{"view=all_valid&category=other&kind=expense&sort=amount_desc", "3921", "2000.00"},
		{"view=all_valid&kind=transfer", "7", "800.00"},
		{"view=all_valid&kind=income", "4", "900.00"},
		{"view=all_valid&kind=refund", "8", "1000.01"},
		{"view=pending&reason=low_confidence&q=alphA", "2", "500.00"},
		{"q=+demo-CARD+", "2", "500.00"},
		{"view=all_valid&from=2026-01-09&q=absent", "", "0.00"},
	} {
		p := getPage(t, h, "?"+tc.query)
		var lines string
		for _, e := range p.Items {
			lines += fmt.Sprint(e.Line)
		}
		if lines != tc.lines || p.TotalAmount != tc.total || p.MatchedCount != len(tc.lines) {
			t.Errorf("%s: got %s (%d, %s)", tc.query, lines, p.MatchedCount, p.TotalAmount)
		}
	}
	if raw := request(h, "GET", "/api/reviews?view=all_valid&q=card", "").Body.String(); strings.Contains(raw, "Demo-Card") {
		t.Fatal("account search leaked the raw account")
	}
	for _, s := range []string{"sort=asc", "kind=invalid", "category=invalid", "view=unknown", "view=all_valid&reason=refund", "kind=refund&kind=income", "q=%FF", "view=large&min_amount=0", "view=large&min_amount=-1", "view=large&min_amount=5.001", "view=large&min_amount=1e3", "page=1&page=1"} {
		if got := request(h, "GET", "/api/reviews?"+s, "").Code; got != 400 {
			t.Errorf("%s returned %d", s, got)
		}
	}
}

func TestFilteredTotalsAcrossPagesAndDuplicateExclusion(t *testing.T) {
	r := paired(t, 300)
	h := New(host, r, nil)
	for _, query := range []string{"?view=all_valid", "?view=all_valid&category=dining&sort=amount_desc", "?view=large&min_amount=0.01&sort=amount_desc"} {
		a, b := getPage(t, h, query), getPage(t, h, query+"&page=999")
		if a.MatchedCount != 300 || a.TotalAmount != "451.50" || b.TotalAmount != a.TotalAmount || b.Page != 12 || b.Items[24].Amount != "0.01" || a.Items[0].Amount != "3.00" {
			t.Error("wrong subtotal, order or pages", query)
		}
		for _, item := range b.Items {
			if item.Excluded || item.Pending {
				t.Fatal("excluded debit in valid view")
			}
		}
	}
	p := getPage(t, h, "?view=pending&reason=duplicate")
	if p.MatchedCount != 300 || p.TotalAmount != "451.50" || !p.Items[0].Excluded {
		t.Fatal("duplicate review subtotal")
	}
}

func TestGrossSubtotalAndKindOverflow(t *testing.T) {
	a := testdata.Expense(model.Bank, "A", 1, math.MaxInt64)
	b := testdata.Expense(model.Bank, "B", 2, math.MaxInt64)
	b.Kind = model.Income
	r, err := engine.Clean([]model.Transaction{a, b}, nil)
	if err != nil {
		t.Fatal(err)
	}
	h := New(host, r, func(*engine.Report) error { t.Fatal("overflow persisted"); return nil })
	p := getPage(t, h, "?view=all_valid")
	if p.TotalAmount != "184467440737095516.14" || getPage(t, h, "?view=all_valid&sort=amount_asc").TotalAmount != p.TotalAmount {
		t.Fatal("mixed-kind sum rounded")
	}
	body, _ := json.Marshal(batchDecision{Revision: p.Revision, IDs: []string{p.Items[0].ID}, Kind: model.Expense})
	if request(h, "POST", "/api/reviews/batch", string(body)).Code != 400 || !reflect.DeepEqual(p, getPage(t, h, "?view=all_valid")) {
		t.Fatal("direction total overflow not rejected")
	}
}
