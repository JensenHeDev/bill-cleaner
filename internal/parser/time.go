package parser

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

var errTime = errors.New("invalid transaction date or time")

var dateSeparators = strings.NewReplacer("/", "-", ".", "-", "年", "-", "月", "-", "日", "")

func parseTime(date, clock string, excel, date1904 bool) (time.Time, error) {
	if date == "" {
		date, clock = clock, ""
	}
	if clock == "" {
		if strings.Contains(date, "T") {
			if d, err := time.Parse(time.RFC3339Nano, date); err == nil {
				return d, nil
			}
			date, clock, _ = strings.Cut(date, "T")
		} else {
			date, clock, _ = strings.Cut(date, " ")
		}
		clock = strings.TrimSpace(clock)
	}
	var base time.Time
	var err error
	if strings.ContainsAny(date, "/-年月") || strings.Count(date, ".") == 2 {
		base, err = time.ParseInLocation("2006-1-2", dateSeparators.Replace(date), model.China)
	} else if len(date) == 14 && clock == "" && !strings.Contains(date, ".") {
		base, err = time.ParseInLocation("20060102150405", date, model.China)
	} else if len(date) == 8 && !strings.Contains(date, ".") {
		base, err = time.ParseInLocation("20060102", date, model.China)
	} else if excel {
		base, err = serialDate(date, date1904)
	} else {
		return time.Time{}, errTime
	}
	if err != nil {
		return time.Time{}, errTime
	}
	if clock == "" {
		return base, nil
	}
	// A numeric HHMMSS cell may have lost its leading zero in Excel.
	if excel && len(clock) > 0 && len(clock) < 6 && clock != "0" && !strings.ContainsAny(clock, ":.") {
		clock = strings.Repeat("0", 6-len(clock)) + clock
	}
	if excel && (clock == "0" || strings.HasPrefix(clock, "0.")) {
		offset, err := serialDate(clock, false)
		if err != nil {
			return time.Time{}, err
		}
		return base.Add(offset.Sub(time.Date(1899, 12, 31, 0, 0, 0, 0, model.China))), nil
	}
	layout := "15:04:05"
	switch strings.Count(clock, ":") {
	case 0:
		layout = "150405"
	case 1:
		layout = "15:04"
	}
	d, err := time.Parse(layout, clock)
	if err != nil {
		return time.Time{}, errTime
	}
	return time.Date(base.Year(), base.Month(), base.Day(), d.Hour(), d.Minute(), d.Second(), d.Nanosecond(), model.China), nil
}

// Serial date 60 in the 1900 system refers to the fictitious 1900-02-29.
// Round the decimal day fraction to a second using integer arithmetic only.
func serialDate(value string, date1904 bool) (time.Time, error) {
	whole, frac, _ := strings.Cut(value, ".")
	days, err := strconv.Atoi(whole)
	if err != nil || days < 0 || days > 2958465 || (!date1904 && days == 60) {
		return time.Time{}, errTime
	}
	base := time.Date(1899, 12, 31, 0, 0, 0, 0, model.China)
	if date1904 {
		base = time.Date(1904, 1, 1, 0, 0, 0, 0, model.China)
	} else if days > 60 {
		days--
	}
	num, den := int64(0), int64(1)
	for i, d := range frac {
		if d < '0' || d > '9' {
			return time.Time{}, errTime
		}
		if i < 12 {
			num, den = num*10+int64(d-'0'), den*10
		}
	}
	seconds := (num*86400 + den/2) / den
	d := base.AddDate(0, 0, days).Add(time.Duration(seconds) * time.Second)
	if d.Year() > 9999 {
		return time.Time{}, errTime
	}
	return d, nil
}
