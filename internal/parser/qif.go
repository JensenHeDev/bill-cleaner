package parser

import (
	"errors"
	"io"
	"strings"
	"time"
)

// Accept ordinary cash, bank and credit-card QIF. A split affects categories,
// not the amount posted to the account, so only the top-level T is imported.
func parseQIF(r io.Reader, t table) error {
	s, err := readText(r)
	if err != nil {
		return err
	}
	bad := errors.New("unsupported or incomplete QIF statement")
	if err := t.consume([]string{"date", "amount", "payee", "memo", "reference"}, 1); err != nil {
		return err
	}
	rows := 0
	fields := make(map[byte]string)
	for raw := range strings.SplitSeq(s, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if len(line) > maxTextBytes {
			return errLimit
		}
		switch line[0] {
		case '!':
			switch strings.ToLower(line) {
			case "!type:bank", "!type:cash", "!type:ccard":
			default:
				return bad
			}
			if len(fields) > 0 {
				return bad
			}
		case '^':
			date := fields['D']
			if date == "" || fields['T'] == "" {
				return bad
			}
			// QIF convention for US exports. Other ambiguous orders are not
			// guessed. Year-first dates keep the usual statement semantics.
			if d, err := time.Parse("1/2/2006", date); err == nil {
				date = d.Format("20060102")
			}
			rows++
			if err := t.consume([]string{date, fields['T'], fields['P'], fields['M'], fields['N']}, rows); err != nil {
				return err
			}
			clear(fields)
		case 'D', 'T', 'P', 'M', 'N':
			if _, ok := fields[line[0]]; ok {
				return bad
			}
			fields[line[0]] = strings.TrimSpace(line[1:])
		}
	}
	if rows == 0 || len(fields) > 0 {
		return bad
	}
	return nil
}
