package airdrop

import (
	"bufio"
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Files travel as one cpio archive, compressed with gzip or DVZip.

const (
	typeCpio  = "application/x-cpio"
	typeDVZip = "application/x-dvzip"

	odcMagic   = "070707"
	newcMagic  = "070701"
	cpioEnd    = "TRAILER!!!"
	odcMaxSize = 1<<33 - 1 // eleven octal digits
	maxCpioRef = 4096      // longest path

	modeType = 0o170000
	modeDir  = 0o040000
	modeFile = 0o100000
)

var errArchive = errors.New("the files arrived damaged")

// entry is one file or folder in an archive.
type entry struct {
	name  string
	mode  uint32
	size  int64
	mtime int64
}

func (e entry) isDir() bool  { return e.mode&modeType == modeDir }
func (e entry) isFile() bool { return e.mode&modeType == modeFile }

// odcHeader is what precedes a file's bytes in the archive. Nothing pads it.
func odcHeader(e entry, inode int) []byte {
	links := 1
	if e.isDir() {
		links = 2
	}
	// The owner is what a Mac's first user has. Receivers ignore it.
	const uid, gid = 501, 20
	return fmt.Appendf(nil, "%s%06o%06o%06o%06o%06o%06o%06o%011o%06o%011o%s\x00", odcMagic,
		0, inode&0o777777, e.mode, uid, gid, links, 0, max(e.mtime, 0), len(e.name)+1, e.size, e.name)
}

// cpioReader reads an archive entry by entry. Reading from it gives the bytes
// of the current file.
type cpioReader struct {
	r    *bufio.Reader
	left int64
	pad  int
}

func newCpioReader(r io.Reader) *cpioReader {
	return &cpioReader{r: bufio.NewReaderSize(r, 64<<10)}
}

func (c *cpioReader) Read(b []byte) (int, error) {
	if c.left == 0 {
		return 0, io.EOF
	}
	n, err := c.r.Read(b[:min(int64(len(b)), c.left)])
	c.left -= int64(n)
	if err == io.EOF {
		err = io.ErrUnexpectedEOF
	}
	return n, err
}

// next goes to the next entry, or returns io.EOF after the last one. The
// archive's own end counts, not the stream's, which may stay open.
func (c *cpioReader) next() (entry, error) {
	if _, err := io.Copy(io.Discard, c); err != nil {
		return entry{}, err
	}
	if _, err := c.r.Discard(c.pad); err != nil {
		return entry{}, noEOF(err)
	}
	magic, err := c.r.Peek(6)
	if err != nil {
		return entry{}, noEOF(err)
	}
	var (
		e        entry
		nameSize int64
		namePad  int
	)
	switch string(magic) {
	case odcMagic:
		h := make([]byte, 76)
		if _, err := io.ReadFull(c.r, h); err != nil {
			return entry{}, noEOF(err)
		}
		mode, err1 := number(h[18:24], 8)
		mtime, err2 := number(h[48:59], 8)
		name, err3 := number(h[59:65], 8)
		size, err4 := number(h[65:76], 8)
		if err := errors.Join(err1, err2, err3, err4); err != nil {
			return entry{}, err
		}
		e.mode, e.mtime, nameSize, e.size, c.pad = uint32(mode), mtime, name, size, 0
	case newcMagic:
		h := make([]byte, 110)
		if _, err := io.ReadFull(c.r, h); err != nil {
			return entry{}, noEOF(err)
		}
		mode, err1 := number(h[14:22], 16)
		mtime, err2 := number(h[46:54], 16)
		size, err3 := number(h[54:62], 16)
		name, err4 := number(h[94:102], 16)
		if err := errors.Join(err1, err2, err3, err4); err != nil {
			return entry{}, err
		}
		e.mode, e.mtime, nameSize, e.size = uint32(mode), mtime, name, size
		namePad, c.pad = int(-(110+name)&3), int(-size&3)
	default:
		return entry{}, errArchive
	}
	if nameSize < 2 || nameSize > maxCpioRef {
		return entry{}, errArchive
	}
	name := make([]byte, nameSize)
	if _, err := io.ReadFull(c.r, name); err != nil {
		return entry{}, noEOF(err)
	}
	if name[nameSize-1] != 0 {
		return entry{}, errArchive
	}
	e.name = string(name[:nameSize-1])
	if e.name == cpioEnd {
		return entry{}, io.EOF
	}
	if _, err := c.r.Discard(namePad); err != nil {
		return entry{}, noEOF(err)
	}
	c.left = e.size
	return e, nil
}

func number(b []byte, base int) (int64, error) {
	n, err := strconv.ParseUint(strings.TrimSpace(string(b)), base, 63)
	if err != nil {
		return 0, errArchive
	}
	return int64(n), nil
}

func noEOF(err error) error {
	if err == io.EOF {
		return io.ErrUnexpectedEOF
	}
	return err
}

// DVZip is a row of chunks, each with its length in front. A set top bit marks
// one that is stored as it is, any other is a zlib stream of its own.
const (
	dvzipPiece    = 64 << 10
	dvzipStored   = 1 << 31
	maxDVZipChunk = 4 << 20
)

// storedSize is how long n bytes get in storedWriter's form.
func storedSize(n int64) int64 { return n + 4*((n+dvzipPiece-1)/dvzipPiece) }

// storedWriter writes DVZip without compressing. Most of what people send is
// compressed already, and this way the length is known before the first byte
// goes out, without a copy of everything on disk.
type storedWriter struct {
	w   io.Writer
	buf []byte
}

func newStoredWriter(w io.Writer) *storedWriter {
	return &storedWriter{w: w, buf: make([]byte, 4, 4+dvzipPiece)}
}

func (s *storedWriter) Write(b []byte) (int, error) {
	n := len(b)
	for len(b) > 0 {
		take := min(len(b), cap(s.buf)-len(s.buf))
		s.buf = append(s.buf, b[:take]...)
		b = b[take:]
		if len(s.buf) == cap(s.buf) {
			if err := s.flush(); err != nil {
				return 0, err
			}
		}
	}
	return n, nil
}

func (s *storedWriter) flush() error {
	n := len(s.buf) - 4
	if n == 0 {
		return nil
	}
	binary.BigEndian.PutUint32(s.buf, uint32(n)|dvzipStored)
	_, err := s.w.Write(s.buf)
	s.buf = s.buf[:4]
	return err
}

// dvzipReader gives back what went into a DVZip stream.
type dvzipReader struct {
	r      io.Reader
	stored int64         // left of a stored chunk
	chunk  *bytes.Reader // the compressed chunk being read
	zlib   io.ReadCloser
}

func (d *dvzipReader) Read(b []byte) (int, error) {
	for {
		switch {
		case d.stored > 0:
			n, err := d.r.Read(b[:min(int64(len(b)), d.stored)])
			d.stored -= int64(n)
			if n > 0 {
				err = nil
			}
			return n, noEOF(err)
		case d.zlib != nil:
			n, err := d.zlib.Read(b)
			if err == io.EOF {
				d.zlib = nil
				if d.chunk.Len() > 0 {
					return n, errArchive
				}
				err = nil
			}
			if n > 0 || err != nil {
				return n, err
			}
		default:
			if err := d.open(); err != nil {
				return 0, err
			}
		}
	}
}

// open starts on the next chunk.
func (d *dvzipReader) open() error {
	var head [4]byte
	if _, err := io.ReadFull(d.r, head[:]); err != nil {
		return err // io.EOF here is the proper end
	}
	raw := binary.BigEndian.Uint32(head[:])
	size := int64(raw &^ dvzipStored)
	if size == 0 || size > maxDVZipChunk {
		return errArchive
	}
	if raw&dvzipStored != 0 {
		d.stored = size
		return nil
	}
	chunk := make([]byte, size)
	if _, err := io.ReadFull(d.r, chunk); err != nil {
		return noEOF(err)
	}
	d.chunk = bytes.NewReader(chunk)
	z, err := zlib.NewReader(d.chunk)
	if err != nil {
		return errArchive
	}
	d.zlib = z
	return nil
}
