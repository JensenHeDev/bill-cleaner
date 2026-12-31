package main

import (
	"os"
	"path/filepath"
	"testing"
)

func sample(name string) string { return filepath.Join("..", "..", "testdata", name) }

func read(t testing.TB, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
