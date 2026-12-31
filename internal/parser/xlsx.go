package parser

import (
	"archive/zip"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
)

const (
	maxMemberBytes  = 128 << 20
	maxArchiveBytes = 256 << 20
	maxEntries      = 2048
	maxStrings      = 1_000_000
	maxTextBytes    = 128 << 10
	maxColumns      = 1024
	maxRows         = 1_048_576
)

var errLimit = errors.New("statement resource limit exceeded")

type workbook struct {
	strings  []string
	sheets   []*zip.File
	date1904 bool
}

func parseXLSX(r io.ReaderAt, size int64, t table) error {
	return parseArchive(r, size, t, &archiveBudget{remaining: maxArchiveBytes})
}

func readWorkbook(archive *zip.Reader, t table) error {
	var book workbook
	var err error
	for _, f := range archive.File {
		switch f.Name {
		case "xl/sharedStrings.xml":
			err = readXML(f, book.sharedStrings)
		case "xl/workbook.xml":
			err = readXML(f, book.properties)
		default:
			if path.Dir(f.Name) == "xl/worksheets" && path.Ext(f.Name) == ".xml" {
				book.sheets = append(book.sheets, f)
			}
		}
		if err != nil {
			return err
		}
	}
	found := false
	for i, sheet := range book.sheets {
		sheetTable := t
		if len(book.sheets) > 1 {
			sheetTable.sheet = path.Base(sheet.Name)
		}
		sheetTable.excel, sheetTable.date1904 = true, book.date1904
		err := readXML(sheet, func(d *xml.Decoder) error { return book.rows(d, &sheetTable) })
		if err != nil {
			return fmt.Errorf("worksheet %d: %w", i+1, err)
		}
		if err := sheetTable.finish(); err != nil {
			return fmt.Errorf("worksheet %d: %w", i+1, err)
		}
		found = found || sheetTable.recognized()
	}
	if !found {
		return errHeader
	}
	return nil
}

func readXML(f *zip.File, read func(*xml.Decoder) error) error {
	stream, err := f.Open()
	if err != nil {
		return err
	}
	defer stream.Close()
	return read(xml.NewDecoder(stream))
}

func (b *workbook) properties(d *xml.Decoder) error {
	for {
		token, err := d.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if tag, ok := token.(xml.StartElement); ok && tag.Name.Local == "workbookPr" {
			for _, a := range tag.Attr {
				if a.Name.Local == "date1904" {
					b.date1904 = a.Value == "1" || a.Value == "true"
				}
			}
		}
	}
}

type richText struct {
	Text string `xml:"t"`
	Runs []struct {
		Text string `xml:"t"`
	} `xml:"r"`
}

func (t richText) value() string {
	if len(t.Runs) == 0 {
		return t.Text
	}
	var s strings.Builder
	s.WriteString(t.Text)
	for _, r := range t.Runs {
		s.WriteString(r.Text)
	}
	return s.String()
}

func (b *workbook) sharedStrings(d *xml.Decoder) error {
	for {
		token, err := d.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		tag, ok := token.(xml.StartElement)
		if !ok || tag.Name.Local != "si" {
			continue
		}
		var text richText
		if err := d.DecodeElement(&text, &tag); err != nil {
			return err
		}
		s := text.value()
		if len(s) > maxTextBytes || len(b.strings) >= maxStrings {
			return errLimit
		}
		b.strings = append(b.strings, s)
	}
}

func (b *workbook) rows(d *xml.Decoder, t *table) error {
	line := 0
	for {
		token, err := d.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		tag, ok := token.(xml.StartElement)
		if !ok || tag.Name.Local != "row" {
			continue
		}
		line++
		for _, a := range tag.Attr {
			if a.Name.Local != "r" {
				continue
			}
			n, err := strconv.Atoi(a.Value)
			if err != nil || n < line {
				return errors.New("invalid XLSX row index")
			}
			line = n
		}
		if line > maxRows {
			return errLimit
		}
		row, err := b.cells(d)
		if err != nil {
			return fmt.Errorf("row %d: %w", line, err)
		}
		if err := t.consume(row, line); err != nil {
			return err
		}
	}
}

type cell struct {
	Ref     string   `xml:"r,attr"`
	Type    string   `xml:"t,attr"`
	Value   string   `xml:"v"`
	Inline  richText `xml:"is"`
	Formula *string  `xml:"f"`
}

func (b *workbook) cells(d *xml.Decoder) ([]string, error) {
	row := make([]string, 0, 16)
	for {
		token, err := d.Token()
		if err != nil {
			return nil, err
		}
		if end, ok := token.(xml.EndElement); ok && end.Name.Local == "row" {
			return row, nil
		}
		tag, ok := token.(xml.StartElement)
		if !ok || tag.Name.Local != "c" {
			continue
		}
		var c cell
		if err := d.DecodeElement(&c, &tag); err != nil {
			return nil, err
		}
		index := len(row)
		if c.Ref != "" {
			index = column(c.Ref)
		}
		if index >= maxColumns {
			return nil, errLimit
		}
		if index < len(row) {
			return nil, errors.New("invalid XLSX cell index")
		}
		for len(row) < index {
			row = append(row, "")
		}
		value := c.Value
		if c.Formula != nil && value == "" {
			return nil, errors.New("uncached XLSX formula")
		}
		switch c.Type {
		case "s":
			i, err := strconv.Atoi(value)
			if err != nil || i < 0 || i >= len(b.strings) {
				return nil, errors.New("invalid XLSX shared string index")
			}
			value = b.strings[i]
		case "inlineStr":
			value = c.Inline.value()
		case "e":
			return nil, errors.New("XLSX cell contains an error")
		}
		if len(value) > maxTextBytes {
			return nil, errLimit
		}
		row = append(row, value)
	}
}

func column(ref string) int {
	n := 0
	for _, c := range ref {
		if c < 'A' || c > 'Z' {
			break
		}
		n = 26*n + int(c-'A') + 1
		if n > maxColumns {
			break
		}
	}
	return n - 1
}
