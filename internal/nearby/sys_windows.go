package nearby

import (
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// FreeSpace is how many bytes the user can still write under dir, or -1 when
// that is unknown.
func FreeSpace(dir string) int64 {
	for {
		var free uint64
		if p, err := windows.UTF16PtrFromString(dir); err == nil && windows.GetDiskFreeSpaceEx(p, &free, nil, nil) == nil {
			return int64(min(free, 1<<62))
		}
		up := filepath.Dir(dir)
		if up == dir {
			return -1
		}
		dir = up
	}
}

// wasReset is for connections the other side dropped.
func wasReset(err error) bool {
	return errors.Is(err, windows.WSAECONNRESET) || errors.Is(err, windows.WSAECONNABORTED)
}

func systemName(name string) string { return windowsName(name) }

// markDownloaded notes that a file came from another device, the way browsers
// do. Windows then checks a program before it runs it, and Office opens a
// document without its macros. Disks without NTFS cannot keep the note.
func markDownloaded(path string) {
	_ = os.WriteFile(path+":Zone.Identifier", []byte("[ZoneTransfer]\r\nZoneId=3\r\n"), 0o644)
}
