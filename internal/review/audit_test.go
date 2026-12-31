//go:build !desktop

package review

import (
	"encoding/json"
	"errors"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/testdata"
)

func TestAuditNotesRollbackAndLocks(t *testing.T) {
	r := offsetReport(t)
	rules := []engine.AuditRule{{Field: "exact", Keyword: "张三", Kind: model.Transfer, FromKind: model.Expense}, {Field: "both", Keyword: "张三", Category: model.Medical}}
	cfg := engine.AuditConfig{Rules: rules, Names: []string{"李四"}}
	failed := false
	h := NewSession(host, r, func([]*engine.Entry) error {
		if failed {
			return errors.New("test write failure")
		}
		return nil
	}, func() (engine.AuditConfig, error) { return cfg, nil })
	p := getPage(t, h, "?view=all_valid")
	id := r.Entries[2].Fingerprint
	postReview(t, h, "batch", batchDecision{Revision: p.Revision, IDs: []string{id}, Annotation: &model.Annotation{Note: "合成订单补充", Tags: "AI会员\n订阅"}, Category: model.Housing}, 200)
	for _, q := range []string{"合成订单补充", "ai会员", "订阅"} {
		p = getPage(t, h, "?view=all_valid&q="+url.QueryEscape(q))
		if len(p.Items) != 1 || p.Items[0].ID != id || !p.Items[0].Locked {
			t.Fatal("note/tag search or manual lock")
		}
	}
	if d := getDetail(t, h, id); d.Tags != "AI会员\n订阅" || d.Note != "合成订单补充" {
		t.Fatal("missing annotation")
	}
	postReview(t, h, "batch", batchDecision{Revision: p.Revision, IDs: []string{id, r.Entries[3].Fingerprint}, Annotation: &model.Annotation{Note: "不应批量写入"}}, 400)
	postReview(t, h, "batch", batchDecision{Revision: p.Revision, IDs: []string{id}, Annotation: &model.Annotation{Note: strings.Repeat("例", 1001)}}, 400)
	before := getPage(t, h, "?view=all_valid")
	failed = true
	postReview(t, h, "rerun", map[string]int64{"revision": p.Revision}, 500)
	if !reflect.DeepEqual(before, getPage(t, h, "?view=all_valid")) {
		t.Fatal("failed audit mutated report")
	}
	failed = false
	var stats engine.AuditStats
	if json.Unmarshal(postReview(t, h, "rerun", map[string]int64{"revision": p.Revision}, 200), &stats) != nil || stats.Locked != 1 || stats.Updated != 3 {
		t.Fatal("wrong audit stats", stats)
	}
	postReview(t, h, "rerun", map[string]int64{"revision": p.Revision}, 409)
	if r.Entries[2].Category != model.Housing || r.Entries[2].EffectiveKind() != model.Income || r.Entries[3].EffectiveKind() != model.Transfer || r.Entries[1].EffectiveKind() != model.Transfer || r.Entries[5].EffectiveKind() != model.Refund || r.Validate() != nil {
		t.Fatal("rule priority, lock or refund protection")
	}
	after := getPage(t, h, "?view=all_valid")
	if after.Pending >= before.Pending || after.PeriodSummary.Transfer == before.PeriodSummary.Transfer {
		t.Fatal("stale dashboard")
	}
	cfg = engine.AuditConfig{}
	postReview(t, h, "rerun", map[string]int64{"revision": after.Revision}, 200)
	restored := getPage(t, h, "?view=all_valid")
	if restored.PeriodSummary.Transfer != before.PeriodSummary.Transfer || restored.Pending != before.Pending || r.Entries[2].Note == "" || r.Validate() != nil {
		t.Fatal("reset must preserve manual edits")
	}
}

func TestTraceClosestAndDuplicateCorrection(t *testing.T) {
	a := testdata.Expense(model.WeChat, "W", 0, 500)
	a.Merchant = "合成餐厅"
	a.MerchantReference = "00077"
	a.Statement = "合成钱包"
	b := testdata.Expense(model.Bank, "B", 30, 500)
	b.Merchant = "财付通"
	b.Account = "合成账户尾号 0012"
	b.CardTail = "0012"
	b.Statement = "合成银行甲"
	c := testdata.Expense(model.Alipay, "A", 31, 501)
	d := testdata.Expense(model.WeChat, "R", 60, 100)
	d.Kind = model.Refund
	d.OriginalReference = "00077"
	r, err := engine.Clean([]model.Transaction{a, b, c, d}, nil)
	if err != nil || r.Validate() != nil {
		t.Fatal("clean")
	}
	h := New(host, r, func(*engine.Report) error { return nil })
	p := getPage(t, h, "?view=duplicates")
	if len(p.Items) != 1 || !p.Items[0].Excluded || !strings.Contains(p.Items[0].Badge, "0012") {
		t.Fatal("missing masked source")
	}
	id := p.Items[0].ID
	trace := getDetail(t, h, id)
	if trace.Candidate == nil || trace.Candidate.MerchantReference != "00077" || trace.Candidate.Gap != 30 || trace.Statement != "合成银行甲" {
		t.Fatal("missing trace")
	}
	if original := getDetail(t, h, trace.Candidate.ID); original.RelatedCount != 2 || original.Refunded != "1.00" {
		t.Fatal("reverse links")
	}
	peers := getPage(t, h, "?view=nearby&sort=closest&anchor="+id)
	if peers.MatchedCount != 3 || peers.Items[0].ID != trace.Candidate.ID || peers.Items[1].Difference != "0.01" {
		t.Fatal("closest first or anchor")
	}
	if request(h, "GET", "/api/reviews?view=nearby&sort=closest", "").Code != 400 {
		t.Fatal("unanchored comparison")
	}
	keep := true
	decision := duplicateDecision{p.Revision, id, &keep}
	postReview(t, h, "duplicate", decision, 204)
	postReview(t, h, "duplicate", decision, 409)
	p = getPage(t, h, "?view=duplicates")
	if !p.Items[0].Kept || p.Exported != 4 || len(r.Transactions()) != 4 || r.Validate() != nil {
		t.Fatal("restore failed")
	}
	keep = false
	decision.Revision = p.Revision
	postReview(t, h, "duplicate", decision, 204)
	if len(r.Transactions()) != 3 || r.Validate() != nil {
		t.Fatal("re-exclude failed")
	}
}

func TestContactDiscoveryAndExact(t *testing.T) {
	h := NewSession(host, offsetReport(t), func([]*engine.Entry) error { return nil })
	var result contactResult
	if json.Unmarshal(postReview(t, h, "contacts", contactRequest{Names: "张三；李四", Exact: true}, 200), &result) != nil || result.Total != 4 || result.Transferred != 1 || result.Matched != 3 {
		t.Fatal("exact count split")
	}
	var suggestions []contactSuggestion
	if json.Unmarshal(request(h, "GET", "/api/reviews/suggestions", "").Body.Bytes(), &suggestions) != nil || len(suggestions) == 0 || suggestions[0].Name != "张三" {
		t.Fatal("bidirectional recommendation")
	}
}
