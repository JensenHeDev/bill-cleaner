package main

import (
	"errors"
	"strings"
	"syscall"
	"unsafe"
)

func (s *surface) loop(atom uintptr, root string, args []string, ready chan<- uintptr) error {
	syscall.NewLazyDLL("comctl32.dll").NewProc("InitCommonControls").Call()
	for face, size := range map[*uintptr]int{&s.font: 16, &s.heading: 26, &s.bold: 18} {
		weight := 400
		if face != &s.font {
			weight = 600
		}
		*face, _, _ = gdi.NewProc("CreateFontW").Call(uintptr(-size), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(wide("Microsoft YaHei UI"))))
		defer gdi.NewProc("DeleteObject").Call(*face)
	}
	var work [4]int32
	user32.NewProc("SystemParametersInfoW").Call(48, 0, uintptr(unsafe.Pointer(&work)), 0)
	w, h := int(work[2]-work[0]), int(work[3]-work[1])
	width, height := min(1200, w), min(820, h)
	s.hwnd, _, _ = user32.NewProc("CreateWindowExW").Call(0, atom, uintptr(unsafe.Pointer(wide(s.t(title)))), 0x02cf0000, uintptr(int(work[0])+(w-width)/2), uintptr(int(work[1])+(h-height)/2), uintptr(width), uintptr(height), 0, 0, s.instance, 0)
	if s.hwnd == 0 {
		return errors.New("无法打开桌面窗口。")
	}
	a := &workbench{surface: s, store: reportStore{root: root}}
	shell32.NewProc("DragAcceptFiles").Call(s.hwnd, 1)
	a.home()
	if len(args) > 0 {
		a.choose(args)
	}
	if ready == nil {
		user32.NewProc("ShowWindow").Call(s.hwnd, 5)
		user32.NewProc("UpdateWindow").Call(s.hwnd)
	} else {
		ready <- s.hwnd
	}
	var msg winMessage
	get, translate, dispatch, dialog := user32.NewProc("GetMessageW"), user32.NewProc("TranslateMessage"), user32.NewProc("DispatchMessageW"), user32.NewProc("IsDialogMessageW")
	for {
		n, _, _ := get.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(n) <= 0 {
			break
		}
		if !s.waiting && msg.message == 0x100 {
			if msg.wparam == 27 && s.back != nil {
				s.back()
				continue
			}
			if action := s.enter[msg.window]; msg.wparam == 13 && action != nil {
				action()
				continue
			}
		}
		if handled, _, _ := dialog.Call(s.hwnd, uintptr(unsafe.Pointer(&msg))); handled != 0 {
			continue
		}
		translate.Call(uintptr(unsafe.Pointer(&msg)))
		dispatch.Call(uintptr(unsafe.Pointer(&msg)))
	}
	return nil
}

// Negative positions anchor to the far edge. A negative width or height
// stretches the control up to that margin as the user resizes the window.
type control struct {
	h                     uintptr
	x, y, w, height       int
	interactive, disabled bool
}

func (c control) place(width, height int) {
	x, y, w, h := c.x, c.y, c.w, c.height
	if x < 0 {
		x += width
	}
	if y < 0 {
		y += height
	}
	if w < 0 {
		w += width - x
	}
	if h < 0 {
		h += height - y
	}
	user32.NewProc("MoveWindow").Call(c.h, uintptr(x), uintptr(y), uintptr(max(1, w)), uintptr(max(1, h)), 1)
}
func (s *surface) add(class, text string, style uintptr, x, y, w, h int) control {
	id := 100 + len(s.children)
	handle, _, _ := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(wide(class))), uintptr(unsafe.Pointer(wide(text))), 0x50000000|style, 0, 0, 0, 0, s.hwnd, uintptr(id), s.instance, 0)
	c := control{h: handle, x: x, y: y, w: w, height: h, interactive: style&0x10000 != 0}
	c.msg(0x30, s.font, 1)
	s.children = append(s.children, c)
	return c
}

//go:uintptrescapes
func (c control) msg(msg, w, l uintptr) uintptr {
	r, _, _ := sendMessage.Call(c.h, msg, w, l)
	return r
}
func (c control) enable(on bool) {
	var v uintptr
	if on {
		v = 1
	}
	user32.NewProc("EnableWindow").Call(c.h, v)
}
func (c control) disable() {
	c.enable(false)
	for i := range ui.children {
		if ui.children[i].h == c.h {
			ui.children[i].disabled = true
		}
	}
}
func (c control) focus() { user32.NewProc("SetFocus").Call(c.h) }
func (c control) set(t string) {
	user32.NewProc("SetWindowTextW").Call(c.h, uintptr(unsafe.Pointer(wide(t))))
}
func (c control) text() string {
	n := c.msg(14, 0, 0)
	b := make([]uint16, n+1)
	c.msg(13, n+1, uintptr(unsafe.Pointer(&b[0])))
	return strings.TrimSpace(syscall.UTF16ToString(b))
}
func (s *surface) label(text string, x, y, w, h int) control {
	c := s.add("STATIC", text, 0x80, x, y, w, h)
	s.colors[c.h] = 0x544535
	return c
}
func (s *surface) strong(text string, x, y, w int) control {
	c := s.label(text, x, y, w, 28)
	c.msg(0x30, s.bold, 1)
	s.colors[c.h] = 0x42301b
	return c
}
func (s *surface) headingText(text string) {
	c := s.label(text, 24, 19, 240, 40)
	c.msg(0x30, s.heading, 1)
	s.colors[c.h] = 0x666408
	s.add("STATIC", "", 0x10, 24, 71, -24, 2)
}
func (s *surface) button(text string, x, y, w int, action func()) control {
	c := s.add("BUTTON", text, 0x10000, x, y, w, 34)
	s.click[c.h] = action
	return c
}
func (s *surface) edit(text string, x, y, w, h int, multi bool) control {
	style := uintptr(0x810080)
	if multi {
		style = 0xa11044
	}
	c := s.add("EDIT", text, style, x, y, w, h)
	c.msg(0xc5, 4<<20, 0)
	c.msg(0xd3, 3, 0x00060006)
	return c
}
func (s *surface) combo(items []string, sel, x, y, w int) control {
	c := s.add("COMBOBOX", "", 0x210003, x, y, w, 360)
	for _, item := range items {
		c.msg(0x143, 0, uintptr(unsafe.Pointer(wide(s.t(item)))))
	}
	c.msg(0x160, uintptr(max(w, 200)), 0) // CB_SETDROPPEDWIDTH
	c.msg(0x14e, uintptr(max(0, sel)), 0)
	c.msg(0x153, ^uintptr(0), 25)
	return c
}
func (c control) index() int { return max(0, int(int32(c.msg(0x147, 0, 0)))) }

type listColumn struct {
	mask, format, width                                       int32
	text                                                      *uint16
	length, sub, image, order, minWidth, defWidth, idealWidth int32
}
type listItem struct {
	mask, index, sub, state, stateMask int32
	text                               *uint16
	length, image                      int32
	param                              uintptr
	indent, groupID, columns           uint32
	ids, formats                       uintptr
	group                              int32
}

func (s *surface) table(headers []string, widths []int, x, y, w, h int, multi bool) control {
	style := uintptr(0x810009)
	if !multi {
		style |= 4
	}
	c := s.add("SysListView32", "", style, x, y, w, h)
	c.msg(0x1036, 0, 0x10020) // full-row selection and double buffering
	for i, name := range headers {
		col := listColumn{mask: 7, width: int32(widths[i]), text: wide(s.t(name))}
		if strings.Contains(name, "金额") || name == "差额与去向" {
			col.format = 1
		}
		c.msg(0x1061, uintptr(i), uintptr(unsafe.Pointer(&col)))
	}
	return c
}
func (c control) row(i int, values ...string) {
	for j, v := range values {
		it := listItem{mask: 1, index: int32(i), sub: int32(j), text: wide(strings.ReplaceAll(v, "\x00", " "))}
		if j == 0 {
			c.msg(0x104d, 0, uintptr(unsafe.Pointer(&it)))
		} else {
			c.msg(0x1074, uintptr(i), uintptr(unsafe.Pointer(&it)))
		}
	}
}
func (c control) selectRow(i int) {
	it := listItem{state: 3, stateMask: 3}
	c.msg(0x102b, uintptr(i), uintptr(unsafe.Pointer(&it)))
	c.msg(0x1013, uintptr(i), 0)
}
func (c control) selected() []int {
	var rows []int
	i := -1
	for {
		i = int(int32(c.msg(0x100c, uintptr(i), 2)))
		if i < 0 {
			return rows
		}
		rows = append(rows, i)
	}
}
func (s *surface) show(initial control) {
	s.resize()
	user32.NewProc("RedrawWindow").Call(s.hwnd, 0, 0, 0x85)
	initial.focus()
}
