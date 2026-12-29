package ble

import (
	"bytes"
	"crypto/sha256"
	"io"
	"log/slog"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/azvyae/goshare/internal/nearby"
)

func TestAdvertFits(t *testing.T) {
	id := nearby.EndpointID{'A', 'B', 'C', 'D'}
	full := fullAdvert(id, nearby.Device{Name: "Laptop", Type: nearby.DeviceLaptop})
	h := advertHeader(full)
	// Flags, the service UUID and the service data have to fit in 31 bytes.
	if n := 3 + 4 + 4 + len(h); n > 31 {
		t.Errorf("advertisement is %d bytes", n)
	}
	sum := sha256.Sum256(full)
	if h[0] != 0x41 || !bytes.Equal(h[11:15], sum[:4]) {
		t.Errorf("header = %x", h)
	}
	// version, hash, size, then the inner advertisement with our ID and name.
	inner := full[8 : len(full)-2]
	if full[0] != 0x48 || int(full[7]) != len(inner) || inner[0] != 0x23 || string(inner[4:8]) != "ABCD" {
		t.Errorf("full = %x", full)
	}
	d, err := nearby.DecodeEndpointInfo(inner[9 : 9+int(inner[8])])
	if err != nil || d.Name != "Laptop" || d.Type != nearby.DeviceLaptop {
		t.Errorf("device = %+v, %v", d, err)
	}
	if 2+2+len(senderBeacon) > 31 {
		t.Error("beacon too long")
	}
	b := appleBeacon()
	b[3], b[4], b[5] = 0xaa, 0xbb, 0xcc // the random tag
	want := []byte{0x05, 0x12, 0x40, 0xaa, 0xbb, 0xcc, 0, 0, 0, 0, 0x03, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	if !bytes.Equal(b, want) || 3+4+len(b) > 31 {
		t.Errorf("Apple beacon = %x", b)
	}
}

// phone is the other end of the Weave transport.
type phone struct {
	t    *testing.T
	w    *weaveServer
	conn net.Conn

	mu   sync.Mutex
	got  [][]byte
	next byte
}

func newPhone(t *testing.T) *phone {
	p := &phone{t: t}
	conns := make(chan net.Conn, 1)
	p.w = &weaveServer{
		log: slog.New(slog.DiscardHandler),
		notify: func(b []byte) error {
			p.mu.Lock()
			defer p.mu.Unlock()
			p.got = append(p.got, bytes.Clone(b))
			return nil
		},
		connected: func(string) bool { return true },
		accept:    func(c net.Conn) { conns <- c },
	}
	p.w.write("phone", 64, []byte{0x80, 0, 1, 0, 1, 0x01, 0xFD})
	p.conn = <-conns
	p.next = 1
	return p
}

// message cuts m into packets the way a phone does.
func (p *phone) message(m []byte, size int) [][]byte {
	var out [][]byte
	for first := true; len(m) > 0; first = false {
		n := min(size-1, len(m))
		h := p.next & 7 << 4
		p.next++
		if first {
			h |= weaveFirst
		}
		if n == len(m) {
			h |= weaveLast
		}
		out = append(out, append([]byte{h}, m[:n]...))
		m = m[n:]
	}
	return out
}

func (p *phone) packets(n int) [][]byte {
	p.t.Helper()
	for range 200 {
		p.mu.Lock()
		if len(p.got) >= n {
			defer p.mu.Unlock()
			return p.got
		}
		p.mu.Unlock()
		time.Sleep(5 * time.Millisecond)
	}
	p.t.Fatalf("got %d packets, want %d", len(p.got), n)
	return nil
}

func TestWeave(t *testing.T) {
	p := newPhone(t)
	// The packet size is the smaller of what was asked and what the link has.
	if c := p.packets(1)[0]; !bytes.Equal(c, []byte{0x81, 0, 1, 0, 61}) {
		t.Fatalf("confirm = %x", c)
	}

	body := bytes.Repeat([]byte("0123456789"), 30)
	frame := append([]byte{0, 0, 1, 44}, body...)
	read := make(chan []byte, 1)
	go func() {
		b := make([]byte, len(frame))
		io.ReadFull(p.conn, b)
		read <- b
	}()
	// The introduction is for the transport itself and must not come through.
	for _, pkt := range p.message([]byte{0, 0, 0, 8, 1, 0x12, 0}, 61) {
		p.w.write("phone", 64, pkt)
	}
	pkts := p.message(append([]byte{0xFC, 0x9F, 0x5E}, frame...), 61)
	pkts[1], pkts[2] = pkts[2], pkts[1] // out of order
	for _, pkt := range pkts {
		p.w.write("stranger", 64, []byte{pkt[0], 'x'})
		p.w.write("phone", 64, pkt)
	}
	if got := <-read; !bytes.Equal(got, frame) {
		t.Fatalf("got %q", got)
	}

	// And the other way.
	p.conn.Write(frame)
	var joined []byte
	for i, pkt := range p.packets(7)[1:] {
		if int(pkt[0]>>4) != (i+1)&7 || len(pkt) > 61 || (pkt[0]&weaveFirst != 0) != (i == 0) || (pkt[0]&weaveLast != 0) != (i == 5) {
			t.Errorf("packet %d: header %x, %d bytes", i, pkt[0], len(pkt))
		}
		joined = append(joined, pkt[1:]...)
	}
	if !bytes.Equal(joined, append([]byte{0xFC, 0x9F, 0x5E}, frame...)) {
		t.Errorf("sent %x", joined)
	}

	// Closing our side closes the channel on the phone.
	p.conn.Close()
	if last := p.packets(8)[7]; !bytes.Equal(last[1:], closeChannel) {
		t.Errorf("close = %x", last)
	}
}

func TestSecondPhoneWaits(t *testing.T) {
	p := newPhone(t)
	p.w.write("other", 64, []byte{0x80, 0, 1, 0, 1, 0x01, 0xFD})
	if n := len(p.packets(1)); n != 1 {
		t.Errorf("a second phone was answered")
	}
	p.w.drop()
	if _, err := p.conn.Read(make([]byte, 1)); err != io.EOF {
		t.Errorf("read after the link dropped: %v", err)
	}
	p.w.write("other", 64, []byte{0x80, 0, 1, 0, 1, 0x01, 0xFD})
	p.packets(2)
}

func TestEndlessMessage(t *testing.T) {
	p := newPhone(t)
	big := make([]byte, 1<<20)
	for i := range 8 {
		big[0] = byte(i+1)&7<<4 | weaveFirst*b2i(i == 0)
		p.w.write("phone", 64, big)
	}
	if p.w.owns("phone") {
		t.Error("a message without end was accepted")
	}
}

func b2i(b bool) byte {
	if b {
		return 1
	}
	return 0
}
