package engine

import (
	"math"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

const MaxMerchantPayments = 4

func withdrawal(e *Entry) bool {
	return e.Kind == model.Expense && merchantReceipt(e.Transaction)
}

// Only an acquiring channel with an unqualified business action may act as
// the anonymous side. A different store name must not become a wildcard.
func settlementChannel(party string) bool {
	return !namedParty(party) || strings.HasSuffix(party, "收单方") || strings.HasSuffix(party, "银行")
}

func anonymousSettlement(e *Entry) bool {
	party := strings.TrimSpace(e.Merchant)
	if !settlementChannel(party) || namedParty(e.Venue) {
		return false
	}
	memo := transferSpaces.Replace(e.Description)
	for _, word := range settlements {
		if !strings.Contains(memo, word) && party != word {
			continue
		}
		rest := strings.Trim(strings.ReplaceAll(memo, word, ""), " -·:：")
		if rest == "" || slices.Contains([]string{"到账", "入账", "成功", "手续费", "款"}, rest) {
			return true
		}
	}
	return false
}

// The importer can prepend the transaction type and a space to the
// first memo field. Subsequent columns are separated by " · ".
func settlementField(memo, label string) string {
	if !strings.Contains(memo, label) {
		return ""
	}
	var value string
	for part := range strings.SplitSeq(memo, " · ") {
		before, after, ok := strings.Cut(part, label)
		if ok && (before == "" || strings.HasSuffix(before, " ")) {
			value = strings.TrimSpace(after)
		}
	}
	return value
}

// SettlementParty keeps a named counterparty, but uses the explicit
// payee behind a channel both in matching and in the editable draft.
func SettlementParty(party, memo string) string {
	if settlementChannel(party) {
		if payee := settlementField(memo, "收款主体："); namedParty(payee) {
			return payee
		}
	}
	return party
}

// SettlementClues exposes only source evidence for the editable desktop
// draft. A merchant order reference is not a reusable business ID.
func SettlementClues(memo string) (word, id string) {
	for _, keyword := range settlements {
		if strings.Contains(memo, keyword) && len(keyword) > len(word) {
			word = keyword
		}
	}
	if word == "" && strings.Contains(memo, "提现") {
		word = "提现"
	}
	return word, settlementField(memo, "商户号：")
}

func compatibleBusiness(a, b *Entry) bool {
	if !strings.Contains(a.Description, "商户号：") || !strings.Contains(b.Description, "商户号：") {
		return true
	}
	left := settlementField(a.Description, "商户号：")
	right := settlementField(b.Description, "商户号：")
	return left == "" || right == "" || strings.EqualFold(left, right)
}

func qualifiedReceipt(e *Entry, condition string) bool {
	word, mark, ok := strings.Cut(condition, "|")
	if !ok || !strings.Contains(strings.ToLower(e.Description+" "+e.Merchant), word) {
		return false
	}
	if strings.EqualFold(e.Merchant, mark) || strings.EqualFold(e.Venue, mark) ||
		strings.EqualFold(settlementField(e.Description, "收款主体："), mark) ||
		strings.EqualFold(settlementField(e.Description, "商户号："), mark) {
		return true
	}
	parts := strings.FieldsFunc(strings.ToLower(e.Description), func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune("·,，;；:：/()（）【】[]=", r)
	})
	return slices.Contains(parts, mark)
}

func eligibleSettlement(e *Entry) bool {
	return e.Pair == nil && e.DuplicateOf == "" && e.RefundedCents == 0 && e.ReviewKind == "" && e.OriginalKind == "" &&
		e.AmountCents > 0 && (e.Kind == model.Income || e.Kind == model.Expense) &&
		!containsAny(strings.ToLower(transferSpaces.Replace(e.Merchant+e.Description)), notSettlement)
}

func (m MerchantAliases) receiptKey(e *Entry) string {
	key := m.alias(e)
	if key != "" {
		if cond := m.conditions[key]; cond != "" && !qualifiedReceipt(e, cond) {
			return ""
		}
		return key
	}
	// An explicitly named third-party payee is not an anonymous channel.
	if namedParty(settlementField(e.Description, "收款主体：")) {
		return ""
	}
	var hit string
	for k, cond := range m.conditions {
		_, mark, _ := strings.Cut(cond, "|")
		if !settlementChannel(e.Merchant) && !strings.EqualFold(e.Merchant, mark) {
			continue
		}
		if qualifiedReceipt(e, cond) {
			if hit != "" {
				return ""
			}
			hit = k
		}
	}
	if hit != "" {
		return hit
	}
	// Combined suggestions require one unambiguous business. The legacy
	// one-to-one amount index remains available separately.
	if len(m.names) == 1 && len(m.conditions) == 0 && anonymousSettlement(e) {
		for k := range m.names {
			return k
		}
	}
	return ""
}

func (m MerchantAliases) paymentKey(e *Entry) string {
	if key := m.alias(e); key != "" {
		return key
	}
	// An acquiring channel may be the only counterparty on a merchant
	// payout. Require the full configured condition on that side as well.
	if len(m.conditions) != 0 && withdrawal(e) {
		return m.receiptKey(e)
	}
	return ""
}

// GroupEvidence rechecks every source row at confirmation time. A
// withdrawal is a separate 1:1 alternative, never part of a payment sum.
func (m MerchantAliases) GroupEvidence(pay []*Entry, in *Entry) (int64, string, bool) {
	if len(pay) == 0 || len(pay) > MaxMerchantPayments || in.Kind != model.Income || !eligibleSettlement(in) {
		return 0, "", false
	}
	key := m.receiptKey(in)
	if key == "" {
		return 0, "", false
	}
	var sum int64
	for i, p := range pay {
		if p.Kind != model.Expense || !eligibleSettlement(p) || m.paymentKey(p) != key || !compatibleBusiness(p, in) || p.AmountCents > math.MaxInt64-sum ||
			in.Time.Before(p.Time) || in.Time.Sub(p.Time) > merchantWindow || (withdrawal(p) && (len(pay) != 1 || in.Source != model.Bank)) {
			return 0, "", false
		}
		for _, prev := range pay[:i] {
			if p.Fingerprint == prev.Fingerprint || !compatibleBusiness(p, prev) {
				return 0, "", false
			}
		}
		sum += p.AmountCents
	}
	if sum != in.AmountCents && !validAmounts(sum, in.AmountCents) {
		return 0, "", false
	}
	return in.AmountCents - sum, m.conditions[key], true
}

// A group stores the ordered payment fingerprints and any matched source
// criterion. No current settings are required to replay an older decision.
func ValidMerchantGroup(entries []*Entry) bool {
	if len(entries) < 2 || len(entries) > MaxMerchantPayments+1 {
		return false
	}
	var in *Entry
	byID := map[string]*Entry{}
	for _, e := range entries {
		if e.Pair == nil || byID[e.Fingerprint] != nil {
			return false
		}
		byID[e.Fingerprint] = e
		if e.Kind == model.Income {
			if in != nil {
				return false
			}
			in = e
		}
	}
	if in == nil || len(in.Pair.Payments) != len(entries)-1 || in.Pair.Peer != in.Pair.Payments[0] {
		return false
	}
	receipt := *in
	receipt.Pair = nil
	pay := make([]*Entry, 0, len(entries)-1)
	for _, id := range in.Pair.Payments {
		e := byID[id]
		if e == nil || e.Kind != model.Expense || e.Pair.Peer != in.Fingerprint || e.Pair.DeltaCents != in.Pair.DeltaCents ||
			!slices.Equal(in.Pair.Payments, e.Pair.Payments) || e.Pair.Criterion != "" {
			return false
		}
		p := *e
		p.Pair = nil
		pay = append(pay, &p)
	}
	// On a channel-only withdrawal the merchant name may occur solely on
	// the receipt. Both sides must still prove the persisted condition.
	names := slices.Collect(merchantNames(pay[0]))
	if in.Pair.Criterion != "" && withdrawal(pay[0]) {
		names = slices.AppendSeq(names, merchantNames(&receipt))
		_, mark, _ := strings.Cut(in.Pair.Criterion, "|")
		names = append(names, mark)
	}
	for _, name := range names {
		if name == "" || strings.Contains(name, "|") {
			continue
		}
		if in.Pair.Criterion != "" {
			name += "|" + in.Pair.Criterion
		}
		m, err := NewMerchantAliases([]string{name})
		if err != nil {
			continue
		}
		if delta, _, ok := m.GroupEvidence(pay, &receipt); ok && delta == in.Pair.DeltaCents {
			return true
		}
	}
	return false
}

type MerchantGroup struct {
	Payments       []int
	Receipt        int
	Total, Delta   int64
	Key, Criterion string
	Withdrawal     bool
}

// Bound both the per-receipt search and total work. The date-sorted
// payment index permits interleaved statements and equal timestamps.
func (m MerchantAliases) Groups(rows []Entry) ([]MerchantGroup, bool) {
	if !m.Enabled() {
		return nil, false
	}
	byName := map[string][]int{}
	for i := range rows {
		p := &rows[i]
		if p.Kind == model.Expense && eligibleSettlement(p) {
			if key := m.paymentKey(p); key != "" {
				byName[key] = append(byName[key], i)
			}
		}
	}
	var result []MerchantGroup
	limited := false
	budget := 400000
	for j := range rows {
		in := &rows[j]
		if in.Kind != model.Income || !eligibleSettlement(in) {
			continue
		}
		key := m.receiptKey(in)
		ids := byName[key]
		if len(ids) == 0 {
			continue
		}
		end := sort.Search(len(ids), func(i int) bool { return rows[ids[i]].Time.After(in.Time) })
		var choices []int
		for k := end - 1; k >= 0; k-- {
			p := &rows[ids[k]]
			if in.Time.Sub(p.Time) > merchantWindow {
				break
			}
			if len(choices) == 16 {
				limited = true
				break
			}
			choices = append(choices, ids[k])
		}
		start := len(result)
		var chosen [MaxMerchantPayments]int
		var visit func(int, int, int64)
		visit = func(at, n int, total int64) {
			for i := at; i < len(choices); i++ {
				if budget <= 0 || len(result) >= 2000 || len(result)-start >= 32 {
					limited = true
					return
				}
				budget--
				id := choices[i]
				p := &rows[id]
				cashout := withdrawal(p)
				if cashout && (n != 0 || in.Source != model.Bank) || !compatibleBusiness(p, in) || p.AmountCents > math.MaxInt64-total {
					continue
				}
				// The bank may omit its business ID. Never combine payments
				// whose own explicit IDs contradict one another.
				if slices.ContainsFunc(chosen[:n], func(prev int) bool {
					return !compatibleBusiness(p, &rows[prev])
				}) {
					continue
				}
				sum := total + p.AmountCents
				chosen[n] = id
				if sum == in.AmountCents || validAmounts(sum, in.AmountCents) {
					result = append(result, MerchantGroup{Payments: slices.Clone(chosen[:n+1]), Receipt: j, Total: sum, Delta: in.AmountCents - sum, Key: key, Criterion: m.conditions[key], Withdrawal: cashout})
				}
				// A further small payment can still fit the negative fee band
				// even if the partial sum already equals the receipt.
				minReceipt, _ := merchantBounds(sum, false)
				if !cashout && n+1 < MaxMerchantPayments && minReceipt <= in.AmountCents {
					visit(i+1, n+1, sum)
				}
			}
		}
		visit(0, 0, 0)
		if budget <= 0 || len(result) >= 2000 {
			return result, true
		}
	}
	return result, limited
}
