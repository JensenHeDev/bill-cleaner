package exporter

import (
	"archive/zip"
	"bufio"
	"encoding/xml"
	"fmt"
	"io"
	"strings"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

const (
	sheetNS       = "http://schemas.openxmlformats.org/spreadsheetml/2006/main"
	relNS         = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	packageRelNS  = "http://schemas.openxmlformats.org/package/2006/relationships"
	sheetCapacity = 1_048_576 - 1 // reserve a row for the header
)

// Inline strings avoid a global shared-string table and never execute
// merchant text as a formula. Only worksheet metadata grows with sheet count.
func writeXLSX(w io.Writer, txs []model.Transaction) error {
	z := zip.NewWriter(w)
	var types, book, rels strings.Builder
	types.WriteString(`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>`)
	book.WriteString(`<workbook xmlns="` + sheetNS + `" xmlns:r="` + relNS + `"><sheets>`)
	rels.WriteString(`<Relationships xmlns="` + packageRelNS + `">`)
	for id := 1; ; id++ {
		fmt.Fprintf(&types, `<Override PartName="/xl/worksheets/sheet%d.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`, id)
		fmt.Fprintf(&book, `<sheet name="交易明细%d" sheetId="%d" r:id="rId%d"/>`, id, id, id)
		fmt.Fprintf(&rels, `<Relationship Id="rId%d" Type="`+relNS+`/worksheet" Target="worksheets/sheet%d.xml"/>`, id, id)

		part, err := z.Create(fmt.Sprintf("xl/worksheets/sheet%d.xml", id))
		if err != nil {
			return err
		}
		n := min(len(txs), sheetCapacity)
		if err := writeSheet(part, txs[:n]); err != nil {
			return err
		}
		txs = txs[n:]
		if len(txs) == 0 {
			break
		}
	}
	for _, file := range []struct{ name, body string }{
		{"[Content_Types].xml", types.String() + "</Types>"},
		{"_rels/.rels", `<Relationships xmlns="` + packageRelNS + `"><Relationship Id="rId1" Type="` + relNS + `/officeDocument" Target="xl/workbook.xml"/></Relationships>`},
		{"xl/workbook.xml", book.String() + "</sheets></workbook>"},
		{"xl/_rels/workbook.xml.rels", rels.String() + "</Relationships>"},
	} {
		part, err := z.Create(file.name)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(part, file.body); err != nil {
			return err
		}
	}
	return z.Close()
}

func writeSheet(w io.Writer, txs []model.Transaction) error {
	out := bufio.NewWriter(w)
	out.WriteString(`<worksheet xmlns="` + sheetNS + `"><sheetViews><sheetView workbookViewId="0"><pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews><cols><col min="1" max="1" width="30" customWidth="1"/><col min="2" max="24" width="20" customWidth="1"/></cols><sheetData>`)
	for i := 0; i <= len(txs); i++ {
		row := tableHeader
		if i > 0 {
			row = tableRow(txs[i-1])
		}
		fmt.Fprintf(out, `<row r="%d">`, i+1)
		for j, value := range row {
			// Excel rounds numeric values beyond 15 significant digits.
			numeric := i > 0 && (j == 4 || j == 10 || j == 12 || tableHeader[j] == "pair_delta_cents" && value != "") && len(value) <= 15
			if numeric {
				fmt.Fprintf(out, `<c r="%c%d"><v>%s</v></c>`, 'A'+j, i+1, value)
				continue
			}
			fmt.Fprintf(out, `<c r="%c%d" t="inlineStr"><is><t xml:space="preserve">`, 'A'+j, i+1)
			if err := xml.EscapeText(out, []byte(value)); err != nil {
				return err
			}
			out.WriteString("</t></is></c>")
		}
		out.WriteString("</row>")
	}
	fmt.Fprintf(out, `</sheetData><autoFilter ref="A1:%c%d"/></worksheet>`, 'A'+len(tableHeader)-1, len(txs)+1)
	return out.Flush()
}
