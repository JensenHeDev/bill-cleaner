//go:build !desktop

package review

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

func submitBatch(t *testing.T, h http.Handler, d batchDecision, code, n int) {
	t.Helper()
	body, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	out := request(h, "POST", "/api/reviews/batch", string(body))
	var result struct{ Updated int }
	if out.Code != code || (code == 200 && (json.Unmarshal(out.Body.Bytes(), &result) != nil || result.Updated != n)) {
		t.Fatalf("got status %d / updated %d, want %d / %d", out.Code, result.Updated, code, n)
	}
}

func TestMerchantBatchAtomicCommitAndReportReopen(t *testing.T) {
	r := analysisReport(t)
	var saved bytes.Buffer
	calls := 0
	h := New(host, r, func(r *engine.Report) error {
		calls++
		if calls == 1 {
			return errors.New("synthetic failure")
		}
		return r.WriteJSON(&saved)
	})
	before := getPage(t, h, "?view=all_valid")
	a := getPage(t, h, "?view=large&from=2026-01-09").Items[0]
	if a.SameMerchant != 3 {
		t.Fatal("group not computed across the report")
	}
	d := batchDecision{Revision: before.Revision, Anchor: a.ID, Kind: model.Transfer, Category: model.Housing, Confirm: true}
	submitBatch(t, h, d, 500, 0)
	if !reflect.DeepEqual(before, getPage(t, h, "?view=all_valid")) {
		t.Fatal("failed batch leaked to report or indexes")
	}
	submitBatch(t, h, d, 200, 3)
	submitBatch(t, h, d, 409, 0)
	after := getPage(t, h, "?view=all_valid&category=housing&kind=transfer")
	if calls != 2 || after.MatchedCount != 3 || after.Confirmed != 3 || after.Pending != before.Pending-3 ||
		after.TotalAmount != "1499.99" || after.PeriodSummary.Transfer != "2299.99" || after.PeriodSummary.Expense != "4500.01" ||
		getPage(t, h, "?view=large").MatchedCount != 3 || getPage(t, h, "?view=pending&category=housing").MatchedCount != 0 {
		t.Fatal("batch did not refresh period, pending and valid amounts")
	}
	reopened, err := engine.ReadReport(&saved)
	if err != nil {
		t.Fatal(err)
	}
	summary, err := reopened.Summary()
	if err != nil || summary.TransferCents != 229999 || summary.ExpenseCents != 450001 {
		t.Fatal("wrong persisted totals")
	}
	var rows []model.Transaction
	if json.Unmarshal(request(h, "GET", "/api/export/json", "").Body.Bytes(), &rows) != nil || !reflect.DeepEqual(rows, reopened.Transactions()) {
		t.Fatal("export differs after reopening")
	}
	for _, i := range []int{0, 1, 8} {
		if rows[i].Kind != model.Transfer || rows[i].Fingerprint != before.Items[8-i].ID || reopened.Entries[i].Kind != model.Expense {
			t.Fatal("manual kind lost or source identity overwritten")
		}
	}
}

func TestValidIDBatchAndBoundaries(t *testing.T) {
	r := analysisReport(t)
	writes := 0
	h := NewSession(host, r, func(entries []*engine.Entry) error {
		if len(entries) != 2 {
			t.Fatal("batch split into multiple commits")
		}
		writes++
		return nil
	})
	p := getPage(t, h, "?view=all_valid")
	id := p.Items[0].ID
	auto := p.Items[3].ID
	for _, d := range []batchDecision{
		{Category: model.Dining}, {IDs: []string{id, id}, Category: model.Social}, {IDs: []string{id}, Anchor: id, Category: model.Other},
		{IDs: []string{id}}, {Anchor: id, Category: "unknown"}, {IDs: []string{id}, Kind: "bad"},
	} {
		d.Revision = p.Revision
		submitBatch(t, h, d, 400, 0)
	}
	submitBatch(t, h, batchDecision{Revision: p.Revision, IDs: []string{id, strings.Repeat("a", 64)}, Category: model.Dining}, 409, 0)
	if writes != 0 || !reflect.DeepEqual(p, getPage(t, h, "?view=all_valid")) {
		t.Fatal("invalid selection mutated the queue")
	}
	d := batchDecision{Revision: p.Revision, IDs: []string{id, auto}, Category: model.Social, Confirm: true}
	submitBatch(t, h, d, 200, 2)
	a := getPage(t, h, "?view=all_valid&category=social")
	if a.MatchedCount != 2 || !a.Items[0].Confirmed || a.Items[1].Pending || a.Items[1].Confirmed || a.Confirmed != 1 || r.Validate() != nil {
		t.Fatal("incorrect confirmation state on automatic row")
	}
	d.Revision, d.Kind, d.Category = a.Revision, model.Income, ""
	submitBatch(t, h, d, 200, 2)
	if b := getPage(t, h, "?view=all_valid&kind=income&category=social"); b.MatchedCount != 2 || b.Confirmed != 1 || b.Items[0].Pending || writes != 2 || r.Validate() != nil {
		t.Fatal("editing confirmed rows must not reopen them")
	}
	dup := New(host, paired(t, 1), nil)
	q := getPage(t, dup, "")
	submitBatch(t, dup, batchDecision{Revision: q.Revision, IDs: []string{q.Items[0].ID}, Category: model.Other}, 409, 0)
	submitBatch(t, dup, batchDecision{Revision: q.Revision, Anchor: q.Items[0].ID, Category: model.Other}, 400, 0)
}
