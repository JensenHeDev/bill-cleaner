package parser

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

// Agricultural Bank credit-card statements can lose all column boundaries
// when copied from a PDF. Keep the six-digit dates specific to this layout:
// they are not Excel serial numbers or times of day.
var (
	cardPrefix   = regexp.MustCompile("^([0-9]{6})[ \t]*([0-9]{6})[ \t]*(?:([0-9]{4})[ \t]*)?([^0-9 \t].*)$")
	cardType     = regexp.MustCompile("^(网上消费退货|网上消费退款|网上消费|网络消费|线上消费|消费退货|消费退款|消费撤销|快捷支付|网上支付|跨行还款|自动还款|信用卡还款|跨行商户分期|分期本金|分期手续费|分期|手续费|利息|年费|还款|退货|退款|消费|取现|转账)")
	cardMoney    = regexp.MustCompile("([+-]?[0-9][0-9,]*[.][0-9]{2})[ \t]*/[ \t]*([A-Za-z]{3})[ \t]*([+-]?)[ \t]*([0-9][0-9,]*[.][0-9]{2})[ \t]*/[ \t]*([A-Za-z]{3})$")
	cardCurrency = regexp.MustCompile("/[ \t]*[A-Za-z]{3}")
	cardSpaces   = strings.NewReplacer("　", " ", "\u00a0", " ", "\u200b", "", "\r", "", "\n", "", "−", "-", "－", "-", "–", "-", "＋", "+", "／", "/", "．", ".")
)

// CardRowError exposes only a row number, never card or merchant data.
type CardRowError struct{ Line int }

func (e *CardRowError) Error() string {
	return fmt.Sprintf("row %d: check card dates and both CNY amounts", e.Line)
}

type cardRows struct {
	line, fragments int
	date            time.Time
	account, body   string
}

func cardStart(text string) []string {
	m := cardPrefix.FindStringSubmatch(text)
	if m == nil || (!cardType.MatchString(m[4]) && !cardCurrency.MatchString(m[4])) {
		return nil
	}
	return m
}

func (t *table) recognized() bool { return t.cols != nil || t.card != nil }

func (t *table) finish() error {
	if t.card != nil && t.card.line != 0 {
		return &CardRowError{t.card.line}
	}
	return nil
}

// Run only before a regular table starts, or for the rest of a recognized
// card table. A merchant can wrap over several physical rows before the two
// amount columns. Do not emit a partial row or join two transactions.
func (t *table) consumeCard(row []string, first string, line int) (bool, error) {
	if t.card == nil && (len(first) < 6 || first[0] < '0' || first[0] > '9') {
		return false, nil
	}
	s := strings.TrimSpace(cardSpaces.Replace(strings.Join(row, " ")))
	start := cardStart(s)
	if t.card == nil {
		if start == nil {
			return false, nil
		}
		t.card = &cardRows{}
	}
	c := t.card
	if start != nil {
		if err := t.finish(); err != nil {
			return true, err
		}
		date, err := time.ParseInLocation("20060102", "20"+start[1], model.China)
		if err != nil {
			return true, &CardRowError{line}
		}
		if _, err = time.ParseInLocation("20060102", "20"+start[2], model.China); err != nil {
			return true, &CardRowError{line}
		}
		account := ""
		if start[3] != "" {
			account = "尾号 " + start[3]
		}
		c.line, c.date, c.account, c.body = line, date, account, start[4]
	} else if c.line != 0 {
		if cardPrefix.MatchString(s) || summary(first) {
			return true, &CardRowError{c.line}
		}
		c.fragments++
		if c.fragments > 32 || len(s) > maxTextBytes-len(c.body) {
			return true, errLimit
		}
		c.body += s
	} else {
		if cardCurrency.MatchString(s) || cardPrefix.MatchString(s) {
			return true, &CardRowError{line}
		}
		return true, nil // headings, statement summaries and page numbers
	}
	if len(c.body) > maxTextBytes {
		return true, errLimit
	}
	if !strings.Contains(c.body, "/") {
		return true, nil
	}
	m := cardMoney.FindStringSubmatchIndex(c.body)
	if m == nil {
		if len(cardCurrency.FindAllStringIndex(c.body, 2)) >= 2 {
			return true, &CardRowError{c.line}
		}
		return true, nil
	}
	field := func(i int) string { return c.body[m[2*i]:m[2*i+1]] }
	if !strings.EqualFold(field(2), "CNY") || !strings.EqualFold(field(5), "CNY") {
		return true, ErrCurrency
	}
	posted, err := model.ParseCents(field(4))
	if err != nil || posted <= 0 {
		return true, &CardRowError{c.line}
	}
	original, err := model.ParseCents(field(1))
	if err != nil || (original != posted && original != -posted) {
		return true, &CardRowError{c.line}
	}
	label := strings.TrimSpace(c.body[:m[0]])
	if label == "" || cardCurrency.MatchString(label) {
		return true, &CardRowError{c.line}
	}
	typ := cardType.FindString(label)
	if typ == "" {
		typ, _, _ = strings.Cut(label, " ")
	}
	merchant := strings.TrimSpace(strings.TrimPrefix(label, typ))
	kind := model.Income
	if field(3) == "-" {
		kind = model.Expense
	} else if strings.Contains(typ, "退") || strings.Contains(typ, "撤销") {
		kind = model.Refund
	} else if strings.Contains(typ, "还款") {
		kind = model.Transfer
	} else if field(3) == "" && strings.Contains(typ, "消费") {
		return true, &CardRowError{c.line}
	}
	tx := model.Transaction{Source: model.Bank, Time: c.date, Line: c.line, Account: t.bankAccount("", c.account, ""), Description: typ, Merchant: merchant, Kind: kind, AmountCents: posted, Statement: t.statementLabel()}
	tx.AccountLabel = t.accountLabel("")
	tx.CardTail = accountTail(tx.Account)
	if err := tx.Normalize(); err != nil {
		return true, &CardRowError{c.line}
	}
	*c = cardRows{}
	return true, t.emit(tx)
}
