//go:build !desktop

package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JensenHeDev/bill-cleaner/testdata"
)

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestPublishFailure(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "previous.json")
	prev := []byte("previous")
	writeFile(t, dest, prev)
	failure := errors.New("simulated failure")
	err := publish(dest, nil, func(w io.Writer) error {
		if _, err := io.WriteString(w, "incomplete"); err != nil {
			return err
		}
		return failure
	})
	if !errors.Is(err, failure) || !bytes.Equal(read(t, dest), prev) {
		t.Fatal("previous output lost", err)
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 {
		t.Fatal("staging file left behind", err)
	}
	if err := publish(dest, []string{dest}, func(w io.Writer) error { return nil }); err == nil {
		t.Fatal("same path allowed")
	}
	alias := filepath.Join(dir, "alias")
	if err := os.Link(dest, alias); err == nil {
		if err := publish(dest, []string{alias}, func(w io.Writer) error { return nil }); err == nil {
			t.Fatal("hardlink allowed")
		}
	}
}

func TestCLIFailures(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "out")
	report := filepath.Join(dir, "report.json")
	invalid := filepath.Join(dir, "invalid.json")
	broken := filepath.Join(dir, "broken.csv")
	rules := filepath.Join(dir, "rules.json")
	book := filepath.Join(dir, "broken.xlsx")
	statement := filepath.Join(dir, "input.csv")
	writeFile(t, statement, read(t, sample("bank.csv")))
	writeFile(t, rules, read(t, sample("rules.json")))
	writeFile(t, broken, append(read(t, statement), []byte("20260203,13:05:06,合成错误,无效金额,合成错误,B003\n")...))
	writeFile(t, book, testdata.Workbook("<合成错误></wrong>", "", ""))
	writeFile(t, invalid, []byte(`{"合成错误":"invalid"}`))
	execute(t, "clean", "-out", report, statement)
	writeFile(t, dest, []byte("previous"))
	files := []string{statement, rules, report, dest}
	before := make(map[string][]byte)
	for _, p := range files {
		before[p] = read(t, p)
	}
	for _, args := range [][]string{
		{"clean", "-out", dest, statement, broken},
		{"clean", "-out", dest, book},
		{"clean", "-out", dest, "-rules", invalid, statement},
		{"clean", "-out", dest, "-rules", dir + "/missing", statement},
		{"clean", "-out", statement, statement},
		{"clean", "-out", rules, "-rules", rules, statement},
		{"export", "-out", report, report},
		{"export", "-out", dest, "-format", "invalid", report},
		{"export", "-out", dest, invalid},
		{"export", "-out", dir, report},
		{"export", "-out", filepath.Join(dir, "missing", "out"), report},
		{"inspect", invalid},
		{"inspect", dir + "/missing"},
	} {
		var out bytes.Buffer
		err := run(args, &out)
		if err == nil || strings.Contains(err.Error(), "合成错误") || out.Len() != 0 {
			t.Fatalf("%s: expected private failure", args[0])
		}
		for _, p := range files {
			if !bytes.Equal(before[p], read(t, p)) {
				t.Fatalf("%s: modified input or previous output", args[0])
			}
		}
	}
	if files, err := filepath.Glob(filepath.Join(dir, ".bill-cleaner-*")); err != nil || len(files) > 0 {
		t.Fatal("leftover temporary files", err)
	}
}
