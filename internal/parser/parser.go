// Package parser reads local statements by content and transaction headers.
package parser

import (
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

type WeChatParser struct{}
type AlipayParser struct{}

// Columns overrides individual bank header labels. Empty fields use built-in aliases.
type Columns struct {
	Date, Time, Amount, Debit, Credit, Direction                               string
	Merchant, Description, Account, Reference, OriginalReference, Status, Type string
}

type GenericBankCSVParser struct{ Columns Columns }

type emitFunc = func(model.Transaction) error

// Parse reads a CSV stream with an explicit source, useful for ambiguous headers.
func (WeChatParser) Parse(r io.Reader, emit emitFunc) error {
	return parseCSV(r, &table{source: model.WeChat, emit: emit})
}
func (AlipayParser) Parse(r io.Reader, emit emitFunc) error {
	return parseCSV(r, &table{source: model.Alipay, emit: emit})
}
func (p GenericBankCSVParser) Parse(r io.Reader, emit emitFunc) error {
	return parseCSV(r, &table{source: model.Bank, custom: p.Columns, emit: emit})
}

// ParseFile infers the wallet or bank from the file contents. The callback is
// synchronous. On error, callers should discard all rows from this import.
func ParseFile(path string, emit emitFunc) error {
	return parseFile(path, table{emit: emit})
}

// ParseUpload accepts a size-limited stream. The extension is deliberately
// ignored: banks also export delimited text or HTML under Excel filenames.
func ParseUpload(name string, r io.Reader, emit emitFunc) error {
	return ParseUploadWithLabel(name, "", r, emit)
}

// ParseUploadWithLabel applies an optional explicit alias to the entire upload.
// An empty override allows per-row, ZIP member and basename labels, in that order.
func ParseUploadWithLabel(name, label string, r io.Reader, emit emitFunc) error {
	label = strings.TrimSpace(label)
	if !model.ValidAccountLabel(label) {
		return errors.New("invalid account label")
	}
	t := table{emit: emit, overrideLabel: label}
	t.setFile(name)
	return parseStatement(r, t, &archiveBudget{remaining: maxArchiveBytes})
}

func (p GenericBankCSVParser) ParseFile(path string, emit emitFunc) error {
	return parseFile(path, table{source: model.Bank, custom: p.Columns, emit: emit})
}

func parseFile(path string, t table) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	t.setFile(path)
	return parseStatement(f, t, &archiveBudget{remaining: maxArchiveBytes})
}

type table struct {
	filename, bank, tail, platform, sheet string
	fileLabel, overrideLabel              string
	fileAccount                           string
	source                                model.Source
	custom                                Columns
	emit                                  emitFunc
	cols                                  *indexes
	card                                  *cardRows
	started                               bool
	width                                 int
	excel, date1904                       bool
}

var errHeader = errors.New("no transaction header with date and amount")

func (t *table) consume(row []string, line int) error {
	for i := range row {
		row[i] = strings.TrimSpace(strings.TrimPrefix(row[i], "\ufeff"))
	}
	first := ""
	for _, field := range row {
		if field != "" {
			first = field
			break
		}
	}
	if first == "" {
		return nil
	}
	if t.card != nil || !t.started && (t.source == "" || t.source == model.Bank) {
		if handled, err := t.consumeCard(row, first, line); handled {
			return err
		}
	}
	if t.cols == nil {
		if t.source == "" {
			switch {
			case strings.Contains(first, "微信支付"):
				t.source = model.WeChat
			case strings.Contains(first, "支付宝"):
				t.source = model.Alipay
			}
		}
		cols, source := headers(row, t.custom)
		if cols == nil {
			t.readAccount(strings.Join(row, " "))
			if t.platform == "" {
				t.platform = orderPlatform(first)
			}
		} else {
			t.cols = cols
			t.width = len(row)
			if t.source == "" {
				if t.bank != "" || t.tail != "" {
					source = model.Bank
				}
				t.source = source
			}
		}
		return nil
	}
	if summary(first) {
		return nil
	}
	if len(row) > t.width {
		for _, v := range row[t.width:] {
			if v != "" {
				return fmt.Errorf("row %d: extra columns; check separators and quoting", line)
			}
		}
	}
	t.started = true
	tx, skip, err := t.transaction(row, line)
	if errors.Is(err, errTime) || errors.Is(err, ErrCurrency) {
		// Repeated page headers in printed or concatenated statements.
		if c, _ := headers(row, t.custom); c != nil && reflect.DeepEqual(c, t.cols) {
			return nil
		}
	}
	if err != nil {
		return fmt.Errorf("row %d: %w", line, err)
	}
	if skip {
		return nil
	}
	return t.emit(tx)
}

func summary(first string) bool {
	for _, prefix := range []string{"合计", "交易合计", "小计", "总计", "收入：", "支出：", "收入:", "支出:", "不计收支：", "说明：", "注：", "----", "===="} {
		if strings.HasPrefix(first, prefix) {
			return true
		}
	}
	return strings.HasPrefix(first, "共") && strings.Contains(first, "笔")
}
