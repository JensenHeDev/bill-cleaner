package engine

import (
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

// AuditRule is separate from the CLI import schema. These rules operate
// on reconciled entries and can be removed without changing their identity.
type AuditRule struct {
	FromKind model.Kind     `json:"from_kind,omitempty"`
	Field    string         `json:"field"`
	Keyword  string         `json:"keyword"`
	Category model.Category `json:"category,omitempty"`
	Kind     model.Kind     `json:"kind,omitempty"`
}

type AuditConfig struct {
	Rules []AuditRule
	Names []string
}

func ValidAuditRules(rules []AuditRule) bool {
	if len(rules) > 128 {
		return false
	}
	for _, r := range rules {
		switch r.Field {
		case "exact", "merchant", "description", "both":
		default:
			return false
		}
		if r.FromKind != "" && !r.FromKind.Valid() || strings.TrimSpace(r.Keyword) == "" || utf8.RuneCountInString(r.Keyword) > 128 ||
			r.Category == "" && r.Kind == "" || r.Category != "" && !r.Category.Valid() || r.Kind != "" && !r.Kind.Valid() {
			return false
		}
	}
	return true
}

type AuditStats struct {
	Updated int `json:"updated"`
	Locked  int `json:"locked"`
	Matched int `json:"matched"`
}

// Reaudit starts from the imported classification on every run. Preserve all
// source-side links, manual decisions and notes. Persist the delta as one unit.
func (r *Report) Reaudit(config AuditConfig, save func([]*Entry) error) (AuditStats, error) {
	var stats AuditStats
	if !ValidAuditRules(config.Rules) {
		return stats, errors.New("invalid audit rules")
	}
	names := map[string]bool{}
	for _, name := range config.Names {
		if name != "" {
			names[strings.ToLower(name)] = true
		}
	}
	rules := append([]AuditRule(nil), config.Rules...)
	for i := range rules {
		rules[i].Keyword = strings.ToLower(strings.TrimSpace(rules[i].Keyword))
	}
	type previous struct {
		category, initial model.Category
		kind              model.Kind
		auto              string
	}
	var before []previous
	var changed []*Entry
	for i := range r.Entries {
		e := &r.Entries[i]
		if e.Locked() {
			stats.Locked++
			continue
		}
		if e.Excluded() {
			continue
		}
		base := e.InitialCategory
		if base == "" {
			base = e.Category
		}
		category, kind, auto := base, e.Kind, ""
		if len(rules) > 0 || len(names) > 0 {
			merchant := strings.ToLower(e.Merchant)
			desc := ""
			if len(rules) > 0 {
				desc = strings.ToLower(e.Description)
			}
			for n, rule := range rules {
				if rule.FromKind != "" && rule.FromKind != e.Kind {
					continue
				}
				hit := false
				switch rule.Field {
				case "exact":
					hit = merchant == rule.Keyword
				case "merchant":
					hit = strings.Contains(merchant, rule.Keyword)
				case "description":
					hit = strings.Contains(desc, rule.Keyword)
				case "both":
					hit = strings.Contains(merchant, rule.Keyword) || strings.Contains(desc, rule.Keyword)
				}
				if !hit {
					continue
				}
				if rule.Category != "" {
					category = rule.Category
				}
				if rule.Kind != "" {
					kind = rule.Kind
				}
				auto = "本机规则 " + strconv.Itoa(n+1)
				break
			}
			if auto == "" && names[merchant] && (kind == model.Income || kind == model.Expense) {
				kind = model.Transfer
				auto = "互转名单"
			}
		}
		if auto != "" {
			stats.Matched++
		}
		if kind == e.Kind {
			kind = ""
		}
		if e.Category == category && e.ReviewKind == kind && e.Auto == auto {
			continue
		}
		before = append(before, previous{e.Category, e.InitialCategory, e.ReviewKind, e.Auto})
		changed = append(changed, e)
		e.Category, e.InitialCategory, e.ReviewKind, e.Auto = category, base, kind, auto
	}
	stats.Updated = len(changed)
	if len(changed) == 0 {
		return stats, nil
	}
	_, err := r.Summary()
	if err == nil && save != nil {
		err = save(changed)
	}
	if err != nil {
		for i, e := range changed {
			p := before[i]
			e.Category, e.InitialCategory, e.ReviewKind, e.Auto = p.category, p.initial, p.kind, p.auto
		}
		return AuditStats{}, err
	}
	return stats, nil
}
