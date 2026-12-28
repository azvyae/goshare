package ble

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/azvyae/goshare/internal/nearby"
)

// Weave is the small transport phones use over a Bluetooth LE connection. Each
// packet starts with one header byte: bit 7 marks a control packet, bits 4-6
// count packets, bits 3 and 2 mark the first and last packet of a message.
const (
	weaveControl = 0x80
	weaveFirst   = 0x08
	weaveLast    = 0x04

	weaveRequest = 0
	weaveConfirm = 1
	weaveError   = 2

	maxPacket  = 509
	maxMessage = 5<<20 + 7
)

// closeChannel is the control message that ends the Quick Share channel: a
// disconnection for the service with our hash. Phones hold back data after a
// move to Wi-Fi until they get it.
var closeChannel = []byte{0, 0, 0, 0x08, 0x02, 0x1A, 0x05, 0x0A, 0x03, 0xFC, 0x9F, 0x5E}

// weaveServer turns the packets of one phone at a time into a net.Conn that
// carries the same stream a TCP connection would.
type weaveServer struct {
	log *slog.Logger
	// notify sends one packet to the subscribed phone.
	notify func([]byte) error
	// connected reports whether a device still has its link.
	connected func(device string) bool
	// accept gets every new connection.
	accept func(net.Conn)

	mu      sync.Mutex
	session *weaveSession
}

type weaveSession struct {
	device string
	pipe   net.Conn // our end; the other goes to accept

	packet   int // largest packet to send, header included
	expected byte
	early    [8][]byte // packets that overtook the expected one
	message  []byte

	sendMu  sync.Mutex
	counter byte
}

// write takes one packet from a phone. mtu is what its link carries.
func (w *weaveServer) write(device string, mtu int, p []byte) {
	if len(p) == 0 {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if p[0]&weaveControl != 0 {
		switch p[0] & 0x0F {
		case weaveRequest:
			w.open(device, mtu, p)
		case weaveError:
			if w.owns(device) {
				w.close()
			}
		}
		return
	}
	// Anyone in range can write here without pairing; only the phone whose
	// session this is gets heard.
	if !w.owns(device) {
		return
	}
	s := w.session
	s.early[p[0]>>4&7] = bytes.Clone(p)
	for {
		next := s.early[s.expected]
		if next == nil {
			return
		}
		s.early[s.expected] = nil
		s.expected = (s.expected + 1) & 7
		if err := s.take(next); err != nil {
			w.log.Debug("Bluetooth session ended", "err", err)
			w.close()
			return
		}
	}
}

func (w *weaveServer) owns(device string) bool {
	return w.session != nil && w.session.device == device
}

func (w *weaveServer) open(device string, mtu int, p []byte) {
	if s := w.session; s != nil && s.device != device && w.connected(s.device) {
		w.log.Debug("ignoring a second phone during a Bluetooth session")
		return
	}
	w.close()

	size := maxPacket
	if len(p) >= 7 {
		size = min(size, int(binary.BigEndian.Uint16(p[5:7])))
	}
	if mtu >= 23 {
		size = min(size, mtu-3)
	}
	size = max(size, 20)
	ours, theirs := net.Pipe()
	s := &weaveSession{device: device, pipe: ours, packet: size, expected: (p[0]>>4 + 1) & 7, counter: 1}
	confirm := []byte{weaveControl | weaveConfirm, 0, 1, 0, 0}
	binary.BigEndian.PutUint16(confirm[3:], uint16(size))
	if err := w.notify(confirm); err != nil {
		w.log.Debug("cannot answer over Bluetooth", "err", err)
		ours.Close()
		return
	}
	w.session = s
	w.log.Info("phone connected over Bluetooth", "packet", size)
	go w.pump(s)
	go w.accept(theirs)
}

// drop ends the session of a phone that is gone.
func (w *weaveServer) drop() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.close()
}

func (w *weaveServer) close() {
	if w.session != nil {
		w.session.pipe.Close()
		w.session = nil
	}
}

// take adds a packet to the current message and passes on whole ones.
func (s *weaveSession) take(p []byte) error {
	if p[0]&weaveFirst != 0 {
		s.message = s.message[:0]
	}
	s.message = append(s.message, p[1:]...)
	if len(s.message) > maxMessage {
		return errors.New("message too large")
	}
	if p[0]&weaveLast == 0 {
		return nil
	}
	m := s.message
	s.message = nil
	switch {
	case len(m) < 3:
		return nil
	case bytes.Equal(m[:3], nearby.ServiceIDHash[:]):
		// The write to us is only confirmed once this returns, which is what
		// keeps a fast phone from getting ahead of us.
		s.pipe.SetWriteDeadline(time.Now().Add(20 * time.Second))
		_, err := s.pipe.Write(m[3:])
		return err
	case bytes.Equal(m[:3], []byte{0, 0, 0}) && len(m) >= 5 && m[3] == 0x08 && m[4] == 2:
		return io.EOF
	}
	return nil
}

// pump sends what the session writes, one message per frame.
func (w *weaveServer) pump(s *weaveSession) {
	for {
		var head [4]byte
		if _, err := io.ReadFull(s.pipe, head[:]); err != nil {
			break
		}
		m := append(bytes.Clone(nearby.ServiceIDHash[:]), head[:]...)
		m = append(m, make([]byte, binary.BigEndian.Uint32(head[:]))...)
		if _, err := io.ReadFull(s.pipe, m[7:]); err != nil {
			break
		}
		if err := s.send(m, w.notify); err != nil {
			w.log.Debug("cannot send over Bluetooth", "err", err)
			break
		}
	}
	_ = s.send(closeChannel, w.notify)
	w.mu.Lock()
	defer w.mu.Unlock()
	s.pipe.Close()
	if w.session == s {
		w.session = nil
	}
}

func (s *weaveSession) send(m []byte, notify func([]byte) error) error {
	s.sendMu.Lock()
	defer s.sendMu.Unlock()
	for first := true; first || len(m) > 0; first = false {
		n := min(len(m), s.packet-1)
		h := s.counter & 7 << 4
		s.counter++
		if first {
			h |= weaveFirst
		}
		if n == len(m) {
			h |= weaveLast
		}
		if err := notify(append([]byte{h}, m[:n]...)); err != nil {
			return err
		}
		m = m[n:]
	}
	return nil
}
