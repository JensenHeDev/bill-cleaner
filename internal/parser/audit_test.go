package parser

import (
	"github.com/JensenHeDev/bill-cleaner/internal/engine"
	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/testdata"
	"testing"
)

func TestMultiCardAndMarketplaceAudit(t *testing.T) {
	tx := parseOrders(t, testdata.CSV(
		[]string{"日期", "金额", "交易对方", "本方账号", "流水号", "商户单号", "交易场所", "摘要"},
		[]string{"2026-01-02", "-15", "财付通", "****0001", "001", "0007", "合成门店", "无卡支付"},
		[]string{"2026-01-02", "-15", "财付通", "****0002", "001", "0008", "合成门店", "无卡支付"}))
	if len(tx) != 2 || tx[0].Fingerprint == tx[1].Fingerprint || tx[0].MerchantReference != "0007" || tx[0].Venue != "合成门店" {
		t.Fatal("card collision or lost context")
	}
	wallet := tx[0]
	wallet.Source = model.WeChat
	wallet.CardTail = "0003"
	wallet.Fingerprint = ""
	report, err := engine.Clean([]model.Transaction{tx[0], wallet}, nil)
	if err != nil || len(report.Transactions()) != 2 || report.Validate() != nil {
		t.Fatal("conflicting cards excluded")
	}
	for _, platform := range []string{"美团", "淘宝", "京东"} {
		orders := parseOrders(t, testdata.CSV([]string{"订单来源", "交易时间", "付款完成时间", "买家实际支付金额", "订单金额", "店铺名", "订单状态"},
			[]string{platform, "2026-01-01", "2026-01-02", "17.68", "25", "合成门店", "已完成"},
			[]string{platform, "", "", "", "", "", "订单已取消"}))
		if len(orders) != 1 || orders[0].Platform != platform || orders[0].AmountCents != 1768 || orders[0].Time.Day() != 2 || orders[0].Kind != model.Expense {
			t.Fatal("marketplace mapping")
		}
	}
}
