// Package i18n translates UI labels and format strings. Data from a report
// must be passed as format arguments, never used as a translation key.
package i18n

import "strings"

type Language string

const (
	Chinese         Language = "zh-CN"
	English         Language = "en-US"
	SettingsVersion          = 1
)

// Parse accepts the language aliases used by early configuration files.
func Parse(v string) (Language, bool) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "en", "en-us", "english":
		return English, true
	case "zh", "zh-cn", "zh-hans":
		return Chinese, true
	default:
		return Chinese, false
	}
}

func (l Language) Valid() bool { return l == Chinese || l == English }

func (l Language) Text(source string) string {
	if l == English {
		if translated, ok := english[source]; ok {
			return translated
		}
	}
	return source
}
