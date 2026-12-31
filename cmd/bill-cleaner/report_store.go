package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/parser"
	"github.com/JensenHeDev/bill-cleaner/internal/review"
)

type reportStore struct{ root string }

func reportsDirectory() (string, error) {
	root, err := os.UserConfigDir()
	if runtime.GOOS == "windows" {
		// Keep statements under LocalAppData, outside roaming profiles.
		root, err = os.UserCacheDir()
	}
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "BillCleaner", "reports"), nil
}

const batchLayout = "20060102T150405.000000000Z"

func validBatch(id string) bool {
	when, err := time.Parse(batchLayout, id)
	return err == nil && when.Format(batchLayout) == id
}

type historyEntry struct {
	ID   string `json:"id"`
	Time string `json:"time"`
}

func (a reportStore) listHistory() ([]historyEntry, error) {
	files, err := os.ReadDir(a.root)
	if err != nil {
		return nil, err
	}
	items := make([]historyEntry, 0)
	for i := len(files) - 1; i >= 0; i-- {
		f := files[i]
		id, ok := strings.CutSuffix(f.Name(), ".json")
		if !ok || !validBatch(id) || !f.Type().IsRegular() {
			continue
		}
		when, _ := time.Parse(batchLayout, id)
		items = append(items, historyEntry{id, when.Local().Format("2006-01-02 15:04:05")})
	}
	return items, nil
}

func storeBatch(root string, report *engine.Report) (string, error) {
	// Saved rules apply to future desktop imports. The transfer
	// lists require a deliberate apply or rerun on each report.
	rules, ruleErr := readAudit(root)
	if ruleErr == nil && len(rules) > 0 {
		_, ruleErr = report.Reaudit(engine.AuditConfig{Rules: rules}, nil)
	}
	if ruleErr != nil {
		return "", errors.New("本机整理规则无法读取或应用，请检查规则文件和金额上限。")
	}
	id := time.Now().UTC().Format(batchLayout)
	path := filepath.Join(root, id+".json")
	logPath := filepath.Join(root, id+".jsonl")
	// Reserve this timestamp exclusively, including across processes.
	log, createErr := os.OpenFile(logPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if createErr != nil {
		return "", errors.New("无法创建新的复核记录，请稍后重试。")
	}
	log.Close()
	if err := publish(path, []string{path}, report.WriteJSON); err != nil {
		_ = os.Remove(logPath)
		return "", errors.New("报告保存失败，请检查磁盘空间和目录权限。")
	}
	return id, nil
}

func loadReport(path string) (*engine.Report, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	report, err := engine.ReadReport(f)
	if err != nil {
		return nil, fmt.Errorf("report: %w", err)
	}
	return report, nil
}

func decodeAudit(r io.Reader) ([]engine.AuditRule, error) {
	var rules []engine.AuditRule
	d := json.NewDecoder(r)
	d.DisallowUnknownFields()
	if d.Decode(&rules) != nil || rules == nil || d.Decode(new(any)) != io.EOF || !engine.ValidAuditRules(rules) {
		return nil, errors.New("invalid audit rules")
	}
	return rules, nil
}
func readAudit(root string) ([]engine.AuditRule, error) {
	if root == "" {
		return nil, errors.New("settings unavailable")
	}
	f, err := os.Open(filepath.Join(root, "audit-rules.json"))
	if errors.Is(err, os.ErrNotExist) {
		return []engine.AuditRule{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return decodeAudit(f)
}
func auditLoader(root string) review.LoadAudit {
	return func() (engine.AuditConfig, error) {
		rules, err := readAudit(root)
		config := engine.AuditConfig{Rules: rules}
		if err != nil {
			return config, err
		}
		f, err := os.Open(filepath.Join(root, "transfer-lists.json"))
		if errors.Is(err, os.ErrNotExist) {
			return config, nil
		}
		if err != nil {
			return config, err
		}
		defer f.Close()
		var lists transferLists
		if !lists.decode(f) {
			return config, errors.New("invalid lists")
		}
		config.Names = review.ContactNames(*lists.Self + "\n" + *lists.Contacts)
		return config, nil
	}
}

// A fixed, per-user file
// keeps the lists available across restarts, independently of each report.
type transferLists struct {
	Self     *string `json:"self"`
	Contacts *string `json:"contacts"`
}

// Require both keys, including when clearing a list. A malformed request
// must not silently replace existing settings with empty strings.
func (lists *transferLists) decode(r io.Reader) bool {
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	return dec.Decode(lists) == nil && lists.Self != nil && lists.Contacts != nil && dec.Decode(new(any)) == io.EOF
}

const (
	maxFiles = 32
	maxBytes = 64 << 20
	maxRows  = 500000
)

func statementError(n int, err error) error {
	message := "无法读取。请检查是否有日期、金额或借贷列，以及交易行的格式。"
	var cardRow *parser.CardRowError
	switch {
	case errors.As(err, &cardRow):
		message = fmt.Sprintf("的第 %d 行附近有不完整的信用卡明细，请核对两列日期、交易金额和带正负号的入账金额。", cardRow.Line)
	case errors.Is(err, parser.ErrCurrency):
		message = "包含非人民币交易，请先按币种拆分。"
	case errors.Is(err, parser.ErrPDF):
		message = "包含 PDF，请解压后在导入页直接选择文字版 PDF。"
	case errors.Is(err, parser.ErrEncrypted):
		message = "已加密，请在本机解密表格或解压后再导入。"
	case errors.Is(err, parser.ErrUnsupported):
		message = "无法识别。请导出带日期和金额的表格，图片请在导入页直接选择。"
	}
	return fmt.Errorf("第 %d 个文件%s", n, message)
}
