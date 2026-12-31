package review

import (
	"strings"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

// Names only travel in the local POST body. They are never added to a
// report, query string or decision log. A preview covers the entire report.
type contactRequest struct {
	Exact    bool   `json:"exact,omitempty"`
	Names    string `json:"names"`
	Page     int    `json:"page,omitempty"`
	Apply    bool   `json:"apply,omitempty"`
	Revision int64  `json:"revision,omitempty"`
	Expected int    `json:"expected,omitempty"`
}

type contactResult struct {
	Revision    int64  `json:"revision"`
	Matched     int    `json:"matched_count"`
	Total       int    `json:"total_count"`
	Transferred int    `json:"transfer_count"`
	Confirmed   int    `json:"confirmed_count"`
	Expense     string `json:"expense"`
	Income      string `json:"income"`
	NetBalance  string `json:"net_balance"`
	Page        int    `json:"page"`
	Pages       int    `json:"pages"`
	Items       []item `json:"items"`
	Updated     int    `json:"updated,omitempty"`
}

func ContactNames(raw string) []string {
	seen := make(map[string]bool)
	var names []string
	for _, word := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '，' || r == '\n' || r == '\r' || r == '、' || r == ';' || r == '；' || r == '\t'
	}) {
		name := strings.ToLower(strings.TrimSpace(word))
		if name != "" && !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	return names
}

func (q *queue) matchContacts(d contactRequest) (contactResult, error) {
	var result contactResult
	names := ContactNames(d.Names)
	if len(names) == 0 || len(names) > 256 || d.Page < 0 ||
		(d.Apply && (d.Revision <= 0 || d.Expected <= 0)) {
		return result, errInvalid
	}
	if d.Apply {
		q.mu.Lock()
		defer q.mu.Unlock()
		if d.Revision != q.revision {
			return result, errConflict
		}
	} else {
		q.mu.RLock()
		defer q.mu.RUnlock()
	}
	exact := make(map[string]bool, len(names))
	for _, name := range names {
		exact[name] = true
	}
	var indexes []int
	var expense, income int64
	for i := len(q.report.Entries) - 1; i >= 0; i-- {
		e := &q.report.Entries[i]
		if e.Excluded() || e.EffectiveKind() == model.Refund {
			continue
		}
		merchant := strings.ToLower(e.Merchant)
		hit := exact[merchant]
		if !hit && !d.Exact {
			description := strings.ToLower(e.Description)
			for _, name := range names {
				if strings.Contains(merchant, name) || strings.Contains(description, name) {
					hit = true
					break
				}
			}
		}
		if !hit {
			continue
		}
		result.Total++
		if e.EffectiveKind() == model.Transfer {
			result.Transferred++
			continue
		}
		if e.Confirmed {
			result.Confirmed++
		}
		indexes = append(indexes, i)
		if e.EffectiveKind() == model.Expense {
			expense += e.AmountCents
		} else {
			income += e.AmountCents
		}
	}
	if d.Apply {
		if len(indexes) != d.Expected {
			return result, errConflict
		}
		if err := q.commit(indexes, batchDecision{Kind: model.Transfer, Confirm: true}); err != nil {
			return result, err
		}
		return contactResult{Updated: len(indexes)}, nil
	}
	result.Revision, result.Matched = q.revision, len(indexes)
	result.Expense, result.Income = model.FormatCents(expense), model.FormatCents(income)
	result.NetBalance = model.FormatCents(income - expense)
	result.Pages = max(1, (len(indexes)+pageSize-1)/pageSize)
	result.Page = min(max(1, d.Page), result.Pages)
	start := (result.Page - 1) * pageSize
	result.Items = make([]item, 0, pageSize)
	for _, i := range indexes[start:min(start+pageSize, len(indexes))] {
		result.Items = append(result.Items, q.project(i))
	}
	return result, nil
}
