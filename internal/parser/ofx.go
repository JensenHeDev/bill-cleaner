package parser

import (
	"errors"
	"html"
	"io"
	"strings"
)

// OFX 1.x (SGML) often omits end tags on leaf values. Both it and OFX 2.x
// carry posted bank and credit card movements in STMTTRN records. Ignore
// statement balances, pending items, and sign-on information.
func parseOFX(r io.Reader, t table) error {
	s, err := readText(r)
	if err != nil {
		return err
	}
	bad := errors.New("invalid or incomplete OFX statement")
	if err = t.consume([]string{"date", "amount", "merchant", "memo", "reference", "currency"}, 1); err != nil {
		return err
	}
	var fields map[string]string
	var currency string
	n := 0
	for {
		_, tail, found := strings.Cut(s, "<")
		if !found {
			break
		}
		tag, rest, ok := strings.Cut(tail, ">")
		if !ok || len(tag) > 1024 {
			return bad
		}
		s = rest
		tag = strings.ToUpper(strings.TrimSpace(tag))
		raw, _, _ := strings.Cut(rest, "<")
		value := strings.TrimSpace(raw)
		if len(value) > maxTextBytes {
			return errLimit
		}
		switch tag {
		case "CURDEF":
			if !isCNY(value) {
				return ErrCurrency
			}
			currency = value
		case "STMTTRN":
			if fields != nil {
				return bad
			}
			fields = make(map[string]string)
		case "/STMTTRN":
			if fields == nil {
				return bad
			}
			date, zone, hasZone := strings.Cut(fields["DTPOSTED"], "[")
			if hasZone {
				offset, _, _ := strings.Cut(strings.TrimSuffix(zone, "]"), ":")
				if offset != "8" && offset != "+8" && offset != "08" && offset != "+08" {
					return errors.New("OFX statement time zone must be UTC+8")
				}
			}
			date, _, _ = strings.Cut(date, ".")
			if len(date) != 8 && len(date) != 14 {
				return bad
			}
			n++
			row := []string{date, fields["TRNAMT"], fields["NAME"], fields["MEMO"], fields["FITID"], currency}
			if err = t.consume(row, n); err != nil {
				return err
			}
			fields = nil
		case "DTPOSTED", "TRNAMT", "NAME", "MEMO", "FITID":
			if fields != nil {
				if _, exists := fields[tag]; exists {
					return bad
				}
				fields[tag] = html.UnescapeString(value)
			}
		}
	}
	if n == 0 || fields != nil {
		return bad
	}
	return nil
}
