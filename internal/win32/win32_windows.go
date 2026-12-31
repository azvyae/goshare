// Package win32 is the little of Windows' own interface that GoShare needs and
// golang.org/x/sys does not have.
package win32

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32  = windows.NewLazySystemDLL("user32.dll")
	shell32 = windows.NewLazySystemDLL("shell32.dll")
	ole32   = windows.NewLazySystemDLL("ole32.dll")
	dwmapi  = windows.NewLazySystemDLL("dwmapi.dll")
	gdi32   = windows.NewLazySystemDLL("gdi32.dll")
	kernel  = windows.NewLazySystemDLL("kernel32.dll")

	registerClassEx     = user32.NewProc("RegisterClassExW")
	createWindowEx      = user32.NewProc("CreateWindowExW")
	destroyWindow       = user32.NewProc("DestroyWindow")
	defWindowProc       = user32.NewProc("DefWindowProcW")
	getMessage          = user32.NewProc("GetMessageW")
	translateMessage    = user32.NewProc("TranslateMessage")
	dispatchMessage     = user32.NewProc("DispatchMessageW")
	postMessage         = user32.NewProc("PostMessageW")
	sendMessageTimeout  = user32.NewProc("SendMessageTimeoutW")
	postQuitMessage     = user32.NewProc("PostQuitMessage")
	registerMessage     = user32.NewProc("RegisterWindowMessageW")
	findWindow          = user32.NewProc("FindWindowW")
	getWindowThread     = user32.NewProc("GetWindowThreadProcessId")
	allowForeground     = user32.NewProc("AllowSetForegroundWindow")
	setForeground       = user32.NewProc("SetForegroundWindow")
	getForeground       = user32.NewProc("GetForegroundWindow")
	showWindow          = user32.NewProc("ShowWindow")
	isIconic            = user32.NewProc("IsIconic")
	setWindowPos        = user32.NewProc("SetWindowPos")
	getDpiForWindow     = user32.NewProc("GetDpiForWindow")
	setDpiAwareness     = user32.NewProc("SetProcessDpiAwarenessContext")
	loadImage           = user32.NewProc("LoadImageW")
	loadCursor          = user32.NewProc("LoadCursorW")
	getSystemMetrics    = user32.NewProc("GetSystemMetrics")
	systemParameters    = user32.NewProc("SystemParametersInfoW")
	createPopupMenu     = user32.NewProc("CreatePopupMenu")
	appendMenu          = user32.NewProc("AppendMenuW")
	destroyMenu         = user32.NewProc("DestroyMenu")
	trackPopupMenu      = user32.NewProc("TrackPopupMenu")
	getCursorPos        = user32.NewProc("GetCursorPos")
	openClipboard       = user32.NewProc("OpenClipboard")
	emptyClipboard      = user32.NewProc("EmptyClipboard")
	setClipboardData    = user32.NewProc("SetClipboardData")
	closeClipboard      = user32.NewProc("CloseClipboard")
	globalAlloc         = kernel.NewProc("GlobalAlloc")
	globalLock          = kernel.NewProc("GlobalLock")
	globalUnlock        = kernel.NewProc("GlobalUnlock")
	globalFree          = kernel.NewProc("GlobalFree")
	createSolidBrush    = gdi32.NewProc("CreateSolidBrush")
	dwmSetAttribute     = dwmapi.NewProc("DwmSetWindowAttribute")
	setAppID            = shell32.NewProc("SetCurrentProcessExplicitAppUserModelID")
	parseDisplayName    = shell32.NewProc("SHParseDisplayName")
	openFolderAndSelect = shell32.NewProc("SHOpenFolderAndSelectItems")
	createShellItem     = shell32.NewProc("SHCreateItemFromParsingName")
	coCreateInstance    = ole32.NewProc("CoCreateInstance")
	oleInitialize       = ole32.NewProc("OleInitialize")
	notifyIcon          = shell32.NewProc("Shell_NotifyIconW")
)

// Messages, as Windows numbers them.
const (
	WMDestroy       = 0x0002
	WMSize          = 0x0005
	WMActivate      = 0x0006
	WMSetFocus      = 0x0007
	WMClose         = 0x0010
	WMEndSession    = 0x0016
	WMSettingChange = 0x001A
	WMGetMinMaxInfo = 0x0024
	WMCopyData      = 0x004A
	WMContextMenu   = 0x007B
	WMMove          = 0x0003
	WMLButtonUp     = 0x0202
	WMRButtonUp     = 0x0205
	WMDPIChanged    = 0x02E0
	WMApp           = 0x8000
)

// text is a string as Windows wants it. It only stays in memory when it turns
// into a number right where a function is called.
func text(s string) *uint16 {
	p, err := windows.UTF16PtrFromString(s)
	if err != nil { // a zero byte in the middle
		return nil
	}
	return p
}

// call returns the error only when Windows says it failed.
//
//go:uintptrescapes
func call(p *windows.LazyProc, args ...uintptr) (uintptr, error) {
	r, _, err := p.Call(args...)
	if r != 0 {
		return r, nil
	}
	if errors.Is(err, windows.ERROR_SUCCESS) {
		err = errors.New("it failed")
	}
	return 0, fmt.Errorf("%s: %w", p.Name, err)
}

// Setup is for the thread that has the windows, before it makes any.
func Setup(appID string) {
	const perMonitorV2 = ^uintptr(3) // -4
	setDpiAwareness.Call(perMonitorV2)
	setAppID.Call(uintptr(unsafe.Pointer(text(appID))))
	oleInitialize.Call(0) // for files dragged onto the window
}

// Handler answers a message. Without handled, Windows does what it usually does.
type Handler func(message uint32, w, l uintptr) (result uintptr, handled bool)

// Window is a window of ours.
type Window struct {
	Handle uintptr
	on     Handler
}

// windows by handle. Only the thread that has them gets here.
var (
	ours     = make(map[uintptr]*Window)
	creating *Window
	proc     = windows.NewCallback(func(h, message, w, l uintptr) uintptr {
		win := ours[h]
		if win == nil && creating != nil {
			win, creating = creating, nil
			win.Handle = h
			ours[h] = win
		}
		if win != nil {
			if r, handled := win.on(uint32(message), w, l); handled {
				return r
			}
			if message == WMDestroy {
				delete(ours, h)
			}
		}
		r, _, _ := defWindowProc.Call(h, message, w, l)
		return r
	})
)

type windowClass struct {
	size       uint32
	style      uint32
	proc       uintptr
	classExtra int32
	extra      int32
	instance   uintptr
	icon       uintptr
	cursor     uintptr
	background uintptr
	menu       uintptr
	name       *uint16
	smallIcon  uintptr
}

// Options describe a new window.
type Options struct {
	Class, Title  string
	Width, Height int    // at 100%; zero for a window that is never shown
	Background    uint32 // 0xRRGGBB
	On            Handler
}

func instance() uintptr {
	var h windows.Handle
	_ = windows.GetModuleHandleEx(0, nil, &h)
	return uintptr(h)
}

// AppIcon is the icon in the program, the number in packaging/windows.
func AppIcon(big bool) uintptr {
	const (
		first    = 1
		typeIcon = 1
		iconX    = 11
		smallX   = 49
	)
	metric := uintptr(smallX)
	if big {
		metric = iconX
	}
	side, _, _ := getSystemMetrics.Call(metric)
	h, _, _ := loadImage.Call(instance(), first, typeIcon, side, side, 0)
	return h
}

// New makes a window without showing it.
func New(o Options) (*Window, error) {
	const (
		arrow      = 32512
		overlapped = 0x00CF0000
		useDefault = 0x80000000
		clipKids   = 0x02000000
	)
	cursor, _, _ := loadCursor.Call(0, arrow)
	swap := o.Background>>16&0xff | o.Background&0xff00 | o.Background&0xff<<16
	brush, _, _ := createSolidBrush.Call(uintptr(swap))
	c := windowClass{proc: proc, instance: instance(), icon: AppIcon(true), smallIcon: AppIcon(false), cursor: cursor, background: brush, name: text(o.Class)}
	c.size = uint32(unsafe.Sizeof(c))
	if _, err := call(registerClassEx, uintptr(unsafe.Pointer(&c))); err != nil && !errors.Is(err, windows.ERROR_CLASS_ALREADY_EXISTS) {
		return nil, err
	}
	w := &Window{on: o.On}
	creating = w
	defer func() { creating = nil }()
	h, err := call(createWindowEx, 0, uintptr(unsafe.Pointer(text(o.Class))), uintptr(unsafe.Pointer(text(o.Title))), overlapped|clipKids,
		useDefault, useDefault, uintptr(o.Width), uintptr(o.Height), 0, 0, c.instance, 0)
	if err != nil {
		return nil, err
	}
	w.Handle = h
	if o.Width > 0 {
		// In the middle of the screen, and no larger than what the taskbar
		// leaves of it.
		const getWorkArea, noOrder, noActivate = 0x30, 0x4, 0x10
		width, height := int32(w.Pixels(o.Width)), int32(w.Pixels(o.Height))
		var area [4]int32 // left, top, right, bottom
		if ok, _, _ := systemParameters.Call(getWorkArea, 0, uintptr(unsafe.Pointer(&area)), 0); ok != 0 {
			width, height = min(width, area[2]-area[0]), min(height, area[3]-area[1])
		}
		x, y := area[0]+(area[2]-area[0]-width)/2, area[1]+(area[3]-area[1]-height)/2
		setWindowPos.Call(h, 0, uintptr(max(x, 0)), uintptr(max(y, 0)), uintptr(width), uintptr(height), noOrder|noActivate)
	}
	return w, nil
}

// Pixels scales a size to the screen the window is on.
func (w *Window) Pixels(n int) uintptr {
	dpi, _, _ := getDpiForWindow.Call(w.Handle)
	if dpi == 0 {
		dpi = 96
	}
	return uintptr(n) * dpi / 96
}

// MinSize answers WMGetMinMaxInfo.
func (w *Window) MinSize(l uintptr, width, height int) {
	type minMax struct{ reserved, maxSize, maxPosition, minTrack, maxTrack [2]int32 }
	m := (*minMax)(unsafe.Pointer(l))
	m.minTrack = [2]int32{int32(w.Pixels(width)), int32(w.Pixels(height))}
}

// FitDPI answers WMDPIChanged: Windows suggests where the window should be.
func (w *Window) FitDPI(l uintptr) {
	r := (*[4]int32)(unsafe.Pointer(l))
	const noOrder, noActivate = 0x4, 0x10
	setWindowPos.Call(w.Handle, 0, uintptr(r[0]), uintptr(r[1]), uintptr(r[2]-r[0]), uintptr(r[3]-r[1]), noOrder|noActivate)
}

// Show brings the window to the front.
func (w *Window) Show() {
	const show, restore = 5, 9
	how := uintptr(show)
	if small, _, _ := isIconic.Call(w.Handle); small != 0 {
		how = restore
	}
	showWindow.Call(w.Handle, how)
	setForeground.Call(w.Handle)
}

// InFront reports whether the user is looking at the window.
func (w *Window) InFront() bool {
	h, _, _ := getForeground.Call()
	return h == w.Handle
}

func (w *Window) Destroy() { destroyWindow.Call(w.Handle) }

// Post sends a message to the window from any thread.
func (w *Window) Post(message uint32) { postMessage.Call(w.Handle, uintptr(message), 0, 0) }

// Dark colours the title bar.
func (w *Window) Dark(on bool) {
	const immersiveDarkMode = 20
	var v int32
	if on {
		v = 1
	}
	dwmSetAttribute.Call(w.Handle, immersiveDarkMode, uintptr(unsafe.Pointer(&v)), unsafe.Sizeof(v))
}

type message struct {
	window  uintptr
	id      uint32
	w, l    uintptr
	time    uint32
	x, y    int32
	private uint32
}

// Loop handles messages until Quit.
func Loop() {
	var m message
	for {
		r, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		translateMessage.Call(uintptr(unsafe.Pointer(&m)))
		dispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// Quit ends Loop.
func Quit() { postQuitMessage.Call(0) }

// Message is the number of a message with a name, the same in every program.
func Message(name string) uint32 {
	r, _, _ := registerMessage.Call(uintptr(unsafe.Pointer(text(name))))
	return uint32(r)
}

type copyData struct {
	kind uintptr
	size uint32
	data *byte
}

// Tell hands bytes to a window of another copy of this program, found by its
// class, and lets it come to the front. It reports whether there was one.
func Tell(class string, b []byte) bool {
	h, _, _ := findWindow.Call(uintptr(unsafe.Pointer(text(class))), 0)
	if h == 0 {
		return false
	}
	var pid uint32
	getWindowThread.Call(h, uintptr(unsafe.Pointer(&pid)))
	allowForeground.Call(uintptr(pid))
	b = append(b, 0) // never empty
	c := copyData{size: uint32(len(b)), data: &b[0]}
	const abortIfHung = 2
	var answer uintptr
	r, _, _ := sendMessageTimeout.Call(h, WMCopyData, 0, uintptr(unsafe.Pointer(&c)), abortIfHung, 5000, uintptr(unsafe.Pointer(&answer)))
	return r != 0
}

// Told reads what Tell sent, out of WMCopyData.
func Told(l uintptr) []byte {
	c := (*copyData)(unsafe.Pointer(l))
	if c.size < 1 || c.size > 1<<20 || c.data == nil {
		return nil
	}
	b := unsafe.Slice(c.data, c.size)
	return append([]byte(nil), b[:len(b)-1]...)
}

// Copy puts text on the clipboard.
func (w *Window) Copy(s string) error {
	u, err := windows.UTF16FromString(s)
	if err != nil {
		return err
	}
	if _, err := call(openClipboard, w.Handle); err != nil {
		return err
	}
	defer closeClipboard.Call()
	emptyClipboard.Call()
	const movable, unicode = 0x2, 13
	h, err := call(globalAlloc, movable, uintptr(len(u)*2))
	if err != nil {
		return err
	}
	p, err := call(globalLock, h)
	if err != nil {
		globalFree.Call(h)
		return err
	}
	copy(unsafe.Slice((*uint16)(unsafe.Pointer(p)), len(u)), u)
	globalUnlock.Call(h)
	if _, err := call(setClipboardData, unicode, h); err != nil {
		globalFree.Call(h)
		return err
	}
	return nil // the memory is the clipboard's now
}

// Open starts whatever Windows has for a file or an address.
func Open(target string) error {
	verb, _ := windows.UTF16PtrFromString("open")
	p, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, p, nil, nil, windows.SW_SHOWNORMAL)
}

// ShowInFolder opens the folder a file is in, with the file selected.
func ShowInFolder(path string) error {
	var item uintptr
	r, _, _ := parseDisplayName.Call(uintptr(unsafe.Pointer(text(path))), 0, uintptr(unsafe.Pointer(&item)), 0, 0)
	if int32(r) < 0 {
		return syscall.Errno(r)
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(item))
	if r, _, _ := openFolderAndSelect.Call(item, 0, 0, 0); int32(r) < 0 {
		return syscall.Errno(r)
	}
	return nil
}

// Complain shows a message without any window of ours.
func Complain(title, body string) {
	t, _ := windows.UTF16PtrFromString(title)
	b, _ := windows.UTF16PtrFromString(body)
	windows.MessageBox(0, b, t, windows.MB_OK|windows.MB_ICONERROR)
}
