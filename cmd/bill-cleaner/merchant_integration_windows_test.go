package main

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/review"
	"github.com/JensenHeDev/bill-cleaner/testdata"
)

func TestLocalMerchantLifecycle(t *testing.T) {
	root, dir := t.TempDir(), t.TempDir()
	var names []string
	for name, contents := range map[string]string{"[旧号]微信.csv": testdata.MerchantPaymentCSV, "[经营卡]银行.csv": testdata.MerchantReceiptCSV, "[副号]支付宝.csv": testdata.MerchantOtherCSV} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
		names = append(names, path)
	}
	files, err := selectStatements(names)
	if err != nil {
		t.Fatal(err)
	}
	for i, f := range files {
		if strings.Contains(f.path, "微信") {
			files[i].label = "主号"
		}
	}
	if err = saveMerchantAliases(root, testdata.MerchantAlias); err != nil {
		t.Fatal(err)
	}
	local, err := openLocal(root, "", files)
	if err != nil {
		t.Fatal(err)
	}
	p, err := local.session.Query(url.Values{"view": {"offsettable"}})
	if err != nil || p.MatchedCount != 2 || p.Items[1].AccountLabel != "主号" || p.Items[0].AccountLabel != "经营卡" {
		t.Fatal("account labels", err)
	}
	item := p.Items[1]
	if text := (&surface{}).offsetText(item); !strings.Contains(text, "主号") || !strings.Contains(text, "经营卡") || !strings.Contains(text, "+1.00") || !strings.Contains(text, "100.00") || !strings.Contains(text, "101.00") {
		t.Fatal("preview")
	}
	h := item.Offset
	d := review.MerchantDecision{Revision: p.Revision, ExpenseID: h.ExpenseID, IncomeID: h.IncomeID, DeltaCents: h.DeltaCents, Confirm: true}
	if err = local.session.DecideMerchant(d); err != nil {
		t.Fatal(err)
	}
	again, err := openLocal(root, local.id, nil)
	if err != nil {
		t.Fatal(err)
	}
	p, err = again.session.Query(url.Values{"view": {"all_valid"}})
	if err != nil || p.Exported != 4 || p.PeriodSummary.Benefit != "1.00" || p.MatchedCount != 3 {
		t.Fatal("statistics")
	}
	if detail, ok := again.session.Detail(h.IncomeID); !ok || detail.PairedWith.AccountLabel != "主号" {
		t.Fatal("link")
	}
	for _, format := range []string{"json", "ledger", "csv", "beancount", "xlsx"} {
		if err = again.export(root, filepath.Join(dir, "out."+format), format, nil); err != nil {
			t.Fatal(format, err)
		}
	}
}

func TestGroupJournalReplay(t *testing.T) {
	for _, withdraw := range []bool{true, false} {
		root := t.TempDir()
		r, err := engine.Clean(testdata.SettlementRows(100, true), nil)
		if err != nil {
			t.Fatal(err)
		}
		id, err := storeBatch(root, r)
		if err != nil {
			t.Fatal(err)
		}
		if err = saveMerchantAliases(root, testdata.MerchantAlias); err != nil {
			t.Fatal(err)
		}
		local, err := openLocal(root, id, nil)
		if err != nil {
			t.Fatal(err)
		}
		groups, err := local.session.Settlements(nil, nil)
		if err != nil || len(groups.Groups) != 2 {
			t.Fatal("combinations", err)
		}
		g := groups.Groups[0]
		if g.Withdrawal != withdraw {
			g = groups.Groups[1]
		}
		d := g.Decision
		d.Confirm = true
		if err = local.session.DecideMerchant(d); err != nil {
			t.Fatal(err)
		}
		if err = saveMerchantAliases(root, ""); err != nil {
			t.Fatal(err)
		}
		again, err := openLocal(root, id, nil)
		if err != nil {
			t.Fatal(err)
		}
		p, _ := again.session.Query(url.Values{"view": {"all_valid"}})
		if p.Confirmed != len(g.Payments)+1 {
			t.Fatal("missing legs")
		}
		for _, format := range []string{"json", "ledger", "csv", "beancount", "xlsx"} {
			if err = again.export(root, filepath.Join(t.TempDir(), "out."+format), format, nil); err != nil {
				t.Fatal(err)
			}
		}
		d.Revision, d.Undo = p.Revision, true
		if err = again.session.DecideMerchant(d); err != nil {
			t.Fatal(err)
		}
		if _, err = openLocal(root, id, nil); err != nil {
			t.Fatal(err)
		}
	}
}
