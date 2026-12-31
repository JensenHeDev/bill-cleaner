//go:build !desktop

package review

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/testdata"
)

func offsetReport(t *testing.T) *engine.Report {
	t.Helper()
	var rows []model.Transaction
	for i, spec := range []struct {
		merchant, note string
		amount         int64
		kind           model.Kind
		day            int
	}{
		{"合成餐厅", "代付", 10001, model.Expense, 0},
		{"李四", "分摊", 10000, model.Income, 14},
		{"张三", "收款", 5200, model.Income, 15},
		{"张三", "付款", 7200, model.Expense, 45},
		{"合成商店", "转给李四", 8000, model.Expense, 46},
		{"李四", "退货", 900, model.Refund, 47},
		{"张三", "划转", 5000, model.Transfer, 48},
		{"合成商店乙", "样本", 123, model.Expense, 49},
	} {
		row := testdata.Expense(model.Bank, fmt.Sprint(i), spec.day*86400, spec.amount)
		row.Merchant, row.Description, row.Kind, row.Line = spec.merchant, spec.note, spec.kind, i+1
		row.Account = "匿名账户"
		rows = append(rows, row)
	}
	report, err := engine.Clean(rows, nil)
	if err != nil || report.Validate() != nil {
		t.Fatal("invalid synthetic report", err)
	}
	return report
}

func postReview(t *testing.T, h http.Handler, path string, body any, status int) []byte {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	out := request(h, "POST", "/api/reviews/"+path, string(b))
	if out.Code != status {
		t.Fatalf("%s HTTP %d, want %d", path, out.Code, status)
	}
	return out.Body.Bytes()
}

func TestOffsetViewAndDecisions(t *testing.T) {
	r := offsetReport(t)
	var saved *engine.Report
	h := New(host, r, func(r *engine.Report) error {
		buf, err := json.Marshal(r)
		if err != nil {
			return err
		}
		return json.Unmarshal(buf, &saved)
	})
	all := getPage(t, h, "?view=offsettable")
	if all.Counts[engine.Offsettable] != 4 || all.MatchedCount != 4 ||
		all.PeriodSummary.NetBalance != "-92.24" || all.Items[0].Offset.Line != 3 ||
		!strings.Contains(all.Items[0].Offset.Hint, "交易对方") ||
		!reflect.DeepEqual(all, getPage(t, h, "?reason=offsettable")) {
		t.Fatal("offset view or alias")
	}
	if p := getPage(t, h, "?view=offsettable&from=2026-01-02&to=2026-01-16"); p.MatchedCount != 0 || p.Counts[engine.Offsettable] != 0 {
		t.Fatal("matched outside selected dates")
	}
	p := getPage(t, h, "?view=pending&reason=offsettable&kind=income&sort=amount_desc&to=2026-01-15")
	if p.MatchedCount != 1 || p.TotalAmount != "100.00" || p.Counts[engine.Offsettable] != 2 ||
		p.Items[0].Offset.ID != r.Entries[0].Fingerprint || p.Items[0].Offset.Category != model.Dining ||
		!strings.Contains(p.Items[0].Offset.Hint, "14") || p.PeriodSummary.NetBalance != "-0.01" {
		t.Fatal("pair filter or partner projection")
	}
	in := p.Items[0]
	postReview(t, h, "batch", batchDecision{Revision: p.Revision, IDs: []string{in.ID}, Kind: model.Refund, Category: in.Offset.Category, Confirm: true}, 200)
	p = getPage(t, h, "?view=offsettable")
	if p.MatchedCount != 2 || p.PeriodSummary.Refund != "109.00" || p.PeriodSummary.NetBalance != all.PeriodSummary.NetBalance ||
		p.PeriodSummary.Income != "52.00" || saved.Entries[1].Category != model.Dining || saved.Validate() != nil {
		t.Fatal("income reversal")
	}
	a := p.Items[0]
	d := batchDecision{Revision: p.Revision, IDs: []string{a.ID, a.Offset.ID}, Kind: model.Transfer, Confirm: true}
	postReview(t, h, "batch", d, 200)
	postReview(t, h, "batch", d, 409)
	p = getPage(t, h, "?view=offsettable")
	if p.MatchedCount != 0 || p.Counts[engine.Offsettable] != 0 || p.PeriodSummary.NetBalance != "-72.24" ||
		p.PeriodSummary.Transfer != "174.00" || saved.Validate() != nil ||
		saved.Transactions()[1].Kind != model.Refund || saved.Transactions()[2].Kind != model.Transfer || saved.Transactions()[3].Kind != model.Transfer {
		t.Fatal("pair was not persisted")
	}
}

func TestOffsetAndContactPagination(t *testing.T) {
	const size = 2*blockSize + 2
	rows := make([]model.Transaction, size)
	for i := range rows {
		row := testdata.Expense(model.Bank, fmt.Sprint(i), i, 500)
		row.Line, row.Merchant = i+1, "张三"
		if i%2 == 1 {
			row.Merchant, row.Kind, row.Description = "李四", model.Income, "AA-合成"
		}
		rows[i] = row
	}
	r, err := engine.Clean(rows, nil)
	if err != nil {
		t.Fatal(err)
	}
	written := 0
	h := NewSession(host, r, func(entries []*engine.Entry) error {
		written = len(entries)
		return nil
	})
	last := getPage(t, h, "?view=offsettable&page=999")
	if last.MatchedCount != size || last.Page != 21 || len(last.Items) != 14 || last.Items[13].Offset.Line != 2 ||
		last.TotalAmount != "2570.00" || last.PeriodSummary.NetBalance != "0.00" {
		t.Fatal("candidate pagination or subtotal")
	}
	var preview contactResult
	d := contactRequest{Names: "张三\naa-合成", Page: 2}
	if json.Unmarshal(postReview(t, h, "contacts", d, 200), &preview) != nil ||
		len(preview.Items) != pageSize || preview.Items[0].Line != size-pageSize || preview.Pages != 21 ||
		preview.Matched != size || preview.Expense != "1285.00" || preview.NetBalance != "0.00" {
		t.Fatal("incomplete preview")
	}
	d.Apply, d.Expected, d.Revision = true, preview.Matched, preview.Revision
	postReview(t, h, "contacts", d, 200)
	after := getPage(t, h, "?view=offsettable")
	if written != size || after.MatchedCount != 0 || after.PeriodSummary.Transfer != "2570.00" || r.Validate() != nil {
		t.Fatal("did not apply across all pages")
	}
}

func TestNetBalanceOverflow(t *testing.T) {
	a := aggregate{refund: math.MaxInt64, income: math.MaxInt64}
	if a.summary().NetBalance != "184467440737095516.14" || (aggregate{}).summary().NetBalance != "0.00" {
		t.Fatal("net balance overflow or zero")
	}
}

func TestContactsPreviewAndAtomicApply(t *testing.T) {
	r := offsetReport(t)
	fail := true
	h := NewSession(host, r, func(entries []*engine.Entry) error {
		if len(entries) != 4 {
			t.Fatal("not one batch")
		}
		if fail {
			return errors.New("test write failure")
		}
		return nil
	})
	before := getPage(t, h, "?view=offsettable")
	d := contactRequest{Names: " 张三，李四, 张三\n分摊、  "}
	var preview contactResult
	body := postReview(t, h, "contacts", d, 200)
	if json.Unmarshal(body, &preview) != nil || preview.Matched != 4 || preview.Expense != "152.00" || preview.Income != "152.00" ||
		preview.NetBalance != "0.00" || len(preview.Items) != 4 || preview.Items[0].Line != 5 || strings.Contains(string(body), "匿名账户") {
		t.Fatal("contact preview")
	}
	for _, names := range []string{" ", " ，,\n、", strings.Repeat(" ,", 100)} {
		postReview(t, h, "contacts", contactRequest{Names: names}, 400)
	}
	d.Apply, d.Revision, d.Expected = true, preview.Revision, preview.Matched+1
	postReview(t, h, "contacts", d, 409)
	d.Expected--
	postReview(t, h, "contacts", d, 500)
	if !reflect.DeepEqual(before, getPage(t, h, "?view=offsettable")) || r.Validate() != nil {
		t.Fatal("failed save changed state")
	}
	fail = false
	postReview(t, h, "contacts", d, 200)
	postReview(t, h, "contacts", d, 409)
	p := getPage(t, h, "?view=all_valid")
	if p.PeriodSummary.Transfer != "354.00" || p.PeriodSummary.Income != "0.00" || p.PeriodSummary.Expense != "101.24" ||
		p.PeriodSummary.Refund != "9.00" || p.Counts[engine.Offsettable] != 0 || r.Validate() != nil {
		t.Fatal("contact totals")
	}
}
