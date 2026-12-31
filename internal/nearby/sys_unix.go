//go:build !windows

package nearby

import (
	"errors"
	"path/filepath"
	"syscall"
)

// FreeSpace is how many bytes the user can still write under dir, or -1 when
// that is unknown.
func FreeSpace(dir string) int64 {
	for {
		var st syscall.Statfs_t
		if err := syscall.Statfs(dir, &st); err == nil {
			return int64(st.Bavail) * st.Bsize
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
	return errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.EPIPE)
}

// systemName makes a name fit for this system's files. Here anything goes.
func systemName(name string) string { return name }

// markDownloaded is for systems that treat files from elsewhere with care.
func markDownloaded(string) {}
