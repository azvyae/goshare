package nearby

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/azvyae/goshare/internal/pb/connections"
	"google.golang.org/protobuf/proto"
)

func quiet() *slog.Logger { return slog.New(slog.DiscardHandler) }

// recorder keeps the snapshots a session reports.
type recorder struct {
	mu   sync.Mutex
	last Snapshot
	ch   chan State
}

func newRecorder() *recorder { return &recorder{ch: make(chan State, 4096)} }

func (r *recorder) update(s Snapshot) {
	r.mu.Lock()
	r.last = s
	r.mu.Unlock()
	r.ch <- s.State
}

func (r *recorder) snapshot() Snapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.last
}

func (r *recorder) wait(t *testing.T, want State) Snapshot {
	t.Helper()
	late := time.After(8 * time.Second)
	for {
		select {
		case s := <-r.ch:
			if s == want {
				return r.snapshot()
			}
			if s.Over() {
				t.Fatalf("ended as %v (%v), want %v", s, r.snapshot().Err, want)
			}
		case <-late:
			t.Fatalf("still %v, want %v", r.snapshot().State, want)
		}
	}
}

// pair runs a sender against a receiver over real TCP.
type pair struct {
	in      *Inbound
	out     *Outbound
	inRec   *recorder
	outRec  *recorder
	dir     string
	inDone  chan error
	outDone chan error
}

func startPair(t *testing.T, payload Payload) *pair {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	p := &pair{inRec: newRecorder(), outRec: newRecorder(), dir: t.TempDir(), inDone: make(chan error, 1), outDone: make(chan error, 1)}
	p.out = NewOutbound(l.Addr().String(), Device{Name: "Laptop"}, payload, OutboundConfig{
		Self: Device{Name: "Phone ünïcode", Type: DevicePhone}, ID: NewEndpointID(), OnUpdate: p.outRec.update, Log: quiet(),
	})
	go func() { p.outDone <- p.out.Run(context.Background()) }()
	conn, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	req, err := NewSwitchboard().Route(conn)
	if err != nil {
		t.Fatal(err)
	}
	p.in = NewInbound(conn, req, InboundConfig{Dir: func() string { return p.dir }, OnUpdate: p.inRec.update, Log: quiet()})
	go func() { p.inDone <- p.in.Run(context.Background()) }()
	return p
}

func writeFile(t *testing.T, path string, size int) []byte {
	t.Helper()
	data := randomBytes(size)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return data
}

func noLeftovers(t *testing.T, dir string) {
	t.Helper()
	filepath.WalkDir(dir, func(p string, _ os.DirEntry, _ error) error {
		if strings.HasSuffix(p, partSuffix) {
			t.Errorf("partial file left behind: %s", p)
		}
		return nil
	})
}

func TestSendFiles(t *testing.T) {
	t.Parallel()
	src := t.TempDir()
	want := map[string][]byte{
		"photo.jpg":           writeFile(t, filepath.Join(src, "photo.jpg"), 3<<20+17),
		"empty.txt":           writeFile(t, filepath.Join(src, "empty.txt"), 0),
		"album/a/one.bin":     writeFile(t, filepath.Join(src, "album/a/one.bin"), chunkSize),
		"album/two words.mp4": writeFile(t, filepath.Join(src, "album/two words.mp4"), 12345),
	}
	files, err := CollectFiles([]string{filepath.Join(src, "photo.jpg"), filepath.Join(src, "empty.txt"), filepath.Join(src, "album")})
	if err != nil {
		t.Fatal(err)
	}
	p := startPair(t, Payload{Files: files})

	ask := p.inRec.wait(t, AwaitingConsent)
	p.outRec.wait(t, AwaitingConsent)
	if ask.Peer.Name != "Phone ünïcode" || ask.Peer.Type != DevicePhone {
		t.Errorf("peer = %+v", ask.Peer)
	}
	if out := p.outRec.snapshot().PIN; len(ask.PIN) != 4 || ask.PIN != out {
		t.Errorf("PINs differ: %q and %q", ask.PIN, out)
	}
	if entries, _ := os.ReadDir(p.dir); len(entries) != 0 {
		t.Error("files on disk before consent")
	}
	p.in.Accept()

	got := p.inRec.wait(t, Finished)
	sent := p.outRec.wait(t, Finished)
	if got.Done != got.Total || sent.Done != sent.Total || got.Total != sent.Total {
		t.Errorf("progress: received %d/%d, sent %d/%d", got.Done, got.Total, sent.Done, sent.Total)
	}
	for name, data := range want {
		b, err := os.ReadFile(filepath.Join(p.dir, name))
		if err != nil {
			t.Error(err)
		} else if !bytes.Equal(b, data) {
			t.Errorf("%s arrived changed", name)
		}
	}
	noLeftovers(t, p.dir)
}

func TestSendText(t *testing.T) {
	t.Parallel()
	for text, kind := range map[string]ItemKind{
		"hello\nsecond line":       KindText,
		"https://azvya.dev/?q=1#x": KindURL,
		"see https://azvya.dev":    KindText,
	} {
		p := startPair(t, Payload{Text: text})
		if it := p.inRec.wait(t, AwaitingConsent).Items[0]; it.Text != "" || it.Kind != kind {
			t.Errorf("before consent: %+v", it)
		}
		p.in.Accept()
		if it := p.inRec.wait(t, Finished).Items[0]; it.Text != text {
			t.Errorf("got %q, want %q", it.Text, text)
		}
		p.outRec.wait(t, Finished)
	}
}

func TestReject(t *testing.T) {
	t.Parallel()
	p := startPair(t, Payload{Text: "no thanks"})
	p.inRec.wait(t, AwaitingConsent)
	p.in.Reject()
	p.inRec.wait(t, Rejected)
	p.outRec.wait(t, Rejected)
}

func bigPayload(t *testing.T) Payload {
	path := filepath.Join(t.TempDir(), "big.bin")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	f.Truncate(1 << 30) // sparse: takes no space, and never finishes in time
	f.Close()
	files, err := CollectFiles([]string{path})
	if err != nil {
		t.Fatal(err)
	}
	return Payload{Files: files}
}

func TestCancelWhileSending(t *testing.T) {
	t.Parallel()
	for name, cancel := range map[string]func(*pair){
		"by sender":   func(p *pair) { p.out.Cancel() },
		"by receiver": func(p *pair) { p.in.Cancel() },
	} {
		t.Run(name, func(t *testing.T) {
			p := startPair(t, bigPayload(t))
			p.inRec.wait(t, AwaitingConsent)
			p.in.Accept()
			p.outRec.wait(t, Transferring)
			time.Sleep(50 * time.Millisecond)
			start := time.Now()
			cancel(p)
			p.outRec.wait(t, Cancelled)
			p.inRec.wait(t, Cancelled)
			if d := time.Since(start); d > 4*time.Second {
				t.Errorf("cancelling took %v", d)
			}
			<-p.inDone
			noLeftovers(t, p.dir)
			if entries, _ := os.ReadDir(p.dir); len(entries) != 0 {
				t.Errorf("cancelled transfer left %v", entries)
			}
		})
	}
}

func TestCancelBeforeAnswer(t *testing.T) {
	t.Parallel()
	p := startPair(t, Payload{Text: "never mind"})
	p.inRec.wait(t, AwaitingConsent)
	p.outRec.wait(t, AwaitingConsent)
	p.out.Cancel()
	p.outRec.wait(t, Cancelled)
	p.inRec.wait(t, Cancelled)
}

// A receiver that accepts the connection but never speaks must not hold up
// Cancel.
func TestCancelWhileConnecting(t *testing.T) {
	t.Parallel()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	rec := newRecorder()
	out := NewOutbound(l.Addr().String(), Device{}, Payload{Text: "x"}, OutboundConfig{ID: NewEndpointID(), OnUpdate: rec.update, Log: quiet()})
	go out.Run(context.Background())
	conn, err := l.Accept()
	must(t, err)
	defer conn.Close()
	time.Sleep(20 * time.Millisecond)
	start := time.Now()
	out.Cancel()
	rec.wait(t, Cancelled)
	if d := time.Since(start); d > time.Second {
		t.Errorf("cancelling took %v", d)
	}
}

func TestPeerVanishes(t *testing.T) {
	t.Parallel()
	p := startPair(t, bigPayload(t))
	p.inRec.wait(t, AwaitingConsent)
	p.in.Accept()
	p.inRec.wait(t, Transferring)
	p.out.conn.Close()
	if s := p.inRec.wait(t, Failed); !errors.Is(s.Err, ErrPeerLeft) {
		t.Errorf("err = %v", s.Err)
	}
	<-p.inDone
	noLeftovers(t, p.dir)
}

// About one key in 128 has a coordinate that starts with a zero byte, which
// arrives shortened. Many handshakes make sure such keys work.
func TestHandshakeManyTimes(t *testing.T) {
	t.Parallel()
	for i := range 600 {
		a, b := net.Pipe()
		type result struct {
			k   *sessionKeys
			err error
		}
		done := make(chan result, 1)
		go func() { k, err := ukey2Server(a); done <- result{k, err} }()
		c, err := ukey2Client(b)
		if err != nil {
			t.Fatalf("client, round %d: %v", i, err)
		}
		s := <-done
		if s.err != nil {
			t.Fatalf("server, round %d: %v", i, s.err)
		}
		if c.pin != s.k.pin || !bytes.Equal(c.encrypt, s.k.decrypt) || !bytes.Equal(c.verify, s.k.sign) {
			t.Fatal("keys differ")
		}
	}
}

func TestShortCoordinate(t *testing.T) {
	t.Parallel()
	dst := make([]byte, 32)
	if !leftPad(dst, []byte{0, 0x81, 2}) || dst[30] != 0x81 || dst[31] != 2 || dst[29] != 0 {
		t.Errorf("padded to %x", dst)
	}
	if leftPad(dst, bytes.Repeat([]byte{1}, 33)) {
		t.Error("accepted 33 significant bytes")
	}
	if got := signedBytes([]byte{0, 0, 0x7f, 1}); !bytes.Equal(got, []byte{0x7f, 1}) {
		t.Errorf("signedBytes = %x", got)
	}
	if got := signedBytes([]byte{0x80}); !bytes.Equal(got, []byte{0, 0x80}) {
		t.Errorf("signedBytes = %x", got)
	}
}

func TestWindowsName(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"photo.jpg":            "photo.jpg",
		"notes.txt:hidden.exe": "notes.txt_hidden.exe",
		"a<b>c|d?e*f\"g.txt":   "a_b_c_d_e_f_g.txt",
		"invoice.exe. . .":     "invoice.exe",
		"nul":                  "_nul",
		"Com1.txt":             "_Com1.txt",
		"LPT².log":             "_LPT².log",
		"con .tar.gz":          "_con .tar.gz",
		"COM10.txt":            "COM10.txt",
		"console.log":          "console.log",
		"...":                  "",
		"12:30 catatan.m4a":    "12_30 catatan.m4a",
	} {
		if got := windowsName(in); got != want {
			t.Errorf("windowsName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSafeFileName(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"photo.jpg":                       "photo.jpg",
		"../../.bashrc":                   "bashrc",
		"/etc/passwd":                     "passwd",
		`..\..\Windows\evil.exe`:          "evil.exe",
		"..":                              "Received file",
		"":                                "Received file",
		"a\x00b\nc.txt":                   "abc.txt",
		strings.Repeat("é", 200) + ".pdf": strings.Repeat("é", 118) + ".pdf",
	} {
		if got := SafeFileName(in); got != want {
			t.Errorf("SafeFileName(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{
		"album/2026": "album/2026", "../../x": "x", "/abs": "abs", "a/../b": "a/b", "": "", "..": "",
	} {
		if got := safeSubdir(in); got != filepath.FromSlash(want) {
			t.Errorf("safeSubdir(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNamesAreNeverReplaced(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.tar.gz"), 5)
	for _, want := range []string{"a (1).tar.gz", "a (2).tar.gz"} {
		f := newIncomingFile(dir, "", "a.tar.gz", 3)
		if err := f.open(); err != nil {
			t.Fatal(err)
		}
		if err := f.write(0, []byte("abc")); err != nil {
			t.Fatal(err)
		}
		if err := f.finish(); err != nil {
			t.Fatal(err)
		}
		if filepath.Base(f.path) != want {
			t.Errorf("saved as %s, want %s", f.path, want)
		}
	}
	noLeftovers(t, dir)
}

func TestEndpointInfo(t *testing.T) {
	t.Parallel()
	d, err := DecodeTXT(EncodeTXT(EncodeEndpointInfo(Device{Name: "Laptop", Type: DeviceLaptop})))
	if err != nil || d != (Device{Name: "Laptop", Type: DeviceLaptop}) {
		t.Errorf("got %+v, %v", d, err)
	}
	// A phone that hides its name sends 17 bytes.
	hidden := append([]byte{1<<5 | 1<<4 | byte(DevicePhone)<<1}, make([]byte, 16)...)
	d, err = DecodeEndpointInfo(hidden)
	if err != nil || d.Type != DevicePhone || d.DisplayName() != "Unnamed phone" {
		t.Errorf("hidden: got %+v, %v", d, err)
	}
	if _, err := DecodeEndpointInfo(append(hidden, 200, 'x')); err == nil {
		t.Error("accepted a name longer than the record")
	}
	// Taken from a real phone's announcement.
	id, ok := ParseMDNSName("Izc5REr8n14AAA")
	if !ok || id.String() != "79DJ" {
		t.Errorf("id = %q, %v", id, ok)
	}
	if id2, _ := ParseMDNSName(MDNSName(id)); id2 != id {
		t.Error("mDNS name does not round trip")
	}
}

// fakePhone speaks the sending side by hand, starting over a "Bluetooth" pipe
// and moving to TCP the way Google's implementation does.
func TestUpgradeToWifi(t *testing.T) {
	t.Parallel()
	if LANAddress() == nil {
		t.Skip("no network")
	}
	board := NewSwitchboard()
	l, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go board.Route(c)
		}
	}()

	phone, ours := tcpPair(t)
	rec := newRecorder()
	dir := t.TempDir()
	req := &connections.ConnectionRequestFrame{
		EndpointId: proto.String("ABCD"), EndpointInfo: EncodeEndpointInfo(Device{Name: "Pixel", Type: DevicePhone}),
	}
	in := NewInbound(ours, req, InboundConfig{
		Dir: func() string { return dir }, OnUpdate: rec.update, Log: quiet(),
		Upgrade: &Upgrade{Board: board, Port: l.Addr().(*net.TCPAddr).Port},
	})
	go in.Run(context.Background())

	src := filepath.Join(t.TempDir(), "clip.mp4")
	data := writeFile(t, src, 2<<20)
	out := NewOutbound("", Device{}, Payload{Files: []OutFile{{Path: src, Size: int64(len(data))}}},
		OutboundConfig{ID: EndpointID{'A', 'B', 'C', 'D'}, OnUpdate: func(Snapshot) {}, Log: quiet()})
	keys, err := ukey2Client(phone)
	must(t, err)
	must(t, writePlain(phone, acceptConnection()))
	_, err = readPlain(phone, connections.V1Frame_CONNECTION_RESPONSE)
	must(t, err)
	out.conn = phone
	out.ctx = context.Background()
	out.sending = out.ctx
	out.snap.State = Connecting
	out.ch, err = newSecureChannel(phone, keys)
	must(t, err)

	next := func() *connections.V1Frame {
		t.Helper()
		out.conn.SetReadDeadline(time.Now().Add(10 * time.Second))
		raw, err := readFrame(out.conn)
		must(t, err)
		f, err := out.ch.open(raw)
		must(t, err)
		return f.GetV1()
	}
	const (
		offer = connections.BandwidthUpgradeNegotiationFrame_UPGRADE_PATH_AVAILABLE
		last  = connections.BandwidthUpgradeNegotiationFrame_LAST_WRITE_TO_PRIOR_CHANNEL
		safe  = connections.BandwidthUpgradeNegotiationFrame_SAFE_TO_CLOSE_PRIOR_CHANNEL
		intro = connections.BandwidthUpgradeNegotiationFrame_CLIENT_INTRODUCTION
	)
	// until handles frames up to the given upgrade event.
	until := func(want connections.BandwidthUpgradeNegotiationFrame_EventType) *connections.BandwidthUpgradeNegotiationFrame {
		t.Helper()
		for {
			v := next()
			if v.GetType() == connections.V1Frame_BANDWIDTH_UPGRADE_NEGOTIATION {
				if got := v.GetBandwidthUpgradeNegotiation().GetEventType(); got != want {
					t.Fatalf("upgrade event %v, want %v", got, want)
				}
				return v.GetBandwidthUpgradeNegotiation()
			}
			// Keep the phone from starting to send files over Bluetooth.
			if b, whole, _ := out.collect(v.GetPayloadTransfer()); whole && out.snap.State == Connecting {
				must(t, out.handleRaw(b))
			}
		}
	}
	go func() { rec.waitQuiet(AwaitingConsent); in.Accept() }()
	sock := until(offer).GetUpgradePathInfo().GetWifiLanSocket()

	addr := &net.TCPAddr{IP: sock.GetIpAddress(), Port: int(sock.GetWifiPort())}
	tcp, err := net.DialTCP("tcp", nil, addr)
	must(t, err)
	must(t, writePlain(tcp, upgradeEvent(intro, func(n *connections.BandwidthUpgradeNegotiationFrame) {
		n.ClientIntroduction = &connections.BandwidthUpgradeNegotiationFrame_ClientIntroduction{EndpointId: proto.String("ABCD")}
	})))
	_, err = readPlain(tcp, connections.V1Frame_BANDWIDTH_UPGRADE_NEGOTIATION)
	must(t, err)

	must(t, out.ch.sendLast(upgradeEvent(last, nil)))
	until(last)
	until(safe)
	must(t, out.ch.sendNow(upgradeEvent(safe, nil)))
	// The goodbye on the old channel is not encrypted.
	raw, err := readFrame(phone)
	must(t, err)
	if _, err := out.ch.open(raw); !errors.Is(err, errPlainDisconnect) {
		t.Fatalf("old channel ended with %v", err)
	}

	out.conn = tcp
	must(t, out.ch.moveTo(tcp))
	go io.Copy(io.Discard, tcp)
	go func() {
		for range out.chunks {
		}
	}()
	must(t, out.sendPayloads())
	done := rec.wait(t, Finished)
	got, err := os.ReadFile(done.Items[0].Path)
	must(t, err)
	if sha256.Sum256(got) != sha256.Sum256(data) {
		t.Error("file arrived changed")
	}
}

// tcpPair is a connected pair with buffers, unlike net.Pipe.
func tcpPair(t *testing.T) (net.Conn, net.Conn) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	must(t, err)
	defer l.Close()
	a, err := net.Dial("tcp", l.Addr().String())
	must(t, err)
	b, err := l.Accept()
	must(t, err)
	return a, b
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (r *recorder) waitQuiet(want State) {
	for s := range r.ch {
		if s == want {
			return
		}
	}
}

func FuzzFirstFrame(f *testing.F) {
	f.Add([]byte{0, 0, 0, 1, 8})
	f.Fuzz(func(t *testing.T, b []byte) {
		a, c := net.Pipe()
		go func() { a.Write(b); a.Close() }()
		if req, err := NewSwitchboard().Route(c); err == nil && req != nil {
			DecodeEndpointInfo(req.GetEndpointInfo())
		}
	})
}
