package model

import (
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"
)

// Tags stays comparable in the ledger. On the wire it is an array of
// individual labels. A newline is forbidden inside a single label.
type Tags string

func (t Tags) MarshalJSON() ([]byte, error) {
	if t == "" {
		return []byte("[]"), nil
	}
	return json.Marshal(strings.Split(string(t), "\n"))
}
func (t *Tags) UnmarshalJSON(data []byte) error {
	var values []string
	if err := json.Unmarshal(data, &values); err != nil || values == nil {
		return errors.New("expected tags array")
	}
	out := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, s := range values {
		s = strings.TrimSpace(s)
		if s == "" || strings.ContainsAny(s, "\r\n\x00") || utf8.RuneCountInString(s) > 32 {
			return errors.New("invalid label")
		}
		k := strings.ToLower(s)
		if !seen[k] {
			seen[k] = true
			out = append(out, s)
		}
	}
	if len(out) > 16 {
		return errors.New("too many labels")
	}
	*t = Tags(strings.Join(out, "\n"))
	return nil
}

func (t Tags) Display() string { return strings.ReplaceAll(string(t), "\n", "、") }

type Annotation struct {
	Note string `json:"note"`
	Tags Tags   `json:"tags"`
}

func (a Annotation) Valid() bool {
	if !utf8.ValidString(a.Note) || strings.ContainsRune(a.Note, 0) || utf8.RuneCountInString(a.Note) > 1000 {
		return false
	}
	if a.Tags == "" {
		return true
	}
	labels := strings.Split(string(a.Tags), "\n")
	if len(labels) > 16 {
		return false
	}
	for _, v := range labels {
		if !utf8.ValidString(v) || strings.TrimSpace(v) == "" || strings.ContainsAny(v, "\r\x00") || utf8.RuneCountInString(v) > 32 {
			return false
		}
	}
	return true
}
