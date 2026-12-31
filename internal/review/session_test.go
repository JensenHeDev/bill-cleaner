package review

import (
	"errors"
	"net/url"
	"testing"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/testdata"
)

func TestDirectSession(t *testing.T) {
	tx := testdata.Expense(model.Bank, "A", 1, 1200)
	tx.Merchant = "合成往来"
	in := tx
	in.Kind = model.Income
	in.Reference = "B"
	r, err := engine.Clean([]model.Transaction{tx, in}, nil)
	if err != nil {
		t.Fatal(err)
	}
	fail := true
	s := Open(r, func(changes []*engine.Entry) error {
		if fail {
			return errors.New("test failure")
		}
		return nil
	})
	q := url.Values{"view": {"offsettable"}}
	p, err := s.Query(q)
	if err != nil || len(p.Items) != 2 || len(s.Suggestions()) != 1 {
		t.Fatal("offset view", err)
	}
	if _, err := s.Query(url.Values{"view": {"nearby"}, "anchor": {p.Items[0].ID}, "sort": {"closest"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Query(url.Values{"view": {"nearby"}, "anchor": {""}}); err == nil {
		t.Fatal("invalid anchor")
	}
	d := ContactRequest{Names: tx.Merchant, Exact: true}
	preview, err := s.Contacts(d)
	if err != nil || preview.Matched != 2 || preview.NetBalance != "0.00" {
		t.Fatal("preview", err)
	}
	d.Apply, d.Expected, d.Revision = true, 2, preview.Revision
	if _, err = s.Contacts(d); err == nil {
		t.Fatal("ignored failed write")
	}
	after, _ := s.Query(q)
	if after.Revision != p.Revision || len(after.Items) != 2 {
		t.Fatal("rollback")
	}
	fail = false
	if n, err := s.Contacts(d); err != nil || n.Updated != 2 {
		t.Fatal("apply", err)
	}
	if _, err = s.Contacts(d); err == nil {
		t.Fatal("stale apply")
	}
	after, _ = s.Query(q)
	if after.MatchedCount != 0 || after.PeriodSummary.Transfer != "24.00" {
		t.Fatal("offsets not refreshed")
	}
	stats, err := s.Rerun(after.Revision, func() (engine.AuditConfig, error) { return engine.AuditConfig{}, nil })
	if err != nil || stats.Locked != 2 || stats.Updated != 0 {
		t.Fatal("manual changes", err)
	}
	if _, err = s.Rows(url.Values{"from": {"invalid"}}); err == nil {
		t.Fatal("invalid export dates")
	}
}
