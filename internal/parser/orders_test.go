package parser

import (
	"bytes"
	"io"
	"testing"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/testdata"
)

func parseOrders(t *testing.T, input io.Reader) []model.Transaction {
	t.Helper()
	var got []model.Transaction
	if err := ParseUpload("synthetic", input, func(tx model.Transaction) error {
		got = append(got, tx)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestPlatformOrderHeadersAndStatuses(t *testing.T) {
	for _, aliases := range [][5]string{
		{"下单时间", "实付金额（元）", "订单标题", "订单状态", "订单号"},
		{"支付时间", "支付金额", "商品名称", "交易状态", "交易单号"},
		{"创建时间", "订单金额", "交易内容", "订单状态", "订单编号"},
	} {
		rows := [][]string{
			{aliases[0], aliases[1], "商户名称", aliases[2], aliases[3], aliases[4]},
			{"2024-02-29 12:08:41", "23.08", "三快在线", "美团单车", "已完成", "SYN-A"},
		}
		for _, status := range []string{"已退款", "已取消", "交易关闭", "退款成功", "订单关闭", "待付款", "支付失败"} {
			rows = append(rows, []string{"", "", "", "", status, "SYN-CLOSED"})
		}
		got := parseOrders(t, testdata.CSV(rows...))
		if len(got) != 1 || got[0].Kind != model.Expense || got[0].AmountCents != 2308 ||
			got[0].Time.Hour() != 12 || got[0].Merchant != "三快在线" || got[0].Description != "美团单车" || got[0].Reference != "SYN-A" {
			t.Fatalf("wrong mapping for %v", aliases)
		}
	}
}

func TestOrderPaymentPriorityAndRefundFlows(t *testing.T) {
	got := parseOrders(t, testdata.CSV(
		[]string{"创建时间", "支付时间", "订单金额", "实付金额", "订单状态", "商品名称", "订单号", "收/支", "原订单号"},
		[]string{"2024-01-31", "2024-02-01", "50", "45.01", "交易成功", "京东到家", "SYN-A", "", ""},
		[]string{"2024-03-01", "", "5", "5", "退款成功", "退款", "SYN-B", "退款", "SYN-A"},
		[]string{"2024-03-02", "", "1", "1", "已退款", "淘宝闪购", "SYN-C", "支出", ""},
		[]string{"2024-03-03", "", "1", "1", "已完成", "合成收入", "SYN-D", "收入", ""},
	))
	if len(got) != 3 || got[0].AmountCents != 4501 || got[0].Time.Month() != 2 ||
		got[1].Kind != model.Refund || got[1].OriginalReference != "SYN-A" || got[2].Kind != model.Income {
		t.Fatal("payment priority, refund or explicit direction lost")
	}
	bank := parseOrders(t, testdata.CSV([]string{"交易时间", "交易金额", "订单号"}, []string{"2024-03-01", "5.01", "SYN"}))
	if len(bank) != 1 || bank[0].Kind != model.Income {
		t.Fatal("bank amount sign overridden by reference column")
	}
}

func TestPlatformXLSX(t *testing.T) {
	sheet := `<row><c t="inlineStr"><is><t>下单时间</t></is></c><c t="inlineStr"><is><t>实付金额</t></is></c><c t="inlineStr"><is><t>订单标题</t></is></c><c t="inlineStr"><is><t>订单状态</t></is></c></row>
	<row><c><v>45351.5</v></c><c><v>9.09</v></c><c t="inlineStr"><is><t>淘宝买菜</t></is></c><c t="inlineStr"><is><t>已完成</t></is></c></row>
	<row><c r="D3" t="inlineStr"><is><t>已取消</t></is></c></row>`
	got := parseOrders(t, bytes.NewReader(testdata.Workbook(sheet, "", "")))
	if len(got) != 1 || got[0].Description != "淘宝买菜" || got[0].Kind != model.Expense || got[0].Time.Hour() != 12 || got[0].AmountCents != 909 {
		t.Fatal("unexpected order worksheet")
	}
}
