//go:build !desktop

package review

import (
	"encoding/csv"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

func getDetail(t *testing.T, h http.Handler, id string) transactionDetail {
	t.Helper()
	out := request(h, "GET", "/api/reviews/detail/"+id, "")
	var d transactionDetail
	if out.Code != 200 || json.Unmarshal(out.Body.Bytes(), &d) != nil {
		t.Fatal("detail request", out.Code)
	}
	return d
}

func TestDetailCrossChannelAndRefund(t *testing.T) {
	h := periodHandler(t)
	p := getPage(t, h, "?view=nearby&from=2024-01-31&to=2024-02-02")
	if p.MatchedCount != 6 || p.PeriodSummary.ValidCount != 5 || p.PeriodSummary.NetBalance != "90.26" {
		t.Fatal("comparison excludes a channel or double-counts a duplicate", p.MatchedCount, p.PeriodSummary.NetBalance)
	}
	var links int
	for _, row := range p.Items {
		d := getDetail(t, h, row.ID)
		link := d.Candidate
		if row.Kind == model.Refund {
			link = d.RefundOf
		}
		if !row.Excluded && row.Kind != model.Refund {
			continue
		}
		if link == nil || link.Source != model.WeChat || link.Amount != "100.03" || link.Merchant != "美团外卖" || link.Time != "2024-01-31 23:59:30" {
			t.Fatal("missing original transaction")
		}
		links++
	}
	if links != 2 || request(h, "GET", "/api/reviews/detail/missing", "").Code != 404 {
		t.Fatal("detail links or invalid ID")
	}
}

func TestDetailEditAndExport(t *testing.T) {
	h := New(host, analysisReport(t), func(*engine.Report) error { return nil })
	p := getPage(t, h, "?view=large&q=alpha")
	row := p.Items[0]
	d := getDetail(t, h, row.ID)
	if d.Account != "Demo-Card" || d.Reference != "1" || d.Description != "Alpha样本" || d.Merchant != "合成甲" || d.Revision != p.Revision {
		t.Fatal("detail metadata")
	}
	for _, kind := range []model.Kind{model.Transfer, model.Expense} {
		postReview(t, h, "batch", batchDecision{Revision: p.Revision, IDs: []string{row.ID}, Kind: kind, Category: model.Housing, Confirm: true}, 200)
		p = getPage(t, h, "?view=all_valid&q=alpha")
		if len(p.Items) != 1 || !p.Items[0].Confirmed || p.Items[0].Kind != kind || p.Items[0].Category != model.Housing {
			t.Fatal("cannot re-edit confirmed transfer")
		}
	}
	for _, format := range []string{"csv", "json"} {
		w := request(h, "GET", "/api/export/"+format+"?from=2026-01-02&to=2026-01-02", "")
		if w.Code != 200 {
			t.Fatal(format)
		}
		if format == "csv" {
			rows, err := csv.NewReader(strings.NewReader(w.Body.String())).ReadAll()
			if err != nil || len(rows) != 2 || rows[0][7] != "account" || rows[0][8] != "reference" || rows[1][7] != d.Account || rows[1][8] != d.Reference {
				t.Fatal("csv columns")
			}
		} else {
			var rows []model.Transaction
			if json.Unmarshal(w.Body.Bytes(), &rows) != nil || len(rows) != 1 || rows[0].Account != d.Account || rows[0].Reference != d.Reference {
				t.Fatal("json fields")
			}
		}
	}
}
