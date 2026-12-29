package airdrop

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/azvyae/goshare/internal/nearby"
)

const (
	maxEntries = 100_000
	// The sender may convert photos on the way out, so what arrives can be
	// larger than what was announced, but not without end.
	growth     = 8
	growthRoom = 64 << 20
	// spareSpace stays free on the disk whatever is sent.
	spareSpace = 100 << 20
)

var errTooMuch = errors.New("more arrived than was announced")

// extractor saves an archive. Everything goes to a hidden folder first and
// moves out once it is complete.
type extractor struct {
	files   []offeredFile
	dir     string // the download folder
	onBytes func(n int64)

	staging string
	root    *os.Root // nothing can be written outside of it
	seen    []bool
	limit   int64
}

func (x *extractor) run(r io.Reader) (saved []nearby.Item, err error) {
	if err := os.MkdirAll(x.dir, 0o755); err != nil {
		return nil, err
	}
	if x.staging, err = os.MkdirTemp(x.dir, ".goshare-*"); err != nil {
		return nil, err
	}
	defer os.RemoveAll(x.staging)
	if x.root, err = os.OpenRoot(x.staging); err != nil {
		return nil, err
	}
	defer x.root.Close()
	x.seen = make([]bool, len(x.files))
	x.setLimit()

	archive := newCpioReader(r)
	for n := 0; ; n++ {
		e, err := archive.next()
		if err == io.EOF {
			break
		}
		if err == nil && n >= maxEntries {
			err = errTooMuch
		}
		if err == nil {
			err = x.save(e, archive)
		}
		if err != nil {
			return nil, err
		}
	}
	for i, ok := range x.seen {
		if !ok {
			return nil, fmt.Errorf("%s did not arrive", x.files[i].name)
		}
	}
	for i, f := range x.files {
		name := nearby.SafeFileName(f.name)
		tmp := filepath.Join(x.staging, strconv.Itoa(i))
		info, err := os.Lstat(tmp)
		if err != nil {
			return saved, err
		}
		size := info.Size()
		if f.dir {
			size = f.size
		}
		to, err := nearby.ClaimName(tmp, x.dir, name)
		if err != nil {
			return saved, err
		}
		saved = append(saved, nearby.Item{Kind: nearby.KindFile, Name: name, Size: size, Path: to})
	}
	return saved, nil
}

func (x *extractor) setLimit() {
	x.limit = 1 << 62
	if free := nearby.FreeSpace(x.dir); free >= 0 {
		x.limit = max(free-spareSpace, 0)
	}
	var total int64
	for _, f := range x.files {
		if f.size == 0 {
			return // unknown
		}
		total += min(f.size, 1<<50)
	}
	x.limit = min(x.limit, total*growth+growthRoom)
}

// save writes one entry of the archive.
func (x *extractor) save(e entry, data io.Reader) error {
	if e.name == "." || e.name == "./" {
		return nil
	}
	parts, err := splitPath(strings.TrimSuffix(e.name, "/"))
	if err != nil {
		return err
	}
	at := x.find(parts)
	last := parts[len(parts)-1]
	switch {
	case at < 0 && e.isDir() && x.wraps(parts[0]) && len(parts) == 1:
		return nil // the folder around a single photo
	case at < 0 && e.isFile() && strings.HasPrefix(last, "._") && x.beside(parts):
		return nil // what a Mac keeps about a file
	case at < 0:
		return fmt.Errorf("%w: %q was not announced", errArchive, e.name)
	}
	f := x.files[at]
	// Files keep to a number until the end, so two photos with one name
	// cannot meet here.
	to := strconv.Itoa(at)
	if f.dir {
		to = path.Join(append([]string{to}, parts[1:]...)...)
	}
	switch {
	case e.isDir():
		if !f.dir {
			return errArchive
		}
		x.seen[at] = true
		return x.root.MkdirAll(to, 0o755)
	case !e.isFile() || f.dir && len(parts) == 1:
		return errArchive // links and devices among them
	case f.dir && strings.HasPrefix(last, "._"):
		return nil
	case !f.dir && x.seen[at]:
		return errArchive
	}
	if e.size > x.limit {
		if free := nearby.FreeSpace(x.dir); free >= 0 && e.size > free-spareSpace {
			return nearby.ErrNoSpace
		}
		return errTooMuch
	}
	x.limit -= e.size
	x.seen[at] = true
	if f.dir {
		if err := x.root.MkdirAll(path.Dir(to), 0o755); err != nil {
			return err
		}
	}
	out, err := x.root.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = io.Copy(countingWriter{out, x.onBytes}, data)
	return errors.Join(err, out.Close())
}

// find is the announced file or folder a path belongs to, or -1.
func (x *extractor) find(parts []string) int {
	whole := strings.Join(parts, "/")
	for i, f := range x.files {
		if f.path == whole || f.dir && f.path == parts[0] {
			return i
		}
	}
	return -1
}

// wraps reports whether a folder is only there to hold an announced file.
func (x *extractor) wraps(folder string) bool {
	for _, f := range x.files {
		if strings.HasPrefix(f.path, folder+"/") {
			return true
		}
	}
	return false
}

// beside reports whether a "._name" lies next to the announced "name".
func (x *extractor) beside(parts []string) bool {
	last := len(parts) - 1
	about := append(append([]string{}, parts[:last]...), strings.TrimPrefix(parts[last], "._"))
	return x.find(about) >= 0
}

// countingWriter also keeps the copy from being handed to the kernel in one
// go, which would show no progress.
type countingWriter struct {
	w       io.Writer
	onBytes func(int64)
}

func (c countingWriter) Write(b []byte) (int, error) {
	n, err := c.w.Write(b)
	c.onBytes(int64(n))
	return n, err
}
