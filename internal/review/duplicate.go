package review

import (
	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"math"
	"time"
)

type duplicateDecision struct {
	Revision int64  `json:"revision"`
	ID       string `json:"fingerprint"`
	Keep     *bool  `json:"keep"`
}

// A reviewer may overturn only a known bank copy. This cannot exclude an
// arbitrary payment. Re-excluding clears its manual accounting direction.

func (q *queue) setDuplicate(d duplicateDecision) error {
	if d.Keep == nil || len(d.ID) != 64 || d.Revision <= 0 {
		return errInvalid
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	i, ok := q.byID[d.ID]
	if !ok || d.Revision != q.revision {
		return errConflict
	}
	e := &q.report.Entries[i]
	if e.DuplicateOf == "" || e.KeepDuplicate == *d.Keep || e.Kind != model.Expense || (*d.Keep && q.totals.expense > math.MaxInt64-e.AmountCents) {
		return errInvalid
	}
	return q.commit([]int{i}, batchDecision{keep: d.Keep, Confirm: true})
}

func (q *queue) refreshBounds() {
	q.bounds = dateBounds{}
	rows := q.report.Entries
	for i := range rows {
		if !rows[i].Excluded() {
			q.bounds.MinDate = rows[i].Time.In(model.China).Format(time.DateOnly)
			break
		}
	}
	for i := len(rows) - 1; i >= 0; i-- {
		if !rows[i].Excluded() {
			q.bounds.MaxDate = rows[i].Time.In(model.China).Format(time.DateOnly)
			break
		}
	}
}
