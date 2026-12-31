package review

import (
	"net/url"
	"slices"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

type Settlement struct {
	Decision   MerchantDecision `json:"decision"`
	Payments   []Item           `json:"payments"`
	Receipt    Item             `json:"receipt"`
	Total      string           `json:"total"`
	Merchant   string           `json:"merchant"`
	Criterion  string           `json:"criterion,omitempty"`
	Withdrawal bool             `json:"withdrawal"`
	Conflict   bool             `json:"conflict"`
}

type Settlements struct {
	Groups  []Settlement `json:"groups"`
	Limited bool         `json:"limited"`
	Count   int          `json:"count"`
	Page    int          `json:"page"`
	Pages   int          `json:"pages"`
}

// The group panel has its own count, separate from the legacy per-row
// suggestions. Pass a draft to preview conditions without changing settings.
func (s *Session) Settlements(v url.Values, draft *string) (Settlements, error) {
	return s.settlements(v, draft, 0)
}

// Native review uses the whole bounded list. HTTP projects one page, but
// conflicts must include competing groups on other pages.
func (s *Session) settlements(v url.Values, draft *string, page int) (Settlements, error) {
	_, period, err := parsePeriod(v.Encode())
	if err != nil {
		return Settlements{}, err
	}
	q := s.q
	q.mu.RLock()
	defer q.mu.RUnlock()
	aliases := q.merchants
	if draft != nil {
		aliases, err = engine.NewMerchantAliases(ContactNames(*draft))
		if err != nil {
			return Settlements{}, err
		}
	}
	lo, hi := period.indexes(q.report.Entries)
	groups, limited := aliases.Groups(q.report.Entries[lo:hi])
	result := Settlements{Limited: limited, Count: len(groups), Groups: []Settlement{}}
	use := map[int]int{}
	for _, g := range groups {
		use[g.Receipt]++
		for _, i := range g.Payments {
			use[i]++
		}
	}
	if page > 0 {
		result.Pages = max(1, (len(groups)+pageSize-1)/pageSize)
		result.Page = min(page, result.Pages)
		start := (result.Page - 1) * pageSize
		groups = groups[start:min(len(groups), start+pageSize)]
	}
	for _, g := range groups {
		in := q.project(lo + g.Receipt)
		row := Settlement{Merchant: g.Key, Criterion: g.Criterion, Receipt: in, Total: model.FormatCents(g.Total), Withdrawal: g.Withdrawal, Conflict: use[g.Receipt] > 1}
		row.Decision = MerchantDecision{Revision: q.revision, From: v.Get("from"), To: v.Get("to"), DeltaCents: g.Delta, IncomeID: in.ID}
		for _, i := range g.Payments {
			p := q.project(lo + i)
			row.Payments = append(row.Payments, p)
			row.Decision.ExpenseIDs = append(row.Decision.ExpenseIDs, p.ID)
			row.Conflict = row.Conflict || use[i] > 1
		}
		result.Groups = append(result.Groups, row)
	}
	return result, nil
}

func (q *queue) decideGroup(d MerchantDecision, period dateRange) error {
	if d.ExpenseID != "" || len(d.ExpenseIDs) > engine.MaxMerchantPayments {
		return errInvalid
	}
	if d.Revision != q.revision {
		return errConflict
	}
	rows := q.report.Entries
	lo, hi := period.indexes(rows)
	var indexes []int
	var old []engine.Entry
	var legs []*engine.Entry
	for _, id := range append(slices.Clone(d.ExpenseIDs), d.IncomeID) {
		i, found := q.byID[id]
		if !found || slices.Contains(indexes, i) || (!d.Undo && (i < lo || i >= hi)) {
			return errConflict
		}
		indexes = append(indexes, i)
		old = append(old, rows[i])
		legs = append(legs, &rows[i])
	}
	receipt := legs[len(legs)-1]
	if receipt.Kind != model.Income {
		return errConflict
	}
	if d.Undo {
		if !engine.ValidMerchantGroup(legs) || !slices.Equal(receipt.Pair.Payments, d.ExpenseIDs) || receipt.Pair.DeltaCents != d.DeltaCents {
			return errConflict
		}
		for _, e := range legs {
			e.Pair = nil
		}
	} else {
		delta, criterion, ok := q.merchants.GroupEvidence(legs[:len(legs)-1], receipt)
		if !ok || delta != d.DeltaCents {
			return errConflict
		}
		ids := slices.Clone(d.ExpenseIDs)
		for _, e := range legs {
			e.Pair = &engine.MerchantPair{Payments: ids, Peer: d.IncomeID, DeltaCents: delta}
		}
		receipt.Pair.Peer = ids[0]
		receipt.Pair.Criterion = criterion
	}
	return q.saveBooking(indexes, old)
}
