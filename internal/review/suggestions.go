package review

import (
	"cmp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

type contactSuggestion struct {
	Name         string `json:"name"`
	Incoming     int    `json:"incoming"`
	Outgoing     int    `json:"outgoing"`
	TransferHint bool   `json:"transfer_hint"`
}

// Suggestions are generated on demand, never stored or applied automatically.
// Count both directions separately. Repeated shopping alone is not a signal.

func (q *queue) suggestNames() []contactSuggestion {
	q.mu.RLock()
	groups := map[string]*contactSuggestion{}
	for i := range q.report.Entries {
		e := &q.report.Entries[i]
		name := e.Merchant
		if !e.CanOffset() || name == "" || len(name) > 192 || utf8.RuneCountInString(name) > 48 || strings.ContainsAny(name, ",，、;；\r\n\t") {
			continue
		}
		switch name {
		case "微信支付", "微信", "财付通", "支付宝", "银联", "移动支付", "其他", "未知", "无卡支付", "转账", "美团支付", "京东支付":
			continue
		}
		key := strings.ToLower(name)
		g := groups[key]
		if g == nil {
			g = &contactSuggestion{Name: name}
			groups[key] = g
		}
		if e.EffectiveKind() == model.Income {
			g.Incoming++
		} else {
			g.Outgoing++
		}
		if !g.TransferHint {
			for _, word := range []string{"转账", "转给", "转入", "转出", "亲友", "分摊", "AA收款"} {
				if strings.Contains(e.Description, word) {
					g.TransferHint = true
					break
				}
			}
		}
	}
	q.mu.RUnlock()
	top := make([]contactSuggestion, 0, 13)
	rank := func(a, b contactSuggestion) int {
		return cmp.Or(cmp.Compare(min(b.Incoming, b.Outgoing), min(a.Incoming, a.Outgoing)),
			cmp.Compare(b.Incoming+b.Outgoing, a.Incoming+a.Outgoing), strings.Compare(a.Name, b.Name))
	}
	for _, g := range groups {
		if (g.Incoming == 0 || g.Outgoing == 0) && !g.TransferHint {
			continue
		}
		pos, _ := slices.BinarySearchFunc(top, *g, rank)
		if pos < 12 {
			top = slices.Insert(top, pos, *g)
			top = top[:min(12, len(top))]
		}
	}
	return top
}
