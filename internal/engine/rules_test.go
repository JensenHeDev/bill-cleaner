package engine

import (
	"slices"
	"strings"
	"testing"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/testdata"
)

func TestPaymentPrefixAndMerchantAliases(t *testing.T) {
	for _, tc := range []struct {
		merchant string
		want     model.Category
	}{
		{"支付宝，上海拉扎斯信息科技有限公司", model.Dining},
		{"财付通-拉扎斯信息科技有限公司", model.Dining},
		{"上海拉扎斯", model.Dining},
		{"美团支付，美团极速优鲜（合成门店）", model.Shopping},
		{"财付通*美团极速优鲜", model.Shopping},
		{"支付宝，地铁乘车码", model.Transport},
		{"财付通，瑞幸咖啡", model.Dining},
		{"支付宝", model.Other},
		{"财付通", model.Other},
	} {
		tx := testdata.Expense(model.Bank, "SYN", 0, 101)
		tx.Merchant, tx.Description = tc.merchant, ""
		e := mustClean(t, tx).Entries[0]
		if e.Category != tc.want || e.Pending() != (tc.want == model.Other) || (e.Confidence < 70) != e.Pending() {
			t.Errorf("%s: got %s (%d)", tc.merchant, e.Category, e.Confidence)
		}
	}
}

func TestPlatformBusinessPriority(t *testing.T) {
	for _, tc := range []struct {
		merchant, keywords string
		category           model.Category
	}{
		{"三快在线", "美团单车、美团电单车、美团打车、美团快车、美团火车票、美团机票", model.Transport},
		{"美团", "美团买菜、小象超市、美团优选、美团闪购、美团超市、美团百货", model.Shopping},
		{"美团", "美团买药、美团大药房、美团健康、美团体检", model.Medical},
		{"三快在线", "美团门票、美团酒店、美团民宿、美团景点、猫眼、美团ktv、美团洗浴、美团足疗", model.Entertainment},
		{"", "美团外卖、美团美食、美团餐饮、美团团购、大众点评、美团、三快在线", model.Dining},
		{"京东世纪贸易", "京东健康、京东大药房", model.Medical},
		{"网银在线", "京东外卖", model.Dining},
		{"", "京东超市、京东到家、京东小时购、七鲜、7fresh、京东商城、京东自营、京东物流、京东快递、京东世纪贸易、网银在线、京东", model.Shopping},
		{"浙江天猫网络", "阿里健康", model.Medical},
		{"淘宝", "淘票票、大麦、飞猪酒店、飞猪门票", model.Entertainment},
		{"浙江淘宝网络", "飞猪机票、飞猪火车票、高德打车", model.Transport},
		{"淘宝", "饿了么", model.Dining},
		{"", "淘宝买菜、淘宝闪购、淘鲜达、盒马、闲鱼、菜鸟、天猫、淘宝、浙江淘宝网络、浙江天猫网络、抖音小店、拼多多、APPLE Store、costco", model.Shopping},
		{"支付宝", "聚餐、微信红包、亲属卡、转账给合成商户、公益", model.Social},
		{"财付通", "话费充值、联通、物业、移动、宽带、家政", model.Housing},
		{"携程", "携程机票、携程火车票、去哪儿机票、T3出行、etc", model.Transport},
		{"", "APP STORE、Apple Music、iCloud、steam、playstation、B站", model.Entertainment},
	} {
		for word := range strings.SplitSeq(tc.keywords, "、") {
			tx := testdata.Expense(model.Bank, "SYN", 0, 101)
			tx.Merchant, tx.Description = tc.merchant, word
			e := mustClean(t, tx).Entries[0]
			if e.Kind != model.Expense || e.Category != tc.category || e.Pending() {
				t.Errorf("%s / %s: got %s %s (%d)", tc.merchant, word, e.Kind, e.Category, e.Confidence)
			}
		}
	}
}

func TestReopenBeforeTransferRuleUpgrade(t *testing.T) {
	// Simulate two already-normalized entries saved by the old classifier.
	old := testdata.Expense(model.Bank, "SYN-OLD", 0, 5)
	old.Merchant, old.Confidence = "京东白条还款", 88
	old.Category = model.Shopping
	fee := testdata.Expense(model.Bank, "SYN-FEE", 1, 5)
	fee.Merchant, fee.Confidence = "提现手续费", 100
	if old.Normalize() != nil || fee.Normalize() != nil {
		t.Fatal("normalization failed")
	}
	fee.Kind = model.Transfer
	report := Report{Version: 1, Entries: []Entry{{Transaction: old}, {Transaction: fee, OriginalKind: model.Expense}}}
	if err := report.Validate(); err != nil {
		t.Fatal(err)
	}
	if report.Entries[0].Kind != model.Expense || report.Entries[1].Kind != model.Transfer {
		t.Fatal("reopening an old report must preserve the saved directions")
	}
}

func TestSplitPlatformNames(t *testing.T) {
	for _, tc := range []struct {
		merchant, detail string
		want             model.Category
	}{
		{"美团", "买药", model.Medical},
		{"京东", "健康", model.Medical},
		{"美团", "买菜", model.Shopping},
	} {
		tx := testdata.Expense(model.Bank, "SYN", 0, 1)
		tx.Merchant, tx.Description = tc.merchant, tc.detail
		if e := mustClean(t, tx).Entries[0]; e.Category != tc.want {
			t.Errorf("split business name %s / %s", tc.merchant, tc.detail)
		}
	}
}

func TestCapitalFlowsAndPaymentInstruments(t *testing.T) {
	for _, word := range strings.Fields(`信用卡还款 还信用卡 信用卡自动还款 自动还款 花呗还款 花呗自动还款 借呗还款 白条还款 京东白条还款 金条还款 美团月付还款 月付还款 分期还款 刷卡金入账
		账户互转 本人转账 跨行转账 跨行汇款 他行汇入 网银转账 手机银行转账 银联入账 银证转账 网商银行转账 提现 零钱提现 余额提现
		理财转入 理财转出 理财申购 理财赎回 基金申购 基金赎回 余额宝转入 余额宝转出 余利宝转入 余利宝转出 零钱通转入 零钱通转出 京东小金库 朝朝宝 活期宝`) {
		tx := testdata.Expense(model.Bank, "SYN", 0, 10)
		tx.Merchant, tx.Description = "", word
		e := mustClean(t, tx).Entries[0]
		if e.Kind != model.Transfer || e.Category != model.Other || e.Confidence != 100 || e.Pending() {
			t.Errorf("missed transfer %s", word)
		}
	}
	for _, word := range []string{"美团外卖 月付支付", "京东白条 京东超市", "淘宝 花呗分期", "京东小金库支付 火锅", "朝朝宝消费", "提现手续费", "信用卡还款服务费"} {
		tx := testdata.Expense(model.Bank, "SYN", 0, 10)
		tx.Merchant = word
		if mustClean(t, tx).Entries[0].Kind != model.Expense {
			t.Errorf("false transfer %s", word)
		}
	}
	for _, word := range []string{"京东白条还款", "美团月付还款", "花呗　还款"} {
		tx := testdata.Expense(model.Alipay, "SYN", 0, 10)
		tx.Description = word
		r, err := Clean([]model.Transaction{tx}, []Rule{{"合成", model.Dining, 90}})
		if err != nil || r.Entries[0].Kind != model.Transfer {
			t.Errorf("repayment must precede custom rule: %s", word)
		}
	}
}

func TestIncomeAndBareAcquirers(t *testing.T) {
	for _, word := range strings.Fields("工资 代发 薪资 奖金 报销 公积金 结息 利息 分红 退税 朝朝宝利息") {
		tx := testdata.Expense(model.Bank, "SYN", 0, 1)
		tx.Kind, tx.Description = model.Income, word
		if e := mustClean(t, tx).Entries[0]; e.Kind != model.Income || e.Pending() || e.Confidence < 90 || e.Category != model.Other {
			t.Errorf("missed income: %s", word)
		}
	}
	for _, word := range strings.Fields("财付通 支付宝 银联商务 拉卡拉 收钱吧 邮政储蓄银行") {
		tx := testdata.Expense(model.Bank, "SYN", 0, 1)
		tx.Merchant, tx.Description = word, "移动支付"
		if e := mustClean(t, tx).Entries[0]; !slices.Contains(e.Reasons, LowConfidence) || e.Category != model.Other {
			t.Errorf("guessed category for %s", word)
		}
	}
}
