//go:build !desktop

package review

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/internal/parser"
	"github.com/JensenHeDev/bill-cleaner/testdata"
)

func TestReviewDownloadTarget(t *testing.T) {
	html, err := assets.ReadFile("web/index.html")
	if err != nil || bytes.Count(html, []byte(`id="download"`)) != 1 ||
		!bytes.Contains(html, []byte(`id="download" download`)) {
		t.Fatal("the export script must target exactly one download link")
	}
}

func periodHandler(t *testing.T) http.Handler {
	t.Helper()
	start := time.Date(2024, 2, 1, 0, 0, 0, 0, model.China)
	row := func(ref, merchant string, kind model.Kind, cents int64, seconds int) model.Transaction {
		tx := testdata.Expense(model.Bank, ref, seconds, cents)
		tx.Merchant, tx.Kind = merchant, kind
		tx.Time = start.Add(time.Duration(seconds) * time.Second).UTC()
		return tx
	}
	order := row("W", "美团外卖", model.Expense, 10003, -30)
	order.Source, order.Line = model.WeChat, 2
	debit := row("B", "财付通", model.Expense, 10003, 0)
	refund := row("R", "合成退款", model.Refund, 3025, 1)
	refund.OriginalReference = debit.Reference
	last := row("X", "合成未知", model.Expense, 1, 0)
	last.Time = start.AddDate(0, 1, 0).Add(-time.Nanosecond).UTC()
	r, err := engine.Clean([]model.Transaction{
		order, order, debit, refund, row("S", "淘宝买菜", model.Expense, 4005, 86400),
		row("I", "代发工资", model.Income, 20009, 86401),
		row("T", "美团月付还款", model.Expense, 502, 86402), last,
	}, nil)
	if err != nil || r.Validate() != nil {
		t.Fatal("invalid synthetic report", err)
	}
	return New(host, r, func(*engine.Report) error { return nil })
}

func TestPeriodValidation(t *testing.T) {
	h := periodHandler(t)
	for _, path := range []string{"/api/reviews", "/api/export/json", "/api/export/xlsx"} {
		for _, q := range []string{"from=", "to=2025-02-29", "from=2024-2-01", "to=0000-01-01", "to=2024/02/01", "from=2024-03-01&to=2024-02-29", "from=2024-01-31&from=2024-02-01", "from=%ZZ"} {
			out := request(h, "GET", path+"?"+q, "")
			if out.Code != 400 || out.Header().Get("Content-Disposition") != "" {
				t.Errorf("%s?%s: got %d", path, q, out.Code)
			}
		}
	}
}

func TestPeriodTotalsAndCrossMonthLinks(t *testing.T) {
	h := periodHandler(t)
	all := getPage(t, h, "")
	if all.DateBounds != (dateBounds{"2024-01-31", "2024-02-29"}) || all.Exported != 6 || all.Input != 8 ||
		all.PeriodSummary.ValidCount != 6 || all.PeriodSummary.NetExpense != "109.84" {
		t.Fatalf("invalid global totals: %+v", all.PeriodSummary)
	}
	jan := getPage(t, h, "?to=2024-01-31")
	if jan.Pending != 0 || jan.PeriodSummary.NetExpense != "100.03" || jan.PeriodSummary.Refund != "0.00" {
		t.Fatal("later refund was subtracted from January")
	}
	feb := getPage(t, h, "?from=2024-02-01&to=2024-02-29&reason=refund")
	want := periodSummary{
		Expense: "40.06", Refund: "30.25", NetExpense: "9.81", NetBalance: "190.28", Income: "200.09", Transfer: "5.02", ValidCount: 5,
		Categories: []categorySummary{{model.Shopping, "40.05", 1}, {model.Other, "0.01", 1}, {model.Dining, "-30.25", 1}},
	}
	if !reflect.DeepEqual(feb.PeriodSummary, want) || feb.DateBounds != all.DateBounds || feb.Exported != 6 ||
		feb.Pending != 3 || feb.Counts[engine.Duplicate] != 1 || feb.Counts[engine.RefundPair] != 1 ||
		feb.Counts[engine.LowConfidence] != 1 || len(feb.Items) != 1 || feb.Items[0].RefundOf == nil ||
		*feb.Items[0].RefundOf != (locator{model.WeChat, 2}) {
		t.Fatalf("wrong February summary or linked refund: %+v", feb.PeriodSummary)
	}
	first := getPage(t, h, "?from=2024-02-01&to=2024-02-01")
	if first.Pending != 2 || len(first.Items) != 2 || !first.Items[1].Excluded || first.PeriodSummary.ValidCount != 1 || first.PeriodSummary.NetExpense != "-30.25" {
		t.Fatal("lost cross-midnight duplicate or negative net expense")
	}
	empty := getPage(t, h, "?from=2024-03-01")
	if empty.Pending != 0 || empty.PeriodSummary.ValidCount != 0 || empty.PeriodSummary.Categories == nil ||
		empty.PeriodSummary.NetExpense != "0.00" || empty.DateBounds != all.DateBounds {
		t.Fatal("invalid empty period")
	}
	d := decision{feb.Revision, feb.Items[0].ID, model.Shopping, true}
	if request(h, "POST", "/api/reviews", encode(t, d)).Code != 204 {
		t.Fatal("save failed")
	}
	updated := getPage(t, h, "?from=2024-02-01")
	if updated.Pending != 2 || updated.Confirmed != 1 || updated.Counts[engine.RefundPair] != 0 ||
		!reflect.DeepEqual(updated.PeriodSummary.Categories, []categorySummary{{model.Shopping, "9.80", 2}, {model.Other, "0.01", 1}}) ||
		getPage(t, h, "?to=2024-01-31").Confirmed != 0 {
		t.Fatal("stale category or review progress after edit")
	}
}

func TestPeriodExports(t *testing.T) {
	h := periodHandler(t)
	for _, tc := range []struct{ query, want string }{
		{"", "WRSITX"}, {"?from=2024-02-01&to=2024-02-01", "R"}, {"?to=2024-01-31", "W"},
		{"?from=2024-02-29", "X"}, {"?from=2024-03-01", ""},
	} {
		for _, format := range []string{"csv", "xlsx", "json", "ledger", "beancount"} {
			out := request(h, "GET", "/api/export/"+format+tc.query, "")
			if out.Code != 200 || !strings.HasPrefix(out.Header().Get("Content-Disposition"), "attachment;") {
				t.Fatalf("%s%s returned %d", format, tc.query, out.Code)
			}
			var refs string
			switch format {
			case "json":
				var rows []model.Transaction
				if err := json.Unmarshal(out.Body.Bytes(), &rows); err != nil {
					t.Fatal(err)
				}
				for _, row := range rows {
					refs += row.Reference
				}
			case "csv":
				rows, err := csv.NewReader(out.Body).ReadAll()
				if err != nil || len(rows) == 0 || rows[0][8] != "reference" {
					t.Fatal("invalid CSV", err)
				}
				for _, row := range rows[1:] {
					refs += row[8]
				}
			case "xlsx":
				if !strings.Contains(out.Header().Get("Content-Type"), "spreadsheetml.sheet") {
					t.Fatal("wrong workbook content type")
				}
				err := parser.ParseUpload("test.xlsx", out.Body, func(tx model.Transaction) error {
					refs += tx.Reference
					return nil
				})
				if err != nil {
					t.Fatal(err)
				}
			case "ledger":
				var rows []struct {
					ID    string     `json:"transaction_id"`
					Kind  model.Kind `json:"kind"`
					Cents int64      `json:"amount_cents"`
				}
				if err := json.Unmarshal(out.Body.Bytes(), &rows); err != nil || len(rows) != len(tc.want) {
					t.Fatal("invalid ledger", err)
				}
				if tc.want == "R" && (rows[0].Kind != model.Refund || rows[0].Cents != 3025 || len(rows[0].ID) != 64) {
					t.Fatal("wrong exported refund")
				}
				continue
			case "beancount":
				if bytes.Count(out.Body.Bytes(), []byte("transaction_id:")) != len(tc.want) {
					t.Fatal("wrong Beancount scope")
				}
				continue
			}
			if refs != tc.want {
				t.Errorf("%s%s: got %q, want %q", format, tc.query, refs, tc.want)
			}
		}
	}
}

func TestPeriodPaginationAcrossBlocks(t *testing.T) {
	rows := make([]model.Transaction, blockSize*3)
	for i := range rows {
		rows[i] = testdata.Expense(model.Bank, fmt.Sprintf("SYN-%d", i), i*86400, 1)
		rows[i].Merchant, rows[i].Line = "合成未知", i+1
	}
	r, err := engine.Clean(rows, nil)
	if err != nil {
		t.Fatal(err)
	}
	h := NewSession(host, r, func([]*engine.Entry) error { return nil })
	query := "?from=" + rows[8].Time.Format(time.DateOnly) + "&to=" + rows[608].Time.Format(time.DateOnly) + "&reason=low_confidence"
	last := getPage(t, h, query+"&page=999")
	if last.Pages != 25 || len(last.Items) != 1 || last.Items[0].Line != 9 || last.Pending != 601 || last.PeriodSummary.Expense != "6.01" {
		t.Fatal("incorrect last page for partial blocks")
	}
	middle := getPage(t, h, query+"&page=13")
	if len(middle.Items) != pageSize || middle.Items[0].Line != 309 {
		t.Fatal("skipped rows across blocks")
	}
	d := decision{middle.Revision, middle.Items[0].ID, model.Dining, true}
	if request(h, "POST", "/api/reviews", encode(t, d)).Code != 204 {
		t.Fatal("confirmation failed")
	}
	p := getPage(t, h, query+"&page=25")
	if p.Page != 24 || p.Pending != 600 || p.Confirmed != 1 || len(p.PeriodSummary.Categories) != 2 || p.PeriodSummary.Categories[1].NetExpense != "0.01" {
		t.Fatal("stale block totals")
	}
}

func TestPeriodBoundsAndExactCents(t *testing.T) {
	tx := testdata.Expense(model.Bank, "SYN", 0, math.MaxInt64)
	tx.Kind = model.Refund
	r, err := engine.Clean([]model.Transaction{tx}, nil)
	if err != nil {
		t.Fatal(err)
	}
	p := getPage(t, NewSession(host, r, nil), "")
	if p.PeriodSummary.NetExpense != "-92233720368547758.07" || p.PeriodSummary.Categories[0].NetExpense != p.PeriodSummary.NetExpense {
		t.Fatal("rounded cents")
	}
	wallet := testdata.Expense(model.WeChat, "SYN-W", 0, 1)
	bank := testdata.Expense(model.Bank, "SYN-B", -1, 1)
	r, err = engine.Clean([]model.Transaction{wallet, bank}, nil)
	if err != nil {
		t.Fatal(err)
	}
	p = getPage(t, NewSession(host, r, nil), "?to=2025-12-31")
	if p.DateBounds != (dateBounds{"2026-01-01", "2026-01-01"}) || p.Pending != 1 || p.PeriodSummary.ValidCount != 0 {
		t.Fatal("excluded debit widened bounds or became exportable")
	}
	r, _ = engine.Clean(nil, nil)
	p = getPage(t, NewSession(host, r, nil), "")
	if p.DateBounds != (dateBounds{}) || p.PeriodSummary.ValidCount != 0 || p.PeriodSummary.Categories == nil {
		t.Fatal("invalid empty report")
	}
}
