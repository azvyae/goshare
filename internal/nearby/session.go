package nearby

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"sync/atomic"
	"time"

	"github.com/azvyae/goshare/internal/pb/connections"
	"github.com/azvyae/goshare/internal/pb/sharing"
	"google.golang.org/protobuf/proto"
)

const (
	handshakeTimeout = 30 * time.Second
	writeTimeout     = 30 * time.Second
	keepAliveEvery   = 5 * time.Second
	// silenceLimit is how long a peer may say nothing at all. Peers answer
	// our keep-alives, so silence means the connection is gone.
	silenceLimit = 60 * time.Second
	// reportEvery limits how often progress goes to the screen.
	reportEvery = 100 * time.Millisecond
	// maxBytesPayload bounds an in-memory payload (sharing frames and text).
	maxBytesPayload = maxFrame
)

// State is where a transfer stands.
type State int

const (
	Connecting      State = iota
	AwaitingConsent       // someone has to accept: us when receiving, them when sending
	Transferring
	Finished
	Rejected
	Cancelled
	Failed
)

// Over reports whether the transfer has ended, well or not.
func (s State) Over() bool { return s >= Finished }

func (s State) String() string {
	return [...]string{"connecting", "awaiting consent", "transferring", "finished", "rejected", "cancelled", "failed"}[s]
}

// ItemKind is what is being shared.
type ItemKind int

const (
	KindFile ItemKind = iota
	KindText
	KindURL
	KindAddress
	KindPhone
	KindWifi
)

// Item is one thing in a transfer.
type Item struct {
	Kind ItemKind
	Name string // file name, a preview of the text, or the network name
	Size int64

	Path     string // where a received file was saved
	Text     string // received text, link or number
	Password string // received Wi-Fi password
}

// Snapshot is a transfer as the user should see it.
type Snapshot struct {
	State State
	Peer  Device
	PIN   string
	Items []Item
	Total int64
	Done  int64
	Err   error // why it failed
}

var (
	// errOver ends a session whose outcome is already in the snapshot.
	errOver = errors.New("session over")

	ErrPeerLost     = errors.New("the other device stopped responding")
	ErrPeerLeft     = errors.New("the other device disconnected")
	ErrNoSpace      = errors.New("there is not enough free space")
	ErrUnsupported  = errors.New("this kind of content is not supported")
	ErrConsentLate  = errors.New("nobody accepted in time")
	ErrNotConfirmed = errors.New("the other device did not confirm it received everything")
)

type rawFrame struct {
	generation int
	body       []byte
	err        error
}

// session is what receiving and sending have in common.
type session struct {
	ctx    context.Context // of the running session
	log    *slog.Logger
	conn   net.Conn
	ch     *secureChannel
	frames chan rawFrame
	// generation counts transports, so frames and errors from one we have
	// moved away from are ignored.
	generation int
	heard      time.Time
	hurry      atomic.Bool

	buffers map[int64][]byte

	snap       Snapshot
	onUpdate   func(Snapshot)
	lastReport time.Time
}

func newSession(conn net.Conn, log *slog.Logger, onUpdate func(Snapshot)) *session {
	return &session{
		log:      log,
		conn:     conn,
		frames:   make(chan rawFrame),
		buffers:  make(map[int64][]byte),
		onUpdate: onUpdate,
		heard:    time.Now(),
	}
}

// report shows the current state. Progress alone is reported at a bounded rate.
func (s *session) report() {
	s.lastReport = time.Now()
	snap := s.snap
	snap.Items = append([]Item(nil), s.snap.Items...)
	s.onUpdate(snap)
}

func (s *session) progress(n int64) {
	s.snap.Done += n
	if time.Since(s.lastReport) >= reportEvery {
		s.report()
	}
}

// end records the outcome and tells the user.
func (s *session) end(state State, err error) error {
	s.snap.State, s.snap.Err = state, err
	s.report()
	return errOver
}

// startReading feeds frames from the current transport into the session loop.
func (s *session) startReading() {
	s.generation++
	ctx, gen, conn := s.ctx, s.generation, s.conn
	go func() {
		for {
			body, err := readFrame(conn)
			select {
			case s.frames <- rawFrame{gen, body, err}:
			case <-ctx.Done():
				return
			}
			if err != nil {
				return
			}
		}
	}()
}

// deadlineWriter gives every write its own deadline, so a peer that vanished
// cannot block us for as long as TCP keeps trying.
type deadlineWriter struct {
	conn  net.Conn
	hurry *atomic.Bool // set once we are leaving and will not wait long
}

func (w deadlineWriter) Write(b []byte) (int, error) {
	limit := writeTimeout
	if w.hurry.Load() {
		limit = time.Second
	}
	if err := w.conn.SetWriteDeadline(time.Now().Add(limit)); err != nil {
		return 0, err
	}
	return w.conn.Write(b)
}

func (s *session) writer() io.Writer { return deadlineWriter{s.conn, &s.hurry} }

// readPlain reads the next unencrypted frame of the wanted type during the
// handshake, passing over keep-alives.
func readPlain(r io.Reader, want connections.V1Frame_FrameType) (*connections.V1Frame, error) {
	for {
		raw, err := readFrame(r)
		if err != nil {
			return nil, err
		}
		var f connections.OfflineFrame
		if err := proto.Unmarshal(raw, &f); err != nil {
			return nil, fmt.Errorf("offline frame: %w", err)
		}
		switch t := f.GetV1().GetType(); t {
		case want:
			return f.GetV1(), nil
		case connections.V1Frame_KEEP_ALIVE:
		case connections.V1Frame_DISCONNECTION:
			return nil, ErrPeerLeft
		default:
			return nil, fmt.Errorf("unexpected frame %v, want %v", t, want)
		}
	}
}

func offline(t connections.V1Frame_FrameType, fill func(*connections.V1Frame)) *connections.OfflineFrame {
	v1 := &connections.V1Frame{Type: t.Enum()}
	if fill != nil {
		fill(v1)
	}
	return &connections.OfflineFrame{Version: connections.OfflineFrame_V1.Enum(), V1: v1}
}

func writePlain(w io.Writer, f *connections.OfflineFrame) error {
	raw, err := proto.Marshal(f)
	if err != nil {
		return err
	}
	return writeFrame(w, raw)
}

func acceptConnection() *connections.OfflineFrame {
	return offline(connections.V1Frame_CONNECTION_RESPONSE, func(v *connections.V1Frame) {
		v.ConnectionResponse = &connections.ConnectionResponseFrame{
			Response: connections.ConnectionResponseFrame_ACCEPT.Enum(),
			OsInfo:   &connections.OsInfo{Type: connections.OsInfo_LINUX.Enum()},
		}
	})
}

func disconnection() *connections.OfflineFrame {
	return offline(connections.V1Frame_DISCONNECTION, func(v *connections.V1Frame) {
		v.Disconnection = &connections.DisconnectionFrame{}
	})
}

func (s *session) sendKeepAlive(ack bool, seq *uint32) error {
	return s.ch.send(offline(connections.V1Frame_KEEP_ALIVE, func(v *connections.V1Frame) {
		v.KeepAlive = &connections.KeepAliveFrame{Ack: proto.Bool(ack), SeqNum: seq}
	}))
}

// sendSharing sends a Quick Share message as a small in-memory payload.
func (s *session) sendSharing(t sharing.V1Frame_FrameType, fill func(*sharing.V1Frame)) error {
	v1 := &sharing.V1Frame{Type: t.Enum()}
	if fill != nil {
		fill(v1)
	}
	body, err := proto.Marshal(&sharing.Frame{Version: sharing.Frame_V1.Enum(), V1: v1})
	if err != nil {
		return err
	}
	return s.sendBytes(randomID(), body)
}

func (s *session) sendBytes(id int64, body []byte) error {
	header := &connections.PayloadTransferFrame_PayloadHeader{
		Id:          proto.Int64(id),
		Type:        connections.PayloadTransferFrame_PayloadHeader_BYTES.Enum(),
		TotalSize:   proto.Int64(int64(len(body))),
		IsSensitive: proto.Bool(false),
	}
	if err := s.ch.send(payloadChunk(header, 0, body, false)); err != nil {
		return err
	}
	return s.ch.send(payloadChunk(header, int64(len(body)), nil, true))
}

func payloadChunk(h *connections.PayloadTransferFrame_PayloadHeader, offset int64, body []byte, last bool) *connections.OfflineFrame {
	var flags int32
	if last {
		flags = int32(connections.PayloadTransferFrame_PayloadChunk_LAST_CHUNK)
	}
	if body == nil {
		body = []byte{}
	}
	return offline(connections.V1Frame_PAYLOAD_TRANSFER, func(v *connections.V1Frame) {
		v.PayloadTransfer = &connections.PayloadTransferFrame{
			PacketType:    connections.PayloadTransferFrame_DATA.Enum(),
			PayloadHeader: h,
			PayloadChunk: &connections.PayloadTransferFrame_PayloadChunk{
				Flags:  proto.Int32(flags),
				Offset: proto.Int64(offset),
				Body:   body,
			},
		}
	})
}

// sendPairedKeyEncryption sends random data where a Google account would prove
// who it is. The peer then falls back to asking its user, which is what we want.
func (s *session) sendPairedKeyEncryption() error {
	return s.sendSharing(sharing.V1Frame_PAIRED_KEY_ENCRYPTION, func(v *sharing.V1Frame) {
		v.PairedKeyEncryption = &sharing.PairedKeyEncryptionFrame{
			SecretIdHash: randomBytes(6),
			SignedData:   randomBytes(72),
		}
	})
}

func (s *session) sendPairedKeyResult() error {
	return s.sendSharing(sharing.V1Frame_PAIRED_KEY_RESULT, func(v *sharing.V1Frame) {
		v.PairedKeyResult = &sharing.PairedKeyResultFrame{Status: sharing.PairedKeyResultFrame_UNABLE.Enum()}
	})
}

// collect adds a chunk to an in-memory payload and returns the whole of it
// once the last chunk is in.
func (s *session) collect(p *connections.PayloadTransferFrame) (body []byte, complete bool, err error) {
	h, c := p.GetPayloadHeader(), p.GetPayloadChunk()
	id := h.GetId()
	buf := s.buffers[id]
	if h.GetTotalSize() > maxBytesPayload || len(buf)+len(c.GetBody()) > maxBytesPayload {
		return nil, false, errors.New("in-memory payload too large")
	}
	if c.GetOffset() != int64(len(buf)) {
		return nil, false, fmt.Errorf("payload chunk at %d, expected %d", c.GetOffset(), len(buf))
	}
	buf = append(buf, c.GetBody()...)
	if !isLast(c) {
		s.buffers[id] = buf
		return nil, false, nil
	}
	delete(s.buffers, id)
	return buf, true, nil
}

func isLast(c *connections.PayloadTransferFrame_PayloadChunk) bool {
	return c.GetFlags()&int32(connections.PayloadTransferFrame_PayloadChunk_LAST_CHUNK) != 0
}

// common handles the frames both directions treat alike. It returns false for
// a frame the caller has to look at itself.
func (s *session) common(v1 *connections.V1Frame) (handled bool, err error) {
	switch v1.GetType() {
	case connections.V1Frame_KEEP_ALIVE:
		// Answering an answer would never stop.
		if v1.GetKeepAlive().GetAck() {
			return true, nil
		}
		return true, s.sendKeepAlive(true, v1.GetKeepAlive().SeqNum)
	case connections.V1Frame_DISCONNECTION:
		if v1.GetDisconnection().GetRequestSafeToDisconnect() {
			_ = s.ch.send(offline(connections.V1Frame_DISCONNECTION, func(v *connections.V1Frame) {
				v.Disconnection = &connections.DisconnectionFrame{AckSafeToDisconnect: proto.Bool(true)}
			}))
		}
		return true, errPlainDisconnect
	}
	return false, nil
}

// tellCancelled tells the peer we are stopping. It does not wait long: the
// point of cancelling is often that the connection is stuck.
func (s *session) tellCancelled() {
	s.hurry.Store(true)
	s.conn.SetWriteDeadline(time.Now().Add(time.Second)) // for a write already waiting
	if s.sendSharing(sharing.V1Frame_CANCEL, nil) == nil {
		_ = s.ch.send(disconnection())
	}
}

func (s *session) cancel() error {
	s.tellCancelled()
	err := s.end(Cancelled, nil)
	s.letArrive()
	return err
}

// hangUp says goodbye and lets it arrive.
func (s *session) hangUp() {
	_ = s.ch.send(disconnection())
	s.letArrive()
}

// letArrive waits for the peer to close first. Closing a socket with data in
// it that nobody read makes the peer lose the last we said, such as that the
// transfer is cancelled.
func (s *session) letArrive() {
	if tcp, ok := s.conn.(*net.TCPConn); ok {
		_ = tcp.CloseWrite()
	}
	timeout := time.NewTimer(2 * time.Second)
	defer timeout.Stop()
	for {
		select {
		case f := <-s.frames:
			if f.generation == s.generation && f.err != nil {
				return
			}
		case <-timeout.C:
			return
		case <-s.ctx.Done():
			return
		}
	}
}

// isHangUp reports whether err is the peer closing the connection, as opposed
// to something going wrong.
func isHangUp(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, errPlainDisconnect) || wasReset(err)
}

// Friendly turns a transport error into something worth showing.
func Friendly(err error) error {
	var netErr net.Error
	switch {
	case isHangUp(err), errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, net.ErrClosed), errors.Is(err, io.ErrClosedPipe):
		return ErrPeerLeft
	case errors.As(err, &netErr) && netErr.Timeout():
		return ErrPeerLost
	}
	return err
}

func randomID() int64 {
	var b [8]byte
	rand.Read(b[:])
	return int64(binary.BigEndian.Uint64(b[:]))
}
