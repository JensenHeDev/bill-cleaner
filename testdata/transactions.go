package testdata

import (
	"strconv"
	"time"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

// Expense constructs an unnormalized statement row for reconciliation cases.
func Expense(source model.Source, ref string, seconds int, cents int64) model.Transaction {
	return model.Transaction{Source: source, Merchant: "合成餐厅", Reference: ref, Time: time.Date(2026, 1, 1, 0, 0, seconds, 0, model.China), AmountCents: cents, Kind: model.Expense}
}

// Pairs makes wallet debits and corresponding bank rows. Dense puts every
// transaction in the same amount and time bucket to stress ambiguity handling.
func Pairs(count int, dense bool) []model.Transaction {
	rows := make([]model.Transaction, count*2)
	for i := range count {
		ref := strconv.Itoa(i)
		cents, seconds := int64(i%5000+1), i*2
		if dense {
			cents, seconds = 1000, 0
		}
		rows[2*i] = Expense(model.WeChat, "W"+ref, seconds, cents)
		rows[2*i+1] = Expense(model.Bank, "B"+ref, seconds+1, cents)
	}
	return rows
}

// ExportRow exercises delimiters, quoting and timestamp conversion.
func ExportRow() model.Transaction {
	return model.Transaction{
		Time:   time.Date(2025, 2, 1, 16, 0, 1, 0, time.UTC),
		Source: model.WeChat, Kind: model.Expense, Category: model.Dining, AmountCents: 101,
		Merchant: "合成商户,示例", Description: "合成商品\"甲\"\n第二行", Account: "测试账户",
		Reference: "SYN-A", OriginalReference: "SYN-B", Line: 3, Confidence: 93,
	}
}
