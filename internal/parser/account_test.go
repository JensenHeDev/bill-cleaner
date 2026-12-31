package parser

import (
	"bytes"
	"strings"
	"testing"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/testdata"
)

func TestBankMetadataAndClues(t *testing.T) {
	tableRows := [][]string{
		{"合成银行交易明细"},
		{"卡号：****0012"},
		{"日期", "金额", "交易对方", "摘要", "交易场所", "交易说明", "附言", "流水号", "卡号后四位"},
		{"2026-01-01", "-50", "张三", "无卡支付", "合成餐厅", "无卡支付", "李四代付", "00007", ""},
		{"2026-01-02", "-80", "李四", "消费", "合成小店", "付款", "付款", "00008", "0003"},
	}
	var sheet strings.Builder
	for _, fields := range tableRows {
		sheet.WriteString("<row>")
		for _, s := range fields {
			sheet.WriteString(`<c t="inlineStr"><is><t>` + s + "</t></is></c>")
		}
		sheet.WriteString("</row>")
	}
	book := testdata.Workbook(sheet.String(), "", "")
	for _, got := range [][]model.Transaction{parseOrders(t, testdata.CSV(tableRows...)), parseOrders(t, bytes.NewReader(book))} {
		if len(got) != 2 || got[0].Account != "合成银行 尾号 0012" || got[1].Account != "合成银行 尾号 0003" ||
			got[0].Description != "无卡支付 · 合成餐厅 · 李四代付" || got[0].Merchant != "张三" || got[0].Reference != "00007" ||
			got[1].Description != "消费 · 合成小店 · 付款" {
			t.Fatal("lost bank or merchant clues")
		}
	}
}

func TestStatementFileAndCardIdentity(t *testing.T) {
	parse := func(name, text string) model.Transaction {
		t.Helper()
		var row model.Transaction
		if err := ParseUpload(name, strings.NewReader(text), func(tx model.Transaction) error { row = tx; return nil }); err != nil {
			t.Fatal(err)
		}
		return row
	}
	const data = "日期,金额,摘要\n2026-01-02,-12,无卡支付\n"
	a, b := parse(`目录\匿名甲.csv`, data), parse("匿名乙.csv", data)
	if a.Account != "来源文件：匿名甲" || b.Account != "来源文件：匿名乙" || a.Fingerprint != b.Fingerprint {
		t.Fatal("filename not isolated from identity")
	}
	c := parse("匿名.pdf", "合成银行 尾号 0001\n250228 250301 0007网上消费 合成餐馆18.75/CNY-18.75/CNY\n")
	if c.Account != "合成银行 尾号 0007" {
		t.Fatal("card row must override preamble suffix")
	}
}
