//go:build !desktop

package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/internal/parser"
)

// Never use an upload name as a path, persist a raw statement or echo a cell.
// Publish nothing unless every file has been parsed and reconciled.
func importStatements(w http.ResponseWriter, r *http.Request) (*engine.Report, error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes+(1<<20))
	reader, err := r.MultipartReader()
	if err != nil {
		return nil, errors.New("请先选择账单文件。")
	}
	// A bounded size hint avoids repeated copies of the entire transaction
	// slice. Unknown/chunked requests and compressed XLSX still grow as needed.
	reserve := min(128<<10, max(256, r.ContentLength/40))
	rows := engine.NewImport(int(reserve))
	remaining := int64(maxBytes)
	var label string
	n := 1
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			var limit *http.MaxBytesError
			if errors.As(err, &limit) {
				return nil, limit
			}
			return nil, errors.New("未能读完账单，请重新选择文件。")
		}
		if n > maxFiles {
			return nil, fmt.Errorf("每批最多导入 %d 个文件。", maxFiles)
		}
		if part.FormName() == "account_label" && part.FileName() == "" && label == "" {
			data, e := io.ReadAll(io.LimitReader(part, 129))
			label = strings.TrimSpace(string(data))
			if e != nil || len(data) > 128 || label == "" || !model.ValidAccountLabel(label) {
				return nil, fmt.Errorf("第 %d 个账户标签无效，请使用不超过 32 字的简称。", n)
			}
			continue
		}
		if part.FormName() != "files" || part.FileName() == "" {
			return nil, fmt.Errorf("第 %d 项不是账单文件，请重新选择。", n)
		}
		start := rows.Len()
		stream := &io.LimitedReader{R: part, N: remaining + 1}
		err = parser.ParseUploadWithLabel(part.FileName(), label, stream, func(tx model.Transaction) error {
			if rows.Len() >= maxRows {
				return errors.New("row limit")
			}
			rows.AddParsed(tx)
			return nil
		})
		if stream.N == 0 {
			return nil, &http.MaxBytesError{Limit: maxBytes}
		}
		remaining = stream.N - 1
		if err != nil {
			if rows.Len() >= maxRows {
				return nil, errors.New("每批最多处理 50 万笔交易，请分批导入。")
			}
			return nil, statementError(n, err)
		}
		if rows.Len() == start {
			return nil, fmt.Errorf("第 %d 个文件中没有可导入的交易。", n)
		}
		n++
		label = ""
	}
	if label != "" {
		return nil, errors.New("账户标签缺少对应文件。")
	}
	if rows.Len() == 0 {
		return nil, errors.New("请先选择账单文件。")
	}
	report := rows.Finish()
	if _, err = report.Summary(); err != nil {
		return nil, errors.New("账单金额合计超出支持范围。")
	}
	return report, nil
}
