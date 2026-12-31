package review

import (
	"cmp"
	"errors"
	"net/url"
	"slices"
	"sort"
	"time"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

type dateBounds struct {
	MinDate string `json:"min_date"`
	MaxDate string `json:"max_date"`
}

// Convert the inclusive statement dates to a half-open time interval. A
// missing endpoint is unbounded, including rows with fractional seconds.
type dateRange struct{ start, end time.Time }

func parsePeriod(raw string) (url.Values, dateRange, error) {
	values, err := url.ParseQuery(raw)
	var period dateRange
	if err != nil {
		return nil, period, err
	}
	for _, key := range []string{"from", "to"} {
		if !values.Has(key) {
			continue
		}
		date, err := time.ParseInLocation(time.DateOnly, values.Get(key), model.China)
		if err != nil || date.Year() < 1 || len(values[key]) != 1 {
			return nil, period, errors.New("invalid date")
		}
		if key == "from" {
			period.start = date
		} else {
			period.end = date.AddDate(0, 0, 1)
		}
	}
	if !period.end.IsZero() && !period.start.IsZero() && !period.start.Before(period.end) {
		return nil, period, errors.New("reversed date range")
	}
	return values, period, nil
}

// Only slice the canonical report. Both excluded debits and refund links
// can refer to an entry on the other side of a date boundary.
func (d dateRange) indexes(rows []engine.Entry) (int, int) {
	lowerBound := func(at time.Time) int {
		return sort.Search(len(rows), func(i int) bool { return !rows[i].Time.Before(at) })
	}
	lo, hi := 0, len(rows)
	if !d.start.IsZero() {
		lo = lowerBound(d.start)
	}
	if !d.end.IsZero() {
		hi = lowerBound(d.end)
	}
	return lo, hi
}

type categorySummary struct {
	Category   model.Category `json:"category"`
	NetExpense string         `json:"net_expense"`
	Count      int            `json:"count"`
}

type periodSummary struct {
	FeeCount    int               `json:"fee_count,omitempty"`
	Adjustments int               `json:"adjustments,omitempty"`
	Benefit     string            `json:"benefit,omitempty"`
	Fee         string            `json:"fee,omitempty"`
	Expense     string            `json:"expense"`
	Refund      string            `json:"refund"`
	NetExpense  string            `json:"net_expense"`
	NetBalance  string            `json:"net_balance"`
	Income      string            `json:"income"`
	Transfer    string            `json:"transfer"`
	ValidCount  int               `json:"valid_count"`
	Categories  []categorySummary `json:"categories"`
}

type spending struct {
	net   int64
	count int
}

// The validated report bounds each gross total to int64 cents. Subsets
// therefore fit too, even when a period has more refunds than expenses.
type aggregate struct {
	adjustments, feeCount             int
	benefit, fee                      int64
	pending                           counts
	confirmed                         int
	valid                             tally
	expense, refund, income, transfer int64
	categories                        map[model.Category]spending
}

func (a *aggregate) addCategory(key model.Category, cents int64, count int) {
	if a.categories == nil {
		a.categories = make(map[model.Category]spending)
	}
	s := a.categories[key]
	s.net += cents
	s.count += count
	a.categories[key] = s
}

func (a *aggregate) adjust(e *engine.Entry, delta int) {
	if e.Pending() {
		a.pending.adjust(e, delta)
	}
	if e.IsConfirmed() {
		a.confirmed += delta
	}
	if e.Excluded() {
		return
	}
	a.valid.add(e.AmountCents, delta)
	if d := e.AdjustmentCents(); d != 0 {
		a.adjustments += delta
		if d > 0 {
			a.benefit += d * int64(delta)
			a.income += d * int64(delta)
		} else {
			fee := -d * int64(delta)
			a.feeCount += delta
			a.fee += fee
			a.expense += fee
			a.addCategory(model.Other, fee, delta)
		}
	}
	amount := e.AmountCents * int64(delta)
	switch e.EffectiveKind() {
	case model.Expense:
		a.expense += amount
		a.addCategory(e.Category, amount, delta)
	case model.Refund:
		a.refund += amount
		a.addCategory(e.Category, -amount, delta)
	case model.Income:
		a.income += amount
	case model.Transfer:
		a.transfer += amount
	}
}

func (a *aggregate) merge(b aggregate) {
	a.pending.all.merge(&b.pending.all)
	a.pending.duplicate.merge(&b.pending.duplicate)
	a.pending.low.merge(&b.pending.low)
	a.pending.refund.merge(&b.pending.refund)
	a.confirmed += b.confirmed
	a.valid.merge(&b.valid)
	a.adjustments += b.adjustments
	a.benefit += b.benefit
	a.fee += b.fee
	a.feeCount += b.feeCount
	a.expense += b.expense
	a.refund += b.refund
	a.income += b.income
	a.transfer += b.transfer
	for key, s := range b.categories {
		a.addCategory(key, s.net, s.count)
	}
}

func (a aggregate) summary() periodSummary {
	// A refund-only interval plus income can exceed int64 cents.
	var balance tally
	balance.add(a.income-a.expense, 1)
	balance.add(a.refund, 1)
	p := periodSummary{
		NetBalance: balance.money(),
		Expense:    model.FormatCents(a.expense), Refund: model.FormatCents(a.refund),
		NetExpense: model.FormatCents(a.expense - a.refund),
		Income:     model.FormatCents(a.income), Transfer: model.FormatCents(a.transfer),
		ValidCount: a.valid.n + a.adjustments, Adjustments: a.adjustments, FeeCount: a.feeCount, Categories: make([]categorySummary, 0, len(a.categories)),
	}
	if a.adjustments != 0 {
		p.Benefit, p.Fee = model.FormatCents(a.benefit), model.FormatCents(a.fee)
	}
	for key, s := range a.categories {
		if s.count > 0 {
			p.Categories = append(p.Categories, categorySummary{key, model.FormatCents(s.net), s.count})
		}
	}
	slices.SortFunc(p.Categories, func(x, y categorySummary) int {
		return cmp.Or(cmp.Compare(a.categories[y.Category].net, a.categories[x.Category].net), cmp.Compare(x.Category, y.Category))
	})
	return p
}

// Full pages use precomputed totals. A partial date range needs at most
// two partial block scans, regardless of the number of matching entries.
func (q *queue) aggregate(lo, hi int) aggregate {
	if lo == 0 && hi == len(q.report.Entries) {
		return q.totals
	}
	var result aggregate
	for lo < hi {
		if lo%blockSize == 0 && lo+blockSize <= hi {
			result.merge(q.blocks[lo/blockSize])
			lo += blockSize
		} else {
			result.adjust(&q.report.Entries[lo], 1)
			lo++
		}
	}
	return result
}
