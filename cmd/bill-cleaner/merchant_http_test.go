//go:build !desktop

package main

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/internal/review"
	"github.com/JensenHeDev/bill-cleaner/testdata"
)

func TestHTTPMerchantLifecycle(t *testing.T) {
	dir := t.TempDir()
	open := func() http.Handler { return newDesktop(localHost, dir, func() {}) }
	h := open()
	upload := func(label string) *httptest.ResponseRecorder {
		var b bytes.Buffer
		w := multipart.NewWriter(&b)
		for i, file := range []struct{ name, data string }{
			{"[原号]微信.csv", testdata.MerchantPaymentCSV}, {"[经营户]银行.csv", testdata.MerchantReceiptCSV}, {"[副号]支付宝.csv", testdata.MerchantOtherCSV},
		} {
			if i == 0 {
				if err := w.WriteField("account_label", label); err != nil {
					t.Fatal(err)
				}
			}
			p, err := w.CreateFormFile("files", file.name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = io.WriteString(p, file.data); err != nil {
				t.Fatal(err)
			}
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		return localRequest(h, "/api/import", b.Bytes(), w.FormDataContentType())
	}
	if upload("invalid/name").Code != 400 {
		t.Fatal("invalid label")
	}
	var batch struct{ URL string }
	res := upload("主号")
	if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &batch) != nil {
		t.Fatal("upload", res.Code)
	}
	prefix := batch.URL + "api/"
	post := func(path string, payload any, want int) {
		t.Helper()
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		if got := localRequest(h, prefix+path, raw, "application/json"); got.Code != want {
			t.Fatal(path, got.Code, want)
		}
	}
	get := func(path string) []byte {
		t.Helper()
		w := localRequest(h, prefix+path, nil, "")
		if w.Code != 200 {
			t.Fatal(path, w.Code)
		}
		return w.Body.Bytes()
	}
	page := func(view string) review.Page {
		var p review.Page
		if err := json.Unmarshal(get("reviews?view="+view), &p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	req := httptest.NewRequest("GET", "http://"+localHost+prefix+"merchant-aliases", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 403 {
		t.Fatal("missing header")
	}
	post("merchant-aliases", map[string]string{"merchants": "财付通"}, 400)
	post("merchant-aliases", map[string]string{"merchants": testdata.MerchantAlias}, 204)
	before := page("offsettable")
	if len(before.Items) != 2 || before.Items[1].AccountLabel != "主号" || before.Items[0].AccountLabel != "经营户" || before.PeriodSummary.Adjustments != 0 {
		t.Fatal("label/preview")
	}
	o := before.Items[0].Offset
	if o == nil || o.Type != review.OffsetMerchant || o.Difference != "+1.00" {
		t.Fatal("wrong hint")
	}
	d := review.MerchantDecision{Revision: before.Revision, ExpenseID: o.ExpenseID, IncomeID: o.IncomeID, DeltaCents: o.DeltaCents, From: "2026-01-01", To: "2026-01-02"}
	post("reviews/merchant", d, 400)
	d.Confirm = true
	d.From = d.To
	post("reviews/merchant", d, 409)
	d.From = "2026-01-01"
	post("reviews/merchant", d, 204)
	post("reviews/merchant", d, 409)
	after := page("all_valid")
	if after.MatchedCount != 3 || after.Exported != 4 || after.PeriodSummary.Benefit != "1.00" || after.PeriodSummary.NetBalance != before.PeriodSummary.NetBalance {
		t.Fatal("statistics")
	}
	if !bytes.Contains(get("reviews/detail/"+d.ExpenseID), []byte("经营户")) {
		t.Fatal("missing peer")
	}
	var rows []model.Transaction
	if err := json.Unmarshal(get("export/json"), &rows); err != nil || len(rows) != 4 || rows[2].PairRole != model.PairBenefit {
		t.Fatal("adjustment export")
	}
	for _, format := range []string{"csv", "beancount", "ledger", "xlsx"} {
		if len(get("export/"+format)) == 0 {
			t.Fatal(format)
		}
	}
	h = open()
	id := strings.TrimSuffix(strings.TrimPrefix(batch.URL, "/review/"), "/")
	if localRequest(h, "/api/open/"+id, []byte{}, "").Code != 200 || !bytes.Contains(get("merchant-aliases"), []byte(testdata.MerchantAlias)) {
		t.Fatal("restore")
	}
	p := page("all_valid")
	if p.Exported != 4 || p.PeriodSummary.Adjustments != 1 {
		t.Fatal("journal")
	}
	d.Revision, d.Undo = p.Revision, true
	post("merchant-aliases", map[string]string{"merchants": ""}, 204)
	post("reviews/merchant", d, 409)
	d.Revision = page("all_valid").Revision
	post("reviews/merchant", d, 204)
	if p = page("all_valid"); p.Exported != 3 || p.PeriodSummary.NetBalance != before.PeriodSummary.NetBalance {
		t.Fatal("undo")
	}
	post("reviews/batch", map[string]any{"revision": p.Revision, "ids": []string{d.ExpenseID}, "kind": "transfer", "confirm": true}, 200)
	if p = page("all_valid"); p.PeriodSummary.Transfer != "100.00" || p.PeriodSummary.Adjustments != 0 {
		t.Fatal("manual")
	}
}

func TestHTTPMerchantAssets(t *testing.T) {
	h := newDesktop(localHost, t.TempDir(), func() {})
	for path, want := range map[string]string{"/home.js": "account_label", "/app.js": "api/reviews/merchant", "/transfers.js": "merchant-aliases", "/app.css": "#merchant-names"} {
		if w := localRequest(h, path, nil, ""); w.Code != 200 || !strings.Contains(w.Body.String(), want) {
			t.Fatal("asset", path)
		}
	}
}
