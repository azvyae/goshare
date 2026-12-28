package nearby

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// partSuffix marks a file still being received.
const partSuffix = ".goshare-part"

// incomingFile is one file being received. The bytes go to a hidden partial
// file next to the destination, which only gets its real name once complete.
type incomingFile struct {
	name string // base name the peer asked for, made safe
	dir  string // folder it goes in
	size int64

	part *os.File
	got  int64
	done bool
	path string // final path, once done
}

func newIncomingFile(root, parent, name string, size int64) *incomingFile {
	return &incomingFile{
		name: safeFileName(name),
		dir:  filepath.Join(root, safeSubdir(parent)),
		size: size,
	}
}

func (f *incomingFile) open() error {
	if err := os.MkdirAll(f.dir, 0o755); err != nil {
		return err
	}
	part, err := os.CreateTemp(f.dir, "."+truncateUTF8(f.name, 180)+".*"+partSuffix)
	if err != nil {
		return err
	}
	f.part = part
	return nil
}

func (f *incomingFile) write(offset int64, b []byte) error {
	if f.part == nil {
		return errors.New("file data before the transfer was accepted")
	}
	if f.done {
		return errors.New("file data after its last chunk")
	}
	if offset != f.got {
		return fmt.Errorf("%s: chunk at %d, expected %d", f.name, offset, f.got)
	}
	if f.got+int64(len(b)) > f.size {
		return fmt.Errorf("%s: more data than announced", f.name)
	}
	n, err := f.part.WriteAt(b, offset)
	f.got += int64(n)
	return err
}

// finish gives the file its real name.
func (f *incomingFile) finish() error {
	if f.done {
		return nil
	}
	if f.part == nil {
		return errors.New("file finished before the transfer was accepted")
	}
	if f.got != f.size {
		return fmt.Errorf("%s: got %d of %d bytes", f.name, f.got, f.size)
	}
	tmp := f.part.Name()
	// CreateTemp makes files private to the user; downloads are ordinary files.
	_ = f.part.Chmod(0o644)
	if err := f.part.Close(); err != nil {
		return err
	}
	path, err := claimName(tmp, f.dir, f.name)
	if err != nil {
		return err
	}
	f.path, f.done = path, true
	return nil
}

// discard removes an unfinished file.
func (f *incomingFile) discard() {
	if f.part != nil && !f.done {
		f.part.Close()
		os.Remove(f.part.Name())
	}
}

// claimName moves tmp to dir/name without ever replacing a file that is there,
// trying "name (1).ext" and so on.
func claimName(tmp, dir, name string) (string, error) {
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	if strings.HasSuffix(stem, ".tar") {
		stem, ext = strings.TrimSuffix(stem, ".tar"), ".tar"+ext
	}
	for i := range 10000 {
		path := filepath.Join(dir, name)
		if i > 0 {
			path = filepath.Join(dir, fmt.Sprintf("%s (%d)%s", stem, i, ext))
		}
		// link fails when the name is taken, unlike rename.
		err := os.Link(tmp, path)
		switch {
		case err == nil:
			return path, os.Remove(tmp)
		case errors.Is(err, fs.ErrExist):
			continue
		}
		// Some filesystems (FAT, some network mounts) have no hard links.
		if _, statErr := os.Lstat(path); statErr == nil {
			continue
		}
		return path, os.Rename(tmp, path)
	}
	return "", fmt.Errorf("no free name for %s in %s", name, dir)
}

// safeFileName reduces a peer-supplied name to a plain file name. The peer
// chooses it, so "../../.bashrc" and "/etc/passwd" have to end up as ordinary
// files in the download folder.
func safeFileName(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = cleanName(filepath.Base(name))
	name = strings.TrimLeft(name, ".")
	if name == "" || name == "/" {
		return "Received file"
	}
	// Leave room for " (123)" within the usual 255-byte limit.
	if len(name) > 240 {
		ext := filepath.Ext(name)
		if len(ext) > 20 {
			ext = ""
		}
		name = truncateUTF8(strings.TrimSuffix(name, ext), 240-len(ext)) + ext
	}
	return name
}

// safeSubdir keeps the folder structure a peer sends, inside the download
// folder.
func safeSubdir(p string) string {
	var out []string
	for part := range strings.SplitSeq(strings.ReplaceAll(p, "\\", "/"), "/") {
		part = strings.TrimLeft(cleanName(part), ".")
		if part == "" {
			continue
		}
		out = append(out, truncateUTF8(part, 200))
		if len(out) == 16 {
			break
		}
	}
	return filepath.Join(out...)
}

// freeSpace is how many bytes the user can still write under dir, or -1 when
// that is unknown.
func freeSpace(dir string) int64 {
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
