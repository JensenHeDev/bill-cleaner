package parser

import (
	"errors"
	"math"
	"strconv"
	"strings"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

func (t *table) transaction(row []string, line int) (model.Transaction, bool, error) {
	c := t.cols
	var tx model.Transaction
	status, typ := get(row, c.status), get(row, c.typ)
	direction := get(row, c.direction)
	refundType := strings.Contains(typ, "退款") || strings.Contains(typ, "退货") || strings.Contains(typ, "冲正") || direction == "退款" || direction == "退货" || strings.EqualFold(direction, "refund")
	refunded := false
	switch status {
	case "已退款", "退款成功", "全额退款", "已全额退款":
		refunded = true
		// A refunded order snapshot isn't a second cash flow. Keep explicit
		// refund rows and wallet debits that can have a separate refund.
		if !refundType && direction == "" && c.debit < 0 && c.credit < 0 {
			return tx, true, nil
		}
	case "交易关闭", "订单关闭", "订单取消", "已取消订单", "未支付", "支付失败", "交易失败", "已关闭", "已取消", "已撤销", "等待付款", "待付款", "退款失败", "退款中", "等待买家付款", "买家已取消", "已取消交易", "交易已关闭", "订单已取消", "已关闭订单", "已失效":
		return tx, true, nil
	}
	if !isCNY(get(row, c.currency)) {
		return tx, false, ErrCurrency
	}
	clock := get(row, c.clock)
	if clock == "" {
		clock = get(row, c.fallbackTime)
	}
	when, err := parseTime(get(row, c.date), clock, t.excel, t.date1904)
	if err != nil {
		return tx, false, err
	}
	cents, kind, err := c.money(row)
	if err != nil {
		return tx, false, err
	}

	if refunded && c.order && kind == model.Expense && !refundType {
		return tx, true, nil
	}
	desc := c.describe(row)
	if typ != "" && !strings.Contains(desc, typ) {
		desc = strings.TrimSpace(typ + " " + desc)
	}
	// The original expense can be marked "已退款" even when the file also
	// contains a separate refund row. Never reverse that expense twice.
	if refundType ||
		(kind != model.Expense && (strings.Contains(desc, "冲正") || strings.Contains(desc, "退款") || strings.Contains(desc, "退货") || refunded)) {
		kind = model.Refund
	}
	source := t.source
	switch strings.ToLower(get(row, c.source)) {
	case "wechat", "微信", "微信支付", "weixin":
		source = model.WeChat
	case "alipay", "支付宝":
		source = model.Alipay
	case "bank", "银行":
		source = model.Bank
	}
	account := get(row, c.account)
	platform := orderPlatform(get(row, c.platform))
	if c.order && platform == "" {
		platform = t.platform
		if platform == "" {
			platform = orderPlatform(get(row, c.source))
		}
	}
	if source == model.Bank {
		if own := get(row, c.ownAccount); own != "" && !strings.Contains(account, own) && t.custom.Account == "" {
			account = strings.TrimSpace(account + " " + own)
		}
		account = t.bankAccount(get(row, c.bank), account, get(row, c.card))
	}
	tx = model.Transaction{
		Source: source, Time: when, Line: line, Kind: kind, AmountCents: cents,
		Merchant: get(row, c.merchant), Description: desc, Account: account,
		Reference: get(row, c.reference), OriginalReference: get(row, c.original),
		AccountLabel: t.accountLabel(get(row, c.accountLabel)), Statement: t.statementLabel(), CardTail: accountTail(account), Venue: get(row, c.venue),
		MerchantReference: get(row, c.merchantRef), Platform: platform,
	}
	err = tx.Normalize()
	return tx, false, err
}

func (t *table) statementLabel() string {
	if t.sheet != "" {
		return t.filename + " · " + strings.TrimSuffix(t.sheet, ".xml")
	}
	return t.filename
}

func isCNY(s string) bool {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "", "人民币", "人民币元", "元", "CNY", "RMB", "156", "¥", "￥", "人民币(CNY)", "人民币（CNY）":
		return true
	}
	return false
}

func (c *indexes) money(row []string) (int64, model.Kind, error) {
	if c.amount < 0 && c.cents < 0 {
		debit, err := optionalAmount(get(row, c.debit))
		if err != nil {
			return 0, "", err
		}
		credit, err := optionalAmount(get(row, c.credit))
		if err != nil {
			return 0, "", err
		}
		if debit != 0 && credit != 0 {
			return 0, "", errors.New("both debit and credit present")
		}
		if debit != 0 {
			return debit, model.Expense, nil
		}
		return credit, model.Income, nil
	}
	var amount int64
	var err error
	if c.cents >= 0 {
		if c.amount >= 0 {
			return 0, "", errors.New("ambiguous amount units")
		}
		amount, err = strconv.ParseInt(get(row, c.cents), 10, 64)
		if err != nil {
			return 0, "", errors.New("invalid integer amount in cents")
		}
	} else {
		amount, err = model.ParseCents(get(row, c.amount))
	}
	if err != nil {
		return 0, "", err
	}
	if amount == math.MinInt64 {
		return 0, "", errors.New("amount magnitude overflows int64")
	}
	kind := model.Income
	if amount < 0 {
		amount = -amount
		kind = model.Expense
	}
	switch strings.ToLower(get(row, c.direction)) {
	case "":
		// Signed bank statements carry direction in the amount.
		if c.order {
			kind = model.Expense
		}
	case "支出", "借", "借方", "付", "付款", "转出", "支", "出", "消费", "debit", "expense", "d", "dr", "out", "借记", "付出", "-1":
		kind = model.Expense
	case "收入", "贷", "贷方", "收", "收款", "转入", "入", "credit", "income", "c", "cr", "in", "贷记", "存入", "+1":
		kind = model.Income
	case "中性交易", "不计收支", "不计入收支", "不计收入支出", "其他", "转账", "transfer":
		kind = model.Transfer
	case "退款", "退货", "refund":
		kind = model.Refund
	default:
		return 0, "", errors.New("unknown transaction direction")
	}
	return amount, kind, nil
}

func optionalAmount(s string) (int64, error) {
	if s == "" {
		return 0, nil
	}
	n, err := model.ParseCents(s)
	if err != nil {
		return 0, err
	}
	if n < 0 {
		return 0, errors.New("negative amount in debit/credit column")
	}
	return n, nil
}
