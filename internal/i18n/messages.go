package i18n

import (
	"regexp"
	"strings"
)

var fileMessage = regexp.MustCompile("^第 ([0-9]+) 个文件(.+)$")
var number = regexp.MustCompile("[0-9]+")

// Message handles application diagnostics and rule provenance only. Match
// known templates and preserve numbers, rule keywords and platform names.
func (l Language) Message(s string) string {
	if l != English || s == "" {
		return s
	}
	if value, ok := english[s]; ok {
		return value
	}
	for _, prefix := range []string{"本机规则 ", "自定义规则 ", "关键词 · ", "订单平台 · "} {
		if tail, ok := strings.CutPrefix(s, prefix); ok {
			return l.Text(prefix) + tail
		}
	}
	for _, pair := range [][2]string{
		{"清空中断，部分文件未能还原。请保留报告目录中的 ", " 文件夹并检查备份。"},
		{"报告已移出列表，但未全部删除。请检查报告目录中的 ", " 文件夹。"},
	} {
		if tail, ok := strings.CutPrefix(s, pair[0]); ok {
			if name, ok := strings.CutSuffix(tail, pair[1]); ok {
				return l.Text(pair[0]) + name + l.Text(pair[1])
			}
		}
	}
	if result, ok := numbered(s); ok {
		return result
	}
	if parts := fileMessage.FindStringSubmatch(s); parts != nil {
		suffix, ok := english[parts[2]]
		if !ok {
			suffix, ok = numbered(parts[2])
		}
		if ok {
			return "File " + parts[1] + suffix
		}
	}
	return s
}

func numbered(s string) (string, bool) {
	at := number.FindStringIndex(s)
	if at == nil {
		return "", false
	}
	format, ok := english[s[:at[0]]+"%d"+s[at[1]:]]
	if !ok {
		return "", false
	}
	return strings.Replace(format, "%d", s[at[0]:at[1]], 1), true
}

var badgeEnding = regexp.MustCompile("(^| · )(尾号 [0-9]{4}(?: · )?)?(账单 [0-9]+)?$")

// Badge leaves the account label (which may itself look like a statement
// number) and platform intact. Only localize generated suffixes.
func (l Language) Badge(value, accountLabel string) string {
	if l != English {
		return value
	}
	tail := strings.TrimPrefix(value, accountLabel)
	return strings.TrimSuffix(value, tail) + badgeEnding.ReplaceAllStringFunc(tail, func(s string) string {
		return strings.Replace(strings.Replace(s, "尾号 ", "Card ", 1), "账单 ", "Statement ", 1)
	})
}
