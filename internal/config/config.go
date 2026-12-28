// Package config keeps the user's settings.
package config

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

// Visibility is who can see this computer.
type Visibility string

const (
	Visible Visibility = "visible"
	Hidden  Visibility = "hidden"
)

// Settings is what is saved.
type Settings struct {
	Name       string     `json:"name,omitempty"` // empty for the computer's own name
	Visibility Visibility `json:"visibility"`
	Dir        string     `json:"download_dir,omitempty"` // empty for the Downloads folder
	Port       int        `json:"port,omitempty"`         // 0 for any free port
}

// Store reads and writes the settings file.
type Store struct {
	path string
	mu   sync.Mutex
	s    Settings
}

// Open loads the settings from the usual place. A missing file means the
// defaults; an unreadable one is reported, and the defaults are used too.
func Open() (*Store, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	return OpenAt(filepath.Join(dir, "goshare", "config.json"))
}

func OpenAt(path string) (*Store, error) {
	st := &Store{path: path, s: Settings{Visibility: Visible}}
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return st, nil
	}
	if err == nil {
		err = json.Unmarshal(raw, &st.s)
	}
	if st.s.Visibility != Hidden {
		st.s.Visibility = Visible
	}
	return st, err
}

func (st *Store) Get() Settings {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.s
}

// Update changes the settings and saves them. The file is replaced in one
// step, so a crash cannot leave half of it.
func (st *Store) Update(change func(*Settings)) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	change(&st.s)
	raw, err := json.MarshalIndent(st.s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(st.path), 0o700); err != nil {
		return err
	}
	tmp := st.path + ".new"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, st.path)
}

// DeviceName is the name other devices see.
func (s Settings) DeviceName() string {
	if n := strings.TrimSpace(s.Name); n != "" {
		return n
	}
	return ComputerName()
}

// ComputerName is what the computer calls itself.
func ComputerName() string {
	// The pretty name is the one in the system settings ("Azvya's Laptop").
	if raw, err := os.ReadFile("/etc/machine-info"); err == nil {
		for line := range strings.SplitSeq(string(raw), "\n") {
			if v, ok := strings.CutPrefix(line, "PRETTY_HOSTNAME="); ok {
				if v = strings.Trim(v, `"'`); v != "" {
					return v
				}
			}
		}
	}
	if h, err := os.Hostname(); err == nil && h != "" {
		return h
	}
	return "Linux computer"
}

// DownloadDir is where received files go.
func (s Settings) DownloadDir() string {
	if s.Dir != "" {
		return s.Dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return os.TempDir()
	}
	if out, err := exec.Command("xdg-user-dir", "DOWNLOAD").Output(); err == nil {
		// Without a Downloads folder it answers with the home folder.
		if dir := filepath.Clean(strings.TrimSpace(string(out))); filepath.IsAbs(dir) && dir != filepath.Clean(home) {
			return dir
		}
	}
	return filepath.Join(home, "Downloads")
}
