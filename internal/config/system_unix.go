//go:build !windows

package config

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// prettyName is the one in the system settings ("Azvya's Laptop").
func prettyName() string {
	raw, err := os.ReadFile("/etc/machine-info")
	if err != nil {
		return ""
	}
	for line := range strings.SplitSeq(string(raw), "\n") {
		if v, ok := strings.CutPrefix(line, "PRETTY_HOSTNAME="); ok {
			return strings.Trim(v, `"'`)
		}
	}
	return ""
}

// downloads is the folder the desktop has for them, or empty.
func downloads() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	out, err := exec.Command("xdg-user-dir", "DOWNLOAD").Output()
	if err != nil {
		return ""
	}
	// Without a Downloads folder it answers with the home folder.
	if dir := filepath.Clean(strings.TrimSpace(string(out))); filepath.IsAbs(dir) && dir != filepath.Clean(home) {
		return dir
	}
	return ""
}
