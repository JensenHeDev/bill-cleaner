package parser

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/testdata"
)

func TestExcelBoundaries(t *testing.T) {
	for _, c := range []struct {
		date, clock, want string
		epoch             bool
	}{
		{"0", "0.5", "1904-01-01 12:00:00", true},
		{"59", "", "1900-02-28 00:00:00", false},
		{"61", "09:00", "1900-03-01 09:00:00", false},
		{"20260101123456", "", "2026-01-01 12:34:56", false},
		{"2026.1.1", "123456", "2026-01-01 12:34:56", false},
		{"2026-01-01T09:00:00+08:00", "", "2026-01-01 09:00:00", false},
		{"20260101", "0.25", "2026-01-01 06:00:00", false},
	} {
		d, err := parseTime(c.date, c.clock, true, c.epoch)
		if err != nil || d.Format("2006-01-02 15:04:05") != c.want {
			t.Errorf("date %s: %v, %v", c.date, d, err)
		}
	}
	for _, invalid := range []string{"60", "-1", "3.1x", "2958466", "2958465.999999999999", "20260230", "2026-01-01 24:01"} {
		if _, err := parseTime(invalid, "", true, false); err == nil {
			t.Errorf("accepted %s", invalid)
		}
	}
}

func TestXLSXCells(t *testing.T) {
	const header = `<row><c t="s"><v>0</v></c><c r="C1" t="s"><v>1</v></c></row>`
	const shared = `<si><r><t>交易</t></r><r><t>日期</t></r></si><si><t>交易金额</t></si>`
	parse := func(body string) (model.Transaction, error) {
		b := testdata.Workbook(header+body, shared, `<workbookPr date1904="true"/>`)
		var got model.Transaction
		err := parseXLSX(bytes.NewReader(b), int64(len(b)), table{emit: func(tx model.Transaction) error { got = tx; return nil }})
		return got, err
	}
	tx, err := parse(`<row r="7"><c r="A7"><v>0</v></c><c r="C7"><v>-1.01</v></c></row>`)
	if err != nil || tx.Time.Year() != 1904 || tx.Line != 7 || tx.AmountCents != 101 {
		t.Fatalf("sparse row failed: %v", err)
	}
	for _, bad := range []string{
		`<row r="1"/>`, `<row><c t="s"><v>5</v></c></row>`, `<row><c t="s"><v>-1</v></c></row>`,
		`<row><c r="B2"/><c r="A2"/></row>`, `<row><c><f>1+1</f></c></row>`, `<row><c t="e"/></row>`, `<row>`,
	} {
		if _, err := parse(bad); err == nil {
			t.Error("expected XLSX error")
		}
	}
	for _, oversize := range []string{`<row r="1048577"/>`, `<row><c r="ZZZ2"/></row>`, `<row><c><v>` + strings.Repeat("x", maxTextBytes+1) + `</v></c></row>`} {
		if _, err := parse(oversize); !errors.Is(err, errLimit) {
			t.Errorf("expected XLSX resource limit, got %v", err)
		}
	}
}

func TestExplicitSourceAndStatus(t *testing.T) {
	type parser interface {
		Parse(io.Reader, emitFunc) error
	}
	for p, source := range map[parser]model.Source{WeChatParser{}: model.WeChat, AlipayParser{}: model.Alipay} {
		r := testdata.CSV([]string{"date", "amount", "status", "kind"}, []string{"20260201", "1", "交易关闭", "expense"}, []string{"20260202", "2", "退款成功", "refund"})
		n := 0
		err := p.Parse(r, func(tx model.Transaction) error {
			n++
			if tx.Source != source || tx.Kind != model.Refund {
				t.Error("wrong source or direction")
			}
			return nil
		})
		if err != nil || n != 1 {
			t.Errorf("expected one completed row, got %d: %v", n, err)
		}
	}
}

func TestMalformedEncoding(t *testing.T) {
	for _, bad := range []string{"\x81", "\x81\x7f", "\x81\x01", "\x81\xff", "\xfe\xfe", "\xff"} {
		if _, err := decodeGBK(bad); !errors.Is(err, errEncoding) {
			t.Error("accepted invalid GBK")
		}
	}
}
