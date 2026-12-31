package engine

import (
	"slices"
	"sort"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

// Amounts are coordinate-compressed. A range maximum over insertion order
// finds the closest row in either price band without scanning the last 72h.
// This also bounds work for dense statements with many identical amounts.
type amountIndex struct {
	values []int64
	tree   []int
}

func (a *amountIndex) add(cents int64, rank int) {
	if a.tree == nil {
		slices.Sort(a.values)
		a.values = slices.Compact(a.values)
		a.tree = make([]int, 2*len(a.values))
	}
	at, _ := slices.BinarySearch(a.values, cents)
	for i := at + len(a.values); i > 0; i /= 2 {
		a.tree[i] = rank // ranks are strictly increasing in this scan
	}
}

func (a *amountIndex) closest(cents int64, payment bool) int {
	if a == nil || a.tree == nil {
		return 0
	}
	best, n := 0, len(a.values)
	for _, bonus := range [...]bool{false, true} {
		var l, r int
		if payment {
			lo, hi := merchantBounds(cents, bonus)
			l = sort.Search(n, func(i int) bool { v := a.values[i]; return v >= lo && (!bonus || v-cents > 1) })
			r = sort.Search(n, func(i int) bool { v := a.values[i]; return v > hi || !bonus && cents-v <= 1 })
		} else {
			// Both bounds increase monotonically with the payment. Invert
			// them by searching in cents, without division or a float rate.
			l = sort.Search(n, func(i int) bool {
				v := a.values[i]
				_, hi := merchantBounds(v, bonus)
				return hi >= cents && (bonus || v-cents > 1)
			})
			r = sort.Search(n, func(i int) bool {
				v := a.values[i]
				lo, _ := merchantBounds(v, bonus)
				return lo > cents || bonus && cents-v <= 1
			})
		}
		for l, r = l+n, r+n; l < r; l, r = l/2, r/2 {
			if l%2 != 0 {
				best = max(best, a.tree[l])
				l++
			}
			if r%2 != 0 {
				r--
				best = max(best, a.tree[r])
			}
		}
	}
	return best
}

// OffsetPeers preserves all legacy suggestions when no aliases are set.
// Near matches on either end take precedence over merchant differences,
// which in turn precede unrestricted same-party suggestions.
func (m MerchantAliases) OffsetPeers(rows []Entry) ([]int, int) {
	peers, count := OffsetPeers(rows)
	if !m.Enabled() {
		return peers, count
	}
	type point struct {
		row int
		key string
	}
	var payments, receipts []point
	for i := range rows {
		e := &rows[i]
		if j := peers[i]; j >= 0 && NearOffset(e, &rows[j]) {
			continue
		}
		key, ok := m.evidence(e)
		if !ok {
			continue
		}
		if e.Kind == model.Expense {
			payments = append(payments, point{i, key})
		} else {
			receipts = append(receipts, point{i, key})
		}
	}
	if len(payments) == 0 || len(receipts) == 0 {
		return peers, count
	}
	scan := func(targets, candidates []point, payment bool) {
		indexes := map[string]*amountIndex{}
		// An unqualified but explicit acquiring settlement may match any
		// configured merchant. Named receipts stay in their own bucket.
		keys := func(p point) []string {
			if !payment {
				return []string{p.key, ""}
			}
			return []string{p.key}
		}
		for _, p := range candidates {
			for _, key := range keys(p) {
				if indexes[key] == nil {
					indexes[key] = new(amountIndex)
				}
				a := indexes[key]
				a.values = append(a.values, rows[p.row].AmountCents)
			}
		}
		n := 0
		for _, p := range targets {
			e := &rows[p.row]
			for n < len(candidates) {
				c := candidates[n]
				next := &rows[c.row]
				if payment && next.Time.Before(e.Time) || !payment && next.Time.After(e.Time) {
					break
				}
				n++
				for _, key := range keys(c) {
					indexes[key].add(next.AmountCents, n)
				}
			}
			rank := indexes[p.key].closest(e.AmountCents, payment)
			if payment {
				rank = max(rank, indexes[""].closest(e.AmountCents, true))
			}
			if rank == 0 {
				continue
			}
			j := candidates[rank-1].row
			pay, in := e, &rows[j]
			if !payment {
				pay, in = in, pay
			}
			if e.Time.Sub(rows[j].Time).Abs() > merchantWindow || !compatibleBusiness(pay, in) || (withdrawal(pay) && in.Source != model.Bank) {
				continue
			}
			if peers[p.row] < 0 {
				count++
			}
			peers[p.row] = j
		}
	}
	scan(receipts, payments, false)
	slices.Reverse(receipts)
	slices.Reverse(payments)
	scan(payments, receipts, true)
	return peers, count
}
