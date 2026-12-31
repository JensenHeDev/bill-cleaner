package engine

import (
	"sort"
	"strings"
	"time"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

const window = 5 * time.Minute

// The index lists are chronological. Two bounds keep even a dense bucket
// (e.g. 100,000 identical fares) from degrading into all-pairs comparison.
func candidates(rows []Entry, ids []int, at time.Time) []int {
	start, end := at.Add(-window), at.Add(window)
	lo := sort.Search(len(ids), func(i int) bool { return !rows[ids[i]].Time.Before(start) })
	hi := sort.Search(len(ids), func(i int) bool { return rows[ids[i]].Time.After(end) })
	return ids[lo:hi]
}

type debitKey struct {
	label   string
	cents   int64
	channel model.Source // empty for a bank with no channel hint, or all wallets
}

func bankChannel(text string) (model.Source, bool) {
	wechat := strings.Contains(text, "微信") || strings.Contains(text, "财付通")
	alipay := strings.Contains(text, "支付宝")
	switch {
	case wechat && alipay:
		return "", false
	case wechat:
		return model.WeChat, true
	case alipay:
		return model.Alipay, true
	default:
		return "", true
	}
}

func matchDebits(rows []Entry) {
	wallets, banks := map[debitKey][]int{}, map[debitKey][]int{}
	for i := range rows {
		e := &rows[i]
		if e.Kind != model.Expense {
			continue
		}
		if e.Source == model.Bank {
			channel, ok := bankChannel(e.Merchant + " " + e.Description)
			if ok {
				key := debitKey{e.AccountLabel, e.AmountCents, channel}
				banks[key] = append(banks[key], i)
			}
			continue
		}
		for _, channel := range []model.Source{"", e.Source} {
			key := debitKey{e.AccountLabel, e.AmountCents, channel}
			wallets[key] = append(wallets[key], i)
		}
	}
	for key, ids := range banks {
		for _, i := range ids {
			b := &rows[i]
			matches := candidates(rows, wallets[key], b.Time)
			if len(matches) == 0 || b.Candidate != "" {
				continue
			}
			// Rank only compatible wallets. Ties choose the earlier one as
			// a review hint, never as a reason to drop another transaction.
			j := sort.Search(len(matches), func(k int) bool { return !rows[matches[k]].Time.Before(b.Time) })
			if j > 0 && (j == len(matches) || b.Time.Sub(rows[matches[j-1]].Time) <= rows[matches[j]].Time.Sub(b.Time)) {
				j--
			}
			w := &rows[matches[j]]
			b.Candidate = w.Fingerprint
			b.Reasons = append(b.Reasons, Duplicate)
			merchant := w.Merchant != "" && (w.Merchant == b.Merchant || w.Merchant == b.Description)
			// Contradictory card suffixes or an order snapshot are review
			// hints only. A coincident amount is insufficient to exclude them.
			if b.Platform != "" || (b.CardTail != "" && w.CardTail != "" && b.CardTail != w.CardTail) || len(matches) != 1 || (key.channel == "" && !merchant) {
				continue
			}
			// Count compatible banks on the reverse edge as well.
			specific := banks[debitKey{key.label, key.cents, w.Source}]
			generic := banks[debitKey{key.label, key.cents, ""}]
			if len(candidates(rows, specific, w.Time))+len(candidates(rows, generic, w.Time)) == 1 {
				b.DuplicateOf = w.Fingerprint
			}
		}
	}
}

type lookup struct {
	label  string
	source model.Source
	key    string
}

func matchRefunds(rows []Entry) {
	references := map[lookup][]int{}
	merchants := map[lookup][]int{}
	byID := map[string]int{}
	for i := range rows {
		byID[rows[i].Fingerprint] = i
	}
	for i := range rows {
		e := &rows[i]
		switch e.Kind {
		case model.Expense:
			if e.Reference != "" {
				key := lookup{e.AccountLabel, e.Source, e.Reference}
				references[key] = append(references[key], i)
			}
			if e.MerchantReference != "" && e.MerchantReference != e.Reference {
				key := lookup{e.AccountLabel, e.Source, e.MerchantReference}
				references[key] = append(references[key], i)
			}
			if e.Merchant != "" {
				key := lookup{e.AccountLabel, e.Source, e.Merchant}
				merchants[key] = append(merchants[key], i)
			}
		case model.Refund:
			e.Reasons = append(e.Reasons, RefundPair)
			var ids []int
			if e.OriginalReference != "" {
				ids = references[lookup{e.AccountLabel, e.Source, e.OriginalReference}]
			} else if e.Merchant != "" {
				ids = merchants[lookup{e.AccountLabel, e.Source, e.Merchant}]
				cutoff := e.Time.AddDate(0, 0, -90)
				lo := sort.Search(len(ids), func(j int) bool { return !rows[ids[j]].Time.Before(cutoff) })
				ids = ids[lo:]
			}
			if len(ids) != 1 {
				continue
			}
			original := &rows[ids[0]]
			if e.Source == model.Bank && ((e.CardTail != "" && original.CardTail != "" && e.CardTail != original.CardTail) || original.Platform != e.Platform) {
				continue
			}
			// Keep the index ordered by the actual bank times. Resolve a
			// linked wallet only after selecting one source-side original.
			if original.DuplicateOf != "" {
				original = &rows[byID[original.DuplicateOf]]
			}
			if original.Time.After(e.Time) || original.AmountCents-original.RefundedCents < e.AmountCents {
				continue
			}
			original.RefundedCents += e.AmountCents
			e.RefundOf = original.Fingerprint
			if e.Category == model.Other && e.Confidence == 0 {
				e.Category, e.Confidence = original.Category, original.Confidence
				e.RuleLabel = "沿用原支出分类"
			}
		}
	}
}
