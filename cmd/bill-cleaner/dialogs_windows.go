package main

import (
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var dialogs = syscall.NewLazyDLL("comdlg32.dll")

type fileDialog struct {
	size                           uint32
	owner, instance                uintptr
	filter, custom                 *uint16
	customSize, index              uint32
	file                           *uint16
	max                            uint32
	fileTitle                      *uint16
	maxTitle                       uint32
	directory, caption             *uint16
	flags                          uint32
	offset, extension              uint16
	defaultExt                     *uint16
	data, hook, template, reserved uintptr
	reserved2, flagsEx             uint32
}

func (s *surface) files(ext string) []string {
	buf := make([]uint16, 65536)
	filter := s.t("账单文件") + "\x00*.csv;*.xlsx;*.xls;*.xlsm;*.tsv;*.txt;*.ods;*.pdf;*.png;*.jpg;*.jpeg;*.bmp;*.tif;*.tiff;*.zip;*.json;*.jsonl;*.ofx;*.qfx;*.qif;*.docx;*.html;*.xml\x00" + s.t("所有文件") + "\x00*.*\x00\x00"
	picker := dialogs.NewProc("GetOpenFileNameW")
	of := fileDialog{owner: s.hwnd, file: &buf[0], max: uint32(len(buf)), index: 1, caption: wide(s.t("选择一份或多份账单")), flags: 0x80000 | 0x1000 | 0x800 | 0x200 | 8 | 4}
	if ext != "" {
		copy(buf, syscall.StringToUTF16(s.t("交易明细.")+ext))
		filter = strings.ToUpper(ext) + s.t(" 文件") + "\x00*." + ext + "\x00\x00"
		of.defaultExt = wide(ext)
		of.caption = wide(s.t("导出有效交易"))
		of.flags = 0x80000 | 0x800 | 8 | 4 | 2
		picker = dialogs.NewProc("GetSaveFileNameW")
	}
	of.filter = &utf16.Encode([]rune(filter))[0]
	of.size = uint32(unsafe.Sizeof(of))
	if ok, _, _ := picker.Call(uintptr(unsafe.Pointer(&of))); ok == 0 {
		if code, _, _ := dialogs.NewProc("CommDlgExtendedError").Call(); code != 0 {
			s.warn("无法完成文件选择，请减少文件数量或缩短路径。")
		}
		return nil
	}
	if ext != "" {
		return []string{syscall.UTF16ToString(buf)}
	}
	var paths []string
	for len(buf) > 0 && buf[0] != 0 {
		i := 0
		for i < len(buf) && buf[i] != 0 {
			i++
		}
		paths = append(paths, syscall.UTF16ToString(buf[:i]))
		buf = buf[i+1:]
	}
	if len(paths) > 1 {
		for i := 1; i < len(paths); i++ {
			paths[i] = filepath.Join(paths[0], paths[i])
		}
		return paths[1:]
	}
	return paths
}

func droppedFiles(drop uintptr) []string {
	defer shell32.NewProc("DragFinish").Call(drop)
	query := shell32.NewProc("DragQueryFileW")
	n, _, _ := query.Call(drop, 0xffffffff, 0, 0)
	if n > maxFiles {
		return make([]string, maxFiles+1)
	}
	paths := make([]string, n)
	for i := range paths {
		size, _, _ := query.Call(drop, uintptr(i), 0, 0)
		buf := make([]uint16, size+1)
		query.Call(drop, uintptr(i), uintptr(unsafe.Pointer(&buf[0])), size+1)
		paths[i] = syscall.UTF16ToString(buf)
	}
	return paths
}
