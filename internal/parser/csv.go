package parser

import (
	"bufio"
	_ "embed"
	"encoding/binary"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

// Reproducible mapping from Python's standard GBK codec (see generate_gbk.py).
//
//go:generate python generate_gbk.py
//go:embed gbk.bin
var gbk []byte

var errEncoding = errors.New("invalid UTF-8 or GBK data")

func decodeGBK(s string) (string, error) {
	var out strings.Builder
	out.Grow(len(s))
	for i := 0; i < len(s); i++ {
		lead := s[i]
		if lead < 0x80 {
			out.WriteByte(lead)
			continue
		}
		if lead == 0x80 {
			out.WriteRune('€')
			continue
		}
		i++
		if lead == 0xff || i >= len(s) {
			return "", errEncoding
		}
		trail := s[i]
		if trail < 0x40 || trail == 0x7f || trail == 0xff {
			return "", errEncoding
		}
		offset := int(lead-0x81)*190 + int(trail-0x40)
		if trail > 0x7f {
			offset--
		}
		code := binary.LittleEndian.Uint16(gbk[2*offset:])
		if code == 0 {
			return "", errEncoding
		}
		out.WriteRune(rune(code))
	}
	return out.String(), nil
}

// Look for a recognizable header instead of counting separators in descriptions,
// quoted amounts, or the introductory lines printed by wallet providers.
func delimiter(sample []byte, custom Columns) rune {
	for line := range strings.SplitSeq(string(sample), "\n") {
		if !strings.ContainsAny(line, ",\t;|") {
			continue
		}
		if !utf8.ValidString(line) {
			var err error
			line, err = decodeGBK(line)
			if err != nil {
				continue
			}
		}
		for _, sep := range ",\t;|" {
			if !strings.ContainsRune(line, sep) {
				continue
			}
			r := csv.NewReader(strings.NewReader(line))
			r.Comma = sep
			r.TrimLeadingSpace = sep != '\t'
			fields, err := r.Read()
			if err == nil {
				if c, _ := headers(fields, custom); c != nil {
					return sep
				}
			}
		}
	}
	return ','
}

func markdownSeparator(row []string) bool {
	dashes := false
	for _, field := range row {
		s := strings.TrimSpace(field)
		if s == "" {
			continue
		}
		s = strings.Trim(s, ":")
		if len(s) < 3 || strings.Trim(s, "-") != "" {
			return false
		}
		dashes = true
	}
	return dashes
}

func parseCSV(r io.Reader, t *table) error {
	if t.emit == nil {
		return errors.New("missing transaction callback")
	}
	input := bufio.NewReaderSize(r, probeSize)
	prefix, err := input.Peek(3)
	if err != nil && err != io.EOF {
		return err
	}
	if string(prefix) == "\xef\xbb\xbf" {
		_, _ = input.Discard(3)
	}
	sample, err := input.Peek(probeSize)
	if err != nil && err != io.EOF {
		return err
	}
	// A pasted card statement is free text. Quotation marks and thousands
	// separators in that text are not CSV syntax.
	if t.source == "" || t.source == model.Bank {
		for raw := range strings.SplitSeq(string(sample), "\n") {
			raw = strings.TrimSpace(raw)
			if len(raw) < 16 || raw[0] < '0' || raw[0] > '9' {
				continue
			}
			if cardStart(cardSpaces.Replace(raw)) != nil {
				return parseCardText(input, t)
			}
			break
		}
	}
	sep := delimiter(sample, t.custom)
	var stream io.Reader = input
	// GBK trail bytes can include '|'. Decode before splitting that format.
	if sep == '|' && !validPrefix(sample) {
		text, err := readText(input)
		if err != nil {
			return err
		}
		stream = strings.NewReader(text)
	}
	reader := csv.NewReader(stream)
	reader.Comma = sep
	reader.FieldsPerRecord = -1
	reader.ReuseRecord = true
	reader.TrimLeadingSpace = sep != '\t'
	useGBK := false
	for {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("CSV: %w", err)
		}
		line, _ := reader.FieldPos(0)
		if len(row) > maxColumns {
			return errLimit
		}
		for _, field := range row {
			if len(field) > maxTextBytes {
				return errLimit
			}
		}
		if !useGBK {
			for _, field := range row {
				if !utf8.ValidString(field) {
					useGBK = true
					break
				}
			}
		}
		if useGBK {
			for i, field := range row {
				row[i], err = decodeGBK(field)
				if err != nil {
					return fmt.Errorf("row %d: %w", line, err)
				}
			}
		}
		if sep == '|' && t.cols != nil && markdownSeparator(row) {
			continue
		}
		if err := t.consume(row, line); err != nil {
			return err
		}
	}
	if !t.recognized() {
		return errHeader
	}
	return t.finish()
}

func parseCardText(r io.Reader, t *table) error {
	scan := bufio.NewScanner(r)
	scan.Buffer(nil, maxTextBytes)
	line := 0
	gbk := false
	for scan.Scan() {
		line++
		s := scan.Text()
		gbk = gbk || !utf8.ValidString(s)
		if gbk {
			var err error
			s, err = decodeGBK(s)
			if err != nil {
				return errEncoding
			}
		}
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if handled, err := t.consumeCard([]string{s}, s, line); err != nil {
			return err
		} else if !handled {
			t.readAccount(s)
		}
	}
	if err := scan.Err(); err != nil {
		return err
	}
	if t.card == nil {
		return errHeader
	}
	return t.finish()
}
