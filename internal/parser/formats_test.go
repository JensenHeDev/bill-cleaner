package parser

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

func zipData(t *testing.T, pairs ...string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for i := 0; i < len(pairs); i += 2 {
		w, err := z.Create(pairs[i])
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write([]byte(pairs[i+1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func wideText(s string, order binary.ByteOrder) []byte {
	var b bytes.Buffer
	_ = binary.Write(&b, order, utf16.Encode([]rune(s)))
	return b.Bytes()
}

func TestStatementByContent(t *testing.T) {
	const tsv = "日期\t支出\t收入\t对方名称\r\n2026-1-2\t12.34\t\t测试\r\n"
	const html = `<html><table><tr><th>交易日</th><th>金额（元）</th></tr><tr><td>2026/1/2</td><td><span>-12.34</span></td></tr></table></html>`
	const xml = `<?xml version="1.0"?><Workbook><Worksheet><Table>
 <Row><Cell><Data>Date</Data></Cell><Cell ss:Index="3"><Data>Amount</Data></Cell></Row>
 <Row><Cell><Data>2026-01-02T00:00:00.000</Data></Cell><Cell ss:Index="3"><Data>-12.34</Data></Cell></Row></Table></Worksheet></Workbook>`
	const ods = `<office:document><table:table><table:table-row><table:table-cell><text:p>日期</text:p></table:table-cell><table:table-cell><text:p>金额</text:p></table:table-cell></table:table-row>
 <table:table-row><table:table-cell office:date-value="2026-01-02"/><table:table-cell office:value="-12.34"><text:p>￥-12.34</text:p></table:table-cell><table:table-cell table:number-columns-repeated="16382"/></table:table-row>
 <table:table-row table:number-rows-repeated="10000"><table:table-cell/></table:table-row></table:table></office:document>`
	const word = `<w:document><w:tbl><w:tr><w:tc><w:p><w:t>日期</w:t></w:p></w:tc><w:tc><w:t>金额</w:t></w:tc></w:tr><w:tr><w:tc><w:t>20260102</w:t></w:tc><w:tc><w:t>-12.34</w:t></w:tc></w:tr></w:tbl></w:document>`
	const object = `{"transactionDate":"2026-01-02","amount":-12.34,"reference":9007199254740993123}`
	const ofx = `<OFX><CURDEF>CNY<STMTTRN><DTPOSTED>20260102000000.000[8:CST]<TRNAMT>-12.34<FITID>abc<NAME>A&amp;B</STMTTRN></OFX>`
	cases := map[string][]byte{
		"noextension": []byte(tsv),
		"table.dat":   wideText("\ufeff"+tsv, binary.LittleEndian),
		"table.txt":   wideText("\ufeff"+tsv, binary.BigEndian),
		"other.psv":   []byte("说明,附录\n记账日|金额|摘要\n20260102|-12.34|测试\n"),
		"notes.md":    []byte("| date | amount |\n| --- | ---: |\n| 20260102 | -12.34 |\n"),
		"money.SSV":   []byte("date;amount;payee\n20260102;-12.34;\"Test; Shop\"\n"),
		"html.XLS":    []byte(html), "sheet.xml": []byte(xml),
		"book.ods": zipData(t, "content.xml", ods), "doc.docx": zipData(t, "word/document.xml", word),
		"transactions.json": []byte("[" + object + "]"),
		"object.jsonl":      []byte(object + "\n"),
		"response":          []byte(`{"data":[{"交易日期":"20260102","交易金额(分)":1234,"收支":"支出"}]}`),
		"bank.ofx":          []byte("OFXHEADER:100\n\n" + ofx),
		"bank.qfx":          []byte(`<?xml version="1.0"?><OFX><CURDEF>CNY</CURDEF><STMTTRN><DTPOSTED>20260102</DTPOSTED><TRNAMT>-12.34</TRNAMT></STMTTRN></OFX>`),
		"bank.qif":          []byte("!Type:Bank\nD1/2/2026\nT-12.34\nPTest\n^\n"),
		"bundle.zip":        zipData(t, "nested/unknown", tsv),
	}
	dir := t.TempDir()
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(dir, name)
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			var got []model.Transaction
			emit := func(tx model.Transaction) error { got = append(got, tx); return tx.Validate() }
			if err := ParseFile(path, emit); err != nil {
				t.Fatal("disk", err)
			}
			if err := ParseUpload(strings.TrimSuffix(name, filepath.Ext(name))+".wrong", bytes.NewReader(data), emit); err != nil {
				t.Fatal("upload", err)
			}
			if len(got) != 2 || got[0] != got[1] || got[0].AmountCents != 1234 || got[0].Kind != model.Expense || got[0].Time.Format("20060102") != "20260102" {
				t.Fatal("wrong row, amount or date")
			}
			if name == "object.jsonl" && got[0].Reference != "9007199254740993123" {
				t.Fatal("lost digits")
			}
			stop := errors.New("stop")
			if err := ParseUpload("", bytes.NewReader(data), func(model.Transaction) error { return stop }); !errors.Is(err, stop) {
				t.Fatal("callback failure not propagated", err)
			}
		})
	}
}

func TestUnrecognizedAndUnsafeInputs(t *testing.T) {
	for i, s := range []string{"", "%PDF-1.7", "\x89PNG\x00", "PK\x03\x04", "\xff\xfe\x00", "date,amount\n20260102,-1,234.56", "date,amount,currency\n20260101,12,USD",
		`[{"date":"20260101","amount":2,"amount":3}]`, `[{"date":"20260101","amount_cents":"SECRET"}]`,
		`{"date":"20260101","amount":1,"amount_cents":100}`, `{"date":"20260101","amount":1}SECRET`,
		`<OFX><CURDEF>USD<STMTTRN><DTPOSTED>20260102<TRNAMT>-12.3</STMTTRN></OFX>`,
		`<table><tr><td colspan="999999999999">bad</td></tr></table>`,
		"!Type:Bank\nD1/2/2026\nT-1\n",
		string(zipData(t, "x", string(zipData(t, "y", "date,amount\n20260101,1")))),
	} {
		err := ParseUpload(".csv", strings.NewReader(s), func(model.Transaction) error { return nil })
		if err == nil || strings.Contains(err.Error(), "SECRET") {
			t.Errorf("case %d: expected sanitized error", i)
		}
	}
}
