package i18n

import (
	"fmt"
	"regexp"
	"slices"
	"testing"
)

func TestCatalog(t *testing.T) {
	verbs := regexp.MustCompile("%[ds%]")
	for source, value := range english {
		if value == "" || !slices.Equal(verbs.FindAllString(source, -1), verbs.FindAllString(value, -1)) {
			t.Errorf("invalid translation of %q", source)
		}
	}
	const party = "收入 · 账单 · 支出"
	if English.Text(party) != party || Chinese.Text("应用设置") != "应用设置" || English.Message("关键词 · "+party) != "Keyword · "+party {
		t.Fatal("translated data")
	}
	if got := fmt.Sprintf(English.Text("%s（收 %d 笔，支 %d 笔）"), party, 1, 2); got != party+" (1 in, 2 out)" {
		t.Fatal(got)
	}
	if got := English.Message("第 3 个文件包含非人民币交易，请先按币种拆分。"); got != "File 3 has non-CNY transactions. Split the statement by currency." {
		t.Fatal(got)
	}
}

func TestBadgeKeepsUserLabel(t *testing.T) {
	const label = "账单 7 · 尾号 1234"
	if got := English.Badge(label+" · 尾号 4321 · 账单 1", label); got != label+" · Card 4321 · Statement 1" {
		t.Fatal(got)
	}
	if got := English.Badge(label, label); got != label {
		t.Fatal(got)
	}
}
