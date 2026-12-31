package parser

import (
	"errors"
	"io"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/testdata"
)

func load(t *testing.T, name string) []model.Transaction {
	t.Helper()
	var txs []model.Transaction
	err := ParseFile(filepath.Join("../../testdata", name), func(tx model.Transaction) error {
		if err := tx.Validate(); err != nil || len(tx.Fingerprint) != 64 {
			t.Fatalf("invalid normalized row %d: %v", tx.Line, err)
		}
		txs = append(txs, tx)
		return nil
	})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return txs
}

func TestFormats(t *testing.T) {
	for _, pair := range [][2]string{{"wechat.csv", "wechat.xlsx"}, {"alipay.csv", "alipay_mixed.csv"}, {"bank.csv", "bank.xlsx"}} {
		left, right := load(t, pair[0]), load(t, pair[1])
		for j, rows := range [][]model.Transaction{left, right} {
			for i := range rows {
				if rows[i].Statement != fileStem(pair[j]) {
					t.Fatal("missing statement label")
				}
				rows[i].Statement = "" // Variant filenames differ, transaction data and IDs must agree.
			}
		}
		if !reflect.DeepEqual(left, right) {
			t.Errorf("formats differ: %v", pair)
		}
	}
	w := load(t, "wechat.csv")
	if len(w) != 3 || w[0].Source != model.WeChat || w[0].Line != 4 || w[0].Reference != "W001" || w[0].Kind != model.Expense || w[0].AmountCents != 2500 || w[1].Kind != model.Refund || w[1].OriginalReference != "W001" || w[1].AmountCents != 500 || w[2].Kind != model.Transfer {
		t.Fatal("unexpected wallet records")
	}
	a := load(t, "alipay.csv")
	if len(a) != 2 || a[0].Source != model.Alipay || a[0].Merchant != "合成商城" || !strings.Contains(a[0].Description, "文具, 纸张") || a[1].AmountCents != 123456 || a[1].Kind != model.Income {
		t.Fatal("unexpected GBK records")
	}
	b := load(t, "bank.xlsx")
	if len(b) != 2 || b[0].Source != model.Bank || b[0].Kind != model.Expense || b[1].AmountCents != 7700 || b[0].Time.Sub(w[0].Time) != time.Minute {
		t.Fatal("unexpected bank records")
	}
}

func TestBankColumns(t *testing.T) {
	parser := GenericBankCSVParser{Columns: Columns{Date: "日期标签", Debit: "借入列", Credit: "贷入列", Merchant: "对端", Description: "内容", Reference: "单据"}}
	input := testdata.CSV([]string{"说明"}, []string{"日期标签", "借入列", "贷入列", "对端", "内容", "单据"}, []string{"2026年1月2日", "1,234.55", "0.00", "模拟甲", "多行\n说明", "SIM-1"}, []string{"2026-2-3", "", "￥5.00", "模拟乙", "", "SIM-2"})
	var txs []model.Transaction
	err := parser.Parse(input, func(tx model.Transaction) error { txs = append(txs, tx); return nil })
	if err != nil || len(txs) != 2 || txs[0].AmountCents != 123455 || txs[0].Kind != model.Expense || txs[0].Description != "多行\n说明" || txs[1].Line != 5 || txs[1].Kind != model.Income || txs[1].Merchant != "模拟乙" || txs[1].Reference != "SIM-2" {
		t.Fatalf("custom mappings: %v", err)
	}
}

func TestInvalidCSV(t *testing.T) {
	header := []string{"交易日期", "金额", "收支"}
	for _, r := range []io.Reader{
		testdata.CSV([]string{"无表头"}), testdata.CSV(header, []string{"2026-02-29", "5", "支出"}),
		testdata.CSV(header, []string{"2026-01-01", "1.009", "支出"}), testdata.CSV(header, []string{"20260101", "-92233720368547758.08", "支出"}),
		testdata.CSV(header, []string{"20260101", "0", "收入"}), testdata.CSV(header, []string{"20260101", "1", "未知"}),
		testdata.CSV(header, []string{"20260101"}), testdata.CSV(header, []string{"\xff"}),
		testdata.CSV([]string{"date", "debit", "credit"}, []string{"20260101", "1.00", "1.00"}),
	} {
		err := (GenericBankCSVParser{}).Parse(r, func(model.Transaction) error { t.Error("unexpected transaction"); return nil })
		if err == nil || strings.Contains(err.Error(), "未知") {
			t.Errorf("missing or unsanitized error: %v", err)
		}
	}
}

func TestEarlyStop(t *testing.T) {
	sentinel := errors.New("stop")
	for _, name := range []string{"wechat.csv", "bank.xlsx"} {
		count := 0
		err := ParseFile(filepath.Join("../../testdata", name), func(model.Transaction) error { count++; return sentinel })
		if !errors.Is(err, sentinel) || count != 1 {
			t.Errorf("%s: expected early stop: %v", name, err)
		}
	}
	for _, name := range []string{"missing.pdf", "missing.xls", "missing.csv"} {
		if err := ParseFile(name, func(model.Transaction) error { return nil }); err == nil {
			t.Fatal("unexpected file success")
		}
	}
}
