package engine

import (
	"errors"
	"iter"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

const merchantWindow = 72 * time.Hour

// MerchantAliases is kept outside the report and never feeds the automatic
// transfer list. A nil or empty set disables merchant suggestions.
type MerchantAliases struct {
	names      map[string]bool
	conditions map[string]string
}

func NewMerchantAliases(names []string) (MerchantAliases, error) {
	m := MerchantAliases{names: make(map[string]bool), conditions: make(map[string]string)}
	for _, raw := range names {
		s, condition, qualified := strings.Cut(strings.ToLower(strings.TrimSpace(raw)), "|")
		s = strings.TrimSpace(s)
		if qualified {
			word, mark, ok := strings.Cut(condition, "|")
			word, mark = strings.TrimSpace(word), strings.TrimSpace(mark)
			if !ok || word == "" || !namedParty(mark) || utf8.RuneCountInString(mark) > 64 || strings.Contains(mark, "|") || utf8.RuneCountInString(mark) < 2 || utf8.RuneCountInString(condition) > 96 || strings.IndexFunc(condition, unicode.IsControl) >= 0 {
				return MerchantAliases{}, errors.New("invalid settlement condition")
			}
			condition = word + "|" + mark
		}
		if m.names[s] && m.conditions[s] != condition {
			return MerchantAliases{}, errors.New("conflicting settlement conditions")
		}
		if qualified {
			m.conditions[s] = condition
		}
		if !namedParty(s) || !utf8.ValidString(s) || utf8.RuneCountInString(s) > 64 || strings.IndexFunc(s, unicode.IsControl) >= 0 {
			return MerchantAliases{}, errors.New("invalid merchant alias")
		}
		m.names[s] = true
	}
	if len(m.names) > 256 {
		return MerchantAliases{}, errors.New("too many merchant aliases")
	}
	return m, nil
}

func (m MerchantAliases) Enabled() bool { return len(m.names) != 0 }

func namedParty(name string) bool {
	switch name {
	case "微信", "零钱", "微信零钱", "微信钱包", "支付宝余额", "支付宝钱包", "余额", "钱包", "银行", "商户号", "收款主体", "收单方", "付款", "入账", "手续费", "成功", "银联商务", "商户", "商家", "收款码", "商户结算", "商户提现", "商家提现", "提现", "结算", "转账", "-", "/":
		return false
	}
	return counterparty(name) && !slices.Contains(settlements, name) && !slices.Contains(settlementMemo, name)
}

var settlements = strings.Fields("商户结算 商家结算 商户清算 收单结算 收单清算 收款码结算 经营收款结算 商户收款结算 商家收款结算 商户提现 商家提现 收款码提现 经营收款提现 商户收款提现 商家收款提现 商户余额提现 商家余额提现 收款码到账 商户款入账 商户入账")
var walletWithdrawals = strings.Fields("零钱 余额 钱包 储蓄卡 信用卡 银行卡")
var settlementMemo = strings.Fields("结算 清算 提现 收单 收款 入账 到账")
var notSettlement = strings.Fields("工资 薪资 薪酬 薪水 薪金 代发 奖金 报销 退款 退货 退回 退费 退还 退单 冲正 撤销 还款 退税 赔付 失败 取消 转账 转帐 红包 好友汇款 refund salary payroll")

// Keep both sides of identifiable settlements available for review. Generic
// wallet cash-outs still use the ordinary internal transfer rule.
func merchantReceipt(t model.Transaction) bool {
	if t.Kind != model.Income && t.Kind != model.Expense {
		return false
	}
	if containsAny(transferSpaces.Replace(t.Merchant+" "+t.Description), settlements) {
		return true
	}
	desc := transferSpaces.Replace(t.Description)
	if strings.Contains(desc, "提现") && (strings.Contains(desc, "商户号：") ||
		(!containsAny(desc, walletWithdrawals) && SettlementParty(t.Merchant, t.Description) != t.Merchant)) {
		return true
	}
	for _, word := range []string{"提现到账", "提现入账", "提现成功", "提现"} {
		if desc == word {
			return namedParty(t.Merchant) && !strings.HasSuffix(t.Merchant, "银行")
		}
		// Some banks put the acquiring channel in merchant and the
		// attributed business in the memo, e.g. "店名 · 提现到账".
		if name, ok := strings.CutSuffix(desc, word); ok {
			name = strings.Trim(name, " ·-:：")
			if namedParty(name) && !strings.HasSuffix(name, "银行") && !containsAny(name, walletWithdrawals) {
				return true
			}
		}
	}
	return false
}

// Accept a full name, including one explicitly attributed in a settlement
// memo. Arbitrary substrings such as "甲店" within "甲店分店" do not suffice.
func merchantNames(e *Entry) iter.Seq[string] {
	return func(yield func(string) bool) {
		party := SettlementParty(e.Merchant, e.Description)
		if !yield(party) || party != e.Merchant || !yield(e.Venue) || !settlementChannel(e.Merchant) || !containsAny(e.Description, settlementMemo) || (e.Kind != model.Income && !withdrawal(e)) {
			return
		}
		for _, part := range strings.FieldsFunc(strings.ToLower(e.Description), func(r rune) bool {
			return unicode.IsSpace(r) || strings.ContainsRune("·,，;；:：/()（）【】[]-", r)
		}) {
			if !yield(part) {
				return
			}
			for _, suffix := range [...]string{"结算入账", "结算款", "结算", "提现到账", "提现入账", "提现成功", "提现", "收款到账"} {
				if key, ok := strings.CutSuffix(part, suffix); ok && !yield(key) {
					return
				}
			}
		}
	}
}

func (m MerchantAliases) alias(e *Entry) string {
	for name := range merchantNames(e) {
		if key := strings.ToLower(name); m.names[key] {
			return key
		}
	}
	return ""
}

func (m MerchantAliases) evidence(e *Entry) (string, bool) {
	if !m.Enabled() || !eligibleSettlement(e) {
		return "", false
	}
	key := m.alias(e)
	// A qualified rule only goes through the group matcher. Never let the
	// older amount index fall back to a less restrictive anonymous receipt.
	if key != "" {
		return key, m.conditions[key] == ""
	}
	return "", e.Kind == model.Income && anonymousSettlement(e)
}

// Role is a review hint only. An anonymous settlement still needs a
// configured payment to be proposed as a pair.
func (m MerchantAliases) Role(e *Entry) string {
	if key, ok := m.evidence(e); ok && key != "" {
		if e.Kind == model.Expense {
			return model.PairPayment
		}
		return model.PairReceipt
	}
	return ""
}

// Round the fee once, to the nearest cent. Split the product so even
// MaxInt64 cents can be processed without overflowing the intermediate.
func roundedFee(cents, bp int64) int64 {
	return cents/10000*bp + (cents%10000*bp+5000)/10000
}

func merchantBounds(cents int64, bonus bool) (int64, int64) {
	if bonus {
		// At most 5% of the payment and at most CNY 20. Leave zero and
		// one-cent differences to the existing 14-day rule.
		maxGain := min(cents/20, 2000, math.MaxInt64-cents)
		return cents, cents + maxGain
	}
	return cents - roundedFee(cents, 60), cents - roundedFee(cents, 38)
}

func validAmounts(payment, receipt int64) bool {
	if payment <= 0 || receipt <= 0 {
		return false
	}
	gap := receipt - payment
	if gap >= -1 && gap <= 1 {
		return false
	}
	lo, hi := merchantBounds(payment, gap > 0)
	return lo <= receipt && receipt <= hi
}

// Matches checks the evidence again at commit, independent of the cached
// suggestion. Payments and receipts can belong to different accounts.
func (m MerchantAliases) Matches(payment, receipt *Entry) bool {
	gap := receipt.Time.Sub(payment.Time)
	if payment.Kind != model.Expense || receipt.Kind != model.Income || (withdrawal(payment) && receipt.Source != model.Bank) || !compatibleBusiness(payment, receipt) || gap < 0 || gap > merchantWindow || !validAmounts(payment.AmountCents, receipt.AmountCents) {
		return false
	}
	p, ok := m.evidence(payment)
	if !ok {
		return false
	}
	r, ok := m.evidence(receipt)
	return ok && (r == "" || p == r)
}
