package parser

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/testdata"
)

func TestAccountLabelSources(t *testing.T) {
	for _, name := range []string{"普通账单.csv", "主号-流水.csv", "[目录]/明细.csv", "[甲][乙].csv", "[2026-01].xlsx", "[ ].csv", "[主号.csv", "[C:目录].txt"} {
		if AccountLabelFromFilename(name) != "" {
			t.Fatal("guessed label", name)
		}
	}
	var rows []model.Transaction
	emit := func(tx model.Transaction) error { rows = append(rows, tx); return nil }
	if err := ParseUpload("C:\\[隐藏目录]\\账单[主号].csv", strings.NewReader(testdata.LabelCSV), emit); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatal(len(rows))
	}
	for i, want := range []model.Source{model.WeChat, model.Alipay, model.Bank} {
		tx := rows[i]
		data, _ := json.Marshal(tx)
		if tx.Source != want || tx.AccountLabel != "主号" || tx.Account != "合成卡(0012)" || tx.CardTail != "0012" || bytes.Contains(data, []byte("隐藏目录")) {
			t.Fatal("lost provenance or path disclosed")
		}
	}
	path := filepath.Join(t.TempDir(), "[副号]流水.csv")
	if err := os.WriteFile(path, []byte(testdata.LabelCSV), 0600); err != nil {
		t.Fatal(err)
	}
	if err := ParseFile(path, emit); err != nil || len(rows) != 6 || rows[3].AccountLabel != "副号" || rows[3].Fingerprint == rows[0].Fingerprint {
		t.Fatal("file import", err)
	}
	if err := ParseUploadWithLabel(path, "手填", strings.NewReader(testdata.LabelCSV), emit); err != nil || rows[6].AccountLabel != "手填" {
		t.Fatal("override", err)
	}
	if ParseUploadWithLabel(path, "dir/a", strings.NewReader(testdata.LabelCSV), emit) == nil {
		t.Fatal("accepted path")
	}
}

func TestMerchantBusinessIDIsNotAnOrder(t *testing.T) {
	var rows []model.Transaction
	err := ParseUpload("合成.csv", strings.NewReader(testdata.BusinessIDCSV), func(tx model.Transaction) error { rows = append(rows, tx); return nil })
	if err != nil || len(rows) != 2 || rows[0].MerchantReference != "ORDER01" || rows[1].MerchantReference != "ORDER02" {
		t.Fatal("merchant order was lost", err)
	}
	for _, row := range rows {
		if !strings.Contains(row.Description, "商户号：M001") || !strings.Contains(row.Description, testdata.MerchantAlias) {
			t.Fatal("merchant evidence missing")
		}
	}
}

func TestLabelArchiveAndCard(t *testing.T) {
	card := "合成银行 尾号 0001\n250228 250301 0007网上消费 合成餐馆18.75/CNY-18.75/CNY\n"
	data := zipData(t, "[目录]/[内层]明细.txt", card, "无标签.csv", testdata.LabelCSV, "[文件]清单.json", `[{"account_label":"行标签","time":"2026-01-01","amount":12}]`)
	var rows []model.Transaction
	err := ParseUpload("[外层]合集.zip", bytes.NewReader(data), func(tx model.Transaction) error { rows = append(rows, tx); return nil })
	if err != nil || len(rows) != 5 || rows[0].AccountLabel != "内层" || rows[0].CardTail != "0007" || rows[1].AccountLabel != "外层" || rows[4].AccountLabel != "行标签" {
		t.Fatal("wrong label precedence", err)
	}
}
