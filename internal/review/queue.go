// Package review exposes local transaction analysis, decisions and complete local exports.
package review

import (
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

type queue struct {
	mu         sync.RWMutex
	report     *engine.Report
	save       func([]*engine.Entry) error
	groups     map[merchantGroup]int
	byID       map[string]int
	blocks     []aggregate
	totals     aggregate
	bounds     dateBounds
	revision   int64
	offsets    offsetIndex
	merchants  engine.MerchantAliases
	statements map[string]int
	related    map[string][]int
}

// Project only the source and line of a match. Keep raw accounts private.
type locator struct {
	Source model.Source `json:"source"`
	Line   int          `json:"line"`
}

type item struct {
	MerchantRole string               `json:"merchant_role,omitempty"`
	Pair         *engine.MerchantPair `json:"merchant_pair,omitempty"`
	AccountLabel string               `json:"account_label,omitempty"`
	BaseKind     model.Kind           `json:"base_kind"`
	Note         string               `json:"note,omitempty"`
	Tags         model.Tags           `json:"tags,omitempty"`
	Locked       bool                 `json:"locked,omitempty"`
	Auto         string               `json:"auto,omitempty"`
	locator
	Badge        string          `json:"badge,omitempty"`
	Kept         bool            `json:"kept,omitempty"`
	Difference   string          `json:"difference,omitempty"`
	Gap          int64           `json:"gap_seconds,omitempty"`
	Pending      bool            `json:"pending"`
	Confirmed    bool            `json:"confirmed"`
	SameMerchant int             `json:"same_merchant_count"`
	ID           string          `json:"fingerprint"`
	Time         string          `json:"time"`
	Kind         model.Kind      `json:"kind"`
	Amount       string          `json:"amount"`
	Merchant     string          `json:"merchant"`
	Description  string          `json:"description"`
	Category     model.Category  `json:"category"`
	Confidence   int             `json:"confidence"`
	Reasons      []engine.Reason `json:"reasons"`
	Excluded     bool            `json:"excluded"`
	Candidate    *locator        `json:"candidate,omitempty"`
	RefundOf     *locator        `json:"refund_of,omitempty"`
	Offset       *offsetHint     `json:"offset,omitempty"`
}

const pageSize = 25

type page struct {
	MatchedCount  int                   `json:"matched_count"`
	TotalAmount   string                `json:"total_amount"`
	DateBounds    dateBounds            `json:"date_bounds"`
	PeriodSummary periodSummary         `json:"period_summary"`
	Revision      int64                 `json:"revision"`
	Exported      int                   `json:"exported"`
	Input         int                   `json:"input"`
	Pending       int                   `json:"pending"`
	Confirmed     int                   `json:"confirmed"`
	Counts        map[engine.Reason]int `json:"counts"`
	Categories    []model.Category      `json:"categories"`
	Page          int                   `json:"page"`
	Pages         int                   `json:"pages"`
	Items         []item                `json:"items"`
}

// Fixed-size blocks skip whole ranges even after many confirmations. They
// preserve chronological order without shifting large slices on every save.
const blockSize = 256

// The sum of positive magnitudes across different kinds can exceed int64,
// even though each validated direction fits in int64 cents.
type tally struct {
	n     int
	cents big.Int
}

func (t *tally) add(amount int64, delta int) {
	t.n += delta
	t.cents.Add(&t.cents, big.NewInt(amount*int64(delta)))
}

func (t *tally) merge(other *tally) {
	t.n += other.n
	t.cents.Add(&t.cents, &other.cents)
}

func (t *tally) money() string {
	if t.cents.IsInt64() {
		return model.FormatCents(t.cents.Int64())
	}
	s := t.cents.String()
	return s[:len(s)-2] + "." + s[len(s)-2:]
}

type counts struct{ all, duplicate, low, refund tally }

func (c *counts) adjust(e *engine.Entry, delta int) {
	c.all.add(e.AmountCents, delta)
	for _, reason := range e.ActiveReasons() {
		c.forReason(reason).add(e.AmountCents, delta)
	}
}

func (c *counts) forReason(reason engine.Reason) *tally {
	switch reason {
	case engine.Duplicate:
		return &c.duplicate
	case engine.LowConfidence:
		return &c.low
	case engine.RefundPair:
		return &c.refund
	default:
		return &c.all
	}
}

func newQueue(report *engine.Report, save func([]*engine.Entry) error) *queue {
	q := &queue{
		report: report, save: save, revision: time.Now().UnixMicro(),
		groups: make(map[merchantGroup]int),
		byID:   make(map[string]int, len(report.Entries)),
		blocks: make([]aggregate, (len(report.Entries)+blockSize-1)/blockSize),
	}
	q.statements = map[string]int{}
	q.related = map[string][]int{}
	for i := range report.Entries {
		e := &report.Entries[i]
		q.byID[e.Fingerprint] = i
		q.adjust(i, e, 1)
		if key := statementKey(e); key != "" && q.statements[key] == 0 {
			q.statements[key] = len(q.statements) + 1
		}
		for _, id := range []string{e.Candidate, e.RefundOf} {
			if id != "" {
				q.related[id] = append(q.related[id], i)
			}
		}
	}
	q.refreshBounds()
	return q
}

func statementKey(e *engine.Entry) string {
	if e.Statement != "" {
		return "f:" + e.Statement
	}
	if e.Source == model.Bank && e.Account != "" {
		return "a:" + e.Account
	}
	return ""
}

var legacyTail = regexp.MustCompile(`([0-9]{4})[)）]?$`)

func (q *queue) badge(e *engine.Entry) string {
	parts := []string{}
	if e.AccountLabel != "" {
		parts = append(parts, e.AccountLabel)
	}
	if e.Platform != "" {
		parts = append(parts, e.Platform)
	}
	tail := e.CardTail
	if tail == "" && !strings.HasPrefix(e.Account, model.FileAccountPrefix) {
		if m := legacyTail.FindStringSubmatch(e.Account); m != nil {
			tail = m[1]
		}
	}
	if tail != "" {
		parts = append(parts, "尾号 "+tail)
	}
	if n := q.statements[statementKey(e)]; n != 0 {
		parts = append(parts, "账单 "+strconv.Itoa(n))
	}
	return strings.Join(parts, " · ")
}

func (q *queue) locate(id string) *locator {
	if i, ok := q.byID[id]; ok {
		e := &q.report.Entries[i]
		return &locator{Source: e.Source, Line: e.Line}
	}
	return nil
}

func (q *queue) list(reason engine.Reason, number int) page {
	return q.query(reviewFilter{reason: reason, page: number}, dateRange{})
}

func (q *queue) adjust(i int, e *engine.Entry, delta int) {
	q.blocks[i/blockSize].adjust(e, delta)
	q.totals.adjust(e, delta)
	if key, ok := groupFor(e); ok {
		q.groups[key] += delta
		if q.groups[key] == 0 {
			delete(q.groups, key)
		}
	}
}

func (q *queue) project(i int) item {
	e := &q.report.Entries[i]
	group, _ := groupFor(e)
	return item{
		BaseKind: e.Kind, AccountLabel: e.AccountLabel, MerchantRole: q.merchants.Role(e), Pair: copyPair(e),
		Note: e.Note, Tags: e.Tags, Locked: e.Locked(), Auto: e.Auto,
		locator: locator{e.Source, e.Line}, ID: e.Fingerprint,
		Time: e.Time.In(model.China).Format("2006-01-02 15:04:05"),
		Kind: e.EffectiveKind(), Amount: model.FormatCents(e.AmountCents),
		Merchant: e.Merchant, Description: e.Description, Category: e.Category,
		Confidence: e.Confidence, Reasons: append([]engine.Reason{}, e.ActiveReasons()...), Excluded: e.Excluded(), Kept: e.KeepDuplicate, Badge: q.badge(e),
		Pending: e.Pending(), Confirmed: e.IsConfirmed(), SameMerchant: q.groups[group],
		Candidate: q.locate(e.Candidate), RefundOf: q.locate(e.RefundOf),
	}
}
