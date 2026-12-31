package parser

import (
	"encoding/xml"
	"errors"
	"io"
	"strconv"
	"strings"
)

// HTML exports (including HTML named .xls), Excel 2003 SpreadsheetML,
// OpenDocument sheets and Word tables use different names for the same
// table/row/cell hierarchy. Only read cell text and saved scalar values.
func parseMarkup(r io.Reader, base table, start string) error {
	html := strings.Contains(start, "<html") || strings.Contains(start, "<table") && !strings.Contains(start, "<workbook") && !strings.Contains(start, "<?xml")
	if start != "" {
		text, err := readText(r)
		if err != nil {
			return err
		}
		r = strings.NewReader(text)
	}
	d := xml.NewDecoder(r)
	if start != "" {
		// readText and the BOM detector already converted this stream.
		d.CharsetReader = func(_ string, input io.Reader) (io.Reader, error) { return input, nil }
	}
	if html {
		d.Strict = false
		d.AutoClose = xml.HTMLAutoClose
		d.Entity = xml.HTMLEntity
	}
	var row []string
	var text strings.Builder
	var cellName, scalar string
	var rows, repeat int
	repeatedRow := false
	var found, formula bool
	t := base
	bad := errors.New("invalid table structure")
	endCell := func() error {
		if cellName == "" {
			return nil
		}
		value := strings.TrimSpace(text.String())
		if scalar != "" {
			value = scalar
		}
		if formula && value == "" {
			return errors.New("uncached spreadsheet formula")
		}
		if len(value) > maxTextBytes {
			return errLimit
		}
		if repeat > maxColumns-len(row) {
			// LibreOffice pads trailing empty columns out to the sheet width.
			if value != "" || cellName != "table-cell" {
				return errLimit
			}
			repeat = maxColumns - len(row)
		}
		if repeat == 0 {
			cellName = ""
			text.Reset()
			return nil
		}
		row = append(row, value)
		for i := 1; i < repeat; i++ {
			if cellName == "table-cell" {
				row = append(row, value)
			} else {
				row = append(row, "")
			}
		}
		cellName = ""
		text.Reset()
		return nil
	}
	endRow := func() error {
		if row == nil {
			return nil
		}
		if err := endCell(); err != nil {
			return err
		}
		if repeatedRow {
			for _, value := range row {
				if value != "" {
					return errors.New("ambiguous repeated spreadsheet row")
				}
			}
		}
		rows++
		if rows > maxRows || len(row) > maxColumns {
			return errLimit
		}
		if err := t.consume(row, rows); err != nil {
			return err
		}
		found = found || t.recognized()
		row = nil
		return nil
	}
	for {
		token, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		switch tag := token.(type) {
		case xml.StartElement:
			name := strings.ToLower(tag.Name.Local)
			switch name {
			case "script", "style":
				if err := d.Skip(); err != nil {
					return bad
				}
			case "table", "tbl":
				if row != nil {
					return bad
				}
				if err := t.finish(); err != nil {
					return err
				}
				t = base
				t.excel = true
			case "tr", "row", "table-row":
				if err := endRow(); err != nil {
					return err
				}
				row = make([]string, 0, 12)
				repeatedRow = false
				for _, a := range tag.Attr {
					if a.Name.Local == "number-rows-repeated" && a.Value != "1" {
						// Never silently duplicate (or collapse) financial rows.
						n, err := strconv.Atoi(a.Value)
						if err != nil || n < 1 || n > maxRows {
							return errLimit
						}
						repeatedRow = true
						break
					}
				}
			case "td", "th", "cell", "table-cell", "covered-table-cell", "tc":
				if row == nil {
					continue
				}
				if err := endCell(); err != nil {
					return err
				}
				cellName, scalar, repeat, formula = name, "", 1, false
				for _, a := range tag.Attr {
					switch strings.ToLower(a.Name.Local) {
					case "index":
						n, err := strconv.Atoi(a.Value)
						if err != nil || n <= len(row) || n > maxColumns {
							return bad
						}
						for len(row)+1 < n {
							row = append(row, "")
						}
					case "number-columns-repeated", "colspan":
						repeat, err = strconv.Atoi(a.Value)
						if err != nil || repeat < 1 || repeat > maxRows {
							return errLimit
						}
					case "date-value", "value", "string-value":
						if name == "table-cell" {
							scalar = a.Value
						}
					case "formula":
						formula = true
					}
				}
			case "br", "p":
				if cellName != "" && text.Len() > 0 {
					text.WriteByte(' ')
				}
			}
		case xml.CharData:
			if cellName != "" {
				if len(tag) > maxTextBytes-text.Len() {
					return errLimit
				}
				text.Write(tag)
			}
		case xml.EndElement:
			name := strings.ToLower(tag.Name.Local)
			if name == cellName {
				if err := endCell(); err != nil {
					return err
				}
			}
			if name == "tr" || name == "row" || name == "table-row" {
				if err := endRow(); err != nil {
					return err
				}
			}
		}
	}
	if err := endRow(); err != nil {
		return err
	}
	if err := t.finish(); err != nil {
		return err
	}
	if !found {
		return errHeader
	}
	return nil
}
