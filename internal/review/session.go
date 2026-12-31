package review

import (
	"errors"
	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"net/url"
)

// Session exposes the same validated, revisioned operations to desktop
// controls without a listener, request bodies or a second report copy.
type Session struct{ q *queue }
type Page = page
type Item = item
type Batch = batchDecision
type ContactRequest = contactRequest
type ContactResult = contactResult

func Open(report *engine.Report, save func([]*engine.Entry) error) *Session {
	return &Session{q: newQueue(report, save)}
}
func (s *Session) Query(values url.Values) (Page, error) {
	_, p, err := parsePeriod(values.Encode())
	if err != nil {
		return Page{}, errors.New("日期请用 YYYY-MM-DD 格式，结束日期不能早于开始日期。")
	}
	f, err := parseFilter(values)
	if err != nil {
		return Page{}, errors.New("请检查筛选条件，大额门槛应为正数。")
	}
	if _, ok := s.q.byID[f.anchor]; !ok && f.anchor != "" {
		return Page{}, errInvalid
	}
	return s.q.query(f, p), nil
}
func (s *Session) Rows(values url.Values) ([]model.Transaction, error) {
	_, p, err := parsePeriod(values.Encode())
	if err != nil {
		return nil, err
	}
	s.q.mu.RLock()
	defer s.q.mu.RUnlock()
	rows := s.q.report.Entries
	lo, hi := p.indexes(rows)
	return (engine.Report{Entries: rows[lo:hi]}).Transactions(), nil
}
func (s *Session) Detail(id string) (transactionDetail, bool) { return s.q.lookup(id) }
func (s *Session) Apply(d Batch) (int, error)                 { return s.q.applyBatch(d) }
func (s *Session) Duplicate(revision int64, id string, keep bool) error {
	return s.q.setDuplicate(duplicateDecision{Revision: revision, ID: id, Keep: &keep})
}
func (s *Session) Rerun(revision int64, load LoadAudit) (engine.AuditStats, error) {
	return s.q.reaudit(revision, load)
}
func (s *Session) Suggestions() []contactSuggestion                 { return s.q.suggestNames() }
func (s *Session) Contacts(d ContactRequest) (ContactResult, error) { return s.q.matchContacts(d) }
