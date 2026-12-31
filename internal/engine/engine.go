// Package engine reconciles normalized transactions without rewriting source amounts.
package engine

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

type Reason string

const (
	Duplicate     Reason = "duplicate"
	LowConfidence Reason = "low_confidence"
	RefundPair    Reason = "refund"
)

type Entry struct {
	Pair   *MerchantPair `json:"merchant_pair,omitempty"`
	Manual bool          `json:"manual,omitempty"`
	Auto   string        `json:"auto,omitempty"`
	model.Transaction
	RuleLabel       string         `json:"rule_label,omitempty"`
	InitialCategory model.Category `json:"initial_category,omitempty"`
	ReviewKind      model.Kind     `json:"review_kind,omitempty"`
	OriginalKind    model.Kind     `json:"original_kind,omitempty"`
	Reasons         []Reason       `json:"reasons,omitempty"`
	Confirmed       bool           `json:"confirmed,omitempty"`
	Candidate       string         `json:"candidate,omitempty"`
	KeepDuplicate   bool           `json:"keep_duplicate,omitempty"`
	DuplicateOf     string         `json:"duplicate_of,omitempty"`
	RefundOf        string         `json:"refund_of,omitempty"`
	RefundedCents   int64          `json:"refunded_cents,omitempty"`
}

// EffectiveKind is the accounting direction. Matching and identity continue
// to use the imported transaction, even after a manual correction.
func (e *Entry) EffectiveKind() model.Kind {
	if e.Pair != nil {
		return model.Transfer
	}
	if e.ReviewKind != "" {
		return e.ReviewKind
	}
	return e.Kind
}

// Keep the original reconciliation graph immutable across review edits.
func (e *Entry) Excluded() bool { return e.DuplicateOf != "" && !e.KeepDuplicate }

// Imported matches stay immutable. A user rule resolves an uncertain
// category, but cannot dismiss duplicate or refund evidence.
func (e Entry) ActiveReasons() []Reason {
	if e.Auto != "" && !e.Confirmed {
		return slices.DeleteFunc(slices.Clone(e.Reasons), func(r Reason) bool { return r == LowConfidence })
	}
	return e.Reasons
}
func (e Entry) Pending() bool {
	return !e.IsConfirmed() && (len(e.Reasons) > 1 || len(e.Reasons) == 1 && (e.Reasons[0] != LowConfidence || e.Auto == ""))
}
func (e Entry) IsConfirmed() bool { return e.Confirmed || e.Pair != nil }
func (e Entry) Locked() bool {
	return e.IsConfirmed() || e.Manual || e.ReviewKind != "" && e.Auto == ""
}

type Report struct {
	Version  int     `json:"version"`
	Repeated int     `json:"repeated"`
	Entries  []Entry `json:"entries"`
}

func (r Report) Transactions() []model.Transaction {
	out := make([]model.Transaction, 0, len(r.Entries))
	for i := range r.Entries {
		if !r.Entries[i].Excluded() {
			e := &r.Entries[i]
			t := e.Transaction
			t.Kind = e.EffectiveKind()
			if e.Pair != nil {
				t.PairPeer, t.PairDeltaCents = e.Pair.Peer, e.Pair.DeltaCents
				t.PairRole = model.PairPayment
				if e.Kind == model.Income {
					t.PairRole = model.PairReceipt
				}
			}
			out = append(out, t)
			if delta := e.AdjustmentCents(); delta != 0 {
				out = append(out, e.adjustment(delta))
			}
		}
	}
	return out
}

// Clean never mutates its input. Stable chronological order also lets same-time
// refunds see expenses, independent of the order files were supplied in.
func Clean(txs []model.Transaction, rules []Rule) (*Report, error) {
	if err := validateRules(rules); err != nil {
		return nil, err
	}
	rules = slices.Clone(rules)
	for i := range rules {
		rules[i].Keyword = strings.ToLower(strings.TrimSpace(rules[i].Keyword))
	}
	rows := make([]Entry, len(txs))
	for i, t := range txs {
		id, kind := t.Fingerprint, t.Kind
		if err := t.Normalize(); err != nil {
			return nil, fmt.Errorf("transaction %d: %w", i+1, err)
		}
		if id != "" && id != t.Fingerprint {
			return nil, fmt.Errorf("transaction %d: inconsistent fingerprint", i+1)
		}
		rows[i].RuleLabel = classify(&t, rules)
		rows[i].Transaction = t
		if t.Kind != kind {
			rows[i].OriginalKind = kind
		}
	}
	return finish(rows), nil
}

// Import owns the final report storage. AddParsed takes only transactions
// freshly normalized by parser, never unchecked data from a saved report.
type Import struct {
	rows []Entry
	last classification
}

type classification struct {
	merchant, description, platform string
	kind                            model.Kind
	category                        model.Category
	confidence                      int
	resultKind                      model.Kind
	resultCategory                  model.Category
	resultConfidence                int
	label                           string
}

func NewImport(capacity int) *Import {
	return &Import{rows: make([]Entry, 0, capacity)}
}

func (b *Import) Len() int { return len(b.rows) }

func (b *Import) AddParsed(t model.Transaction) {
	kind := t.Kind
	// Classification depends only on these fields and the fixed built-in
	// rules. A one-row cache is enough for recurring merchants, with no
	// growth for statements containing only unique descriptions.
	c := &b.last
	if kind != c.kind || t.Merchant != c.merchant || t.Description != c.description || t.Platform != c.platform || t.Category != c.category || t.Confidence != c.confidence {
		*c = classification{merchant: t.Merchant, description: t.Description, platform: t.Platform, kind: kind, category: t.Category, confidence: t.Confidence}
		c.label = classify(&t, nil)
		c.resultKind, c.resultCategory, c.resultConfidence = t.Kind, t.Category, t.Confidence
	} else {
		t.Kind, t.Category, t.Confidence = c.resultKind, c.resultCategory, c.resultConfidence
	}
	e := Entry{Transaction: t, RuleLabel: c.label}
	if t.Kind != kind {
		e.OriginalKind = kind
	}
	b.rows = append(b.rows, e)
}

func (b *Import) Finish() *Report {
	rows := b.rows
	*b = Import{}
	return finish(rows)
}

func finish(rows []Entry) *Report {
	n := len(rows)
	// Sort compact indexes, then rotate each cycle once. Swapping entire
	// entries at each sort comparison is costly for large, unsorted files.
	for i := 1; i < n; i++ {
		if compareRows(&rows[i-1], &rows[i]) <= 0 {
			continue
		}
		order := make([]int, n)
		for j := range order {
			order[j] = j
		}
		slices.SortFunc(order, func(a, b int) int { return compareRows(&rows[a], &rows[b]) })
		for j := range order {
			if order[j] == j {
				continue
			}
			saved := rows[j]
			k := j
			for order[k] != j {
				next := order[k]
				rows[k], order[k] = rows[next], k
				k = next
			}
			rows[k], order[k] = saved, k
		}
		break
	}
	rows = reconcile(rows)
	for i := range rows {
		rows[i].InitialCategory = rows[i].Category
	}
	return &Report{Version: 1, Repeated: n - len(rows), Entries: rows}
}

func compareRows(a, b *Entry) int {
	if order := a.Time.Compare(b.Time); order != 0 {
		return order
	}
	if a.Kind == model.Refund && b.Kind != model.Refund {
		return 1
	}
	if b.Kind == model.Refund && a.Kind != model.Refund {
		return -1
	}
	if order := strings.Compare(a.Fingerprint, b.Fingerprint); order != 0 {
		return order
	}
	// Resolve equivalent imports deterministically, regardless of file order.
	return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Merchant, b.Merchant),
		cmp.Compare(a.Description, b.Description), cmp.Compare(a.Account, b.Account),
		cmp.Compare(a.OriginalReference, b.OriginalReference), cmp.Compare(a.MerchantReference, b.MerchantReference), cmp.Compare(a.Venue, b.Venue), cmp.Compare(a.Statement, b.Statement))
}

// Equal source identities are adjacent before we assign occurrence IDs. Only
// a real reference justifies dropping a reimport. Indistinguishable unnumbered
// rows stay exportable and point to the first occurrence for manual review.
func reconcile(sorted []Entry) []Entry {
	rows := sorted[:0]
	var previous string
	var occurrence int
	var hasRefund, hasBank, hasWallet bool
	for _, e := range sorted {
		if e.Fingerprint != previous {
			previous, occurrence = e.Fingerprint, 1
		} else if e.Reference != "" {
			continue
		} else {
			occurrence++
			sum := sha256.Sum256([]byte(previous + ":" + strconv.Itoa(occurrence)))
			e.Fingerprint = hex.EncodeToString(sum[:])
			e.Candidate = previous
			e.Reasons = append(e.Reasons, Duplicate)
		}
		switch e.Kind {
		case model.Expense:
			if e.Source == model.Bank {
				hasBank = true
			} else {
				hasWallet = true
			}
		case model.Refund:
			hasRefund = true
		}
		rows = append(rows, e)
	}
	clear(sorted[len(rows):])
	if hasWallet && hasBank {
		matchDebits(rows)
	}
	if hasRefund {
		matchRefunds(rows)
	}
	for i := range rows {
		e := &rows[i]
		if e.Kind == model.Refund && e.Confidence == 0 {
			e.Confidence = 30
		}
		if e.Confidence < 70 && e.DuplicateOf == "" {
			e.Reasons = append(e.Reasons, LowConfidence)
		}
	}
	return rows
}
