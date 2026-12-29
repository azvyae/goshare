package airdrop

import (
	"bufio"
	"compress/gzip"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/azvyae/goshare/internal/nearby"
)

const (
	// receivePort is ours, 8770 is Apple's. Owly's own receiver uses this one
	// too, so a firewall that lets it in lets us in.
	receivePort = 8771
	applePort   = 8770

	handshakeTimeout = 15 * time.Second
	idleTimeout      = 60 * time.Second
	// consentLimit is how long the user gets to answer. An iPhone gives up
	// after about 45 seconds.
	consentLimit = 40 * time.Second
	reportEvery  = 100 * time.Millisecond

	// Anyone in radio range can connect, so nobody gets to use up everything.
	maxConns        = 16
	maxConnsPerPeer = 4
	maxHead         = 64 << 10
	maxMessage      = 4 << 20
	minUpload       = 32 << 10 // in every uploadWindow
	uploadWindow    = 30 * time.Second
)

var errTooSlow = errors.New("the other device stopped sending")

// newCertificate is what we show Apple devices. In "Everyone" mode they take
// any certificate: it encrypts the transfer and proves nothing.
func newCertificate() (tls.Certificate, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if err != nil {
		return tls.Certificate{}, err
	}
	t := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "GoShare"},
		NotBefore:    time.Now().AddDate(0, 0, -1),
		NotAfter:     time.Now().AddDate(10, 0, 0),
	}
	der, err := x509.CreateCertificate(rand.Reader, t, t, key.Public(), key)
	if err != nil {
		return tls.Certificate{}, err
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, nil
}

// curves leaves out the post-quantum ones: their keys are too large for one
// packet, and packets are expensive on this link.
var curves = []tls.CurveID{tls.X25519, tls.CurveP256, tls.CurveP384}

// server answers Apple devices that want to send something.
type server struct {
	log  *slog.Logger
	name func() string
	dir  func() string
	// serve runs a transfer. It returns once the transfer is over.
	serve func(*Inbound)
	tls   *tls.Config

	mu    sync.Mutex
	conns map[net.Conn]*guest
	wg    sync.WaitGroup
}

// guest is who is on a connection.
type guest struct {
	from  netip.Addr
	since time.Time
	busy  bool // with a transfer
}

func newServer(cfg Config) (*server, error) {
	cert, err := newCertificate()
	if err != nil {
		return nil, err
	}
	return &server{
		log: cfg.Log, name: cfg.Name, dir: cfg.Dir, serve: cfg.Serve, conns: make(map[net.Conn]*guest),
		tls: &tls.Config{
			Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12,
			CurvePreferences: curves, SessionTicketsDisabled: true,
		},
	}, nil
}

// run serves until ctx ends, and drops what is still connected then.
func (s *server) run(ctx context.Context, l net.Listener) {
	stop := context.AfterFunc(ctx, func() {
		l.Close()
		s.mu.Lock()
		defer s.mu.Unlock()
		for c := range s.conns {
			c.Close()
		}
	})
	defer stop()
	defer s.wg.Wait()
	for {
		c, err := l.Accept()
		if ctx.Err() != nil {
			if err == nil {
				c.Close()
			}
			return
		}
		if err != nil {
			s.log.Warn("accepting an AirDrop connection", "err", err)
			sleep(ctx, time.Second)
			continue
		}
		if !s.admit(c) {
			c.Close()
			continue
		}
		s.wg.Go(func() {
			defer s.release(c)
			if err := s.handle(ctx, c); err != nil {
				s.log.Debug("AirDrop connection ended", "from", c.RemoteAddr(), "err", err)
			}
		})
	}
}

// admit finds room for a connection. An iPhone leaves one open for half a
// minute each time it looks around, so the oldest idle one has to go when there
// are too many. A transfer never does.
func (s *server) admit(c net.Conn) bool {
	addr, err := netip.ParseAddrPort(c.RemoteAddr().String())
	if err != nil {
		return false
	}
	from := addr.Addr()
	s.mu.Lock()
	defer s.mu.Unlock()
	same := 0
	for _, g := range s.conns {
		if g.from == from {
			same++
		}
	}
	if same >= maxConnsPerPeer || len(s.conns) >= maxConns {
		var oldest net.Conn
		for c, g := range s.conns {
			if g.busy || same >= maxConnsPerPeer && g.from != from {
				continue
			}
			if oldest == nil || g.since.Before(s.conns[oldest].since) {
				oldest = c
			}
		}
		if oldest == nil {
			return false
		}
		oldest.Close()
		delete(s.conns, oldest)
	}
	s.conns[c] = &guest{from: from, since: time.Now()}
	return true
}

// occupy keeps a connection from being dropped for a new one. It reports false
// when that has already happened.
func (s *server) occupy(c net.Conn) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.conns[c]
	if g == nil {
		return false
	}
	g.busy = true
	return true
}

func (s *server) release(c net.Conn) {
	c.Close()
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.conns, c)
}

// peerConn is a connection being read as HTTP. Go's own server is no use here:
// it refuses requests without a Host header, and Apple devices send none.
type peerConn struct {
	raw   net.Conn
	tls   *tls.Conn
	limit *io.LimitedReader
	r     *bufio.Reader
}

func newPeerConn(raw net.Conn, c *tls.Conn) *peerConn {
	limit := &io.LimitedReader{R: c}
	return &peerConn{raw: raw, tls: c, limit: limit, r: bufio.NewReader(limit)}
}

// request reads the next request. Its body may be as long as maxMessage unless
// the caller allows more.
func (p *peerConn) request() (*http.Request, error) {
	p.raw.SetDeadline(time.Now().Add(idleTimeout))
	p.limit.N = maxHead
	req, err := http.ReadRequest(p.r)
	if err != nil {
		return nil, err
	}
	p.limit.N = maxMessage
	return req, nil
}

func (p *peerConn) body(req *http.Request) ([]byte, error) {
	if err := p.proceed(req); err != nil {
		return nil, err
	}
	return io.ReadAll(req.Body)
}

// proceed tells a sender that asked first to go on with the body.
func (p *peerConn) proceed(req *http.Request) error {
	if !strings.EqualFold(req.Header.Get("Expect"), "100-continue") {
		return nil
	}
	_, err := io.WriteString(p.tls, "HTTP/1.1 100 Continue\r\n\r\n")
	return err
}

func (p *peerConn) answer(status int, last bool, body []byte) error {
	b := fmt.Appendf(nil, "HTTP/1.1 %d %s\r\n", status, http.StatusText(status))
	if len(body) > 0 {
		b = append(b, "Content-Type: application/octet-stream\r\n"...)
	}
	if last {
		b = append(b, "Connection: close\r\n"...)
	}
	b = fmt.Appendf(b, "Content-Length: %d\r\n\r\n", len(body))
	p.raw.SetWriteDeadline(time.Now().Add(writeTimeout))
	_, err := p.tls.Write(append(b, body...))
	return err
}

// refuse answers a request that has no place here and gives up on the
// connection.
func (p *peerConn) refuse(status int, why string) error {
	p.answer(status, true, nil)
	p.tls.Close()
	return errors.New(why)
}

func (s *server) handle(ctx context.Context, raw net.Conn) error {
	raw.SetDeadline(time.Now().Add(handshakeTimeout))
	c := tls.Server(raw, s.tls)
	if err := c.HandshakeContext(ctx); err != nil {
		return fmt.Errorf("handshake: %w", err)
	}
	p := newPeerConn(raw, c)
	discovered := false
	for {
		req, err := p.request()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		s.log.Debug("AirDrop request", "from", raw.RemoteAddr(), "method", req.Method, "path", req.URL.Path)
		switch {
		case req.Method == http.MethodGet, req.Method == http.MethodHead:
			if err := p.answer(http.StatusOK, true, nil); err != nil {
				return err
			}
			return c.Close()
		case req.Method != http.MethodPost:
			return p.refuse(http.StatusBadRequest, "unknown method")
		case req.URL.Path == "/Discover" && !discovered:
			body, err := p.body(req)
			if err != nil {
				return err
			}
			if _, err := parseDict(body); err != nil {
				return p.refuse(http.StatusBadRequest, "malformed /Discover")
			}
			discovered = true
			// 100: visible to everyone. Naming no video or picture formats gets
			// us the ones everything can open.
			err = p.answer(http.StatusOK, false, encodePlist(map[string]any{
				"StatusCode":                100,
				"ReceiverComputerName":      s.name(),
				"ReceiverModelName":         model,
				"ReceiverMediaCapabilities": []byte(`{"Version":1}`),
			}))
			if err != nil {
				return err
			}
		case req.URL.Path == "/Ask":
			body, err := p.body(req)
			if err != nil {
				return err
			}
			a, err := parseAsk(body)
			if err != nil {
				return p.refuse(http.StatusBadRequest, "malformed /Ask: "+err.Error())
			}
			in := &Inbound{
				peer: p, ask: a, name: s.name(), dir: s.dir,
				answers: make(chan bool, 1), cancel: make(chan struct{}, 1),
				progress: progress{snap: nearby.Snapshot{Peer: a.sender, Items: a.items()}},
			}
			for _, f := range a.files {
				in.snap.Total += f.size
			}
			if s.occupy(raw) {
				s.serve(in)
			}
			return nil
		default:
			return p.refuse(http.StatusBadRequest, "nothing at "+req.URL.Path)
		}
	}
}

// progress is what the user sees of a transfer.
type progress struct {
	// OnUpdate has to be set before the transfer runs.
	OnUpdate func(nearby.Snapshot)

	snap nearby.Snapshot
	last time.Time
}

func (p *progress) report() {
	p.last = time.Now()
	snap := p.snap
	snap.Items = append([]nearby.Item(nil), p.snap.Items...)
	p.OnUpdate(snap)
}

func (p *progress) add(n int64) {
	// What arrives can be larger than announced, see growth.
	p.snap.Done = min(p.snap.Done+n, p.snap.Total)
	if time.Since(p.last) >= reportEvery {
		p.report()
	}
}

func (p *progress) enter(state nearby.State, err error) {
	p.snap.State, p.snap.Err = state, err
	p.report()
}

// Inbound is one transfer from an Apple device.
type Inbound struct {
	progress
	peer *peerConn
	ask  *ask
	name string
	dir  func() string

	answers chan bool
	cancel  chan struct{}
}

func (in *Inbound) Accept() { offer(in.answers, true) }
func (in *Inbound) Reject() { offer(in.answers, false) }
func (in *Inbound) Cancel() { offer(in.cancel, struct{}{}) }

// offer is for buttons: whoever clicks again is not waited for.
func offer[T any](c chan T, v T) {
	select {
	case c <- v:
	default:
	}
}

// Run asks the user and receives. The snapshot has the outcome; the error is
// for the log.
func (in *Inbound) Run(ctx context.Context) error {
	in.enter(nearby.AwaitingConsent, nil)

	// A sender that changes its mind hangs up. The upload only comes after our
	// answer, so until then reading can only find that out.
	in.peer.raw.SetDeadline(time.Time{})
	next := make(chan error, 1)
	go func() {
		_, err := in.peer.r.Peek(1)
		next <- err
	}()
	late := time.NewTimer(consentLimit)
	defer late.Stop()
	yes := false
	select {
	case yes = <-in.answers:
	case <-in.cancel:
	case <-late.C:
		in.decline()
		in.enter(nearby.Failed, nearby.ErrConsentLate)
		return nearby.ErrConsentLate
	case err := <-next:
		in.enter(nearby.Cancelled, nil)
		if err == nil {
			return in.peer.refuse(http.StatusBadRequest, "sent something before our answer")
		}
		return nil
	case <-ctx.Done():
		in.decline()
		in.enter(nearby.Cancelled, nil)
		return nil
	}
	if !yes {
		in.decline()
		in.enter(nearby.Rejected, nil)
		return nil
	}

	err := in.peer.answer(http.StatusOK, false, encodePlist(map[string]any{
		"ReceiverComputerName": in.name,
		"ReceiverModelName":    model,
	}))
	if err != nil {
		in.enter(nearby.Failed, nearby.Friendly(err))
		return err
	}
	if len(in.ask.links) > 0 {
		in.enter(nearby.Finished, nil)
		return in.peer.tls.Close()
	}
	in.enter(nearby.Transferring, nil)

	done := make(chan struct{})
	defer close(done)
	stopped := make(chan struct{})
	go func() {
		select {
		case <-in.cancel:
		case <-ctx.Done():
		case <-done:
			return
		}
		close(stopped)
		in.peer.raw.Close()
	}()
	err = in.receive(next)
	if err == nil {
		return nil
	}
	select {
	case <-stopped:
		in.enter(nearby.Cancelled, nil)
		return nil
	default:
	}
	in.enter(nearby.Failed, nearby.Friendly(err))
	return err
}

func (in *Inbound) decline() {
	// Without an answer the iPhone keeps saying "Waiting".
	in.peer.answer(http.StatusUnauthorized, true, nil)
	in.peer.tls.Close()
}

// receive takes the upload that follows an accepted request.
func (in *Inbound) receive(next <-chan error) error {
	p := in.peer
	p.raw.SetReadDeadline(time.Now().Add(idleTimeout))
	if err := <-next; err != nil {
		return err
	}
	req, err := p.request()
	if err != nil {
		return err
	}
	kind, _, _ := mime.ParseMediaType(req.Header.Get("Content-Type"))
	switch {
	case req.Method != http.MethodPost || req.URL.Path != "/Upload":
		return p.refuse(http.StatusBadRequest, "expected /Upload, got "+req.URL.Path)
	case in.ask.transfer != "" && !strings.EqualFold(req.Header.Get("TransferID"), in.ask.transfer):
		return p.refuse(http.StatusBadRequest, "the upload belongs to another transfer")
	case kind != typeCpio && kind != typeDVZip:
		return p.refuse(http.StatusNotAcceptable, "unknown archive "+kind)
	}
	if err := p.proceed(req); err != nil {
		return err
	}
	p.limit.N = 1 << 62 // the extractor has its own limits
	var body io.Reader = &patientReader{r: req.Body, conn: p.raw}
	if kind == typeDVZip {
		body = &dvzipReader{r: body}
	} else {
		z, err := gzip.NewReader(body)
		if err != nil {
			return p.refuse(http.StatusBadRequest, "not gzip: "+err.Error())
		}
		// Do not look for a second stream after this one: the sender waits for
		// our answer and may not have ended the request.
		z.Multistream(false)
		body = z
	}
	x := extractor{files: in.ask.files, dir: in.dir(), onBytes: in.add}
	saved, err := x.run(body)
	if err != nil {
		p.answer(http.StatusInternalServerError, true, nil)
		p.tls.Close()
		return err
	}
	in.snap.Items, in.snap.Done = saved, in.snap.Total
	in.enter(nearby.Finished, nil) // it is on the disk, whatever happens next

	// The end of the archive counts, not that of the request. The sender has to
	// get our answer before the connection goes, though.
	if err := p.answer(http.StatusOK, true, nil); err != nil {
		return nil
	}
	p.raw.SetReadDeadline(time.Now().Add(2 * time.Second))
	io.Copy(io.Discard, p.tls)
	p.tls.Close()
	return nil
}

// patientReader waits for slow senders but not for ones that have stopped.
type patientReader struct {
	r    io.Reader
	conn net.Conn
	got  int64
	end  time.Time // of the current window
}

func (p *patientReader) Read(b []byte) (int, error) {
	now := time.Now()
	if now.After(p.end) {
		if !p.end.IsZero() && p.got < minUpload {
			return 0, errTooSlow
		}
		p.got, p.end = 0, now.Add(uploadWindow)
	}
	p.conn.SetReadDeadline(now.Add(uploadWindow))
	n, err := p.r.Read(b)
	p.got += int64(n)
	return n, err
}
