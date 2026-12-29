package airdrop

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/azvyae/goshare/internal/nearby"
)

const (
	dialTimeout     = 10 * time.Second
	discoverTimeout = 10 * time.Second
	writeTimeout    = 30 * time.Second
	// The person with the iPhone gets as long as another iPhone would give
	// them, and a little more.
	askTimeout = 60 * time.Second
	// saveTimeout is for the answer after the last byte. Slow links have much
	// of the upload still on its way by then.
	saveTimeout = 2 * time.Minute
)

var (
	errTooBig  = errors.New("AirDrop cannot send files larger than 8 GB")
	errChanged = errors.New("a file changed while it was being sent")
	errRefused = errors.New("the other device could not save it")
)

var clientTLS = &tls.Config{
	// There is nobody to vouch for an iPhone's certificate. As with Apple's
	// own "Everyone" mode, the person looking at both screens does.
	InsecureSkipVerify: true,
	MinVersion:         tls.VersionTLS12,
	CurvePreferences:   curves,
}

// dial connects to a device. The connection closes when ctx ends.
func dial(ctx context.Context, addr netip.AddrPort) (*peerConn, func(), error) {
	d := net.Dialer{Timeout: dialTimeout}
	raw, err := d.DialContext(ctx, "tcp6", addr.String())
	if err != nil {
		return nil, nil, err
	}
	// A large buffer would swallow a photo at once and show it as sent.
	raw.(*net.TCPConn).SetWriteBuffer(256 << 10)
	stop := context.AfterFunc(ctx, func() { raw.Close() })
	raw.SetDeadline(time.Now().Add(dialTimeout))
	c := tls.Client(raw, clientTLS)
	if err := c.HandshakeContext(ctx); err != nil {
		stop()
		raw.Close()
		return nil, nil, err
	}
	return newPeerConn(raw, c), func() { stop(); c.Close() }, nil
}

func (p *peerConn) post(path, headers string, body []byte) error {
	b := fmt.Appendf(nil, "POST %s HTTP/1.1\r\nUser-Agent: AirDrop/1.0\r\nConnection: keep-alive\r\n%s", path, headers)
	if body != nil {
		b = fmt.Appendf(b, "Content-Type: application/octet-stream\r\nContent-Length: %d\r\n", len(body))
	}
	b = append(append(b, "\r\n"...), body...)
	p.raw.SetWriteDeadline(time.Now().Add(writeTimeout))
	_, err := p.tls.Write(b)
	return err
}

func (p *peerConn) response(wait time.Duration) (status int, body []byte, err error) {
	p.raw.SetReadDeadline(time.Now().Add(wait))
	for {
		p.limit.N = maxMessage
		resp, err := http.ReadResponse(p.r, nil)
		if err != nil {
			return 0, nil, err
		}
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			return 0, nil, err
		}
		if resp.StatusCode >= 200 {
			return resp.StatusCode, body, nil
		}
	}
}

// discover asks a device who it is. A device that does not want us to know
// has no name in its answer.
func discover(ctx context.Context, addr netip.AddrPort) (nearby.Device, error) {
	ctx, stop := context.WithTimeout(ctx, discoverTimeout)
	defer stop()
	p, hangUp, err := dial(ctx, addr)
	if err != nil {
		return nearby.Device{}, err
	}
	defer hangUp()
	if err := p.post("/Discover", "", encodePlist(map[string]any{})); err != nil {
		return nearby.Device{}, err
	}
	status, body, err := p.response(discoverTimeout)
	if err != nil {
		return nearby.Device{}, err
	}
	if status != http.StatusOK {
		return nearby.Device{}, fmt.Errorf("/Discover got status %d", status)
	}
	d, err := parseDict(body)
	if err != nil {
		return nearby.Device{}, err
	}
	who := nearby.Device{
		Name: nearby.CleanName(text(d["ReceiverComputerName"])),
		Type: deviceType(text(d["ReceiverModelName"])),
	}
	if who.Name == "" {
		return who, errors.New("it does not want to be seen")
	}
	return who, nil
}

// outFile is one entry of the archive we send.
type outFile struct {
	entry
	open func() (io.ReadCloser, error)
}

// Outbound is one transfer to an Apple device.
type Outbound struct {
	progress
	log     *slog.Logger
	addr    netip.AddrPort
	self    nearby.Device
	payload nearby.Payload
	cancel  chan struct{}
}

// NewOutbound prepares to send to a device at addr, which Service found.
func NewOutbound(addr string, to nearby.Device, payload nearby.Payload, self nearby.Device, log *slog.Logger) (*Outbound, error) {
	a, err := netip.ParseAddrPort(addr)
	if err != nil {
		return nil, err
	}
	return &Outbound{
		log: log, addr: a, self: self, payload: payload, cancel: make(chan struct{}, 1),
		progress: progress{snap: nearby.Snapshot{Peer: to}},
	}, nil
}

func (o *Outbound) Cancel() { offer(o.cancel, struct{}{}) }

// Run sends until the transfer is over. The snapshot has the outcome; the
// error is for the log.
func (o *Outbound) Run(ctx context.Context) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	go func() {
		select {
		case <-o.cancel:
			stop()
		case <-ctx.Done():
		}
	}()
	request, files, err := pack(o.payload)
	if err != nil {
		o.snap.Items = []nearby.Item{{Kind: nearby.KindFile, Name: "Files"}}
		o.enter(nearby.Failed, err)
		return err
	}
	o.snap.Items = request.items()
	for _, f := range request.files {
		o.snap.Total += f.size
	}
	o.enter(nearby.Connecting, nil)

	accepted, err := o.send(ctx, request, files)
	switch {
	case ctx.Err() != nil:
		o.enter(nearby.Cancelled, nil)
		return nil
	case err != nil:
		o.enter(nearby.Failed, nearby.Friendly(err))
		return err
	case !accepted:
		o.enter(nearby.Rejected, nil)
		return nil
	}
	o.snap.Done = o.snap.Total
	o.enter(nearby.Finished, nil)
	return nil
}

func (o *Outbound) send(ctx context.Context, request *ask, files []outFile) (accepted bool, err error) {
	p, hangUp, err := dial(ctx, o.addr)
	if err != nil {
		return false, err
	}
	defer hangUp()
	request.transfer = newUUID()
	id := make([]byte, 6)
	rand.Read(id)
	if err := p.post("/Ask", "", request.message(o.self, fmt.Sprintf("%x", id))); err != nil {
		return false, err
	}
	o.enter(nearby.AwaitingConsent, nil)
	status, _, err := p.response(askTimeout)
	var late net.Error
	switch {
	case errors.As(err, &late) && late.Timeout():
		return false, nearby.ErrConsentLate
	case err != nil:
		o.log.Debug("AirDrop request ended without an answer", "err", err)
		return false, nil // some devices hang up to say no
	case status != http.StatusOK:
		return false, nil
	case len(request.links) > 0:
		return true, nil
	}
	o.enter(nearby.Transferring, nil)

	var size int64
	for i, f := range files {
		size += int64(len(odcHeader(f.entry, i))) + f.size
	}
	size += int64(len(odcHeader(entry{name: cpioEnd}, 0)))
	err = p.post("/Upload", fmt.Sprintf("TransferID: %s\r\nTotalBytes: 0\r\nContent-Type: %s\r\nContent-Length: %d\r\n",
		request.transfer, typeDVZip, storedSize(size)), nil)
	if err == nil {
		err = o.upload(p, files)
	}
	if errors.Is(err, errChanged) {
		return false, err
	}
	// When the other side stops the upload, its answer says more than our
	// failing to write.
	wait := saveTimeout
	if err != nil {
		wait = 2 * time.Second
	}
	status, _, answerErr := p.response(wait)
	switch {
	case answerErr == nil && status != http.StatusOK:
		return false, fmt.Errorf("%w (status %d)", errRefused, status)
	case err != nil:
		return false, err
	}
	return true, answerErr
}

func (o *Outbound) upload(p *peerConn, files []outFile) error {
	w := newStoredWriter(patientWriter{p})
	for i, f := range files {
		if _, err := w.Write(odcHeader(f.entry, i)); err != nil {
			return err
		}
		if f.open == nil {
			continue
		}
		r, err := f.open()
		if err != nil {
			return fmt.Errorf("%w: %w", errChanged, err)
		}
		n, err := io.Copy(countingWriter{w, o.add}, io.LimitReader(r, f.size))
		r.Close()
		if err != nil {
			return err
		}
		if n != f.size {
			return errChanged
		}
	}
	if _, err := w.Write(odcHeader(entry{name: cpioEnd}, 0)); err != nil {
		return err
	}
	return w.flush()
}

// patientWriter gives every write a deadline of its own.
type patientWriter struct{ p *peerConn }

func (w patientWriter) Write(b []byte) (int, error) {
	w.p.raw.SetWriteDeadline(time.Now().Add(writeTimeout))
	return w.p.tls.Write(b)
}

// pack turns what the user chose into a request and the archive behind it.
// Files from one folder arrive as that folder.
func pack(p nearby.Payload) (*ask, []outFile, error) {
	if link := strings.TrimSpace(p.Text); len(p.Files) == 0 && nearby.IsURL(link) {
		return &ask{links: []string{link}}, nil, nil
	}
	a := &ask{}
	files := []outFile{{entry: entry{name: ".", mode: modeDir | 0o755, mtime: time.Now().Unix()}}}
	if len(p.Files) == 0 {
		// AirDrop has no plain text, only files and links.
		const name = "Text.txt"
		a.files = []offeredFile{{name: name, path: name, size: int64(len(p.Text))}}
		return a, append(files, outFile{
			entry: entry{name: "./" + name, mode: modeFile | 0o644, size: int64(len(p.Text)), mtime: time.Now().Unix()},
			open:  func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader([]byte(p.Text))), nil },
		}), nil
	}

	folders := make(map[string]int)    // by name on this side, to a.files
	made := make(map[string]bool)      // folders already in the archive
	taken := make(map[string]struct{}) // names on the other side
	free := func(name string) string {
		ext := path.Ext(name)
		stem := strings.TrimSuffix(name, ext)
		for i := 1; ; i++ {
			if _, ok := taken[name]; !ok {
				taken[name] = struct{}{}
				return name
			}
			name = fmt.Sprintf("%s (%d)%s", stem, i, ext)
		}
	}
	for _, f := range p.Files {
		if f.Size > odcMaxSize {
			return nil, nil, errTooBig
		}
		info, err := os.Stat(f.Path)
		if err != nil {
			return nil, nil, err
		}
		mtime := info.ModTime().Unix()
		name := sendable(filepath.Base(f.Path))
		to := name
		if f.Parent == "" {
			to = free(name)
			a.files = append(a.files, offeredFile{name: to, path: to, size: f.Size})
		} else {
			parts := strings.Split(filepath.ToSlash(f.Parent), "/")
			for i := range parts {
				parts[i] = sendable(parts[i])
			}
			top, known := folders[parts[0]]
			if !known {
				top = len(a.files)
				folders[parts[0]] = top
				dir := free(parts[0])
				a.files = append(a.files, offeredFile{name: dir, path: dir, dir: true})
			}
			a.files[top].size += f.Size
			parts[0] = a.files[top].name
			for i := range parts {
				dir := strings.Join(parts[:i+1], "/")
				if !made[dir] {
					made[dir] = true
					files = append(files, outFile{entry: entry{name: "./" + dir, mode: modeDir | 0o755, mtime: mtime}})
				}
			}
			to = path.Join(append(parts, name)...)
		}
		files = append(files, outFile{
			entry: entry{name: "./" + to, mode: modeFile | 0o644, size: f.Size, mtime: mtime},
			open:  func() (io.ReadCloser, error) { return os.Open(f.Path) },
		})
	}
	return a, files, nil
}

// sendable is a file name the other side will take.
func sendable(name string) string {
	if n := nearby.CleanName(name); n != "" {
		return n
	}
	return "File"
}

func newUUID() string {
	b := make([]byte, 16)
	rand.Read(b)
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%X-%X-%X-%X-%X", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
