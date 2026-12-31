package engine

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/testdata"
)

type shortWriter struct{}

func (shortWriter) Write(_ []byte) (int, error) { return 0, io.ErrClosedPipe }

func TestReportStream(t *testing.T) {
	raw := testdata.Expense(model.Bank, "", 0, 10)
	raw.Description = strings.Repeat("合成文本", 1000)
	r := mustClean(t, raw, raw)
	var buf bytes.Buffer
	if err := r.WriteJSON(&buf); err != nil {
		t.Fatal(err)
	}
	if err := r.WriteJSON(shortWriter{}); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal("write failure ignored", err)
	}
	decoded, err := ReadReport(&buf)
	if err != nil || len(decoded.Transactions()) != 2 || decoded.Entries[1].Candidate != r.Entries[0].Fingerprint {
		t.Fatal("stream did not preserve review metadata", err)
	}
	if err := mustClean(t).WriteJSON(shortWriter{}); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal("flush failure ignored")
	}
	if _, err := ReadReport(strings.NewReader(`{"entries":[],"repeated":0,"version":1}`)); err != nil {
		t.Fatal("field order affected validation", err)
	}
	for _, bad := range []string{
		`{"version":1,"entries":[]}`,
		`{"version":1,"repeated":0,"entries":null}`,
		`{"version":1,"repeated":0,"entries":[null]}`,
		`{"version":1,"repeated":0,"entries":[{"合成字段":0}]}`,
		`{"version":1,"repeated":0,"entries":[}`,
		`{"version":1,"repeated":0,"entries":[],"entries":[]}`,
		`{"version":1,"repeated":0,"entries":[],"v":0}`,
		`{"version":1,"repeated":0,"entries":[]} null`,
		`{"version":1,"repeated":0,"entries":[]`,
		`{"version":1,"repeated":false,"entries":[]}`,
		`{"version":"合成字段","repeated":0,"entries":[]}`,
	} {
		if _, err := ReadReport(strings.NewReader(bad)); err == nil || strings.Contains(err.Error(), "合成字段") {
			t.Fatal("invalid or unsafe report parsing")
		}
	}
}
