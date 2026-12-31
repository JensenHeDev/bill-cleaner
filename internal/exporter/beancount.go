package exporter

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

// Only validated enum values are used in account names. Bank account labels and
// other free text never become directives or account identifiers.
func accounts(tx model.Transaction) (string, string) {
	asset := "Assets:Bank"
	switch tx.Source {
	case model.WeChat:
		asset = "Assets:WeChat"
	case model.Alipay:
		asset = "Assets:Alipay"
	}
	// Both raw legs already hit the real assets. Clear only their difference
	// against income/expenses, so the adjustment never hits the bank twice.
	switch tx.PairRole {
	case model.PairBenefit:
		return "Assets:Transfers", "Income:MerchantBenefit"
	case model.PairFee:
		return "Assets:Transfers", "Expenses:MerchantFee"
	}
	if tx.Kind == model.Transfer {
		// The input has one leg only. Reconcile its counterpart manually.
		return asset, "Assets:Transfers"
	}
	name := string(tx.Category)
	name = strings.ToUpper(name[:1]) + name[1:]
	if tx.Kind == model.Income {
		return asset, "Income:" + name
	}
	return asset, "Expenses:" + name
}

func writeBeancount(w io.Writer, txs []model.Transaction) error {
	if len(txs) == 0 {
		return nil
	}
	first := txs[0].Time
	used := make(map[string]bool)
	for _, tx := range txs {
		if tx.Time.Before(first) {
			first = tx.Time
		}
		asset, counter := accounts(tx)
		used[asset], used[counter] = true, true
	}
	opening := first.In(model.China).Format(time.DateOnly)
	for _, name := range slices.Sorted(maps.Keys(used)) {
		if _, err := fmt.Fprintf(w, "%s open %s CNY\n", opening, name); err != nil {
			return err
		}
	}
	for _, tx := range txs {
		asset, counter := accounts(tx)
		cents := tx.AmountCents
		if tx.Kind == model.Expense || tx.Kind == model.Transfer && tx.PairRole != model.PairReceipt {
			cents = -cents
		}
		_, err := fmt.Fprintf(w,
			"\n%s * \"%s\" \"%s\"\n  transaction_id: \"%s\"\n%s  %s  %s CNY\n  %s  %s CNY\n",
			tx.Time.In(model.China).Format(time.DateOnly), beanText(tx.Merchant),
			beanText(tx.Description), beanText(tx.Fingerprint), beanMetadata(tx),
			asset, model.FormatCents(cents), counter, model.FormatCents(-cents))
		if err != nil {
			return err
		}
	}
	return nil
}

// Account identifiers are metadata only. Escape each free-text value
// before writing a single physical line, including embedded newlines.
func beanMetadata(tx model.Transaction) string {
	var b strings.Builder
	for i, v := range tableRow(tx) {
		if v == "" || i == 5 || i == 6 || i == 11 {
			continue
		}
		fmt.Fprintf(&b, "  bill_%s: \"%s\"\n", tableHeader[i], beanText(v))
	}
	return b.String()
}

var beanEscapes = strings.NewReplacer(`\`, `\\`, `"`, `\"`)

func beanText(s string) string {
	return beanEscapes.Replace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return ' '
		}
		return r
	}, s))
}
