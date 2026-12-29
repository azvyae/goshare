package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a", "config.json")
	st, err := OpenAt(path)
	if err != nil || st.Get().Visibility != Visible {
		t.Fatalf("defaults: %+v, %v", st.Get(), err)
	}
	if err := st.Update(func(s *Settings) { s.Name, s.Visibility = " Laptop ", Hidden }); err != nil {
		t.Fatal(err)
	}
	again, err := OpenAt(path)
	if err != nil || again.Get().Visibility != Hidden || again.Get().DeviceName() != "Laptop" {
		t.Errorf("reloaded: %+v, %v", again.Get(), err)
	}

	os.WriteFile(path, []byte("{broken"), 0o600)
	st, err = OpenAt(path)
	if err == nil || st == nil || st.Get().DeviceName() == "" {
		t.Errorf("damaged file: %+v, %v", st, err)
	}
}

func TestDownloadDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	// Windows does not go by the environment.
	if dir := (Settings{}).DownloadDir(); dir != filepath.Join(home, "Downloads") && runtime.GOOS != "windows" {
		t.Errorf("dir = %s", dir)
	}
	if dir := (Settings{Dir: "/srv/in"}).DownloadDir(); dir != "/srv/in" {
		t.Errorf("dir = %s", dir)
	}
}
