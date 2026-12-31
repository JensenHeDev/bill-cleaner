package main

import (
	"cmp"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
	"unsafe"

	"github.com/JensenHeDev/bill-cleaner/internal/i18n"
	"github.com/JensenHeDev/bill-cleaner/internal/model"
	"github.com/JensenHeDev/bill-cleaner/internal/parser"
)

type scanPage struct {
	Preview []byte
	Pages   int
	Words   [][]any
}

func recognizePage(f statement, page int) (scanPage, error) {
	var result scanPage
	in, err := os.Open(f.path)
	if err != nil {
		return result, err
	}
	defer in.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	script := fmt.Sprintf("$desktopScan = $true\n$pageNumber = %d\n", page) + windowsOCR
	out, err := runRecognizer(ctx, io.LimitReader(in, f.size), script)
	if err != nil {
		return result, err
	}
	if json.Unmarshal(out, &result) != nil || result.Pages <= page || result.Pages > 500 || len(result.Preview) < 54 {
		return result, errors.New("invalid scan")
	}
	return result, nil
}

type wordBox struct {
	text       string
	x, y, w, h float64
}

func scanLines(words [][]any) string {
	var parts []wordBox
	for _, w := range words {
		if len(w) != 5 {
			continue
		}
		text, _ := w[0].(string)
		x, _ := w[1].(float64)
		y, _ := w[2].(float64)
		width, _ := w[3].(float64)
		height, _ := w[4].(float64)
		if text != "" && height > 0 {
			parts = append(parts, wordBox{text, x, y + height/2, width, height})
		}
	}
	slices.SortFunc(parts, func(a, b wordBox) int { return cmp.Compare(a.y, b.y) })
	var text strings.Builder
	for len(parts) > 0 {
		last := 1
		for last < len(parts) && parts[last].y-parts[0].y < max(3, 0.55*max(parts[0].h, parts[last].h)) {
			last++
		}
		line := parts[:last]
		slices.SortFunc(line, func(a, b wordBox) int { return cmp.Compare(a.x, b.x) })
		for j, p := range line {
			if j > 0 {
				prev := line[j-1]
				gap := p.x - prev.x - prev.w
				if gap > p.h*.85 {
					text.WriteByte('\t')
				} else if gap > p.h*.25 {
					text.WriteByte(' ')
				}
			}
			text.WriteString(p.text)
		}
		text.WriteString("\r\n")
		parts = parts[last:]
	}
	return text.String()
}

var scanDate = regexp.MustCompile(`\b(20[0-9]{2})[-/.年]?([01][0-9])[-/.月]?([0-3][0-9])日?`)
var scanMoney = regexp.MustCompile(`[+\-]?[0-9]+\.[0-9]{2}\b`)
var scanClock = regexp.MustCompile(`\b[0-2][0-9]:[0-5][0-9](:[0-5][0-9])?\b`)

var scanPunctuation = strings.NewReplacer("，", ",", "−", "-", "．", ".", "：", ":", "·", ".", "－", "-")
var scanSeparator = regexp.MustCompile(`([0-9])[ \t]*[一-][ \t]*([0-9])`)
var scanDecimal = regexp.MustCompile(`([0-9])[ \t]*\.[ \t]*([0-9])`)

func scanDraft(raw string) string {
	var result strings.Builder
	for line := range strings.SplitSeq(raw, "\n") {
		line = scanPunctuation.Replace(line)
		line = scanSeparator.ReplaceAllString(line, "${1}-${2}")
		line = scanDecimal.ReplaceAllString(line, "${1}.${2}")
		line = strings.ReplaceAll(line, "\t一", "\t-")
		d := scanDate.FindStringSubmatch(line)
		// Remove the date first so OCR punctuation cannot turn part of
		// it into a second, fictitious amount.
		line = scanDate.ReplaceAllString(line, " ")
		amounts := scanMoney.FindAllString(strings.ReplaceAll(line, ",", ""), -1)
		if len(d) == 0 || len(amounts) != 1 {
			continue
		}
		direction := "待核对"
		switch {
		case strings.Contains(line, "退款"):
			direction = "退款"
		case strings.Contains(line, "转账"):
			direction = "转账"
		case strings.Contains(line, "支出") || strings.HasPrefix(amounts[0], "-"):
			direction = "支出"
		case strings.Contains(line, "收入") || strings.HasPrefix(amounts[0], "+"):
			direction = "收入"
		}
		date := strings.Join(d[1:], "-")
		if clock := scanClock.FindString(line); clock != "" {
			date += " " + clock
		}
		fmt.Fprintf(&result, "%s,%s,%s,\r\n", date, strings.TrimLeft(amounts[0], "+-"), direction)
	}
	return result.String()
}

const scanHeader = "交易时间,金额,收支,交易对方\r\n"

func (a *workbench) checkScan(i int) {
	a.scan(i, 0, "")
}
func (a *workbench) scan(i, index int, accepted string) {
	a.work(fmt.Sprintf(a.t("正在调用 Windows 本机识别第 %d 页…"), index+1), func() func() {
		p, err := recognizePage(a.files[i], index)
		raw := scanLines(p.Words)
		draft := scanDraft(raw)
		if a.language == i18n.English {
			draft = englishScanDraft(draft)
		}
		return func() {
			if err != nil {
				p.Pages = index + 1
				raw = a.t("未能读取此页。请先解锁加密文件，或对照原始文件手工录入全部剩余交易。")
			}
			a.reset(a.home)
			a.headingText(a.t("核对识别结果"))
			a.label(fmt.Sprintf(a.t("第 %d 份文件    第 %d / %d 页"), i+1, index+1, p.Pages), 282, 30, -165, 26)
			a.button(a.t("取消导入"), -148, 20, 124, a.home)
			a.label(a.t("请核对笔数、日期、收支方向和金额，补齐漏行及交易对方。"), 24, 89, -24, 26)
			a.previewImage = p.Preview
			a.add("STATIC", "", 0x0d, 24, 125, 360, -110)
			a.label(a.t("识别原文"), 402, 123, -24, 24)
			a.add("EDIT", raw, 0xa11844, 402, 154, -24, 112)
			a.label(a.t("每行一笔，用英文逗号分隔。可选方向为支出、收入、退款、转账。"), 402, 277, -24, 46)
			a.label(a.t("示例    2026-01-01 12:30,12.50,支出,超市"), 402, 322, -24, 26)
			edit := a.edit(draft, 402, 350, -24, -110, true)
			next := func(skip bool) {
				data := accepted
				if !skip {
					text := edit.text()
					n := 0
					e := parser.ParseUpload("scan.csv", strings.NewReader(scanHeader+text), func(t model.Transaction) error { n++; return nil })
					if e != nil || n == 0 {
						a.warn("请逐行核对日期、金额和收支方向，或取消后改用表格。")
						return
					}
					for line := range strings.SplitSeq(text, "\n") {
						if strings.TrimSpace(line) == "" {
							continue
						}
						parts := strings.Split(line, ",")
						if len(parts) != 4 || !validScanKind(parts[2]) {
							a.warn("每行应包含日期时间、金额、收支和对方，请用英文逗号分隔。")
							return
						}
					}
					if !a.confirm(fmt.Sprintf(a.t("已对照原件，确认本页共 %d 笔交易？"), n)) {
						return
					}
					data += text + "\r\n"
				} else if !a.confirm(a.t("确认此页没有需要导入的记录？")) {
					return
				}
				if index+1 < p.Pages {
					a.scan(i, index+1, data)
					return
				}
				if data == "" {
					a.warn("本文件至少需要一笔交易。")
					return
				}
				a.files[i].checked = scanHeader + data
				a.home()
				a.start()
			}
			a.button(a.t("核对并继续"), -191, -88, 167, func() { next(false) })
			if p.Pages > 1 {
				a.button(a.t("跳过此页"), -342, -88, 132, func() { next(true) })
			}
			a.status.set(a.t("只有确认后的交易会写入报告。识别原文和预览图不会另存。"))
			a.show(edit)
		}
	})
}

// The OS creates an uncompressed BMP in memory. Paint a scaled copy with
// GDI, without a temporary image file or a second graphics runtime.
func (s *surface) paintPreview(l uintptr) {
	data := s.previewImage
	if len(data) < 54 || string(data[:2]) != "BM" {
		return
	}
	var d struct {
		kind, id, index, action, state uint32
		hwnd, dc                       uintptr
		rect                           [4]int32
		param                          uintptr
	}
	copyMemory.Call(uintptr(unsafe.Pointer(&d)), l, unsafe.Sizeof(d))
	offset := int(binary.LittleEndian.Uint32(data[10:]))
	w, h := int(binary.LittleEndian.Uint32(data[18:])), int(binary.LittleEndian.Uint32(data[22:]))
	if w < 1 || h < 1 || w > 1600 || h > 1600 || offset < 54 || offset >= len(data) {
		return
	}
	scale := math.Min(float64(d.rect[2])/float64(w), float64(d.rect[3])/float64(h))
	dw, dh := uintptr(float64(w)*scale), uintptr(float64(h)*scale)
	gdi.NewProc("SetStretchBltMode").Call(d.dc, 4)
	gdi.NewProc("StretchDIBits").Call(d.dc, 0, 0, dw, dh, 0, 0, uintptr(w), uintptr(h), uintptr(unsafe.Pointer(&data[offset])), uintptr(unsafe.Pointer(&data[14])), 0, 0xcc0020)
}

// The editable draft uses the same four direction values as the importer.
// Keep OCR text and the other three columns untouched.
func validScanKind(value string) bool {
	value = strings.TrimSpace(value)
	return slices.Contains(kindText[1:], value) || slices.Contains([]string{"expense", "income", "transfer", "refund"}, strings.ToLower(value))
}

func englishScanDraft(text string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		fields := strings.SplitN(line, ",", 4)
		if len(fields) == 4 {
			fields[2] = strings.ToLower(i18n.English.Text(fields[2]))
			lines[i] = strings.Join(fields, ",")
		}
	}
	return strings.Join(lines, "\n")
}
