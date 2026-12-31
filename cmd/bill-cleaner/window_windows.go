package main

import (
	"errors"
	"os"
	"runtime"
	"syscall"
	"unsafe"

	"github.com/JensenHeDev/bill-cleaner/internal/i18n"
)

var (
	user32      = syscall.NewLazyDLL("user32.dll")
	kernel32    = syscall.NewLazyDLL("kernel32.dll")
	shell32     = syscall.NewLazyDLL("shell32.dll")
	gdi         = syscall.NewLazyDLL("gdi32.dll")
	sendMessage = user32.NewProc("SendMessageW")
	defaultProc = user32.NewProc("DefWindowProcW")
	copyMemory  = kernel32.NewProc("RtlMoveMemory")
)

const title = "Bill Cleaner · 账单整理"
const taskDone = 0x8001
const activateRow = 0x8002
const activateButton = 0x8003

func wide(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }
func notice(hwnd uintptr, message string, flags uintptr) bool {
	caption := title
	if ui != nil {
		caption = ui.t(title)
	}
	r, _, _ := user32.NewProc("MessageBoxW").Call(hwnd, uintptr(unsafe.Pointer(wide(message))), uintptr(unsafe.Pointer(wide(caption))), flags)
	return r == 6
}

type windowClass struct {
	size, style                        uint32
	proc                               uintptr
	classExtra, windowExtra            int32
	instance, icon, cursor, background uintptr
	menu, name                         *uint16
	smallIcon                          uintptr
}
type winMessage struct {
	window         uintptr
	message        uint32
	wparam, lparam uintptr
	time           uint32
	x, y           int32
	private        uint32
}

type surface struct {
	language                                   i18n.Language
	hwnd, instance, font, heading, bold, paper uintptr
	children                                   []control
	click                                      map[uintptr]func()
	enter                                      map[uintptr]func()
	colors                                     map[uintptr]uintptr
	status                                     control
	back                                       func()
	drop                                       func([]string)
	waiting                                    bool
	finished                                   chan func()
	previewImage                               []byte
}

var ui *surface // All controls and callbacks belong to the single UI thread.

func (s *surface) reset(back func()) {
	s.previewImage = nil
	s.click = nil
	s.enter = nil
	for _, c := range s.children {
		user32.NewProc("DestroyWindow").Call(c.h)
	}
	s.children = nil
	s.back, s.drop = back, nil
	s.click = make(map[uintptr]func())
	s.enter = make(map[uintptr]func())
	s.colors = make(map[uintptr]uintptr)
	s.status = s.label("", 24, -36, -24, 24)
}

func (s *surface) resize() {
	var rect [4]int32
	user32.NewProc("GetClientRect").Call(s.hwnd, uintptr(unsafe.Pointer(&rect)))
	for _, c := range s.children {
		c.place(int(rect[2]), int(rect[3]))
	}
}

func (s *surface) t(label string) string   { return s.language.Text(label) }
func (s *surface) warn(msg string)         { notice(s.hwnd, s.language.Message(msg), 0x30) }
func (s *surface) confirm(msg string) bool { return notice(s.hwnd, msg, 0x124) } // No by default

// A job can only return an action to run on the UI thread. No Go pointer
// is passed through PostMessage. Wait for any in-flight write before exit.
func (s *surface) work(label string, job func() func()) {
	if s.waiting {
		return
	}
	s.waiting = true
	s.status.set(label)
	for _, c := range s.children {
		if c.interactive {
			c.enable(false)
		}
	}
	go func() {
		s.finished <- job()
		user32.NewProc("PostMessageW").Call(s.hwnd, taskDone, 0, 0)
	}()
}

func windowProc(hwnd uintptr, msg uint32, w, l uintptr) uintptr {
	s := ui
	switch msg {
	case 0x24: // WM_GETMINMAXINFO, minimum tracking size
		size := [2]int32{916, 624}
		copyMemory.Call(l+24, uintptr(unsafe.Pointer(&size)), 8)
		return 0
	case 5:
		if w != 1 && s != nil && s.hwnd != 0 {
			s.resize()
		}
	case 0x138: // WM_CTLCOLORSTATIC
		if color, ok := s.colors[l]; ok {
			gdi.NewProc("SetTextColor").Call(w, color)
			gdi.NewProc("SetBkColor").Call(w, 0xffffff)
			return s.paper
		}
	case 0x2b:
		if l != 0 {
			s.paintPreview(l)
		}
		return 1
	case 0x111: // button click
		if !s.waiting && w>>16 == 0 && s.click[l] != nil {
			// The sender still owns its input state during BN_CLICKED.
			// Never destroy a button on its own notification stack.
			user32.NewProc("PostMessageW").Call(hwnd, activateButton, l, 0)
		}
		return 0
	case activateButton:
		if action := s.click[w]; !s.waiting && action != nil {
			action()
		}
		return 0
	case 0x4e: // NM_DBLCLK
		if l != 0 && !s.waiting {
			var header struct {
				from, id uintptr
				code     int32
			}
			copyMemory.Call(uintptr(unsafe.Pointer(&header)), l, unsafe.Sizeof(header))
			if header.code == -3 && s.enter[header.from] != nil {
				// Let the list finish handling the double-click before an
				// action replaces and destroys its controls.
				user32.NewProc("PostMessageW").Call(hwnd, activateRow, header.from, 0)
			}
		}
	case activateRow:
		if action := s.enter[w]; !s.waiting && action != nil {
			action()
		}
		return 0
	case 0x233:
		paths := droppedFiles(w)
		if !s.waiting && s.drop != nil {
			s.drop(paths)
		}
		return 0
	case taskDone:
		if s.waiting {
			select {
			case finish := <-s.finished:
				s.waiting = false
				for i := range s.children {
					c := &s.children[i]
					if c.interactive {
						c.enable(!c.disabled)
					}
				}
				s.status.set("")
				finish()
			default:
			}
		}
		return 0
	case 0x10:
		if s.waiting {
			s.status.set(s.t("正在处理，请完成后再关闭窗口。"))
			return 0
		}
	case 2:
		user32.NewProc("PostQuitMessage").Call(0)
		return 0
	}
	r, _, _ := defaultProc.Call(hwnd, uintptr(msg), w, l)
	return r
}

func runDesktop(args []string, ready chan<- uintptr) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	root, err := reportsDirectory()
	if err != nil || os.MkdirAll(root, 0700) != nil {
		return errors.New("无法打开本地报告目录，请检查权限和磁盘空间。")
	}
	settings, _ := loadUISettings(root)
	s := &surface{language: settings.Language, finished: make(chan func(), 1)}
	ui = s
	defer func() { ui = nil }()
	s.instance, _, _ = kernel32.NewProc("GetModuleHandleW").Call(0)
	s.paper, _, _ = gdi.NewProc("GetStockObject").Call(0)
	exe, _ := os.Executable()
	icon, _, _ := shell32.NewProc("ExtractIconW").Call(s.instance, uintptr(unsafe.Pointer(wide(exe))), 0)
	cursor, _, _ := user32.NewProc("LoadCursorW").Call(0, 32512)
	wc := windowClass{instance: s.instance, icon: icon, smallIcon: icon, cursor: cursor, background: s.paper, name: wide("BillCleanerDesktop"), proc: syscall.NewCallback(windowProc)}
	wc.size = uint32(unsafe.Sizeof(wc))
	atom, _, _ := user32.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&wc)))
	bad := errors.New("无法创建 Windows 桌面窗口。")
	if atom == 0 {
		return bad
	}
	defer user32.NewProc("UnregisterClassW").Call(atom, s.instance)
	return s.loop(atom, root, args, ready)
}
