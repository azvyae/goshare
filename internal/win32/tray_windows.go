package win32

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

type iconData struct {
	size        uint32
	window      uintptr
	id          uint32
	flags       uint32
	callback    uint32
	icon        uintptr
	tip         [128]uint16
	state       uint32
	stateMask   uint32
	info        [256]uint16
	version     uint32
	infoTitle   [64]uint16
	infoFlags   uint32
	guid        windows.GUID
	balloonIcon uintptr
}

// AddIcon puts the icon of this program next to the clock. Clicks on it come
// to the window as message, with the kind of click in the last word.
func (w *Window) AddIcon(message uint32, tip string) error {
	const add, hasMessage, hasIcon, hasTip = 0, 1, 2, 4
	d := iconData{window: w.Handle, id: 1, flags: hasMessage | hasIcon | hasTip, callback: message, icon: AppIcon(false)}
	d.size = uint32(unsafe.Sizeof(d))
	if u, err := windows.UTF16FromString(tip); err == nil {
		copy(d.tip[:len(d.tip)-1], u)
	}
	_, err := call(notifyIcon, add, uintptr(unsafe.Pointer(&d)))
	return err
}

func (w *Window) RemoveIcon() {
	const remove = 2
	d := iconData{window: w.Handle, id: 1}
	d.size = uint32(unsafe.Sizeof(d))
	notifyIcon.Call(remove, uintptr(unsafe.Pointer(&d)))
}

// MenuEntry is a line of a menu. One without a label is a separator.
type MenuEntry struct {
	Label   string
	Checked bool
}

// Menu shows a menu at the mouse and returns the entry chosen, or -1.
func (w *Window) Menu(entries []MenuEntry) int {
	const separator, checked = 0x800, 0x8
	m, _, _ := createPopupMenu.Call()
	if m == 0 {
		return -1
	}
	defer destroyMenu.Call(m)
	for i, e := range entries {
		switch {
		case e.Label == "":
			appendMenu.Call(m, separator, 0, 0)
		case e.Checked:
			appendMenu.Call(m, checked, uintptr(i+1), uintptr(unsafe.Pointer(text(e.Label))))
		default:
			appendMenu.Call(m, 0, uintptr(i+1), uintptr(unsafe.Pointer(text(e.Label))))
		}
	}
	var at [2]int32
	getCursorPos.Call(uintptr(unsafe.Pointer(&at)))
	// Without this the menu stays when the user clicks somewhere else.
	setForeground.Call(w.Handle)
	const rightButton, returnChoice, noNotify = 0x2, 0x100, 0x80
	r, _, _ := trackPopupMenu.Call(m, rightButton|returnChoice|noNotify, uintptr(at[0]), uintptr(at[1]), 0, w.Handle, 0)
	w.Post(0)
	return int(r) - 1
}
