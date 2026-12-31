package review

import (
	"cmp"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

type reviewFilter struct {
	view, sort, keyword, anchor string
	reason                      engine.Reason
	category                    model.Category
	kind                        model.Kind
	minCents                    int64
	page                        int
}

func parseFilter(v url.Values) (reviewFilter, error) {
	f := reviewFilter{
		view: v.Get("view"), anchor: v.Get("anchor"), sort: v.Get("sort"), keyword: strings.ToLower(strings.TrimSpace(v.Get("q"))),
		reason: engine.Reason(v.Get("reason")), category: model.Category(v.Get("category")),
		kind: model.Kind(v.Get("kind")), minCents: 50000, page: 1,
	}
	bad := errors.New("invalid review filter")
	for _, key := range []string{"view", "sort", "q", "reason", "category", "kind", "min_amount", "page", "anchor"} {
		if len(v[key]) > 1 {
			return f, bad
		}
	}
	if f.view == "" {
		f.view = "pending"
	}
	if f.reason == "pending" {
		f.reason = ""
	}
	if f.reason == engine.Offsettable && (f.view == "pending" || f.view == "offsettable") {
		f.view, f.reason = "offsettable", ""
	}
	switch f.view {
	case "pending":
		switch f.reason {
		case "", engine.Duplicate, engine.LowConfidence, engine.RefundPair:
		default:
			return f, bad
		}
	case "large", "all_valid", "offsettable", "nearby", "duplicates":
		if f.reason != "" {
			return f, bad
		}
	default:
		return f, bad
	}
	if v.Has("anchor") && (f.view != "nearby" || len(f.anchor) != 64) {
		return f, bad
	}
	switch f.sort {
	case "closest":
		if f.anchor == "" {
			return f, bad
		}
	case "", "time_desc", "amount_desc", "amount_asc":
	default:
		return f, bad
	}
	if f.category != "" && !f.category.Valid() || f.kind != "" && !f.kind.Valid() || !utf8.ValidString(v.Get("q")) {
		return f, bad
	}
	if v.Has("min_amount") {
		cents, err := model.ParseCents(v.Get("min_amount"))
		if err != nil || cents <= 0 || f.view != "large" {
			return f, bad
		}
		f.minCents = cents
	}
	if v.Has("page") {
		n, err := strconv.Atoi(v.Get("page"))
		if err != nil || n < 1 {
			return f, bad
		}
		f.page = n
	}
	return f, nil
}

func (f reviewFilter) matches(e *engine.Entry) bool {
	switch f.view {
	case "duplicates":
		if !slices.Contains(e.Reasons, engine.Duplicate) {
			return false
		}
	case "nearby":
		if e.Fingerprint == f.anchor {
			return false
		}
		// Compare every channel, including excluded bank copies.
	case "all_valid", "large", "offsettable":
		if e.Excluded() || f.view == "large" && (e.EffectiveKind() != model.Expense || e.AmountCents < f.minCents) {
			return false
		}
	default:
		if !e.Pending() || f.reason != "" && !slices.Contains(e.ActiveReasons(), f.reason) {
			return false
		}
	}
	if f.category != "" && f.category != e.Category || f.kind != "" && f.kind != e.EffectiveKind() {
		return false
	}
	return f.keyword == "" || strings.Contains(strings.ToLower(e.Merchant), f.keyword) ||
		strings.Contains(strings.ToLower(e.Note), f.keyword) || strings.Contains(strings.ToLower(string(e.Tags)), f.keyword) ||
		strings.Contains(strings.ToLower(e.Description), f.keyword) || strings.Contains(strings.ToLower(e.Account), f.keyword) ||
		strings.Contains(strings.ToLower(e.AccountLabel), f.keyword) ||
		strings.Contains(strings.ToLower(e.Reference), f.keyword) || strings.Contains(strings.ToLower(e.OriginalReference), f.keyword) ||
		strings.Contains(strings.ToLower(e.MerchantReference), f.keyword) || strings.Contains(strings.ToLower(e.Statement), f.keyword) || strings.Contains(strings.ToLower(e.Venue), f.keyword) || strings.Contains(e.Platform, f.keyword)
}

func (p *page) paginate(total *tally, number int) int {
	p.MatchedCount, p.TotalAmount = total.n, total.money()
	p.Pages = max(1, (total.n+pageSize-1)/pageSize)
	p.Page = min(number, p.Pages)
	return (p.Page - 1) * pageSize
}

func (f reviewFilter) tally(a *aggregate) *tally {
	if f.view == "all_valid" {
		return &a.valid
	}
	return a.pending.forReason(f.reason)
}

func amountGap(a, b *engine.Entry) int64 {
	d := a.AmountCents - b.AmountCents
	if d < 0 {
		return -d
	}
	return d
}

func (q *queue) query(f reviewFilter, period dateRange) page {
	q.mu.RLock()
	defer q.mu.RUnlock()
	rows := q.report.Entries
	lo, hi := period.indexes(rows)
	stats := q.aggregate(lo, hi)
	peers, count := q.suggestions(lo, hi, &stats)
	pending := &stats.pending
	p := page{
		DateBounds: q.bounds, PeriodSummary: stats.summary(),
		Revision: q.revision, Input: len(rows) + q.report.Repeated, Exported: q.totals.valid.n + q.totals.adjustments,
		Pending: pending.all.n, Confirmed: stats.confirmed,
		Counts:     map[engine.Reason]int{engine.Duplicate: pending.duplicate.n, engine.LowConfidence: pending.low.n, engine.RefundPair: pending.refund.n, engine.Offsettable: count},
		Categories: model.Categories(), Items: make([]item, 0, pageSize),
	}
	byAmount := f.sort == "amount_desc" || f.sort == "amount_asc"
	// Reverse the time-ordered index, never the source rows. The common
	// unfiltered views can still jump across complete blocks on deep pages.
	if !byAmount && (f.view == "" || f.view == "pending" || f.view == "all_valid") && f.category == "" && f.kind == "" && f.keyword == "" {
		skip := p.paginate(f.tally(&stats), f.page)
		for i := hi - 1; i >= lo && len(p.Items) < pageSize; {
			if (i+1)%blockSize == 0 && i+1-blockSize >= lo {
				n := f.tally(&q.blocks[i/blockSize]).n
				if skip >= n {
					skip -= n
					i -= blockSize
					continue
				}
			}
			if f.matches(&rows[i]) {
				if skip > 0 {
					skip--
				} else {
					p.Items = append(p.Items, q.project(i))
				}
			}
			i--
		}
		return p
	}

	var matches []int
	var total tally
	for i := hi - 1; i >= lo; i-- {
		if f.view == "offsettable" && (peers == nil || peers[i-lo] < 0) {
			continue
		}
		if f.matches(&rows[i]) {
			matches = append(matches, i)
			total.add(rows[i].AmountCents, 1)
		}
	}
	if f.sort == "closest" {
		anchor := &rows[q.byID[f.anchor]]
		slices.SortFunc(matches, func(i, j int) int {
			a, b := &rows[i], &rows[j]
			if d := cmp.Compare(amountGap(a, anchor), amountGap(b, anchor)); d != 0 {
				return d
			}
			if (a.Source == anchor.Source) != (b.Source == anchor.Source) {
				if a.Source != anchor.Source {
					return -1
				}
				return 1
			}
			return cmp.Or(cmp.Compare(a.Time.Sub(anchor.Time).Abs(), b.Time.Sub(anchor.Time).Abs()), cmp.Compare(j, i))
		})
	} else if byAmount {
		slices.SortFunc(matches, func(i, j int) int {
			order := cmp.Compare(rows[i].AmountCents, rows[j].AmountCents)
			if f.sort == "amount_desc" {
				order = -order
			}
			return cmp.Or(order, cmp.Compare(j, i))
		})
	}
	start := p.paginate(&total, f.page)
	for _, i := range matches[start:min(start+pageSize, len(matches))] {
		row := q.project(i)
		if f.anchor != "" {
			a := &rows[q.byID[f.anchor]]
			row.Difference = model.FormatCents(amountGap(a, &rows[i]))
			row.Gap = int64(rows[i].Time.Sub(a.Time).Abs() / time.Second)
		}
		if f.view == "offsettable" {
			row.Offset = q.hint(i, lo+peers[i-lo], lo, peers)
		}
		p.Items = append(p.Items, row)
	}
	return p
}
