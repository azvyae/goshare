package win32

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	classOpenDialog = windows.GUID{Data1: 0xDC1C5A9C, Data2: 0xE88A, Data3: 0x4DDE, Data4: [8]byte{0xA5, 0xA1, 0x60, 0xF8, 0x2A, 0x20, 0xAE, 0xF7}}
	openDialogID    = windows.GUID{Data1: 0xD57C7288, Data2: 0xD4AD, Data3: 0x4768, Data4: [8]byte{0xBE, 0x02, 0x9D, 0x96, 0x95, 0x32, 0xD9, 0x60}}
	shellItemID     = windows.GUID{Data1: 0x43826D1E, Data2: 0xE718, Data3: 0x42EE, Data4: [8]byte{0xBC, 0x55, 0xA1, 0xE2, 0x61, 0xC3, 0x7B, 0xFE}}
)

// object is something of COM's: a pointer to a table of functions.
type object struct{ functions *[64]uintptr }

//go:uintptrescapes
func (o *object) call(n int, args ...uintptr) error {
	r, _, _ := syscall.SyscallN(o.functions[n], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	if int32(r) < 0 {
		return syscall.Errno(r)
	}
	return nil
}

func (o *object) release() { syscall.SyscallN(o.functions[2], uintptr(unsafe.Pointer(o))) }

// The functions of IFileOpenDialog, IShellItemArray and IShellItem, by their
// place in the table.
const (
	dialogShow       = 3
	dialogSetOptions = 9
	dialogSetFolder  = 12
	dialogSetTitle   = 17
	dialogGetResults = 27
	listCount        = 7
	listItem         = 8
	itemName         = 5
)

// ChooseFiles asks for files to open. No answer is an empty list.
func (w *Window) ChooseFiles(title string) ([]string, error) {
	const multiple, mustExist = 0x200, 0x1000
	return w.choose(title, "", multiple|mustExist)
}

// ChooseFolder asks for a folder, starting in dir.
func (w *Window) ChooseFolder(title, dir string) (string, error) {
	const folders, mustExist = 0x20, 0x800
	paths, err := w.choose(title, dir, folders|mustExist)
	if len(paths) == 0 {
		return "", err
	}
	return paths[0], err
}

func (w *Window) choose(title, dir string, options uintptr) ([]string, error) {
	const (
		inProcess = 1
		onDisk    = 0x40 // no libraries, phones and the like
		filePath  = 0x80058000
		cancelled = 0x800704C7
	)
	var d *object
	if r, _, _ := coCreateInstance.Call(uintptr(unsafe.Pointer(&classOpenDialog)), 0, inProcess,
		uintptr(unsafe.Pointer(&openDialogID)), uintptr(unsafe.Pointer(&d))); int32(r) < 0 {
		return nil, syscall.Errno(r)
	}
	defer d.release()
	if err := d.call(dialogSetOptions, options|onDisk); err != nil {
		return nil, err
	}
	d.call(dialogSetTitle, uintptr(unsafe.Pointer(text(title))))
	if dir != "" {
		var item *object
		if r, _, _ := createShellItem.Call(uintptr(unsafe.Pointer(text(dir))), 0, uintptr(unsafe.Pointer(&shellItemID)), uintptr(unsafe.Pointer(&item))); int32(r) >= 0 {
			d.call(dialogSetFolder, uintptr(unsafe.Pointer(item)))
			item.release()
		}
	}
	if err := d.call(dialogShow, w.Handle); err != nil {
		if e, ok := err.(syscall.Errno); ok && uint32(e) == cancelled {
			return nil, nil
		}
		return nil, err
	}
	var list *object
	if err := d.call(dialogGetResults, uintptr(unsafe.Pointer(&list))); err != nil {
		return nil, err
	}
	defer list.release()
	var n uint32
	if err := list.call(listCount, uintptr(unsafe.Pointer(&n))); err != nil {
		return nil, err
	}
	var paths []string
	for i := range n {
		var item *object
		if err := list.call(listItem, uintptr(i), uintptr(unsafe.Pointer(&item))); err != nil {
			return nil, err
		}
		var name *uint16
		err := item.call(itemName, filePath, uintptr(unsafe.Pointer(&name)))
		item.release()
		if err != nil {
			return nil, err
		}
		paths = append(paths, windows.UTF16PtrToString(name))
		windows.CoTaskMemFree(unsafe.Pointer(name))
	}
	return paths, nil
}

// CallMethod calls a function of a COM object by its place in the table.
func CallMethod(o unsafe.Pointer, n int) error { return (*object)(o).call(n) }
