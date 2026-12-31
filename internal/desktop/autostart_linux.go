package desktop

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const autostartEntry = `[Desktop Entry]
Type=Application
Name=GoShare
Comment=Receive files from phones nearby
Exec=%s --background
Icon=` + AppID + `
Terminal=false
X-GNOME-Autostart-enabled=true
`

func autostartPath() (string, error) {
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, "autostart", AppID+".desktop"), err
}

// StartsAtLogin reports whether the desktop starts GoShare at login.
func StartsAtLogin() bool {
	path, err := autostartPath()
	if err != nil {
		return false
	}
	_, err = os.Stat(path)
	return err == nil
}

func SetStartAtLogin(on bool) error {
	path, err := autostartPath()
	if err != nil {
		return err
	}
	if !on {
		if err := os.Remove(path); !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	// The full path: the desktop's PATH at login is not always the user's.
	self, err := os.Executable()
	if err != nil {
		return err
	}
	return os.WriteFile(path, fmt.Appendf(nil, autostartEntry, quoteExec(self)), 0o644)
}

// quoteExec quotes a path for the Exec line of a .desktop file.
func quoteExec(s string) string {
	s = strings.NewReplacer(`\`, `\\\\`, `"`, `\\"`, "`", "\\\\`", "$", `\\$`, "%", "%%").Replace(s)
	return `"` + s + `"`
}
