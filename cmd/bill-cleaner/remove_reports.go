package main

import (
	"errors"
	"os"
	"path/filepath"
)

// Caller serializes changes. Revalidate every file against the snapshot
// shown to the user before staging any deletion.
func (a reportStore) removeConfirmed(confirmed map[string]bool, invalidate func()) (string, int) {
	items, err := a.listHistory()
	if err != nil {
		return "无法读取本地报告，未清空账单。", 500
	}
	const changed = "报告列表已变化，未清空账单。请核对最新列表后重试。"
	if len(confirmed) != len(items) {
		return changed, 409
	}

	// Derive every path from directory entries, never from arbitrary input.
	var names []string
	for _, item := range items {
		if !confirmed[item.ID] {
			return changed, 409
		}
		for _, ext := range []string{".json", ".jsonl"} {
			name := item.ID + ext
			info, err := os.Lstat(filepath.Join(a.root, name))
			if ext == ".jsonl" && errors.Is(err, os.ErrNotExist) {
				continue // Older reports may not have a decision log.
			}
			if err != nil || !info.Mode().IsRegular() {
				return "报告文件状态异常，未清空账单。请检查本地报告目录。", 409
			}
			names = append(names, name)
		}
	}

	// Stage all files on the same volume before deleting any. If a file is
	// busy, put the earlier files back without discarding review decisions.
	stage, err := os.MkdirTemp(a.root, ".clear-")
	if err != nil {
		return "无法写入报告目录，未清空账单。", 500
	}
	for i, name := range names {
		if err := os.Rename(filepath.Join(a.root, name), filepath.Join(stage, name)); err != nil {
			for j := i - 1; j >= 0; j-- {
				dst := filepath.Join(a.root, names[j])
				if _, err := os.Lstat(dst); errors.Is(err, os.ErrNotExist) {
					_ = os.Rename(filepath.Join(stage, names[j]), dst)
				}
			}
			if os.Remove(stage) != nil {
				invalidate()
				return "清空中断，部分文件未能还原。请保留报告目录中的 " + filepath.Base(stage) + " 文件夹并检查备份。", 500
			} else {
				return "未清空账单。请关闭占用报告的其他程序后重试。", 500
			}
		}
	}
	invalidate()
	var failed bool
	for _, name := range names {
		if os.Remove(filepath.Join(stage, name)) != nil {
			failed = true
		}
	}
	if os.Remove(stage) != nil || failed {
		return "报告已移出列表，但未全部删除。请检查报告目录中的 " + filepath.Base(stage) + " 文件夹。", 500
	}
	return "", 0
}
