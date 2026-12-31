package review

import (
	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"time"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

// Keep account and reference out of bulk lists. Resolve links against the
// whole report, even when the original lies outside the selected interval.
type linkedTransaction struct {
	AccountLabel      string `json:"account_label,omitempty"`
	ID                string `json:"fingerprint"`
	Badge             string `json:"badge,omitempty"`
	Account           string `json:"account,omitempty"`
	Reference         string `json:"reference,omitempty"`
	MerchantReference string `json:"merchant_reference,omitempty"`
	Description       string `json:"description,omitempty"`
	Statement         string `json:"statement,omitempty"`
	Difference        string `json:"difference"`
	Gap               int64  `json:"gap_seconds"`
	Excluded          bool   `json:"excluded"`
	Relation          string `json:"relation"`
	locator
	Time     string     `json:"time"`
	Amount   string     `json:"amount"`
	Kind     model.Kind `json:"kind"`
	Merchant string     `json:"merchant"`
}

type transactionDetail struct {
	MerchantRole      string               `json:"merchant_role,omitempty"`
	Pair              *engine.MerchantPair `json:"merchant_pair,omitempty"`
	GroupPayments     []*linkedTransaction `json:"group_payments,omitempty"`
	PairedWith        *linkedTransaction   `json:"paired_with,omitempty"`
	AccountLabel      string               `json:"account_label,omitempty"`
	Note              string               `json:"note"`
	Tags              model.Tags           `json:"tags"`
	Locked            bool                 `json:"locked"`
	Auto              string               `json:"auto,omitempty"`
	RefundHints       []*linkedTransaction `json:"refund_hints,omitempty"`
	OriginalReference string               `json:"original_reference,omitempty"`
	MerchantReference string               `json:"merchant_reference,omitempty"`
	Venue             string               `json:"venue,omitempty"`
	Statement         string               `json:"statement,omitempty"`
	InitialCategory   model.Category       `json:"initial_category,omitempty"`
	InitialKind       model.Kind           `json:"initial_kind"`
	RuleLabel         string               `json:"rule_label,omitempty"`
	Related           []*linkedTransaction `json:"related,omitempty"`
	RelatedCount      int                  `json:"related_count,omitempty"`
	Refunded          string               `json:"refunded,omitempty"`
	Revision          int64                `json:"revision"`
	Account           string               `json:"account"`
	Reference         string               `json:"reference"`
	Merchant          string               `json:"merchant"`
	Description       string               `json:"description"`
	Candidate         *linkedTransaction   `json:"candidate,omitempty"`
	RefundOf          *linkedTransaction   `json:"refund_of,omitempty"`
}

func (q *queue) linked(anchor *engine.Entry, id, relation string) *linkedTransaction {
	i, ok := q.byID[id]
	if !ok {
		return nil
	}
	e := &q.report.Entries[i]
	return &linkedTransaction{
		ID: e.Fingerprint, Badge: q.badge(e), Statement: e.Statement, Description: e.Description, Account: e.Account, AccountLabel: e.AccountLabel, Reference: e.Reference,
		MerchantReference: e.MerchantReference, Excluded: e.Excluded(), Relation: relation,
		Difference: model.FormatCents(amountGap(anchor, e)), Gap: int64(e.Time.Sub(anchor.Time).Abs() / time.Second),
		locator: locator{e.Source, e.Line},
		Time:    e.Time.In(model.China).Format("2006-01-02 15:04:05"),
		Amount:  model.FormatCents(e.AmountCents), Kind: e.EffectiveKind(), Merchant: e.Merchant,
	}
}

func (q *queue) lookup(id string) (transactionDetail, bool) {
	q.mu.RLock()
	defer q.mu.RUnlock()
	i, ok := q.byID[id]
	if !ok {
		return transactionDetail{}, false
	}
	e := &q.report.Entries[i]
	candidate := e.Candidate
	if candidate == "" {
		candidate = e.DuplicateOf
	}
	refundReason := "同一对方 · 90 天内唯一原支出"
	if e.OriginalReference != "" {
		refundReason = "按原单号关联"
	}
	duplicateReason := "同额扣款 · 5 分钟内"
	if original, ok := q.byID[candidate]; ok && q.report.Entries[original].Source == e.Source {
		duplicateReason = "缺少单号 · 流水信息相同"
	}
	d := transactionDetail{MerchantRole: q.merchants.Role(e), Pair: copyPair(e), Note: e.Note, Tags: e.Tags, Locked: e.Locked(), Auto: e.Auto, Revision: q.revision, Account: e.Account, AccountLabel: e.AccountLabel, Reference: e.Reference,
		Merchant: e.Merchant, Description: e.Description, Candidate: q.linked(e, candidate, duplicateReason), RefundOf: q.linked(e, e.RefundOf, refundReason),
		MerchantReference: e.MerchantReference, OriginalReference: e.OriginalReference, Statement: e.Statement, Venue: e.Venue,
		InitialCategory: e.InitialCategory, InitialKind: e.Kind, RuleLabel: e.RuleLabel}
	if e.Pair != nil {
		d.PairedWith = q.linked(e, e.Pair.Peer, "已确认商户抵消")
		for _, id := range e.Pair.Payments {
			if id != e.Fingerprint && id != e.Pair.Peer {
				d.GroupPayments = append(d.GroupPayments, q.linked(e, id, "同组付款"))
			}
		}
	}
	if e.OriginalKind != "" {
		d.InitialKind = e.OriginalKind
	}
	if e.RefundedCents != 0 {
		d.Refunded = model.FormatCents(e.RefundedCents)
	}
	// An original can have thousands of copies. Bound the detail response.
	ids := q.related[e.Fingerprint]
	// Ambiguous refunds remain unlinked. Show up to three recent, eligible
	// payments without falling back from an explicit but unknown order ID.
	if e.EffectiveKind() == model.Refund && e.RefundOf == "" && e.OriginalReference == "" && e.Merchant != "" {
		cutoff := e.Time.AddDate(0, 0, -90)
		for j := i - 1; j >= 0 && len(d.RefundHints) < 3; j-- {
			other := &q.report.Entries[j]
			if other.Time.Before(cutoff) {
				break
			}
			if other.Source != e.Source || other.AccountLabel != e.AccountLabel || other.Platform != e.Platform || other.Merchant != e.Merchant || other.Excluded() ||
				other.EffectiveKind() != model.Expense || other.AmountCents-other.RefundedCents < e.AmountCents ||
				(e.CardTail != "" && other.CardTail != "" && e.CardTail != other.CardTail) {
				continue
			}
			d.RefundHints = append(d.RefundHints, q.linked(e, other.Fingerprint, "同一对方 · 可能的原支出"))
		}
	}
	d.RelatedCount = len(ids)
	for n := len(ids) - 1; n >= max(0, len(ids)-3); n-- {
		other := &q.report.Entries[ids[n]]
		relation := "疑似重复记录"
		if other.RefundOf == e.Fingerprint {
			relation = "关联退款"
		}
		d.Related = append(d.Related, q.linked(e, other.Fingerprint, relation))
	}
	return d, true
}
