package parser

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/testdata"
)

const syntheticCard = "合成信用卡账单\n" +
	"250228 250301 0007网上消费 模拟平台，合成餐馆18.75/CNY-18.75/CNY\n" +
	"250301 250302 0007网上消费 合成商店（测试\n）\n9.60/CNY-9.60/CNY\n" +
	"250302 250302 0007网上消费 English Demo Shop\n分店\n1,012.30/CNY -1,012.30/CNY\n" +
	"2503032503030007网上消费匿名店4.01/CNY−4.01/CNY\n" +
	"第 2 页\n交易日 记账日 卡号后四位 交易类型 交易金额 入账金额\n" +
	"250304 250305 0007消费退款 合成商店 3.09 / CNY +3.09 / CNY\n"

func TestCardStatement(t *testing.T) {
	for _, data := range [][]byte{[]byte(syntheticCard), wideText("\ufeff"+syntheticCard, binary.LittleEndian), []byte("\ufeff" + strings.ReplaceAll(syntheticCard, "\n", "\r\n"))} {
		var rows []model.Transaction
		err := ParseUpload(".txt", bytes.NewReader(data), func(tx model.Transaction) error { rows = append(rows, tx); return nil })
		if err != nil || len(rows) != 5 {
			t.Fatal(len(rows), err)
		}
		for i, want := range []struct {
			date, merchant string
			cents          int64
			kind           model.Kind
			line           int
		}{
			{"20250228", "模拟平台，合成餐馆", 1875, model.Expense, 2},
			{"20250301", "合成商店（测试）", 960, model.Expense, 3},
			{"20250302", "English Demo Shop分店", 101230, model.Expense, 6},
			{"20250303", "匿名店", 401, model.Expense, 9},
			{"20250304", "合成商店", 309, model.Refund, 12},
		} {
			got := rows[i]
			if got.Time.Format("20060102") != want.date || got.Merchant != want.merchant || got.AmountCents != want.cents || got.Kind != want.kind || got.Line != want.line || got.Source != model.Bank || got.Account != "尾号 0007" || got.Reference != "" || got.Validate() != nil {
				t.Fatalf("unexpected card record %d", i)
			}
		}
	}
	stop := errors.New("stop")
	err := ParseUpload("", strings.NewReader(syntheticCard), func(model.Transaction) error { return stop })
	if !errors.Is(err, stop) {
		t.Fatal("callback error lost")
	}
}

func TestCardStatementTables(t *testing.T) {
	var xml strings.Builder
	for _, cells := range [][]string{
		{"交易日", "记账日", "卡号后四位", "交易类型", "交易说明", "交易金额", "入账金额"},
		{"250401", "250402", "0007", "网上消费", "合成商店", "7.89/CNY", "-7.89/CNY"},
		{"250402", "250402", "0007", "网上消费", "合成"},
		{"", "", "", "", "商店", "7.89/CNY", "-7.89/CNY"},
	} {
		xml.WriteString("<row>")
		for _, s := range cells {
			fmt.Fprintf(&xml, "<c t=\"inlineStr\"><is><t>%s</t></is></c>", s)
		}
		xml.WriteString("</row>")
	}
	for _, data := range [][]byte{
		testdata.Workbook(xml.String(), "", ""),
		[]byte("交易日,记账日,卡号后四位,交易类型,交易说明,交易金额,入账金额\n250401,250402,0007,网上消费,合成商店,7.89/CNY,-7.89/CNY\n250402,250402,0007,网上消费,合成商店,7.89/CNY,-7.89/CNY\n"),
	} {
		count := 0
		err := ParseUpload("", bytes.NewReader(data), func(tx model.Transaction) error {
			count++
			if tx.Time.Day() != count || tx.AmountCents != 789 || tx.Merchant != "合成商店" {
				t.Fatal("unexpected spreadsheet card data")
			}
			return nil
		})
		if err != nil || count != 2 {
			t.Fatal("table", count, err)
		}
	}
}

func TestCardStatementRejectsPartialOrAmbiguous(t *testing.T) {
	const start = "250505 250506 0007网上消费 PRIVATE"
	for i, s := range []string{
		start, start + "5.50/CNY", start + "5.50/CNY-5.51/CNY", start + "5.50/USD-5.50/CNY",
		start + "5.50/CNY-5.50/USD", start + "0.00/CNY-0.00/CNY", start + "\n" + start + "4.00/CNY-4.00/CNY",
		start + "5.50/CNY5.50/CNY", start + "5.50/CNY-5.50/CNY\n" + start,
		"250229 250301 0007网上消费 PRIVATE4.00/CNY-4.00/CNY",
		"250301 250230 0007网上消费 PRIVATE4.00/CNY-4.00/CNY",
	} {
		err := ParseUpload("", strings.NewReader(s), func(model.Transaction) error { return nil })
		var row *CardRowError
		if err == nil || (!errors.As(err, &row) && !errors.Is(err, ErrCurrency)) || strings.Contains(err.Error(), "PRIVATE") || strings.Contains(err.Error(), "0007") {
			t.Fatalf("case %d: expected private error", i)
		}
	}
}

func TestCardStatementInstallmentWithoutSuffix(t *testing.T) {
	input := "250315 250315 跨行商户分期 本期分期本金 第2/12期 100.00/CNY -100.00/CNY\n"
	var got []model.Transaction
	if err := ParseUpload("", strings.NewReader(input), func(tx model.Transaction) error {
		got = append(got, tx)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].AmountCents != 10000 || got[0].Kind != model.Expense || got[0].Description != "跨行商户分期" {
		t.Fatalf("unexpected installment tx: %+v", got)
	}
}
