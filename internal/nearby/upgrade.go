package nearby

import (
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/azvyae/goshare/internal/pb/connections"
	"google.golang.org/protobuf/proto"
)

// Switchboard takes every TCP connection a peer opens to us. Most start a new
// transfer; some belong to a transfer that began over Bluetooth and is moving
// to Wi-Fi. Both arrive on the same port, so one firewall rule covers them.
type Switchboard struct {
	mu      sync.Mutex
	waiting map[string]chan net.Conn
}

func NewSwitchboard() *Switchboard {
	return &Switchboard{waiting: make(map[string]chan net.Conn)}
}

// expect registers a transfer that offered its peer a move to Wi-Fi.
func (b *Switchboard) expect(endpoint string) <-chan net.Conn {
	b.mu.Lock()
	defer b.mu.Unlock()
	ch := make(chan net.Conn, 1)
	b.waiting[endpoint] = ch
	return ch
}

func (b *Switchboard) forget(endpoint string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.waiting, endpoint)
}

// Route reads the first frame of a new connection. It returns the peer's
// connection request, or nil when the connection went to a waiting transfer.
func (b *Switchboard) Route(conn net.Conn) (*connections.ConnectionRequestFrame, error) {
	conn.SetDeadline(time.Now().Add(handshakeTimeout))
	raw, err := readFrame(conn)
	if err != nil {
		return nil, err
	}
	var f connections.OfflineFrame
	if err := proto.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("first frame: %w", err)
	}
	v1 := f.GetV1()
	if req := v1.GetConnectionRequest(); v1.GetType() == connections.V1Frame_CONNECTION_REQUEST && req != nil {
		return req, nil
	}
	up := v1.GetBandwidthUpgradeNegotiation()
	if up.GetEventType() != connections.BandwidthUpgradeNegotiationFrame_CLIENT_INTRODUCTION {
		return nil, fmt.Errorf("unexpected first frame %v", v1.GetType())
	}

	endpoint := up.GetClientIntroduction().GetEndpointId()
	b.mu.Lock()
	ch := b.waiting[endpoint]
	delete(b.waiting, endpoint)
	b.mu.Unlock()
	if ch == nil {
		return nil, errors.New("introduction for a transfer that is not waiting")
	}
	err = writePlain(conn, upgradeEvent(connections.BandwidthUpgradeNegotiationFrame_CLIENT_INTRODUCTION_ACK,
		func(n *connections.BandwidthUpgradeNegotiationFrame) {
			n.ClientIntroductionAck = &connections.BandwidthUpgradeNegotiationFrame_ClientIntroductionAck{}
		}))
	if err != nil {
		return nil, err
	}
	conn.SetDeadline(time.Time{})
	ch <- conn
	return nil, nil
}

func upgradeEvent(t connections.BandwidthUpgradeNegotiationFrame_EventType, fill func(*connections.BandwidthUpgradeNegotiationFrame)) *connections.OfflineFrame {
	n := &connections.BandwidthUpgradeNegotiationFrame{EventType: t.Enum()}
	if fill != nil {
		fill(n)
	}
	return offline(connections.V1Frame_BANDWIDTH_UPGRADE_NEGOTIATION, func(v *connections.V1Frame) {
		v.BandwidthUpgradeNegotiation = n
	})
}

// LANAddress is the IPv4 address peers on the local network reach us at: the
// one the default route uses, so never a container bridge or a VPN that is not
// the default.
func LANAddress() net.IP {
	// Connecting a UDP socket sends nothing; it only asks for the route.
	conn, err := net.Dial("udp4", "192.0.2.1:9")
	if err != nil {
		return nil
	}
	defer conn.Close()
	addr, ok := conn.LocalAddr().(*net.UDPAddr)
	if !ok || addr.IP.IsLoopback() {
		return nil
	}
	return addr.IP.To4()
}
