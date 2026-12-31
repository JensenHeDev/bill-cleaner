package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/JensenHeDev/bill-cleaner/internal/i18n"
)

func TestLanguageSettings(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, uiSettingsFile)
	for _, tc := range []struct {
		data string
		want i18n.Language
		bad  bool
	}{
		{"", i18n.Chinese, false}, {`{}`, i18n.Chinese, false}, {`{"language":"en"}`, i18n.English, false},
		{`{"language":"unknown"}`, i18n.Chinese, false}, {`{"version":2,"language":"en-US"}`, i18n.Chinese, true},
		{`{"language":"en-US"}{}`, i18n.Chinese, true}, {"{", i18n.Chinese, true},
	} {
		if tc.data != "" {
			if err := os.WriteFile(path, []byte(tc.data), 0600); err != nil {
				t.Fatal(err)
			}
		}
		got, err := loadUISettings(root)
		if got.Language != tc.want || (err != nil) != tc.bad || got.Version != 1 {
			t.Errorf("%s: %+v %v", tc.data, got, err)
		}
	}
	if err := saveUISettings(root, uiSettings{Language: i18n.English}); err != nil {
		t.Fatal(err)
	}
	if err := saveUISettings(root, uiSettings{Language: "invalid"}); err == nil {
		t.Fatal("saved unsupported locale")
	}
	if got, err := loadUISettings(root); err != nil || got.Language != i18n.English {
		t.Fatal(got, err)
	}
}
