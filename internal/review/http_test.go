//go:build !desktop

package review

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/testdata"
)

const host = "127.0.0.1:8345"

func request(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "http://"+host+path, strings.NewReader(body))
	req.Header.Set("Origin", "http://"+host)
	req.Header.Set("Content-Type", "application/json; charset=UTF-8")
	out := httptest.NewRecorder()
	h.ServeHTTP(out, req)
	return out
}

func getPage(t testing.TB, h http.Handler, query string) page {
	t.Helper()
	out := request(h, "GET", "/api/reviews"+query, "")
	var p page
	if out.Code != 200 || json.Unmarshal(out.Body.Bytes(), &p) != nil || p.Items == nil {
		t.Fatal("invalid queue response", out.Code)
	}
	return p
}

func encode(t testing.TB, d decision) string {
	t.Helper()
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func paired(t *testing.T, n int) *engine.Report {
	t.Helper()
	r, err := engine.Clean(testdata.Pairs(n, false), nil)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestQueuePrivacyPaginationAndCounts(t *testing.T) {
	r := paired(t, pageSize+1)
	h := New(host, r, func(r *engine.Report) error { return nil })
	a := getPage(t, h, "")
	b := getPage(t, h, "?reason=duplicate&page=999")
	if a.Pending != pageSize+1 || a.Counts[engine.Duplicate] != a.Pending || len(a.Items) != pageSize ||
		a.Pages != 2 || b.Page != 2 || len(b.Items) != 1 || !b.Items[0].Excluded || b.Items[0].Candidate.Source != model.WeChat {
		t.Fatal("bad pagination or duplicate projection")
	}
	if !slices.Equal(a.Categories, model.Categories()) || len(getPage(t, h, "?reason=refund").Items) != 0 {
		t.Fatal("categories or filter")
	}
	raw := request(h, "GET", "/api/reviews", "").Body.String()
	for _, forbidden := range []string{r.Entries[0].Fingerprint, `"reference"`, `"account"`, `"original_reference"`, `"entries"`} {
		if strings.Contains(raw, forbidden) {
			t.Fatal("unexpected field or hidden transaction in review data")
		}
	}
	last := b.Items[0]
	body := encode(t, decision{b.Revision, last.ID, last.Category, true})
	if request(h, "POST", "/api/reviews", body).Code != 204 {
		t.Fatal("confirmation failed")
	}
	c := getPage(t, h, "?page=2")
	if c.Page != 1 || c.Pages != 1 || c.Confirmed != 1 || c.Pending != pageSize || c.Exported != a.Exported || c.Revision == a.Revision {
		t.Fatal("queue not updated after final page removed")
	}
}

func TestIndexedPagesAfterConfirmations(t *testing.T) {
	r := paired(t, blockSize+22)
	q := newQueue(r, func([]*engine.Entry) error { return nil })
	// Clear an entire block and several nonadjacent positions in the next.
	for i := range r.Entries {
		e := &r.Entries[i]
		if !e.Pending() || (i >= blockSize && i%7 != 0) {
			continue
		}
		if err := q.apply(decision{q.revision, e.Fingerprint, e.Category, true}); err != nil {
			t.Fatal(err)
		}
	}
	var expected []string
	for i := range r.Entries {
		if e := &r.Entries[i]; e.Pending() {
			expected = append(expected, e.Fingerprint)
		}
	}
	slices.Reverse(expected)
	for _, reason := range []engine.Reason{"", engine.Duplicate} {
		var actual []string
		for n := 1; ; n++ {
			p := q.list(reason, n)
			for _, item := range p.Items {
				actual = append(actual, item.ID)
			}
			if p.Pending != len(expected) || p.Confirmed+p.Pending != blockSize+22 {
				t.Fatal("stale index counts")
			}
			if n == p.Pages {
				break
			}
		}
		if !slices.Equal(actual, expected) {
			t.Fatal("skipped or reordered rows across blocks")
		}
	}
}

func TestMultipleReasonsAndExactMoney(t *testing.T) {
	tx := testdata.Expense(model.Bank, "", 0, math.MaxInt64)
	tx.Kind = model.Refund
	tx.Merchant = ""
	r, err := engine.Clean([]model.Transaction{tx}, nil)
	if err != nil {
		t.Fatal(err)
	}
	h := New(host, r, func(*engine.Report) error { return nil })
	for _, query := range []string{"", "?reason=low_confidence", "?reason=refund"} {
		p := getPage(t, h, query)
		if p.Pending != 1 || p.Counts[engine.RefundPair] != 1 || p.Counts[engine.LowConfidence] != 1 ||
			len(p.Items) != 1 || p.Items[0].Amount != "92233720368547758.07" || p.Items[0].RefundOf != nil {
			t.Fatal("overlapping filters or incorrect amount")
		}
	}
}

func TestDefaultHTTPPort(t *testing.T) {
	h := New("127.0.0.1:80", paired(t, 1), func(*engine.Report) error { return nil })
	req := httptest.NewRequest("GET", "http://127.0.0.1/api/reviews", nil)
	req.Header.Set("Origin", "http://127.0.0.1")
	out := httptest.NewRecorder()
	h.ServeHTTP(out, req)
	if out.Code != http.StatusOK {
		t.Fatal("browser omitted the default port", out.Code)
	}
}

func TestReviewBoundaries(t *testing.T) {
	r := paired(t, 1)
	h := New(host, r, func(*engine.Report) error { t.Fatal("unexpected save"); return nil })
	p := getPage(t, h, "")
	valid := decision{p.Revision, p.Items[0].ID, model.Dining, true}
	body := encode(t, valid)
	for _, tc := range []struct {
		method, path, body string
		want               int
	}{
		{"GET", "/report.json", "", 404},
		{"GET", "/web/", "", 404},
		{"GET", "/api/reviews?page=0", "", 400},
		{"GET", "/api/reviews?reason=other", "", 400},
		{"GET", "/api/export/unknown", "", 400},
		{"POST", "/api/export/json", "", 405},
		{"PUT", "/api/reviews", body, 405},
		{"POST", "/api/reviews", strings.Replace(body, "dining", "wrong", 1), 400},
		{"POST", "/api/reviews", strings.Replace(body, "{", `{"amount_cents":1,`, 1), 400},
		{"POST", "/api/reviews", body + "{}", 400},
		{"POST", "/api/reviews", body + strings.Repeat(" ", 2048), 400},
		{"POST", "/api/reviews", strings.Replace(body, valid.ID, r.Entries[0].Fingerprint, 1), 409},
	} {
		out := request(h, tc.method, tc.path, tc.body)
		if out.Code != tc.want || strings.Contains(out.Body.String(), valid.ID) {
			t.Errorf("%s %s: got %d, want %d", tc.method, tc.path, out.Code, tc.want)
		}
	}
	for _, tc := range []struct {
		key, value string
		want       int
	}{
		{"Host", "127.0.0.1:8000", 403},
		{"Origin", "http://127.0.0.1:8000", 403},
		{"Origin", "null", 403},
		{"Sec-Fetch-Site", "cross-site", 403},
		{"Content-Type", "text/plain", 415},
	} {
		req := httptest.NewRequest("POST", "http://"+host+"/api/reviews", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if tc.key == "Host" {
			req.Host = tc.value
		} else {
			req.Header.Set(tc.key, tc.value)
		}
		out := httptest.NewRecorder()
		h.ServeHTTP(out, req)
		if out.Code != tc.want || out.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Error("unexpected response", tc.key, out.Code)
		}
	}
	for _, path := range []string{"/", "/app.css", "/app.js", "/api/reviews", "/api/export/ledger"} {
		out := request(h, "GET", path, "")
		headers := out.Header()
		if out.Code != 200 || out.Body.Len() == 0 || headers.Get("Cache-Control") != "no-store" ||
			headers.Get("Cross-Origin-Resource-Policy") != "same-origin" || !strings.Contains(headers.Get("Content-Security-Policy"), "frame-ancestors 'none'") {
			t.Error("bad asset or privacy headers", path)
		}
	}
}

func TestSaveFailureRollbackAndConcurrentDecisions(t *testing.T) {
	r := paired(t, 1)
	var attempts int
	h := New(host, r, func(*engine.Report) error {
		attempts++
		if attempts == 1 {
			return errors.New("simulated disk failure")
		}
		return nil
	})
	before := getPage(t, h, "")
	d := decision{before.Revision, before.Items[0].ID, model.Social, true}
	body := encode(t, d)
	out := request(h, "POST", "/api/reviews", body)
	if out.Code != 500 || strings.Contains(out.Body.String(), "simulated") || !reflect.DeepEqual(before, getPage(t, h, "")) {
		t.Fatal("save failure leaked details or changed queue")
	}
	var wg sync.WaitGroup
	results := make(chan int, 8)
	for range cap(results) {
		wg.Go(func() {
			results <- request(h, "POST", "/api/reviews", body).Code
		})
	}
	wg.Wait()
	close(results)
	ok := 0
	for status := range results {
		switch status {
		case 204:
			ok++
		case 409:
		default:
			t.Error("unexpected save response", status)
		}
	}
	after := getPage(t, h, "")
	if ok != 1 || attempts != 2 || after.Pending != 0 || after.Confirmed != 1 || len(after.Items) != 0 {
		t.Fatal("stale decision committed")
	}
	d.Revision = after.Revision
	if request(h, "POST", "/api/reviews", encode(t, d)).Code != 409 {
		t.Fatal("edited confirmed record")
	}
	if bytes.Contains(request(h, "GET", "/api/export/ledger", "").Body.Bytes(), []byte(d.ID)) {
		t.Fatal("confirmation restored an excluded row")
	}
}
