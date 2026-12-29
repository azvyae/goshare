package main

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// logTo opens a file, because a program with a window has nowhere to print to.
// It has everything in it: when something goes wrong, nobody starts GoShare
// again with --verbose first. A new one starts when it gets long, and the one
// before it is kept.
func logTo(slog.Level) (io.Writer, slog.Level) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return io.Discard, slog.LevelError
	}
	dir = filepath.Join(dir, "GoShare")
	path := filepath.Join(dir, "goshare.log")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return io.Discard, slog.LevelError
	}
	const long = 2 << 20
	if info, err := os.Stat(path); err == nil && info.Size() > long {
		_ = os.Rename(path, filepath.Join(dir, "goshare.old.log"))
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return io.Discard, slog.LevelError
	}
	// Go writes there when it crashes.
	_ = windows.SetStdHandle(windows.STD_ERROR_HANDLE, windows.Handle(f.Fd()))
	os.Stderr = f
	return f, slog.LevelDebug
}

func say(text string) {
	t, _ := windows.UTF16PtrFromString("GoShare")
	b, _ := windows.UTF16PtrFromString(strings.TrimSpace(text))
	windows.MessageBox(0, b, t, windows.MB_OK|windows.MB_ICONINFORMATION)
}
