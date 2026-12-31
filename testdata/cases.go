// Package testdata constructs synthetic statements for parser boundary tests.
package testdata

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"strings"
)

// CSV generates records without relying on hand-escaped delimiters.
func CSV(rows ...[]string) io.Reader {
	var b strings.Builder
	w := csv.NewWriter(&b)
	if err := w.WriteAll(rows); err != nil {
		panic(err)
	}
	return strings.NewReader(b.String())
}

// BankRows writes a regular sequence to a writer so a large benchmark can
// generate a file before the timer starts without buffering all records.
func BankRows(w io.Writer, count int) error {
	if _, err := fmt.Fprintln(w, "交易日期,交易时间,交易对方,交易金额,流水号"); err != nil {
		return err
	}
	for i := 0; i < count; i++ {
		if _, err := fmt.Fprintf(w, "20260203,13:05:06,合成商户,-11.02,S%d\n", i); err != nil {
			return err
		}
	}
	return nil
}

// Workbook creates a minimal worksheet with controlled XML for malformed input.
func Workbook(sheet, shared, properties string) []byte {
	var b bytes.Buffer
	archive := zip.NewWriter(&b)
	for _, f := range []struct{ name, body string }{
		{"xl/workbook.xml", "<workbook>" + properties + "</workbook>"},
		{"xl/sharedStrings.xml", "<sst>" + shared + "</sst>"},
		{"xl/worksheets/sheet1.xml", "<worksheet><sheetData>" + sheet + "</sheetData></worksheet>"},
	} {
		part, err := archive.Create(f.name)
		if err != nil {
			panic(err)
		}
		if _, err := io.WriteString(part, f.body); err != nil {
			panic(err)
		}
	}
	if err := archive.Close(); err != nil {
		panic(err)
	}
	return b.Bytes()
}
