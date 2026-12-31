package parser

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

type archiveBudget struct {
	remaining uint64
	bundle    bool
}

func parseArchive(r io.ReaderAt, size int64, t table, budget *archiveBudget) error {
	book, err := zip.NewReader(r, size)
	if err != nil {
		return errors.New("invalid ZIP container")
	}
	if len(book.File) > maxEntries {
		return errLimit
	}
	seen := make(map[string]bool)
	var xmlFile *zip.File
	excel := false
	for _, f := range book.File {
		if f.Flags&1 != 0 {
			return ErrEncrypted
		}
		if f.UncompressedSize64 > maxMemberBytes || f.UncompressedSize64 > budget.remaining {
			return errLimit
		}
		budget.remaining -= f.UncompressedSize64
		if seen[f.Name] {
			return errors.New("duplicate ZIP entry")
		}
		seen[f.Name] = true
		switch {
		case f.Name == "xl/workbook.xml", path.Dir(f.Name) == "xl/worksheets":
			excel = true
		case f.Name == "content.xml", f.Name == "word/document.xml":
			xmlFile = f
		}
	}
	if excel {
		return readWorkbook(book, t)
	}
	if xmlFile != nil {
		src, err := xmlFile.Open()
		if err != nil {
			return err
		}
		defer src.Close()
		return parseMarkup(src, t, "")
	}
	// A ZIP bundle may contain ordinary statements and packaged spreadsheets.
	// Never extract paths to disk or recursively expand nested bundles.
	if budget.bundle {
		return errors.New("nested ZIP bundles are not supported")
	}
	budget.bundle = true
	count := 0
	for _, f := range book.File {
		if f.FileInfo().IsDir() || strings.HasPrefix(f.Name, "__MACOSX/") || path.Base(f.Name) == ".DS_Store" {
			continue
		}
		count++
		if count > 32 {
			return errLimit
		}
		src, err := f.Open()
		if err != nil {
			return err
		}
		child := t
		child.bank, child.tail = "", ""
		child.setFile(f.Name)
		emitted := false
		child.emit = func(tx model.Transaction) error { emitted = true; return t.emit(tx) }
		err = parseStatement(src, child, budget)
		if err == nil {
			_, err = io.Copy(io.Discard, src)
			if !emitted && err == nil {
				err = errHeader
			}
		}
		src.Close()
		if err != nil {
			return fmt.Errorf("ZIP entry %d: %w", count, err)
		}
	}
	if count == 0 {
		return errHeader
	}
	return nil
}
