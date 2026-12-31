package main

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/exporter"
	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/internal/parser"
	"github.com/JensenHeDev/bill-cleaner/internal/review"
)

type statement struct {
	path    string
	label   string
	size    int64
	scan    bool
	checked string
}

func selectStatements(paths []string) ([]statement, error) {
	if len(paths) == 0 || len(paths) > maxFiles {
		return nil, errors.New("请选择 1 至 32 份账单。")
	}
	var total int64
	var files []statement
	for i, path := range paths {
		f, err := os.Open(path)
		if err != nil {
			return nil, fmt.Errorf("无法打开第 %d 个文件，请检查文件权限。", i+1)
		}
		info, err := f.Stat()
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			f.Close()
			return nil, fmt.Errorf("第 %d 项不是有效文件。", i+1)
		}
		var head [16]byte
		n, _ := f.Read(head[:])
		f.Close()
		if info.Size() > maxBytes-total {
			return nil, errors.New("每批文件合计不能超过 64 MiB。")
		}
		total += info.Size()
		prefix := string(head[:n])
		scan := strings.HasPrefix(prefix, "%PDF-") || strings.HasPrefix(prefix, "\x89PNG") || strings.HasPrefix(prefix, "\xff\xd8\xff") || strings.HasPrefix(prefix, "GIF8") || strings.HasPrefix(prefix, "BM") || strings.HasPrefix(prefix, "II*\x00") || strings.HasPrefix(prefix, "MM\x00*") || (len(prefix) >= 12 && prefix[8:12] == "WEBP")
		files = append(files, statement{path: path, size: info.Size(), scan: scan})
	}
	return files, nil
}

type localReport struct {
	session *review.Session
	id      string
	inputs  []string
}

func readStatements(files []statement) (*engine.Report, error) {
	if len(files) == 0 || len(files) > maxFiles {
		return nil, errors.New("请先选择账单。")
	}
	var estimate, total int64
	for _, file := range files {
		if file.size <= 0 || file.size > maxBytes-total {
			return nil, errors.New("文件合计过大。")
		}
		total += file.size
		switch strings.ToLower(filepath.Ext(file.path)) {
		case ".csv", ".tsv", ".txt":
			estimate += file.size / 40
		}
	}
	batch := engine.NewImport(int(min(128<<10, max(256, estimate))))
	emit := func(t model.Transaction) error {
		if batch.Len() >= maxRows {
			return errors.New("row limit")
		}
		batch.AddParsed(t)
		return nil
	}
	for i, file := range files {
		before := batch.Len()
		var err error
		if file.scan {
			if file.checked == "" {
				return nil, errors.New("图片或 PDF 必须先核对识别结果。")
			}
			err = parser.ParseUploadWithLabel(filepath.Base(file.path), file.label, strings.NewReader(file.checked), emit)
		} else {
			f, e := os.Open(file.path)
			if e != nil {
				return nil, fmt.Errorf("第 %d 个文件无法打开。", i+1)
			}
			info, e := f.Stat()
			if e != nil || !info.Mode().IsRegular() || info.Size() != file.size {
				f.Close()
				return nil, errors.New("文件已变化，请重新选择。")
			}
			err = parser.ParseUploadWithLabel(filepath.Base(file.path), file.label, io.NewSectionReader(f, 0, file.size), emit)
			f.Close()
		}
		if err != nil {
			if batch.Len() >= maxRows {
				return nil, errors.New("每批最多 50 万笔交易，请分批导入。")
			}
			return nil, statementError(i+1, err)
		}
		if batch.Len() == before {
			return nil, fmt.Errorf("第 %d 个文件中没有可导入的交易。", i+1)
		}
	}
	report := batch.Finish()
	if _, err := report.Summary(); err != nil {
		return nil, errors.New("账单合计超出了金额范围。")
	}
	return report, nil
}

func openLocal(root, id string, files []statement) (*localReport, error) {
	raw, err := readMerchantAliases(root)
	if err != nil {
		return nil, errors.New("个人经营商户配置无法读取，请检查 merchant-aliases.json。")
	}
	var report *engine.Report
	var inputs []string
	if id == "" {
		report, err = readStatements(files)
		if err != nil {
			return nil, err
		}
		id, err = storeBatch(root, report)
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			inputs = append(inputs, f.path)
		}
	} else {
		if !validBatch(id) {
			return nil, errors.New("无效的报告编号。")
		}
		report, err = loadReport(filepath.Join(root, id+".json"))
		if err != nil {
			return nil, errors.New("无法读取这份报告，请检查文件是否完整。")
		}
	}
	save, err := openChanges(filepath.Join(root, id+".jsonl"), report)
	if err != nil {
		return nil, errors.New("复核记录无法读取，请检查备份。")
	}
	session := review.Open(report, save)
	if err = session.SetMerchants(review.ContactNames(raw)); err != nil {
		return nil, err
	}
	return &localReport{session, id, inputs}, nil
}

func (r *localReport) export(root, path, format string, period url.Values) error {
	out, err := filepath.EvalSymlinks(filepath.Dir(path))
	base, rootErr := filepath.EvalSymlinks(root)
	if err != nil || rootErr != nil || strings.EqualFold(out, base) {
		return errors.New("请选择本地报告目录以外的导出位置。")
	}
	rows, err := r.session.Rows(period)
	if err != nil {
		return err
	}
	src := append([]string{filepath.Join(root, r.id+".json"), filepath.Join(root, r.id+".jsonl")}, r.inputs...)
	return publish(path, src, func(w io.Writer) error { return exporter.Write(w, format, rows) })
}
