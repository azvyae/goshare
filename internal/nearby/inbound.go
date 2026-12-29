package nearby

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"time"

	"github.com/azvyae/goshare/internal/pb/connections"
	"github.com/azvyae/goshare/internal/pb/sharing"
	"google.golang.org/protobuf/proto"
)

// Upgrade lets a transfer that starts over Bluetooth continue over Wi-Fi.
type Upgrade struct {
	Board *Switchboard
	Port  int // our TCP port
}

// InboundConfig is what receiving needs from the rest of the app.
type InboundConfig struct {
	Dir      func() string // the download folder, asked when a transfer is accepted
	OnUpdate func(Snapshot)
	Log      *slog.Logger
	Upgrade  *Upgrade // set for Bluetooth connections only
}

type action int

const (
	actAccept action = iota
	actReject
	actCancel
)

// Inbound is one transfer to this computer.
type Inbound struct {
	*session
	cfg     InboundConfig
	req     *connections.ConnectionRequestFrame
	actions chan action

	files   map[int64]*incomingFile
	fileIdx map[int64]int // payload ID to item
	textIdx map[int64]int
	pending map[int64]bool // payloads still to complete

	newConn    <-chan net.Conn
	next       net.Conn // Wi-Fi connection we are moving to
	offered    bool
	lanFailed  bool
	switchLate <-chan time.Time
}

// NewInbound prepares to receive over conn, whose connection request has
// already been read by a Switchboard.
func NewInbound(conn net.Conn, req *connections.ConnectionRequestFrame, cfg InboundConfig) *Inbound {
	return &Inbound{
		session: newSession(conn, cfg.Log, cfg.OnUpdate),
		cfg:     cfg,
		req:     req,
		actions: make(chan action, 4),
		files:   make(map[int64]*incomingFile),
		fileIdx: make(map[int64]int),
		textIdx: make(map[int64]int),
		pending: make(map[int64]bool),
	}
}

func (s *Inbound) Accept() { s.act(actAccept) }
func (s *Inbound) Reject() { s.act(actReject) }
func (s *Inbound) Cancel() { s.act(actCancel) }

func (s *Inbound) act(a action) {
	select {
	case s.actions <- a:
	default: // the user is clicking faster than the session loop runs
	}
}

// Run receives until the transfer is over. The snapshot has the outcome; the
// error is for the log.
func (s *Inbound) Run(ctx context.Context) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	s.ctx = ctx
	defer func() {
		for _, f := range s.files {
			f.discard()
		}
		s.conn.Close()
		if s.next != nil {
			s.next.Close()
		}
		if s.offered {
			s.cfg.Upgrade.Board.forget(s.req.GetEndpointId())
		}
	}()

	if err := s.handshake(); err != nil {
		// Nothing has been shown yet, so there is nothing to take back.
		return fmt.Errorf("handshake: %w", err)
	}
	s.startReading()
	err := s.loop()
	if errors.Is(err, errOver) {
		return nil
	}
	switch {
	case s.snap.State == AwaitingConsent && isHangUp(err):
		// The sender changed their mind before we answered.
		s.end(Cancelled, nil)
	case s.snap.State != Connecting && !s.snap.State.Over():
		s.end(Failed, Friendly(err))
	}
	return err
}

func (s *Inbound) handshake() error {
	s.conn.SetDeadline(time.Now().Add(handshakeTimeout))
	peer, err := DecodeEndpointInfo(s.req.GetEndpointInfo())
	if err != nil {
		return err
	}
	if peer.Name == "" {
		peer.Name = CleanName(s.req.GetEndpointName())
	}
	s.snap.Peer = peer

	keys, err := ukey2Server(s.conn)
	if err != nil {
		return err
	}
	resp, err := readPlain(s.conn, connections.V1Frame_CONNECTION_RESPONSE)
	if err != nil {
		return err
	}
	if resp.GetConnectionResponse().GetResponse() == connections.ConnectionResponseFrame_REJECT {
		return errors.New("peer rejected the connection")
	}
	if err := writePlain(s.conn, acceptConnection()); err != nil {
		return err
	}
	s.snap.PIN = keys.pin
	s.conn.SetDeadline(time.Time{})
	if s.ch, err = newSecureChannel(s.writer(), keys); err != nil {
		return err
	}
	return s.sendPairedKeyEncryption()
}

func (s *Inbound) loop() error {
	keepAlive := time.NewTicker(keepAliveEvery)
	defer keepAlive.Stop()
	s.heard = time.Now()
	for {
		select {
		case <-s.ctx.Done():
			return s.cancel()
		case a := <-s.actions:
			if err := s.handleAction(a); err != nil {
				return err
			}
		case f := <-s.frames:
			if f.generation != s.generation {
				continue
			}
			if f.err != nil {
				if s.switchLate != nil {
					// Both sides were done with this channel; the peer was
					// only quicker to close it.
					if err := s.switchToWifi(); err != nil {
						return err
					}
					continue
				}
				return f.err
			}
			s.heard = time.Now()
			v1, err := s.openFrame(f.body)
			if err != nil {
				return err
			}
			if err := s.handle(v1); err != nil {
				return err
			}
		case <-keepAlive.C:
			if time.Since(s.heard) > silenceLimit {
				return ErrPeerLost
			}
			if err := s.sendKeepAlive(false, nil); err != nil {
				return err
			}
		case conn := <-s.newConn:
			// The peer reached us over Wi-Fi. From here nothing new goes out
			// over Bluetooth until both sides have finished with it.
			s.newConn = nil
			s.next = conn
			s.log.Debug("peer connected over Wi-Fi, leaving Bluetooth")
			if err := s.ch.sendLast(upgradeEvent(connections.BandwidthUpgradeNegotiationFrame_LAST_WRITE_TO_PRIOR_CHANNEL, nil)); err != nil {
				return err
			}
		case <-s.switchLate:
			if err := s.switchToWifi(); err != nil {
				return err
			}
		}
	}
}

func (s *Inbound) openFrame(body []byte) (*connections.V1Frame, error) {
	f, err := s.ch.open(body)
	if err != nil {
		return nil, err
	}
	return f.GetV1(), nil
}

func (s *Inbound) handleAction(a action) error {
	switch a {
	case actAccept:
		if s.snap.State != AwaitingConsent {
			return nil
		}
		return s.accept()
	case actReject:
		if s.snap.State != AwaitingConsent {
			return nil
		}
		return s.refuse(sharing.ConnectionResponseFrame_REJECT, Rejected, nil)
	default:
		return s.cancel()
	}
}

func (s *Inbound) accept() error {
	for _, f := range s.files {
		if err := f.open(); err != nil {
			_ = s.respond(sharing.ConnectionResponseFrame_REJECT)
			s.hangUp()
			return s.end(Failed, fmt.Errorf("cannot save files: %w", err))
		}
	}
	if err := s.respond(sharing.ConnectionResponseFrame_ACCEPT); err != nil {
		return err
	}
	s.snap.State = Transferring
	s.report()
	return s.offerWifi()
}

func (s *Inbound) respond(status sharing.ConnectionResponseFrame_Status) error {
	return s.sendSharing(sharing.V1Frame_RESPONSE, func(v *sharing.V1Frame) {
		v.ConnectionResponse = &sharing.ConnectionResponseFrame{Status: status.Enum()}
	})
}

func (s *Inbound) refuse(status sharing.ConnectionResponseFrame_Status, state State, why error) error {
	if err := s.respond(status); err != nil {
		return err
	}
	out := s.end(state, why)
	s.hangUp()
	return out
}

func (s *Inbound) handle(v1 *connections.V1Frame) error {
	if handled, err := s.common(v1); handled {
		return err
	}
	switch v1.GetType() {
	case connections.V1Frame_PAYLOAD_TRANSFER:
		return s.handlePayload(v1.GetPayloadTransfer())
	case connections.V1Frame_BANDWIDTH_UPGRADE_NEGOTIATION:
		return s.handleUpgrade(v1.GetBandwidthUpgradeNegotiation())
	case connections.V1Frame_BANDWIDTH_UPGRADE_RETRY:
		return s.handleUpgradeRetry(v1.GetBandwidthUpgradeRetry())
	}
	s.log.Debug("ignoring frame", "type", v1.GetType())
	return nil
}

func (s *Inbound) handlePayload(p *connections.PayloadTransferFrame) error {
	h, c := p.GetPayloadHeader(), p.GetPayloadChunk()
	if p.GetPacketType() == connections.PayloadTransferFrame_CONTROL {
		switch p.GetControlMessage().GetEvent() {
		case connections.PayloadTransferFrame_ControlMessage_PAYLOAD_CANCELED:
			return s.end(Cancelled, nil)
		case connections.PayloadTransferFrame_ControlMessage_PAYLOAD_ERROR:
			return errors.New("the other device could not read a file")
		}
		return nil
	}
	if h == nil || c == nil {
		return nil
	}
	id := h.GetId()

	switch h.GetType() {
	case connections.PayloadTransferFrame_PayloadHeader_FILE:
		f := s.files[id]
		if f == nil {
			return errors.New("the other device sent a file it did not announce")
		}
		body := c.GetBody()
		if len(body) > 0 {
			if err := f.write(c.GetOffset(), body); err != nil {
				return err
			}
			s.progress(int64(len(body)))
		}
		if !isLast(c) {
			return nil
		}
		if err := f.finish(); err != nil {
			return err
		}
		s.snap.Items[s.fileIdx[id]].Path = f.path
		return s.complete(id)

	case connections.PayloadTransferFrame_PayloadHeader_BYTES:
		body, whole, err := s.collect(p)
		if err != nil || !whole {
			return err
		}
		if i, ok := s.textIdx[id]; ok {
			if s.snap.State != Transferring {
				return errors.New("text before the transfer was accepted")
			}
			return s.receiveText(id, i, body)
		}
		var f sharing.Frame
		if err := proto.Unmarshal(body, &f); err != nil {
			s.log.Debug("ignoring undecodable sharing message", "err", err)
			return nil
		}
		return s.handleSharing(f.GetV1())
	}
	return nil
}

func (s *Inbound) receiveText(id int64, i int, body []byte) error {
	it := &s.snap.Items[i]
	if it.Kind == KindWifi {
		var w sharing.WifiCredentials
		if err := proto.Unmarshal(body, &w); err != nil {
			return fmt.Errorf("Wi-Fi password: %w", err)
		}
		it.Password = w.GetPassword()
	} else {
		it.Text = string(body)
		if it.Kind == KindText && IsURL(it.Text) {
			it.Kind = KindURL // some apps share links as plain text
		}
	}
	s.progress(int64(len(body)))
	return s.complete(id)
}

// complete marks one payload as done and ends the transfer with the last one.
func (s *Inbound) complete(id int64) error {
	delete(s.pending, id)
	if len(s.pending) > 0 {
		s.report()
		return nil
	}
	s.snap.Done = s.snap.Total
	out := s.end(Finished, nil)
	s.hangUp()
	return out
}

// handleSharing goes by what a message is and not by which one should come
// next: phones put extra messages before the introduction.
func (s *Inbound) handleSharing(v1 *sharing.V1Frame) error {
	switch v1.GetType() {
	case sharing.V1Frame_PAIRED_KEY_ENCRYPTION:
		return s.sendPairedKeyResult()
	case sharing.V1Frame_INTRODUCTION:
		if s.snap.State == Connecting && v1.GetIntroduction() != nil {
			return s.introduce(v1.GetIntroduction())
		}
	case sharing.V1Frame_CANCEL:
		return s.end(Cancelled, nil)
	}
	return nil
}

func (s *Inbound) introduce(in *sharing.IntroductionFrame) error {
	root := s.cfg.Dir()
	addFile := func(id int64, parent, name string, size int64) error {
		if size < 0 || s.pending[id] {
			return errors.New("the other device announced an invalid file")
		}
		f := newIncomingFile(root, parent, name, size)
		s.files[id], s.pending[id] = f, true
		s.fileIdx[id] = len(s.snap.Items)
		s.snap.Items = append(s.snap.Items, Item{Kind: KindFile, Name: f.name, Size: size})
		s.snap.Total += size
		return nil
	}
	for _, f := range in.GetFileMetadata() {
		if err := addFile(f.GetPayloadId(), f.GetParentFolder(), f.GetName(), f.GetSize()); err != nil {
			return err
		}
	}
	for _, a := range in.GetAppMetadata() {
		names, sizes := a.GetFileName(), a.GetFileSize()
		for i, id := range a.GetPayloadId() {
			if i >= len(names) || i >= len(sizes) {
				return errors.New("the other device announced an invalid app")
			}
			if err := addFile(id, a.GetAppName(), names[i], sizes[i]); err != nil {
				return err
			}
		}
	}
	addText := func(id int64, it Item) {
		s.pending[id] = true
		s.textIdx[id] = len(s.snap.Items)
		s.snap.Items = append(s.snap.Items, it)
		s.snap.Total += it.Size
	}
	for _, t := range in.GetTextMetadata() {
		kind := KindText
		switch t.GetType() {
		case sharing.TextMetadata_URL:
			kind = KindURL
		case sharing.TextMetadata_ADDRESS:
			kind = KindAddress
		case sharing.TextMetadata_PHONE_NUMBER:
			kind = KindPhone
		}
		addText(t.GetPayloadId(), Item{Kind: kind, Name: CleanName(t.GetTextTitle()), Size: max(t.GetSize(), 0)})
	}
	for _, w := range in.GetWifiCredentialsMetadata() {
		addText(w.GetPayloadId(), Item{Kind: KindWifi, Name: CleanName(w.GetSsid())})
	}

	if len(s.snap.Items) == 0 {
		return s.refuse(sharing.ConnectionResponseFrame_UNSUPPORTED_ATTACHMENT_TYPE, Failed, ErrUnsupported)
	}
	if free := FreeSpace(root); free >= 0 && len(s.files) > 0 && s.snap.Total > free {
		return s.refuse(sharing.ConnectionResponseFrame_NOT_ENOUGH_SPACE, Failed, ErrNoSpace)
	}
	s.snap.State = AwaitingConsent
	s.report()
	return nil
}

// offerWifi invites a peer that came in over Bluetooth to continue on Wi-Fi,
// some hundred times faster. If it cannot, the transfer stays where it is.
func (s *Inbound) offerWifi() error {
	up := s.cfg.Upgrade
	if up == nil || s.offered || s.next != nil || s.snap.State != Transferring {
		return nil
	}
	ip := LANAddress()
	if ip == nil {
		return nil
	}
	s.newConn = up.Board.expect(s.req.GetEndpointId())
	s.offered = true
	s.log.Debug("offering Wi-Fi", "address", ip, "port", up.Port)
	return s.ch.send(upgradeEvent(connections.BandwidthUpgradeNegotiationFrame_UPGRADE_PATH_AVAILABLE,
		func(n *connections.BandwidthUpgradeNegotiationFrame) {
			n.UpgradePathInfo = &connections.BandwidthUpgradeNegotiationFrame_UpgradePathInfo{
				Medium: connections.BandwidthUpgradeNegotiationFrame_UpgradePathInfo_WIFI_LAN.Enum(),
				WifiLanSocket: &connections.BandwidthUpgradeNegotiationFrame_UpgradePathInfo_WifiLanSocket{
					IpAddress: ip,
					WifiPort:  proto.Int32(int32(up.Port)),
				},
				SupportsDisablingEncryption:   proto.Bool(false),
				SupportsClientIntroductionAck: proto.Bool(true),
			}
		}))
}

func (s *Inbound) handleUpgrade(n *connections.BandwidthUpgradeNegotiationFrame) error {
	if s.cfg.Upgrade == nil {
		return nil // already on Wi-Fi
	}
	s.log.Debug("upgrade event", "type", n.GetEventType())
	switch n.GetEventType() {
	case connections.BandwidthUpgradeNegotiationFrame_UPGRADE_PATH_REQUEST:
		return s.offerWifi()
	case connections.BandwidthUpgradeNegotiationFrame_UPGRADE_FAILURE:
		if s.next == nil {
			s.cfg.Upgrade.Board.forget(s.req.GetEndpointId())
			s.newConn, s.offered, s.lanFailed = nil, false, true
		}
	case connections.BandwidthUpgradeNegotiationFrame_LAST_WRITE_TO_PRIOR_CHANNEL:
		if s.next == nil {
			// The introduction was acknowledged before this frame was sent,
			// so the connection is on its way to us.
			select {
			case s.next = <-s.newConn:
				s.newConn = nil
				if err := s.ch.sendLast(upgradeEvent(connections.BandwidthUpgradeNegotiationFrame_LAST_WRITE_TO_PRIOR_CHANNEL, nil)); err != nil {
					return err
				}
			case <-time.After(5 * time.Second):
				return errors.New("the move to Wi-Fi failed")
			}
		}
		// The peer should confirm in turn. If that never comes, move anyway:
		// it has nothing more to say on this channel.
		s.switchLate = time.After(3 * time.Second)
		return s.ch.sendNow(upgradeEvent(connections.BandwidthUpgradeNegotiationFrame_SAFE_TO_CLOSE_PRIOR_CHANNEL, nil))
	case connections.BandwidthUpgradeNegotiationFrame_SAFE_TO_CLOSE_PRIOR_CHANNEL:
		if s.next != nil {
			return s.switchToWifi()
		}
	}
	return nil
}

// handleUpgradeRetry answers a phone that asks how else we can be reached. A
// phone leaves Wi-Fi while its share sheet is open and comes back once the
// transfer starts, so an offer that just failed is worth repeating.
func (s *Inbound) handleUpgradeRetry(r *connections.BandwidthUpgradeRetryFrame) error {
	if s.cfg.Upgrade == nil || s.next != nil || LANAddress() == nil {
		return nil
	}
	err := s.ch.send(offline(connections.V1Frame_BANDWIDTH_UPGRADE_RETRY, func(v *connections.V1Frame) {
		v.BandwidthUpgradeRetry = &connections.BandwidthUpgradeRetryFrame{
			SupportedMedium: []connections.BandwidthUpgradeRetryFrame_Medium{connections.BandwidthUpgradeRetryFrame_WIFI_LAN},
			IsRequest:       proto.Bool(false),
		}
	}))
	if err != nil || !s.lanFailed {
		return err
	}
	for _, m := range r.GetSupportedMedium() {
		if m == connections.BandwidthUpgradeRetryFrame_WIFI_LAN {
			s.lanFailed = false
			return s.offerWifi()
		}
	}
	return nil
}

// switchToWifi finishes the move. The goodbye on the old channel is plain on
// purpose: an encrypted one would use up a sequence number the peer may never
// see. Without it a phone waits ten seconds before it goes on.
func (s *Inbound) switchToWifi() error {
	old := s.conn
	_ = writePlain(s.writer(), disconnection())
	s.conn, s.next, s.switchLate = s.next, nil, nil
	s.cfg.Upgrade, s.offered = nil, false
	old.Close()
	s.startReading()
	s.log.Info("transfer moved to Wi-Fi")
	return s.ch.moveTo(s.writer())
}
