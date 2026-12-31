package engine

import (
	"math"
	"time"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

// Offsettable is computed for the selected interval, never stored in Reasons.
const Offsettable Reason = "offsettable"

const offsetWindow = 14 * 24 * time.Hour

func (e *Entry) CanOffset() bool {
	k := e.EffectiveKind()
	return !e.Excluded() && (k == model.Income || k == model.Expense)
}

func NearOffset(a, b *Entry) bool {
	diff := a.AmountCents - b.AmountCents
	return diff >= -1 && diff <= 1 && a.Time.Sub(b.Time).Abs() <= offsetWindow
}

func counterparty(name string) bool {
	switch name {
	case "", "微信支付", "支付宝", "财付通", "银联", "移动支付", "未知", "其他":
		return false
	}
	return true
}

// OffsetPeers returns one suggestion per eligible row, or -1. Suggestions
// are alternatives, not bookings: several expenses can share an incoming
// payment. Scan both ways in canonical order to find the closest opposite
// row for each key without enumerating every pair of small payments.
func OffsetPeers(rows []Entry) ([]int, int) {
	peers := make([]int, len(rows))
	for i := range peers {
		peers[i] = -1
	}
	count := 0
	type index struct {
		amount map[int64]int
		party  map[string]int
	}
	var sides [2]index
	for i := range sides {
		sides[i] = index{make(map[int64]int), make(map[string]int)}
	}
	for _, step := range []int{1, -1} {
		start := 0
		if step < 0 {
			start = len(rows) - 1
			for _, side := range sides {
				clear(side.amount)
				clear(side.party)
			}
		}
		for i := start; i >= 0 && i < len(rows); i += step {
			e := &rows[i]
			if !e.CanOffset() {
				continue
			}
			side := 0
			if e.EffectiveKind() == model.Income {
				side = 1
			}
			own, other := sides[side], sides[1-side]
			consider := func(j int) {
				if peers[i] < 0 {
					peers[i] = j
					count++
					return
				}
				old, next := &rows[peers[i]], &rows[j]
				// Prefer the amount/time rule, then smallest time gap.
				if a, b := NearOffset(e, next), NearOffset(e, old); a != b {
					if a {
						peers[i] = j
					}
				} else if e.Time.Sub(next.Time).Abs() < e.Time.Sub(old.Time).Abs() {
					peers[i] = j
				}
			}
			for _, delta := range [...]int64{0, -1, 1} {
				if delta == 1 && e.AmountCents == math.MaxInt64 {
					continue
				}
				if j, ok := other.amount[e.AmountCents+delta]; ok && NearOffset(e, &rows[j]) {
					consider(j)
				}
			}
			own.amount[e.AmountCents] = i
			if counterparty(e.Merchant) {
				if j, ok := other.party[e.Merchant]; ok {
					consider(j)
				}
				own.party[e.Merchant] = i
			}
		}
	}
	return peers, count
}
