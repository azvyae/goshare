package nearby

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/azvyae/goshare/internal/pb/connections"
	"github.com/azvyae/goshare/internal/pb/sharing"
	"google.golang.org/protobuf/proto"
)

const (
	dialTimeout = 10 * time.Second
	chunkSize   = 512 << 10
	// consentLimit is how long the person on the other side gets to accept.
	// Phones give up by themselves after about a minute.
	consentLimit = 2 * time.Minute
	// A receiver hangs up once it has saved everything. Hanging up first can
	// make it report a transfer that arrived intact as failed, so we wait for
	// it, then say goodbye ourselves, then stop waiting.
	hangUpGrace  = 10 * time.Second
	goodbyeGrace = 5 * time.Second
)

// OutFile is a file to send.
type OutFile struct {
	Path   string
	Parent string // folder on the receiving side, for files from a folder
	Size   int64
}

// Payload is what to send: files, or a piece of text.
type Payload struct {
	Files []OutFile
	Text  string
}

// CollectFiles turns paths into files to send, going into folders.
func CollectFiles(paths []string) ([]OutFile, error) {
	var out []OutFile
	for _, p := range paths {
		p, err := filepath.Abs(p)
		if err != nil {
			return nil, err
		}
		info, err := os.Stat(p)
		if err != nil {
			return nil, err
		}
		if info.Mode().IsRegular() {
			out = append(out, OutFile{Path: p, Size: info.Size()})
			continue
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("%s is not a file or folder", p)
		}
		base := filepath.Dir(p)
		err = filepath.WalkDir(p, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.Type().IsRegular() {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			parent, err := filepath.Rel(base, filepath.Dir(path))
			if err != nil {
				return err
			}
			out = append(out, OutFile{Path: path, Parent: parent, Size: info.Size()})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	if len(out) == 0 {
		return nil, errors.New("there are no files in that folder")
	}
	return out, nil
}

// OutboundConfig is what sending needs from the rest of the app.
type OutboundConfig struct {
	Self     Device
	ID       EndpointID
	OnUpdate func(Snapshot)
	Log      *slog.Logger
}

// Outbound is one transfer from this computer.
type Outbound struct {
	*session
	cfg     OutboundConfig
	addr    string
	payload Payload
	cancels chan struct{}

	ids      []int64
	sending  context.Context // ends when the sending goroutine has to stop
	stopSend context.CancelFunc
	sent     chan error // its result
	chunks   chan int64 // bytes it has sent

	allSent bool
	confirm <-chan time.Time
	goodbye bool
}

// NewOutbound prepares to send payload to the peer at addr.
func NewOutbound(addr string, peer Device, payload Payload, cfg OutboundConfig) *Outbound {
	s := &Outbound{
		session: newSession(nil, cfg.Log, cfg.OnUpdate),
		cfg:     cfg,
		addr:    addr,
		payload: payload,
		cancels: make(chan struct{}, 1),
		sent:    make(chan error, 1),
		chunks:  make(chan int64, 16),
	}
	s.snap.Peer = peer
	for _, f := range payload.Files {
		s.snap.Items = append(s.snap.Items, Item{Kind: KindFile, Name: filepath.Base(f.Path), Size: f.Size, Path: f.Path})
		s.snap.Total += f.Size
		s.ids = append(s.ids, randomID())
	}
	if len(payload.Files) == 0 {
		kind := KindText
		if IsURL(payload.Text) {
			kind = KindURL
		}
		n := int64(len(payload.Text))
		s.snap.Items = []Item{{Kind: kind, Name: preview(payload.Text), Size: n, Text: payload.Text}}
		s.snap.Total = n
		s.ids = []int64{randomID()}
	}
	return s
}

// Snapshot is the transfer before it starts.
func (s *Outbound) Snapshot() Snapshot { return s.snap }

func (s *Outbound) Cancel() {
	select {
	case s.cancels <- struct{}{}:
	default:
	}
}

// Run sends until the transfer is over. The snapshot has the outcome; the
// error is for the log.
func (s *Outbound) Run(ctx context.Context) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	s.ctx = ctx
	s.sending, s.stopSend = context.WithCancel(ctx)
	defer s.stopSend()
	s.report()

	// Cancelling has to work while we are still connecting, too.
	handshakeDone := make(chan struct{})
	early := make(chan struct{})
	dialCtx, stopDial := context.WithCancel(ctx)
	defer stopDial()
	go func() {
		defer close(early)
		select {
		case <-s.cancels:
			stopDial()
		case <-ctx.Done():
			stopDial()
		case <-handshakeDone:
		}
	}()
	err := s.connect(dialCtx)
	close(handshakeDone)
	<-early
	if s.conn != nil {
		defer s.conn.Close()
	}
	if dialCtx.Err() != nil {
		s.end(Cancelled, nil)
		return nil
	}
	if err != nil {
		s.end(Failed, Friendly(err))
		return fmt.Errorf("connecting: %w", err)
	}

	s.startReading()
	err = s.loop()
	if errors.Is(err, errOver) {
		return nil
	}
	if isHangUp(err) && (s.allSent || s.justSent()) {
		s.snap.Done = s.snap.Total
		s.end(Finished, nil)
		return nil
	}
	s.end(Failed, Friendly(err))
	return err
}

// justSent covers a receiver that hangs up on the last byte, before the
// session loop has heard from the sending goroutine.
func (s *Outbound) justSent() bool {
	if s.snap.State != Transferring {
		return false
	}
	late := time.After(time.Second)
	for {
		select {
		case <-s.chunks:
		case err := <-s.sent:
			return err == nil
		case <-late:
			return false
		}
	}
}

func (s *Outbound) stop() error {
	s.stopSend()
	return s.cancel()
}

func (s *Outbound) connect(ctx context.Context) error {
	dialer := net.Dialer{Timeout: dialTimeout}
	conn, err := dialer.DialContext(ctx, "tcp", s.addr)
	if err != nil {
		return fmt.Errorf("cannot reach %s: %w", s.snap.Peer.DisplayName(), err)
	}
	s.conn = conn
	defer context.AfterFunc(ctx, func() { conn.SetDeadline(time.Unix(1, 0)) })()

	conn.SetDeadline(time.Now().Add(handshakeTimeout))
	err = writePlain(conn, offline(connections.V1Frame_CONNECTION_REQUEST, func(v *connections.V1Frame) {
		v.ConnectionRequest = &connections.ConnectionRequestFrame{
			EndpointId:   proto.String(s.cfg.ID.String()),
			EndpointName: proto.String(s.cfg.Self.Name),
			EndpointInfo: EncodeEndpointInfo(s.cfg.Self),
			Mediums:      []connections.ConnectionRequestFrame_Medium{connections.ConnectionRequestFrame_WIFI_LAN},
		}
	}))
	if err != nil {
		return err
	}
	keys, err := ukey2Client(conn)
	if err != nil {
		return err
	}
	if err := writePlain(conn, acceptConnection()); err != nil {
		return err
	}
	v1, err := readPlain(conn, connections.V1Frame_CONNECTION_RESPONSE)
	if err != nil {
		return err
	}
	if r := v1.GetConnectionResponse(); r.GetResponse() == connections.ConnectionResponseFrame_REJECT || r.GetStatus() != 0 {
		return errors.New("the other device refused the connection")
	}
	s.snap.PIN = keys.pin
	conn.SetDeadline(time.Time{})
	s.ch, err = newSecureChannel(s.writer(), keys)
	return err
}

func (s *Outbound) loop() error {
	keepAlive := time.NewTicker(keepAliveEvery)
	defer keepAlive.Stop()
	consent := time.NewTimer(consentLimit)
	defer consent.Stop()
	s.heard = time.Now()
	var (
		broken error // why sending stopped
		last   <-chan time.Time
	)
	for {
		select {
		case <-s.ctx.Done():
			return s.stop()
		case <-s.cancels:
			return s.stop()
		case f := <-s.frames:
			if f.err != nil {
				return f.err
			}
			s.heard = time.Now()
			frame, err := s.ch.open(f.body)
			if err != nil {
				return err
			}
			if err := s.handle(frame.GetV1()); err != nil {
				return err
			}
		case n := <-s.chunks:
			s.heard = time.Now() // the peer is taking data
			s.progress(n)
		case err := <-s.sent:
			if isHangUp(err) {
				// They may have said why before they closed. That is still to
				// be read.
				broken, last = err, time.After(time.Second)
				continue
			}
			if err != nil {
				return err
			}
			s.allSent = true
			s.confirm = time.After(hangUpGrace)
			s.snap.Done = s.snap.Total
			s.report()
		case <-last:
			return broken
		case <-s.confirm:
			if s.goodbye {
				return ErrNotConfirmed
			}
			s.goodbye = true
			s.confirm = time.After(goodbyeGrace)
			if err := s.ch.send(disconnection()); err != nil {
				return err
			}
		case <-consent.C:
			if s.snap.State == Connecting || s.snap.State == AwaitingConsent {
				s.tellCancelled()
				return s.end(Failed, ErrConsentLate)
			}
		case <-keepAlive.C:
			if time.Since(s.heard) > silenceLimit {
				return ErrPeerLost
			}
			// While data flows, it says we are alive; a keep-alive would only
			// wait behind it.
			if s.snap.State == Transferring && !s.allSent {
				continue
			}
			if s.goodbye {
				continue
			}
			if err := s.sendKeepAlive(false, nil); err != nil {
				return err
			}
		}
	}
}

func (s *Outbound) handle(v1 *connections.V1Frame) error {
	if handled, err := s.common(v1); handled {
		return err
	}
	if v1.GetType() != connections.V1Frame_PAYLOAD_TRANSFER {
		s.log.Debug("ignoring frame", "type", v1.GetType())
		return nil
	}
	p := v1.GetPayloadTransfer()
	if p.GetPacketType() == connections.PayloadTransferFrame_CONTROL {
		switch p.GetControlMessage().GetEvent() {
		case connections.PayloadTransferFrame_ControlMessage_PAYLOAD_CANCELED:
			return s.end(Cancelled, nil)
		case connections.PayloadTransferFrame_ControlMessage_PAYLOAD_ERROR:
			return errors.New("the other device could not save a file")
		}
		return nil
	}
	if p.GetPayloadHeader().GetType() != connections.PayloadTransferFrame_PayloadHeader_BYTES || p.GetPayloadChunk() == nil {
		return nil
	}
	body, whole, err := s.collect(p)
	if err != nil || !whole {
		return err
	}
	return s.handleRaw(body)
}

func (s *Outbound) handleRaw(body []byte) error {
	var f sharing.Frame
	if err := proto.Unmarshal(body, &f); err != nil {
		s.log.Debug("ignoring undecodable sharing message", "err", err)
		return nil
	}
	return s.handleSharing(f.GetV1())
}

func (s *Outbound) handleSharing(v1 *sharing.V1Frame) error {
	switch v1.GetType() {
	case sharing.V1Frame_PAIRED_KEY_ENCRYPTION:
		// Ours waits for theirs: that is the first sign the receiver has
		// switched its side to encryption.
		if err := s.sendPairedKeyEncryption(); err != nil {
			return err
		}
		return s.sendPairedKeyResult()
	case sharing.V1Frame_PAIRED_KEY_RESULT:
		if s.snap.State != Connecting {
			return nil
		}
		if err := s.sendIntroduction(); err != nil {
			return err
		}
		s.snap.State = AwaitingConsent
		s.report()
	case sharing.V1Frame_RESPONSE:
		if s.snap.State == AwaitingConsent {
			return s.answered(v1.GetConnectionResponse().GetStatus())
		}
	case sharing.V1Frame_CANCEL:
		return s.end(Cancelled, nil)
	}
	return nil
}

func (s *Outbound) answered(status sharing.ConnectionResponseFrame_Status) error {
	switch status {
	case sharing.ConnectionResponseFrame_ACCEPT:
		s.snap.State = Transferring
		s.report()
		go func() { s.sent <- s.sendPayloads() }()
		return nil
	case sharing.ConnectionResponseFrame_NOT_ENOUGH_SPACE:
		s.end(Failed, errors.New("the other device has not enough free space"))
	case sharing.ConnectionResponseFrame_UNSUPPORTED_ATTACHMENT_TYPE:
		s.end(Failed, errors.New("the other device does not support this kind of content"))
	case sharing.ConnectionResponseFrame_TIMED_OUT:
		s.end(Failed, ErrConsentLate)
	default:
		s.end(Rejected, nil)
	}
	s.hangUp()
	return errOver
}

func (s *Outbound) sendIntroduction() error {
	in := &sharing.IntroductionFrame{}
	for i, f := range s.payload.Files {
		mimeType := mimeOf(f.Path)
		m := &sharing.FileMetadata{
			Id:        proto.Int64(randomID()),
			PayloadId: proto.Int64(s.ids[i]),
			Name:      proto.String(filepath.Base(f.Path)),
			Size:      proto.Int64(f.Size),
			MimeType:  proto.String(mimeType),
			Type:      fileType(mimeType).Enum(),
		}
		if f.Parent != "" {
			m.ParentFolder = proto.String(filepath.ToSlash(f.Parent))
		}
		in.FileMetadata = append(in.FileMetadata, m)
	}
	if len(s.payload.Files) == 0 {
		it := s.snap.Items[0]
		t := sharing.TextMetadata_TEXT
		if it.Kind == KindURL {
			t = sharing.TextMetadata_URL
		}
		in.TextMetadata = []*sharing.TextMetadata{{
			Id:        proto.Int64(randomID()),
			PayloadId: proto.Int64(s.ids[0]),
			TextTitle: proto.String(it.Name),
			Type:      t.Enum(),
			Size:      proto.Int64(it.Size),
		}}
	}
	return s.sendSharing(sharing.V1Frame_INTRODUCTION, func(v *sharing.V1Frame) { v.Introduction = in })
}

// sendPayloads runs beside the session loop, which stays free to answer
// keep-alives and to cancel.
func (s *Outbound) sendPayloads() error {
	if len(s.payload.Files) == 0 {
		return s.sendBytes(s.ids[0], []byte(s.payload.Text))
	}
	buf := make([]byte, chunkSize)
	for i, f := range s.payload.Files {
		if err := s.sendFile(s.ids[i], f, buf); err != nil {
			return err
		}
	}
	return nil
}

func (s *Outbound) sendFile(id int64, f OutFile, buf []byte) error {
	file, err := os.Open(f.Path)
	if err != nil {
		return err
	}
	defer file.Close()
	name := filepath.Base(f.Path)
	header := &connections.PayloadTransferFrame_PayloadHeader{
		Id:          proto.Int64(id),
		Type:        connections.PayloadTransferFrame_PayloadHeader_FILE.Enum(),
		TotalSize:   proto.Int64(f.Size),
		IsSensitive: proto.Bool(false),
		FileName:    proto.String(name),
	}
	if f.Parent != "" {
		header.ParentFolder = proto.String(filepath.ToSlash(f.Parent))
	}
	var offset int64
	for offset < f.Size {
		if s.sending.Err() != nil {
			return s.sending.Err()
		}
		n, err := io.ReadFull(file, buf[:min(int64(len(buf)), f.Size-offset)])
		if err != nil {
			return fmt.Errorf("%s changed while it was being sent", name)
		}
		if err := s.ch.send(payloadChunk(header, offset, buf[:n], false)); err != nil {
			return err
		}
		offset += int64(n)
		select {
		case s.chunks <- int64(n):
		case <-s.sending.Done():
			return s.sending.Err()
		}
	}
	return s.ch.send(payloadChunk(header, offset, nil, true))
}

func mimeOf(path string) string {
	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".apk" {
		return "application/vnd.android.package-archive"
	}
	if t := mime.TypeByExtension(ext); t != "" {
		t, _, _ = strings.Cut(t, ";")
		return t
	}
	return "application/octet-stream"
}

func fileType(mimeType string) sharing.FileMetadata_Type {
	switch kind, _, _ := strings.Cut(mimeType, "/"); {
	case kind == "image":
		return sharing.FileMetadata_IMAGE
	case kind == "video":
		return sharing.FileMetadata_VIDEO
	case kind == "audio":
		return sharing.FileMetadata_AUDIO
	case mimeType == "application/vnd.android.package-archive":
		return sharing.FileMetadata_ANDROID_APP
	case kind == "text", mimeType == "application/pdf":
		return sharing.FileMetadata_DOCUMENT
	}
	return sharing.FileMetadata_UNKNOWN
}

// IsURL reports whether s is a web address and nothing else.
func IsURL(s string) bool {
	if strings.ContainsAny(s, " \n\t") {
		return false
	}
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// preview is the first line of a text, short enough for one row.
func preview(s string) string {
	s = strings.TrimSpace(s)
	line, _, _ := strings.Cut(s, "\n")
	if utf8.RuneCountInString(line) > 60 {
		line = string([]rune(line)[:59]) + "…"
	}
	return CleanName(line)
}
