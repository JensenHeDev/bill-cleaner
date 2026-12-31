package model

import (
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"
)

var errMoney = errors.New("invalid CNY amount or out of range")

// ParseCents rejects ambiguous grouping, rounding and exponents. The signed
// result is used only to infer direction before normalizing a transaction.
func ParseCents(raw string) (int64, error) {
	s := strings.TrimSpace(raw)
	negative := strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")")
	if negative {
		s = strings.TrimSpace(s[1 : len(s)-1])
	}
	signed, currency := negative, false
	for len(s) > 0 {
		switch {
		case !signed && (s[0] == '-' || s[0] == '+'):
			negative = s[0] == '-'
			signed = true
			s = strings.TrimSpace(s[1:])
		case !currency && (strings.HasPrefix(s, "¥") || strings.HasPrefix(s, "￥")):
			currency = true
			_, size := utf8.DecodeRuneInString(s)
			s = strings.TrimSpace(s[size:])
		default:
			return parseDigits(strings.TrimSpace(strings.TrimSuffix(s, "元")), negative)
		}
	}
	return 0, errMoney
}

func parseDigits(s string, negative bool) (int64, error) {
	whole, frac, decimal := strings.Cut(s, ".")
	if whole == "" || (decimal && (len(frac) == 0 || len(frac) > 2)) {
		return 0, errMoney
	}
	if strings.Contains(whole, ",") {
		parts := strings.Split(whole, ",")
		for i, p := range parts {
			if len(p) == 0 || len(p) > 3 || (i > 0 && len(p) != 3) {
				return 0, errMoney
			}
		}
		whole = strings.Join(parts, "")
	}
	digits := whole + frac + strings.Repeat("0", 2-len(frac))
	for i := range len(digits) {
		if digits[i] < '0' || digits[i] > '9' {
			return 0, errMoney
		}
	}
	if negative {
		digits = "-" + digits
	}
	value, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return 0, errMoney
	}
	return value, nil
}

func FormatCents(cents int64) string {
	s := strconv.FormatInt(cents, 10)
	prefix := ""
	if cents < 0 {
		prefix = "-"
		s = s[1:]
	}
	if len(s) < 3 {
		s = strings.Repeat("0", 3-len(s)) + s
	}
	return prefix + s[:len(s)-2] + "." + s[len(s)-2:]
}
