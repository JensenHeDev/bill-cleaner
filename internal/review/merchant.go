package review

import (
	"net/url"
	"slices"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

func copyPair(e *engine.Entry) *engine.MerchantPair {
	if e.Pair == nil {
		return nil
	}
	p := *e.Pair
	p.Payments = slices.Clone(p.Payments)
	return &p
}

// SetMerchants replaces only the local suggestion configuration. Call at
// open and after settings edits, including clears. Old previews then expire.
func (s *Session) SetMerchants(names []string) error { return s.q.setMerchants(names) }

func (q *queue) setMerchants(names []string) error {
	m, err := engine.NewMerchantAliases(names)
	if err != nil {
		return errInvalid
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	q.merchants = m
	q.offsets.peers = nil
	q.revision++
	return nil
}

// MerchantDecision requires both source IDs, the signed amount shown in
// the preview, and explicit consent. Undo also requires consent.
type MerchantDecision struct {
	Revision   int64    `json:"revision"`
	ExpenseIDs []string `json:"expense_ids,omitempty"`
	ExpenseID  string   `json:"expense_id"`
	IncomeID   string   `json:"income_id"`
	DeltaCents int64    `json:"delta_cents"`
	From       string   `json:"from,omitempty"`
	To         string   `json:"to,omitempty"`
	Confirm    bool     `json:"confirm"`
	Undo       bool     `json:"undo,omitempty"`
}

func (s *Session) DecideMerchant(d MerchantDecision) error { return s.q.decideMerchant(d) }

// A same-party fallback can point at a row reserved by a near match.
// Verify priority at both ends under the same interval and revision.
func (q *queue) merchantCandidate(pay, in, lo int, peers []int) bool {
	rows := q.report.Entries
	if len(peers) == 0 || (peers[pay-lo] != in-lo && peers[in-lo] != pay-lo) ||
		!q.merchants.Matches(&rows[pay], &rows[in]) {
		return false
	}
	for _, i := range [...]int{pay, in} {
		if j := peers[i-lo]; j >= 0 && engine.NearOffset(&rows[i], &rows[lo+j]) {
			return false
		}
	}
	return true
}

func (q *queue) decideMerchant(d MerchantDecision) error {
	if q.save == nil || !d.Confirm || d.Revision <= 0 || (len(d.ExpenseIDs) == 0 && d.DeltaCents == 0) || d.ExpenseID == d.IncomeID {
		return errInvalid
	}
	v := url.Values{}
	if d.From != "" {
		v.Set("from", d.From)
	}
	if d.To != "" {
		v.Set("to", d.To)
	}
	_, period, err := parsePeriod(v.Encode())
	if err != nil {
		return errInvalid
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(d.ExpenseIDs) > 0 {
		return q.decideGroup(d, period)
	}
	i, ok := q.byID[d.ExpenseID]
	j, found := q.byID[d.IncomeID]
	if d.Revision != q.revision || !ok || !found {
		return errConflict
	}
	rows := q.report.Entries
	a, b := &rows[i], &rows[j]
	if b.AmountCents-a.AmountCents != d.DeltaCents {
		return errConflict
	}
	oldA, oldB := *a, *b
	if d.Undo {
		if a.Kind != model.Expense || !engine.ValidMerchantPair(a, b) {
			return errConflict
		}
		a.Pair, b.Pair = nil, nil
	} else {
		lo, hi := period.indexes(rows)
		if i < lo || j < lo || i >= hi || j >= hi {
			return errConflict
		}
		stats := q.aggregate(lo, hi)
		peers, _ := q.suggestions(lo, hi, &stats)
		if !q.merchantCandidate(i, j, lo, peers) {
			return errConflict
		}
		a.Pair = &engine.MerchantPair{Peer: b.Fingerprint, DeltaCents: d.DeltaCents}
		b.Pair = &engine.MerchantPair{Peer: a.Fingerprint, DeltaCents: d.DeltaCents}
	}
	return q.saveBooking([]int{i, j}, []engine.Entry{oldA, oldB})
}

// Publish the aggregate indexes only after the complete journal entry
// has been synced. Any failed validation or write restores every leg.
func (q *queue) saveBooking(indexes []int, old []engine.Entry) error {
	changed := make([]*engine.Entry, len(indexes))
	for k, i := range indexes {
		changed[k] = &q.report.Entries[i]
	}
	_, err := q.report.Summary()
	if err != nil {
		err = errInvalid
	} else {
		err = q.save(changed)
	}
	if err != nil {
		for k, e := range changed {
			*e = old[k]
		}
		return err
	}
	for k, i := range indexes {
		q.adjust(i, &old[k], -1)
	}
	for k, i := range indexes {
		q.adjust(i, changed[k], 1)
	}
	q.offsets.peers = nil
	q.revision++
	return nil
}
