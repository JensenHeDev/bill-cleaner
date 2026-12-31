package engine

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

// Version 1 reports predate the expanded transfer rules. Reopening one must
// preserve its original matching graph and any saved review decisions.
var originalTransferActions = strings.Fields("信用卡还款 还信用卡 信用卡自动还款 提现 理财转入 理财转出 理财申购 理财赎回 余额宝转入 余额宝转出 零钱通转入 零钱通转出 账户互转 本人转账")

func matchesTransferKind(t model.Transaction, kind model.Kind) bool {
	transferred := kind == model.Transfer
	if internalTransfer(t) == transferred || (transferred && merchantReceipt(t) && containsAny(transferSpaces.Replace(t.Merchant+t.Description), transferActions)) {
		return true
	}
	// Only expense/income conversions can differ between the rule sets.
	return (t.Kind == model.Expense || t.Kind == model.Income) &&
		containsAny(strings.ReplaceAll(t.Merchant+t.Description, " ", ""), originalTransferActions) == transferred
}

// Validate rebuilds the identity, matches and refund totals from the source
// fields, without needing the user's rules. Confirmations and categories can
// be edited, but must never be able to hide extra rows during export.
func (r Report) Validate() error {
	if r.Version != 1 || r.Repeated < 0 || r.Entries == nil {
		return errors.New("invalid clean report")
	}
	expected := make([]Entry, len(r.Entries))
	hasReference := false
	for i := range r.Entries {
		e := &r.Entries[i]
		if e.InitialCategory != "" && !e.InitialCategory.Valid() {
			return fmt.Errorf("entry %d: invalid initial category", i+1)
		}
		if e.KeepDuplicate && (e.DuplicateOf == "" || !e.Confirmed) {
			return fmt.Errorf("entry %d: invalid duplicate correction", i+1)
		}
		if e.ReviewKind != "" && (!e.ReviewKind.Valid() || e.Excluded()) {
			return fmt.Errorf("entry %d: invalid review kind", i+1)
		}
		t := e.Transaction
		if err := t.Validate(); err != nil {
			return fmt.Errorf("entry %d: %w", i+1, err)
		}
		if e.OriginalKind != "" {
			if e.Kind != model.Transfer || (e.OriginalKind != model.Expense && e.OriginalKind != model.Income) {
				return fmt.Errorf("entry %d: invalid original kind", i+1)
			}
			t.Kind = e.OriginalKind
		}
		if err := t.Normalize(); err != nil {
			return fmt.Errorf("entry %d: %w", i+1, err)
		}
		if !matchesTransferKind(t, e.Kind) {
			return fmt.Errorf("entry %d: inconsistent transfer kind", i+1)
		}
		t.Kind = e.Kind
		expected[i].Transaction = t
		hasReference = hasReference || t.Reference != ""
		if i > 0 && compareRows(&expected[i-1], &expected[i]) > 0 {
			return errors.New("report entries are not in canonical order")
		}
	}
	if r.Repeated > 0 && !hasReference {
		return errors.New("repeated count without a referenced entry")
	}
	expected = reconcile(expected)
	if len(expected) != len(r.Entries) {
		return errors.New("repeated reference in report")
	}
	for i := range expected {
		want, got := &expected[i], &r.Entries[i]
		if got.Transaction != want.Transaction || !slices.Equal(got.Reasons, want.Reasons) ||
			got.Candidate != want.Candidate || got.DuplicateOf != want.DuplicateOf ||
			got.RefundOf != want.RefundOf || got.RefundedCents != want.RefundedCents ||
			(got.Confirmed && len(got.Reasons) == 0) {
			return fmt.Errorf("entry %d: inconsistent identity, review reason or match", i+1)
		}
	}
	_, err := r.Summary()
	return err
}

// Summary counts all pending reviews, even for excluded bank duplicates.
// Amounts cover only exported rows. Gross expenses are never overwritten.
type Summary struct {
	Adjustments     int   `json:"adjustments,omitempty"`
	BenefitCents    int64 `json:"benefit_cents,omitempty"`
	FeeCents        int64 `json:"fee_cents,omitempty"`
	Input           int   `json:"input"`
	Repeated        int   `json:"repeated"`
	Duplicates      int   `json:"duplicates"`
	Exported        int   `json:"exported"`
	Pending         int   `json:"pending"`
	MatchedRefunds  int   `json:"matched_refunds"`
	ExpenseCents    int64 `json:"expense_cents"`
	RefundCents     int64 `json:"refund_cents"`
	NetExpenseCents int64 `json:"net_expense_cents"`
	IncomeCents     int64 `json:"income_cents"`
	TransferCents   int64 `json:"transfer_cents"`
}

func (r Report) Summary() (Summary, error) {
	if r.Repeated < 0 || r.Repeated > math.MaxInt-len(r.Entries) {
		return Summary{}, errors.New("invalid input count")
	}
	s := Summary{Input: len(r.Entries) + r.Repeated, Repeated: r.Repeated}
	hasPairs := false
	for i := range r.Entries {
		e := &r.Entries[i]
		hasPairs = hasPairs || e.Pair != nil
		if e.Pending() {
			s.Pending++
		}
		if e.Excluded() {
			s.Duplicates++
			continue
		}
		s.Exported++
		var total *int64
		switch e.EffectiveKind() {
		case model.Expense:
			total = &s.ExpenseCents
		case model.Refund:
			total = &s.RefundCents
			if e.RefundOf != "" {
				s.MatchedRefunds++
			}
		case model.Transfer:
			total = &s.TransferCents
		case model.Income:
			total = &s.IncomeCents
		default:
			return Summary{}, errors.New("invalid kind")
		}
		if e.AmountCents <= 0 || *total > math.MaxInt64-e.AmountCents {
			return Summary{}, errors.New("invalid amount or total exceeds int64 cents")
		}
		*total += e.AmountCents
		if err := s.addAdjustment(e.AdjustmentCents()); err != nil {
			return Summary{}, err
		}
	}
	if hasPairs {
		if err := r.validatePairs(); err != nil {
			return Summary{}, err
		}
	}
	s.NetExpenseCents = s.ExpenseCents - s.RefundCents
	return s, nil
}
