package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"math"
	"strings"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

// Pair overlays the two source entries. A reversal just removes the overlay,
// restoring even an earlier manual confirmation or category verbatim.
type MerchantPair struct {
	Payments   []string `json:"payments,omitempty"`
	Criterion  string   `json:"criterion,omitempty"`
	Peer       string   `json:"peer"`
	DeltaCents int64    `json:"delta_cents"` // receipt minus payment, on both rows
}

// ValidMerchantPair verifies an existing decision without consulting today's
// settings. Reconstruct possible payment aliases from the source only. Never
// serialize the user's alias list or infer new matches while replaying a log.
func ValidMerchantPair(a, b *Entry) bool {
	if a.Kind == model.Income {
		a, b = b, a
	}
	if a.Pair == nil || b.Pair == nil || len(a.Pair.Payments) != 0 || len(b.Pair.Payments) != 0 || a.Pair.Criterion != "" || b.Pair.Criterion != "" || a.Pair.Peer != b.Fingerprint || b.Pair.Peer != a.Fingerprint ||
		a.Fingerprint == b.Fingerprint || a.Pair.DeltaCents != b.Pair.DeltaCents || a.Pair.DeltaCents != b.AmountCents-a.AmountCents {
		return false
	}
	x, y := *a, *b
	x.Pair, y.Pair = nil, nil
	for name := range merchantNames(&x) {
		if name != "" {
			m, err := NewMerchantAliases([]string{name})
			if err == nil && m.Matches(&x, &y) {
				return true
			}
		}
	}
	return false
}

func (r Report) validatePairs() error {
	var pairs map[string]*Entry
	var groups map[string][]*Entry
	for i := range r.Entries {
		e := &r.Entries[i]
		if e.Pair != nil {
			if len(e.Pair.Payments) > 0 {
				if groups == nil {
					groups = make(map[string][]*Entry)
				}
				id := e.Pair.Peer
				if e.Kind == model.Income {
					id = e.Fingerprint
				}
				groups[id] = append(groups[id], e)
				continue
			}
			if pairs == nil {
				pairs = make(map[string]*Entry)
			}
			pairs[e.Fingerprint] = e
		}
	}
	for _, entries := range groups {
		if !ValidMerchantGroup(entries) {
			return errors.New("invalid merchant group")
		}
	}
	for _, e := range pairs {
		peer := pairs[e.Pair.Peer]
		// Check reciprocity for every row, expensive source evidence once per pair.
		if peer == nil || peer.Pair.Peer != e.Fingerprint || e.Fingerprint == e.Pair.Peer ||
			(e.Fingerprint < e.Pair.Peer && !ValidMerchantPair(e, peer)) {
			return errors.New("invalid merchant pair")
		}
	}
	return nil
}

// AdjustmentCents is posted exactly once, on the settlement date, even
// when exporting just one day or month of a report.
func (e *Entry) AdjustmentCents() int64 {
	if e.Pair != nil && e.Kind == model.Income {
		return e.Pair.DeltaCents
	}
	return 0
}

func (e *Entry) adjustment(delta int64) model.Transaction {
	key := e.Pair.Peer
	if len(e.Pair.Payments) > 1 {
		key = strings.Join(e.Pair.Payments, ":")
	}
	id := sha256.Sum256([]byte("merchant-adjustment-v1:" + key + ":" + e.Fingerprint))
	t := model.Transaction{
		Source: e.Source, Time: e.Time, Line: e.Line, Merchant: e.Merchant,
		Account: e.Account, AccountLabel: e.AccountLabel, Statement: e.Statement, CardTail: e.CardTail,
		Category: model.Other, Confidence: 100, OriginalReference: e.Reference,
		Fingerprint: hex.EncodeToString(id[:]), PairDeltaCents: delta, PairPeer: e.Fingerprint,
	}
	t.Reference = t.Fingerprint
	if delta > 0 {
		t.Kind, t.AmountCents, t.PairRole, t.Description = model.Income, delta, model.PairBenefit, "商户自扫优惠净收益"
	} else {
		t.Kind, t.AmountCents, t.PairRole, t.Description = model.Expense, -delta, model.PairFee, "商户自扫手续费"
	}
	return t
}

func (s *Summary) addAdjustment(delta int64) error {
	if delta == 0 {
		return nil
	}
	gross, sub := &s.IncomeCents, &s.BenefitCents
	if delta < 0 {
		gross, sub = &s.ExpenseCents, &s.FeeCents
		delta = -delta
	}
	if delta <= 0 || *gross > math.MaxInt64-delta {
		return errors.New("invalid merchant adjustment or total exceeds int64 cents")
	}
	*gross += delta
	*sub += delta
	s.Adjustments++
	s.Exported++
	return nil
}
