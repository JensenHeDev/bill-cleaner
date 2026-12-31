package exporter

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"
)

func TestAllAnnotationExports(t *testing.T) {
	tx := synthetic(t)
	tx.Note = "=合成备注"
	tx.Tags = "订阅\n软件"
	tx.MerchantReference = "00008"
	tx.Venue = "合成场所"
	for _, format := range formats {
		data := output(t, format, tx)
		if format == "xlsx" {
			z, err := zip.NewReader(bytes.NewReader([]byte(data)), int64(len(data)))
			if err != nil {
				t.Fatal(err)
			}
			f, err := z.Open("xl/worksheets/sheet1.xml")
			if err != nil {
				t.Fatal(err)
			}
			b, err := io.ReadAll(f)
			f.Close()
			if err != nil {
				t.Fatal(err)
			}
			data = string(b)
			if !strings.Contains(data, "A1:X2") || strings.Contains(data, "<f>") {
				t.Fatal("sheet filter or escaping")
			}
		}
		if format == "csv" && !strings.Contains(data, "'=合成备注") {
			t.Fatal("formula guard")
		}
		if format == "ledger" || format == "json" {
			var rows []struct {
				Tags []string
				Note string
			}
			if json.Unmarshal([]byte(data), &rows) != nil || len(rows) != 1 || len(rows[0].Tags) != 2 || rows[0].Note != tx.Note {
				t.Fatal("annotation schema")
			}
		}
		for _, value := range []string{"合成备注", "订阅", "软件", "00008", "合成场所"} {
			if !strings.Contains(data, value) {
				t.Fatal(format, "missing metadata")
			}
		}
	}
}
