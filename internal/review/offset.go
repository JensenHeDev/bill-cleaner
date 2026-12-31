package review

import (
	"sync"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

// Hold at most one immutable interval index. Callers hold q.mu for the
// lifetime of a read. A direction change invalidates it under q.mu.Lock.
type offsetIndex struct {
	mu     sync.Mutex
	lo, hi int
	peers  []int
	count  int
}

func (q *queue) suggestions(lo, hi int, stats *aggregate) ([]int, int) {
	if stats.expense == 0 || stats.income == 0 {
		return nil, 0
	}
	c := &q.offsets
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.peers == nil || lo != c.lo || hi != c.hi {
		c.peers, c.count = q.merchants.OffsetPeers(q.report.Entries[lo:hi])
		c.lo, c.hi = lo, hi
	}
	return c.peers, c.count
}

const (
	OffsetNear     = "near"
	OffsetParty    = "counterparty"
	OffsetMerchant = "merchant_difference"
)

type offsetHint struct {
	Type         string `json:"type"`
	ExpenseID    string `json:"expense_id"`
	IncomeID     string `json:"income_id"`
	DeltaCents   int64  `json:"delta_cents"`
	Difference   string `json:"difference"`
	AccountLabel string `json:"account_label,omitempty"`
	Badge        string `json:"badge,omitempty"`
	locator
	ID          string         `json:"fingerprint"`
	Time        string         `json:"time"`
	Merchant    string         `json:"merchant"`
	Description string         `json:"description"`
	Kind        model.Kind     `json:"kind"`
	Amount      string         `json:"amount"`
	Category    model.Category `json:"category"`
	Hint        string         `json:"hint"`
}

func (q *queue) hint(i, j, lo int, peers []int) *offsetHint {
	e, peer := &q.report.Entries[i], &q.report.Entries[j]
	pay, in := i, j
	if e.EffectiveKind() == model.Income {
		pay, in = j, i
	}
	expense, income := &q.report.Entries[pay], &q.report.Entries[in]
	delta := income.AmountCents - expense.AmountCents
	diff := model.FormatCents(delta)
	if delta > 0 {
		diff = "+" + diff
	}
	typ := OffsetParty
	hint := "同一交易对方有转入和转出，请核实是否为互转。"
	if engine.NearOffset(e, peer) {
		typ = OffsetNear
		hint = "14 天内有同额收支（相差不超过 1 分），可能是垫付收回或互转。"
	} else if q.merchantCandidate(pay, in, lo, peers) {
		typ = OffsetMerchant
		hint = "立减金/商户差额候选。72 小时内净入账略低，按约 0.38% 至 0.6% 手续费估算。确认后只计手续费。"
		if delta > 0 {
			hint = "立减金/商户差额候选。72 小时内入账略高，补贴上限为付款的 5% 且不超过 20 元。确认后只计优惠净收益。"
		}
	}
	return &offsetHint{
		Type: typ, ExpenseID: expense.Fingerprint, IncomeID: income.Fingerprint, DeltaCents: delta, Difference: diff, AccountLabel: peer.AccountLabel,
		locator: locator{peer.Source, peer.Line}, ID: peer.Fingerprint, Badge: q.badge(peer),
		Time:     peer.Time.In(model.China).Format("2006-01-02 15:04:05"),
		Merchant: peer.Merchant, Description: peer.Description, Kind: peer.EffectiveKind(),
		Category: peer.Category, Amount: model.FormatCents(peer.AmountCents), Hint: hint,
	}
}
