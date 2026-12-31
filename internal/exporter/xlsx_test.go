package exporter

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"math"
	"strings"
	"testing"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/internal/parser"
	"github.com/JensenHeDev/bill-cleaner/testdata"
)

func TestWorkbookEscapingAndPrecision(t *testing.T) {
	tx := testdata.ExportRow()
	tx.Merchant = "=合成商户 & <示例>"
	tx.AmountCents = math.MaxInt64
	tx.Reference = "000000000000000001"
	tx.Account = "合成银行 尾号 0007"
	data := []byte(output(t, "xlsx", tx))
	book, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"[Content_Types].xml", "_rels/.rels", "xl/workbook.xml", "xl/_rels/workbook.xml.rels", "xl/worksheets/sheet1.xml"} {
		part, err := book.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		d := xml.NewDecoder(part)
		for {
			token, err := d.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			if start, ok := token.(xml.StartElement); ok && start.Name.Local == "f" {
				t.Fatal("unexpected formula")
			}
		}
		if err := part.Close(); err != nil {
			t.Fatal(err)
		}
	}
	count := 0
	if err := parser.ParseUpload("synthetic.xlsx", bytes.NewReader(data), func(got model.Transaction) error {
		count++
		if got.Account != tx.Account || got.Merchant != tx.Merchant || got.Description != tx.Description || got.Reference != tx.Reference ||
			got.AmountCents != tx.AmountCents || !got.Time.Equal(tx.Time) {
			t.Fatal("lost workbook precision or text")
		}
		return nil
	}); err != nil || count != 1 {
		t.Fatal("cannot import exported workbook", err)
	}
	if err := parser.ParseUpload("empty.xlsx", strings.NewReader(output(t, "xlsx")), func(model.Transaction) error {
		t.Fatal("unexpected row in empty workbook")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
