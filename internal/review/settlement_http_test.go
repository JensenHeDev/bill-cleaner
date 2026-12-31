//go:build !desktop

package review

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/testdata"
)

func TestSettlementHTTPPreviewAndCommit(t *testing.T) {
	r, err := engine.Clean(testdata.SettlementRows(-24, true), nil)
	if err != nil {
		t.Fatal(err)
	}
	writes := 0
	s := Open(r, func(changed []*engine.Entry) error {
		writes++
		if len(changed) != 3 {
			t.Fatal("partial save")
		}
		return r.Validate()
	})
	h := s.Handler(host)
	const path = "/api/reviews/settlements"
	const raw = "合成经营甲店|商户提现|M001"
	preview := func(query, body string) Settlements {
		t.Helper()
		response := request(h, "POST", path+query, body)
		var p Settlements
		if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &p) != nil || p.Groups == nil {
			t.Fatal("preview", response.Code)
		}
		if strings.Contains(response.Body.String(), `"account":`) || strings.Contains(response.Body.String(), `"reference":`) {
			t.Fatal("exposed raw account or reference")
		}
		return p
	}
	for _, bad := range []struct{ query, body string }{
		{"?from=x", "{}"}, {"?to=2026-01-02&to=2026-01-01", "{}"},
		{"?view=all_valid", "{}"}, {"", `{"page":-1}`}, {"", `{"draft":"财付通"}`}, {"", `{"confirm":true}`},
	} {
		if request(h, "POST", path+bad.query, bad.body).Code != 400 {
			t.Fatal("invalid preview accepted")
		}
	}
	draft := preview("", `{"draft":"`+raw+`"}`)
	if draft.Count != 2 || len(preview("", "{}").Groups) != 0 || writes != 0 {
		t.Fatal("draft was applied")
	}
	if s.SetMerchants([]string{raw}) != nil || preview("?to=2026-01-01", "{}").Count != 0 {
		t.Fatal("date filter")
	}
	p := preview("?from=2026-01-01", "{}")
	if len(p.Groups) != 2 || p.Pages != 1 || !p.Groups[0].Conflict || !p.Groups[1].Conflict {
		t.Fatal("expected alternatives")
	}
	g := p.Groups[0]
	if g.Withdrawal {
		g = p.Groups[1]
	}
	d := g.Decision
	if len(g.Payments) != 2 || d.DeltaCents != -24 || g.Total != "49.00" || d.From != "2026-01-01" || d.Confirm {
		t.Fatal("fee preview")
	}
	submit := func(want int) {
		t.Helper()
		body, err := json.Marshal(d)
		if err != nil {
			t.Fatal(err)
		}
		if got := request(h, "POST", "/api/reviews/merchant", string(body)); got.Code != want {
			t.Fatal(got.Code, want)
		}
	}
	submit(400)
	d.Confirm = true
	submit(204)
	submit(409)
	after := getPage(t, h, "?view=all_valid")
	if preview("", "{}").Count != 0 || after.PeriodSummary.Fee != "0.24" || writes != 1 {
		t.Fatal("booking or conflicting group")
	}
	d.Revision, d.Undo = after.Revision, true
	submit(204)
	if preview("", "{}").Count != 2 || writes != 2 {
		t.Fatal("undo")
	}
}

func TestSettlementHTTPPagination(t *testing.T) {
	tx := testdata.SettlementRows(100, false)
	for i := range pageSize {
		in := tx[3]
		in.Reference = "ALTERNATIVE" + strconv.Itoa(i)
		tx = append(tx, in)
	}
	r, err := engine.Clean(tx, nil)
	if err != nil {
		t.Fatal(err)
	}
	s := Open(r, nil)
	if err = s.SetMerchants([]string{testdata.MerchantAlias}); err != nil {
		t.Fatal(err)
	}
	response := request(s.Handler(host), "POST", "/api/reviews/settlements", `{"page":2}`)
	var p Settlements
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &p) != nil || p.Count != pageSize+1 ||
		len(p.Groups) != 1 || !p.Groups[0].Conflict || p.Page != 2 || p.Pages != 2 {
		t.Fatal("lost cross-page conflict", response.Code, p.Count)
	}
}
