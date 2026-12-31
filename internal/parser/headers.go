package parser

import (
	"strings"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

type indexes struct {
	accountLabel, bank, card, venue, payee, merchantID, merchantRef, platform, ownAccount int
	details                                                                               []int
	order                                                                                 bool
	fallbackTime                                                                          int
	currency, source, cents                                                               int
	date, clock, amount, debit, credit, direction                                         int
	merchant, description, account, reference, original, status, typ                      int
}

var normalizeHeader = strings.NewReplacer(" ", "", "（", "(", "）", ")", "(元)", "", "(人民币)", "", "\t", "", "\n", "", "\r", "", "　", "")

func headerKey(s string) string {
	s = strings.ToLower(normalizeHeader.Replace(strings.TrimSpace(s)))
	for _, suffix := range []string{"(元)", "(人民币元)", "(人民币)", "(cny)", "[元]", "(￥)", "(¥)"} {
		s = strings.TrimSuffix(s, suffix)
	}
	return s
}

func headers(row []string, custom Columns) (*indexes, model.Source) {
	positions := make(map[string]int, len(row))
	for i, field := range row {
		if field != "" {
			positions[headerKey(field)] = i
		}
	}
	find := func(override string, names ...string) int {
		if override != "" {
			if index, ok := positions[headerKey(override)]; ok {
				return index
			}
			return -1
		}
		for _, key := range names {
			if index, ok := positions[key]; ok {
				return index
			}
		}
		return -1
	}
	var c indexes
	c.date = find(custom.Date, "交易日期", "交易年月日", "交易发生日期", "日期", "交易日", "发生日期", "记账日期", "入账日期", "记账日", "账务日期", "入账日", "记帐日期", "交易日付", "date", "transactiondate", "transaction_date", "postingdate", "posted_date", "valuedate")
	c.clock = find(custom.Time, "交易时间", "交易日期时间", "交易日期及时间", "交易日期/时间", "交易时刻", "支付时间", "付款时间", "付款完成时间", "下单时间", "交易创建时间", "创建时间", "订单创建时间", "发生时间", "记账时间", "时间", "datetime", "time", "timestamp", "transactiontime", "transaction_time", "transactiondatetime", "transaction_datetime", "created_at", "paid_at")
	if c.date < 0 && c.clock < 0 {
		return nil, ""
	}
	c.amount = find(custom.Amount, "实付金额", "实际支付金额", "买家实际支付金额", "订单实付金额", "实付", "实付款", "支付金额", "交易金额", "订单金额", "金额", "发生金额", "交易发生额", "发生额", "交易金额(人民币元)", "交易金额(￥)", "交易金额[元]", "本币金额", "人民币金额", "交易额", "收支金额", "交易金额人民币", "本次金额", "交易金额/元", "金额/元", "交易额/元", "amount", "transactionamount", "transaction_amount", "signedamount")
	c.debit = find(custom.Debit, "支出金额", "支出发生额", "支出(借方)", "借方发生金额", "借方交易金额", "取款金额", "消费金额", "借方发生额", "借方金额", "借方", "支出", "借方金额/支出", "支取金额", "转出金额", "debit", "debitamount", "withdrawal", "expense")
	c.credit = find(custom.Credit, "收入金额", "收入发生额", "收入(贷方)", "贷方发生金额", "贷方交易金额", "存款金额", "存入金额", "贷方发生额", "贷方金额", "贷方", "收入", "贷方金额/收入", "转入金额", "credit", "creditamount", "deposit", "income")
	c.cents = find("", "amount_cents", "amountcents", "金额(分)", "交易金额(分)")
	c.currency = find("", "币种", "币别", "交易币种", "货币", "currency", "currencycode", "currency_code")
	c.source = find("", "source", "来源", "交易来源")
	if c.amount < 0 && c.cents < 0 && c.debit < 0 && c.credit < 0 {
		return nil, ""
	}
	c.direction = find(custom.Direction, "收/支", "收支", "收支类型", "收支方向", "交易方向", "借贷标志", "借贷标识", "收支标志", "借贷方向", "借/贷", "方向", "借贷", "收支类别", "收付标志", "交易方向标志", "direction", "kind")
	c.merchant = find(custom.Merchant, "交易对方", "交易对手", "交易对手名称", "交易对手户名", "对方账户户名", "对方账号户名", "对方户名", "对方姓名", "交易对方户名", "交易对方姓名", "对手户名", "交易场所", "对方名称", "交易对方名称", "对方账户名称", "交易商户", "商户名称", "商家名称", "店铺名称", "店铺名", "商家", "卖家昵称", "商户", "收款方", "收款主体", "merchant", "payee", "counterparty", "merchantname", "merchant_name", "对方账号及户名", "对方单位名称", "交易对象")
	c.description = find(custom.Description, "订单标题", "商品", "商品说明", "商品名称", "商品标题", "宝贝标题", "订单内容", "交易内容", "摘要", "交易摘要", "摘要说明", "摘要名称", "交易说明", "交易描述", "用途", "附言", "备注", "description", "memo", "narrative", "details", "note", "remark", "交易附言")
	c.accountLabel = find("", "账户标签", "账号标签", "account_label")
	c.account = find(custom.Account, "支付方式", "收/付款方式", "付款方式", "交易账户", "支付账户", "账户", "账号", "account")
	c.bank = find("", "银行名称", "银行", "发卡行", "开户行", "bank", "bankname", "bank_name")
	c.card = find("", "交易卡号", "卡号", "银行卡号", "尾号", "卡号尾号", "卡号后四位", "末四位", "卡尾号", "卡号末四位", "账户尾号", "卡片尾号", "card_tail", "cardnumber", "card_number", "last4")
	c.ownAccount = find("", "本方账号", "本方账户", "交易账号", "交易帐号", "账户号码", "银行卡账号", "账号", "账户")
	c.venue = find("", "交易场所", "交易地点", "消费地点", "商户地点", "venue")
	c.payee = find("", "收款主体")
	c.merchantID = find("", "商户号", "商户编号", "商家编号", "merchant_id", "merchantid")
	c.merchantRef = find("", "商户单号", "商家订单号", "商户订单号", "商家单号", "merchant_reference")
	c.platform = find("", "平台", "下单平台", "订单来源", "platform")
	if c.description >= 0 {
		c.details = append(c.details, c.description)
	}
	for i, value := range row {
		if i == c.description || i == c.merchant && i != c.venue {
			continue
		}
		switch headerKey(value) {
		case "收款主体", "交易场所", "交易地点", "消费地点", "商户地点", "商户名称", "商家名称", "商品名称", "商品说明", "商品标题", "商品", "订单标题", "交易内容", "交易说明", "附言", "交易附言", "交易摘要", "摘要", "摘要说明", "交易描述", "备注", "用途", "description", "memo", "note", "remark":
			c.details = append(c.details, i)
		}
	}
	c.reference = find(custom.Reference, "交易单号", "交易订单号", "交易号", "交易流水号", "流水号", "交易流水", "主机流水号", "凭证号", "订单号", "订单编号", "reference", "transaction_id", "transactionid", "流水编号", "凭证号码", "ref", "fitid")
	c.original = find(custom.OriginalReference, "原交易单号", "原交易订单号", "原交易号", "原订单号", "原流水号", "原交易流水号", "原商户单号", "original_reference")
	c.status = find(custom.Status, "当前状态", "交易状态", "订单状态", "交易结果", "状态", "status")
	// Positive order totals are payments when the platform omits direction.
	c.order = find("", "实付金额", "实际支付金额", "买家实际支付金额", "订单实付金额", "实付", "实付款", "支付金额", "订单金额", "下单时间", "订单状态", "订单标题", "订单创建时间") >= 0
	c.fallbackTime = -1
	if c.order && custom.Time == "" && c.date < 0 {
		if paid := find("", "支付时间", "付款时间", "付款完成时间", "paid_at"); paid >= 0 {
			c.clock = paid
		}
		c.fallbackTime = find("", "下单时间", "订单创建时间", "创建时间", "交易创建时间", "交易时间")
	}
	c.typ = find(custom.Type, "交易类型", "交易分类", "业务类型", "交易类别", "类型", "type")
	switch {
	case c.bank >= 0 || c.card >= 0 || c.ownAccount >= 0 && c.direction < 0:
		return &c, model.Bank
	case c.order && find("", "交易分类", "收/付款方式", "当前状态", "收/支") < 0:
		return &c, model.Bank
	case find("", "收/付款方式", "交易订单号", "商家订单号", "交易创建时间") >= 0 || (find("", "交易分类") >= 0 && find("", "商品说明") >= 0):
		return &c, model.Alipay
	case find("", "当前状态", "商户单号") >= 0 || (find("", "交易单号") >= 0 && find("", "交易对方") >= 0):
		return &c, model.WeChat
	}
	return &c, model.Bank
}

func get(row []string, index int) string {
	if index < 0 || index >= len(row) {
		return ""
	}
	s := row[index]
	if s == "/" || s == "--" || s == "-" {
		return ""
	}
	return s
}
