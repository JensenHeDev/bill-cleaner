package parser

import (
	"cmp"
	"path"
	"regexp"
	"strings"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

var (
	bankTitle  = regexp.MustCompile(`^(?:银行名称[:：]?)?([\p{Han}]{1,14}?银行)`)
	cardLabel  = regexp.MustCompile(`(?:^|[：:，,;； \t]|银行|信用卡)(?:卡号(?:后四位|尾号)?|账号|尾号|末四位)[:： ]*([0-9*Xx-]{4,32})`)
	lastFour   = regexp.MustCompile(`[0-9]{4}$`)
	cardNumber = regexp.MustCompile(`(?:[0-9*Xx][ -]?){6,24}([0-9]{4})`)
)

func fileStem(name string) string {
	name = path.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.TrimSpace(strings.TrimSuffix(name, path.Ext(name)))
	if name == "." || name == ".." {
		return ""
	}
	return cardNumber.ReplaceAllString(name, "****$1")
}

// Examine only preamble lines and the basename, never a counterparty column.
func (t *table) readAccount(text string) {
	compact := strings.Join(strings.Fields(text), "")
	if bank := bankTitle.FindStringSubmatch(compact); bank != nil {
		t.bank = bank[1]
	}
	if card := cardLabel.FindStringSubmatch(text); card != nil {
		t.tail = card[1]
	}
}

// AccountLabelFromFilename accepts one explicit [alias] in the basename.
// Never infer ownership from a parent directory, date, bank name or card tail.
func AccountLabelFromFilename(name string) string {
	stem := fileStem(name)
	if strings.Count(stem, "[") != 1 || strings.Count(stem, "]") != 1 {
		return ""
	}
	_, rest, _ := strings.Cut(stem, "[")
	raw, _, ok := strings.Cut(rest, "]")
	label := strings.TrimSpace(raw)
	if !ok || !model.ValidAccountLabel(label) || strings.Trim(label, "0123456789-.* ") == "" {
		return ""
	}
	return label
}

func (t *table) accountLabel(row string) string {
	return cmp.Or(t.overrideLabel, row, t.fileLabel)
}

func (t *table) setFile(name string) {
	t.filename = fileStem(name)
	t.fileAccount = ""
	title := t.filename
	if label := AccountLabelFromFilename(name); label != "" {
		t.fileLabel = label
		// A tag at the start must not hide a bank title or supply a card suffix.
		title = strings.TrimSpace(title[:strings.Index(title, "[")] + title[strings.Index(title, "]")+1:])
	}
	t.readAccount(title)
}

func (t *table) bankAccount(bank, account, card string) string {
	if bank == "" {
		bank = t.bank
	}
	if card == "" && accountTail(account) == "" {
		card = t.tail
	}
	if card != "" {
		card = strings.NewReplacer(" ", "", "-", "").Replace(card)
		if last := lastFour.FindString(card); last != "" {
			if accountTail(account) != last {
				account = strings.TrimSpace(account + " 尾号 " + last)
			}
		}
	}
	if account == "" && bank == "" && t.filename != "" {
		if t.fileAccount == "" {
			t.fileAccount = model.FileAccountPrefix + t.filename
		}
		return t.fileAccount
	}
	if bank != "" && !strings.Contains(account, bank) && !strings.Contains(account, "银行") {
		account = strings.TrimSpace(bank + " " + account)
	}
	return account
}

// Only surface four trailing digits, never a full account in list views.
func accountTail(account string) string {
	if strings.HasPrefix(account, model.FileAccountPrefix) {
		return ""
	}
	return lastFour.FindString(strings.TrimRight(account, "）) ]】"))
}

func orderPlatform(value string) string {
	for _, name := range []string{"美团", "淘宝", "京东", "天猫"} {
		if strings.HasPrefix(value, name) {
			return name
		}
	}
	return ""
}

func (c *indexes) describe(row []string) string {
	parts := []string{}
	seen := make(map[string]bool)
	for _, col := range c.details {
		text := get(row, col)
		// Preserve a separate payee column even when the counterparty is
		// just a payment channel and a free-text memo repeats the name.
		if col == c.payee && text != "" {
			text = "收款主体：" + text
		}
		if text != "" && !seen[text] {
			parts = append(parts, text)
			seen[text] = true
			// PDF summaries can already contain the structured venue.
			for part := range strings.SplitSeq(text, " · ") {
				seen[part] = true
			}
		}
	}
	// A business ID identifies the payee, never an order for refund matching.
	// Keep it in the source memo so all five exports retain the evidence.
	if id := get(row, c.merchantID); id != "" && !seen["商户号："+id] {
		parts = append(parts, "商户号："+id)
	}
	return strings.Join(parts, " · ")
}
