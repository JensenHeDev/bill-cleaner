package engine

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
)

// JSON errors can quote raw data. Keep field values out of error messages.
func ReadRules(r io.Reader) ([]Rule, error) {
	var rules []Rule
	d := json.NewDecoder(r)
	d.DisallowUnknownFields()
	if d.Decode(&rules) != nil || rules == nil || !atEnd(d) {
		return nil, errors.New("expected one JSON rule array with the documented fields")
	}
	return rules, validateRules(rules)
}

func atEnd(d *json.Decoder) bool {
	_, err := d.Token()
	return err == io.EOF
}

func delimiter(d *json.Decoder, want json.Delim) bool {
	token, err := d.Token()
	return err == nil && token == want
}

// ReadReport decodes one entry at a time so the decoder needn't buffer another
// complete copy of a large report. The envelope may use any field order.
func ReadReport(r io.Reader) (*Report, error) {
	d := json.NewDecoder(r)
	d.DisallowUnknownFields()
	bad := errors.New("expected one clean report with version, repeated and entries")
	if !delimiter(d, '{') {
		return nil, bad
	}
	var version, repeated *int
	var entries []Entry
	seen := make(map[string]bool)
	for d.More() {
		token, err := d.Token()
		key, ok := token.(string)
		if err != nil || !ok || seen[key] {
			return nil, bad
		}
		seen[key] = true
		switch key {
		case "version":
			if d.Decode(&version) != nil {
				return nil, bad
			}
		case "repeated":
			if d.Decode(&repeated) != nil {
				return nil, bad
			}
		case "entries":
			entries, err = readEntries(d, r)
			if err != nil {
				return nil, err
			}
		default:
			return nil, bad
		}
	}
	if !delimiter(d, '}') || !atEnd(d) || version == nil || repeated == nil || entries == nil {
		return nil, bad
	}
	report := &Report{Version: *version, Repeated: *repeated, Entries: entries}
	if err := report.Validate(); err != nil {
		return nil, err
	}
	return report, nil
}

func readEntries(d *json.Decoder, r io.Reader) ([]Entry, error) {
	if !delimiter(d, '[') {
		return nil, errors.New("expected an array of entries")
	}
	// File size is just a bounded capacity hint, never a row limit.
	var capacity int64
	if f, ok := r.(*os.File); ok {
		if info, err := f.Stat(); err == nil {
			capacity = min(128<<10, info.Size()/256)
		}
	}
	entries := make([]Entry, 0, capacity)
	for d.More() {
		entries = append(entries, Entry{})
		if d.Decode(&entries[len(entries)-1]) != nil {
			return nil, fmt.Errorf("invalid JSON in entry %d", len(entries))
		}
	}
	if !delimiter(d, ']') {
		return nil, errors.New("invalid entries array")
	}
	return entries, nil
}

// WriteJSON writes a cleaned or validated report, preserving all review data.
// The caller publishes the output only after the final flush succeeds.
func (r Report) WriteJSON(w io.Writer) error {
	out := bufio.NewWriterSize(w, 128<<10)
	if _, err := fmt.Fprintf(out, `{"version":%d,"repeated":%d,"entries":[`, r.Version, r.Repeated); err != nil {
		return err
	}
	enc := json.NewEncoder(out)
	for i := range r.Entries {
		if i != 0 {
			if err := out.WriteByte(','); err != nil {
				return err
			}
		}
		if err := enc.Encode(&r.Entries[i]); err != nil {
			return err
		}
	}
	if _, err := out.WriteString("]}\n"); err != nil {
		return err
	}
	return out.Flush()
}
