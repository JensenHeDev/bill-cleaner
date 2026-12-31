package parser

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

var errJSON = errors.New("invalid JSON statement; expected transaction objects")

// Token reads keep monetary decimals and long order numbers in their original
// spelling. Resolve keys independently per object: order and optional keys vary.
func parseJSON(r io.Reader, base table) error {
	d := json.NewDecoder(r)
	d.UseNumber()
	line := 0
	var record func(bool) error
	array := func() error {
		for d.More() {
			if tok, err := d.Token(); err != nil || tok != json.Delim('{') {
				return errJSON
			}
			if err := record(false); err != nil {
				return err
			}
		}
		if tok, err := d.Token(); err != nil || tok != json.Delim(']') {
			return errJSON
		}
		return nil
	}
	record = func(allowWrapper bool) error {
		var keys, values []string
		seen := make(map[string]bool)
		wrapped := false
		for d.More() {
			tok, err := d.Token()
			key, ok := tok.(string)
			if err != nil || !ok || len(keys) >= maxColumns || len(key) > maxTextBytes {
				return errJSON
			}
			norm := headerKey(key)
			if seen[norm] {
				return errJSON
			}
			seen[norm] = true
			v, err := d.Token()
			if err != nil {
				return errJSON
			}
			var value string
			switch v := v.(type) {
			case nil:
			case string:
				value = v
			case json.Number:
				value = v.String()
			case bool:
				if v {
					value = "true"
				} else {
					value = "false"
				}
			case json.Delim:
				// JSON and Ledger exports include a bounded tags array. Tags
				// are review metadata, not an alternate statement wrapper.
				if norm == "tags" && v == '[' {
					for n := 0; d.More(); n++ {
						tag, err := d.Token()
						s, ok := tag.(string)
						if err != nil || !ok || n >= 16 || len(s) > maxTextBytes {
							return errJSON
						}
					}
					if end, err := d.Token(); err != nil || end != json.Delim(']') {
						return errJSON
					}
					continue
				}
				if !allowWrapper || wrapped || v != '[' {
					return errJSON
				}
				switch norm {
				case "transactions", "data", "rows", "records", "list", "items", "交易明细", "流水":
				default:
					return errJSON
				}
				if err := array(); err != nil {
					return err
				}
				wrapped = true
				continue
			default:
				return errJSON
			}
			if len(value) > maxTextBytes {
				return errLimit
			}
			keys = append(keys, key)
			values = append(values, strings.TrimSpace(value))
		}
		if tok, err := d.Token(); err != nil || tok != json.Delim('}') {
			return errJSON
		}
		t := base
		var source model.Source
		t.cols, source = headers(keys, t.custom)
		if wrapped {
			if t.cols != nil {
				return errJSON
			}
			return nil
		}
		if t.cols == nil {
			return errHeader
		}
		if t.source == "" {
			t.source = source
		}
		line++
		tx, skip, err := t.transaction(values, line)
		if err != nil {
			return fmt.Errorf("record %d: %w", line, err)
		}
		if skip {
			return nil
		}
		return t.emit(tx)
	}
	first, err := d.Token()
	if err != nil {
		return errJSON
	}
	switch first {
	case json.Delim('['):
		if err = array(); err != nil {
			return err
		}
	case json.Delim('{'):
		if err = record(true); err != nil {
			return err
		}
		for {
			next, err := d.Token()
			if err == io.EOF {
				break
			}
			if err != nil || next != json.Delim('{') {
				return errJSON
			}
			if err = record(false); err != nil {
				return err
			}
		}
	default:
		return errJSON
	}
	if _, err = d.Token(); err != io.EOF || line == 0 {
		return errJSON
	}
	return nil
}
