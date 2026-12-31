package review

import (
	"errors"
	"math"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

type decision struct {
	Revision int64          `json:"revision"`
	ID       string         `json:"fingerprint"`
	Category model.Category `json:"category"`
	Confirm  bool           `json:"confirm"`
}

// Select explicit valid IDs, or derive an exact merchant group from one
// fingerprint. Never use a search substring as a write selector.
type batchDecision struct {
	Annotation *model.Annotation `json:"annotation,omitempty"`
	keep       *bool             // Only the single-copy correction endpoint can set this.
	Revision   int64             `json:"revision"`
	IDs        []string          `json:"ids,omitempty"`
	Anchor     string            `json:"same_merchant_as,omitempty"`
	Category   model.Category    `json:"category,omitempty"`
	Kind       model.Kind        `json:"kind,omitempty"`
	Confirm    bool              `json:"confirm"`
}

type merchantGroup struct {
	merchant string
	category model.Category
	kind     model.Kind
}

func groupFor(e *engine.Entry) (merchantGroup, bool) {
	if e.Merchant == "" || e.Excluded() || e.IsConfirmed() {
		return merchantGroup{}, false
	}
	return merchantGroup{e.Merchant, e.Category, e.EffectiveKind()}, true
}

var errConflict = errors.New("review no longer current")
var errInvalid = errors.New("invalid decision")

func (q *queue) apply(d decision) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	i, ok := q.byID[d.ID]
	if d.Revision != q.revision || !ok || !q.report.Entries[i].Pending() || !d.Category.Valid() {
		return errConflict
	}
	return q.commit([]int{i}, batchDecision{Category: d.Category, Confirm: d.Confirm})
}

func (q *queue) applyBatch(d batchDecision) (int, error) {
	if d.Revision <= 0 || (len(d.IDs) == 0) == (d.Anchor == "") ||
		(d.Annotation != nil && (len(d.IDs) != 1 || d.Anchor != "" || !d.Annotation.Valid())) || (d.Category == "" && d.Kind == "" && d.Annotation == nil) || (d.Category != "" && !d.Category.Valid()) ||
		(d.Kind != "" && !d.Kind.Valid()) {
		return 0, errInvalid
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if d.Revision != q.revision {
		return 0, errConflict
	}
	var indexes []int
	if d.Anchor != "" {
		i, ok := q.byID[d.Anchor]
		if !ok {
			return 0, errConflict
		}
		key, ok := groupFor(&q.report.Entries[i])
		if !ok {
			return 0, errInvalid
		}
		for j := range q.report.Entries {
			if k, eligible := groupFor(&q.report.Entries[j]); eligible && k == key {
				indexes = append(indexes, j)
			}
		}
	} else {
		seen := make(map[int]bool, len(d.IDs))
		for _, id := range d.IDs {
			i, ok := q.byID[id]
			if !ok || q.report.Entries[i].Excluded() && (d.Annotation == nil || d.Kind != "") {
				return 0, errConflict
			}
			if seen[i] {
				return 0, errInvalid
			}
			seen[i] = true
			indexes = append(indexes, i)
		}
	}
	if err := q.commit(indexes, d); err != nil {
		return 0, err
	}
	return len(indexes), nil
}

// One revision, one durable write. Only publish index changes after the
// whole batch has been saved. All targets share the same destination kind.
func (q *queue) commit(indexes []int, d batchDecision) error {
	for _, i := range indexes {
		if q.report.Entries[i].Pair != nil {
			return errConflict
		}
	}
	if d.Kind != "" {
		total := map[model.Kind]int64{model.Expense: q.totals.expense, model.Income: q.totals.income,
			model.Transfer: q.totals.transfer, model.Refund: q.totals.refund}[d.Kind]
		for _, i := range indexes {
			e := &q.report.Entries[i]
			if e.EffectiveKind() != d.Kind {
				if total > math.MaxInt64-e.AmountCents {
					return errInvalid
				}
				total += e.AmountCents
			}
		}
	}
	type previous struct {
		note            string
		tags            model.Tags
		manual          bool
		category        model.Category
		kind            model.Kind
		confirmed, keep bool
	}
	before := make([]previous, len(indexes))
	changed := make([]*engine.Entry, len(indexes))
	for j, i := range indexes {
		e := &q.report.Entries[i]
		before[j] = previous{e.Note, e.Tags, e.Manual, e.Category, e.ReviewKind, e.Confirmed, e.KeepDuplicate}
		changed[j] = e
		e.Manual = true
		if d.Annotation != nil {
			e.Note, e.Tags = d.Annotation.Note, d.Annotation.Tags
		}
		if d.keep != nil {
			e.KeepDuplicate = *d.keep
			if !*d.keep {
				e.ReviewKind = ""
			}
		}
		if d.Category != "" {
			e.Category = d.Category
		}
		if d.Kind != "" {
			e.ReviewKind = d.Kind
			if e.Kind == d.Kind {
				e.ReviewKind = ""
			}
		}
		if d.Confirm && e.Pending() {
			e.Confirmed = true
		}
	}
	err := q.save(changed)
	for j, i := range indexes {
		e := changed[j]
		old := *e
		old.Note, old.Tags, old.Manual = before[j].note, before[j].tags, before[j].manual
		old.KeepDuplicate = before[j].keep
		old.Category, old.ReviewKind, old.Confirmed = before[j].category, before[j].kind, before[j].confirmed
		if err != nil {
			*e = old
			continue
		}
		if old.EffectiveKind() != e.EffectiveKind() || old.Excluded() != e.Excluded() {
			q.offsets.peers = nil
		}
		q.adjust(i, &old, -1)
		q.adjust(i, e, 1)
	}
	if err == nil {
		if d.keep != nil {
			q.refreshBounds()
		}
		q.revision++
	}
	return err
}
