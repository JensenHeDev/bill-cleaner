package testdata

import (
	"time"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

const MerchantAlias = "合成经营甲店"

// MerchantRows straddles midnight, with independent account labels and
// payment instruments. Both rows are normalized by the caller.
func MerchantRows(delta int64) []model.Transaction {
	a := Expense(model.WeChat, "PAY", 23*3600, 10000)
	a.Merchant, a.Description, a.AccountLabel, a.Account, a.CardTail = MerchantAlias, "扫码消费", "主号", "合成卡(0007)", "0007"
	b := Expense(model.Bank, "CREDIT", 0, a.AmountCents+delta)
	b.Time = a.Time.Add(2 * time.Hour)
	b.Kind, b.Merchant, b.Description, b.AccountLabel, b.Account, b.CardTail = model.Income, "合成收单方", "商户结算", "经营户", "合成银行 尾号 0008", "0008"
	return []model.Transaction{a, b}
}

// SettlementRows includes unrelated intervening spending. With alternatives
// there is also a competing merchant withdrawal into the same bank credit.
func SettlementRows(delta int64, alternatives bool) []model.Transaction {
	tx := MerchantRows(delta)
	a, in := tx[0], tx[1]
	a.Time = a.Time.Add(-time.Hour)
	a.AmountCents = 1950
	b := a
	b.Source, b.Reference, b.AccountLabel, b.AmountCents, b.Time = model.Alipay, "P2", "合成副号", 2950, a.Time.Add(25*time.Minute)
	other := a
	other.Reference, other.Merchant, other.AmountCents, other.Time = "OTHER", "无关商店", 1200, a.Time.Add(12*time.Minute)
	in.AmountCents = 4900 + delta
	in.Merchant, in.Description = MerchantAlias, "商户提现 M001"
	rows := []model.Transaction{a, other, b, in}
	if alternatives {
		out := a
		out.Time, out.Reference, out.AccountLabel, out.Description, out.AmountCents = b.Time.Add(time.Minute), "WITHDRAW", "经营号", "商户提现", in.AmountCents
		rows = append(rows, out)
	}
	return rows
}

const MerchantCSVHeader = "time,source,kind,amount,account,reference,merchant,description\n"
const MerchantPaymentCSV = MerchantCSVHeader + "2026-01-01 23:00:00,wechat,expense,100,合成卡(0007),P,合成经营甲店,扫码消费\n"
const MerchantReceiptCSV = MerchantCSVHeader + "2026-01-02 01:00:00,bank,income,101,合成卡(0008),R,合成经营甲店,商户结算\n"
const MerchantOtherCSV = MerchantCSVHeader + "2026-01-02 03:00:00,alipay,expense,12,合成卡(0009),O,无关商店,购物\n"

// Separate type and business columns, without a free-text description.
const SettlementTypeCSV = "time,source,kind,amount,交易对方,交易类型,商户号\n" +
	"2026-01-01 23:00:00,wechat,expense,100,合成经营甲店,商户提现,M001\n" +
	"2026-01-02 01:00:00,bank,income,101,合成经营甲店,商户提现,M002\n"

const SettlementPayeeCSV = "time,source,kind,amount,交易对方,交易类型,收款主体,商户号\n" +
	"2026-01-01 23:00:00,wechat,expense,100,财付通,扫码消费,合成经营甲店,M001\n" +
	"2026-01-02 01:00:00,bank,income,101,财付通,商户结算,合成经营甲店,M001\n"

const BusinessIDCSV = "time,source,kind,amount,交易对方,收款主体,商户号,商户单号,摘要\n" +
	"2026-01-01 23:00:00,wechat,expense,100,财付通,合成经营甲店,M001,ORDER01,商户提现\n" +
	"2026-01-02 01:00:00,bank,income,100,财付通,合成经营甲店,M001,ORDER02,商户提现\n"

const LabelCSV = "time,source,kind,amount,account,reference,merchant\n" +
	"2026-01-01,wechat,expense,10,合成卡(0012),A,合成商店\n" +
	"2026-01-01,alipay,expense,10,合成卡(0012),A,合成商店\n" +
	"2026-01-01,bank,expense,10,合成卡(0012),A,合成商店\n"
