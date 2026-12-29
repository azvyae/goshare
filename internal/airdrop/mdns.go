package airdrop

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// Avahi announces a service a few times and is then quiet until asked. An
// iPhone visits our channel for a few milliseconds at a time and would miss
// that, so on this one network interface we announce ourselves, as often as the
// radio says.

const (
	mdnsPort = 5353

	typePTR  = 12
	typeTXT  = 16
	typeAAAA = 28
	typeSRV  = 33
	typeANY  = 255

	classIN    = 1
	classFlush = 0x8000 // "this replaces what you know", or "answer only me"

	hostTTL  = 120
	otherTTL = 4500

	// receiverFlags: links, files of several types, and answering /Discover.
	// Without DVZip among them, Apple devices send gzip.
	receiverFlags = 0x089
)

var mdnsGroup = netip.MustParseAddr("ff02::fb")

var serviceName = dnsName("_airdrop", "_tcp", "local")

// dnsName is a name in DNS form.
func dnsName(labels ...string) string {
	var b strings.Builder
	for _, l := range labels {
		b.WriteByte(byte(len(l)))
		b.WriteString(l)
	}
	b.WriteByte(0)
	return b.String()
}

type record struct {
	name  string
	kind  uint16
	class uint16
	ttl   uint32
	data  []byte
}

func (r record) append(b []byte) []byte {
	b = append(b, r.name...)
	b = binary.BigEndian.AppendUint16(b, r.kind)
	b = binary.BigEndian.AppendUint16(b, r.class)
	b = binary.BigEndian.AppendUint32(b, r.ttl)
	b = binary.BigEndian.AppendUint16(b, uint16(len(r.data)))
	return append(b, r.data...)
}

// announcement is how Apple devices find this computer.
type announcement struct {
	link Link
	port int
}

// records are the pointer to us, our address and port, what we can do, and
// our IP address, in that order.
func (a announcement) records() [4]record {
	id := a.link.serviceID()
	name := string(dnsLabel(id)) + serviceName
	host := dnsName("goshare-"+id, "local")
	addr := a.link.Addr.As16()
	flags := "flags=" + strconv.Itoa(receiverFlags)
	srv := binary.BigEndian.AppendUint16(make([]byte, 4), uint16(a.port))
	return [4]record{
		{serviceName, typePTR, classIN, otherTTL, []byte(name)},
		{name, typeSRV, classIN | classFlush, hostTTL, append(srv, host...)},
		{name, typeTXT, classIN | classFlush, otherTTL, dnsLabel(flags)},
		{host, typeAAAA, classIN | classFlush, hostTTL, addr[:]},
	}
}

func dnsLabel(s string) []byte { return append([]byte{byte(len(s))}, s...) }

// message is an answer with these records.
func message(answers []record) []byte {
	b := []byte{0, 0, 0x84, 0, 0, 0, 0, byte(len(answers)), 0, 0, 0, 0}
	for _, r := range answers {
		b = r.append(b)
	}
	return b
}

func (a announcement) message() []byte {
	r := a.records()
	return message(r[:])
}

// goodbye takes the announcement back.
func (a announcement) goodbye() []byte {
	r := a.records()
	for i := range r {
		r[i].ttl = 0
	}
	return message(r[:])
}

// answer is what to say to a query, or nil when it is not about us. alone says
// that only the one asking wants to know.
func (a announcement) answer(query []byte) (reply []byte, alone bool) {
	questions, err := parseQuestions(query)
	if err != nil {
		return nil, false
	}
	records := a.records()
	var want [4]bool
	alone = true
	for _, q := range questions {
		hit := false
		for i, r := range records {
			if strings.EqualFold(r.name, q.name) && (q.kind == r.kind || q.kind == typeANY) {
				want[i], hit = true, true
			}
		}
		if hit && q.class&classFlush == 0 {
			alone = false
		}
	}
	if want[0] { // whoever finds us wants the rest next
		want = [4]bool{true, true, true, true}
	}
	if want[1] {
		want[3] = true
	}
	var out []record
	for i, w := range want {
		if w {
			out = append(out, records[i])
		}
	}
	if out == nil {
		return nil, false
	}
	return message(out), alone
}

type question struct {
	name        string
	kind, class uint16
}

var errDNS = errors.New("not a DNS query")

func parseQuestions(b []byte) ([]question, error) {
	if len(b) < 12 || b[2]&0x80 != 0 {
		return nil, errDNS
	}
	n := int(binary.BigEndian.Uint16(b[4:]))
	at := 12
	var out []question
	for range min(n, 32) {
		name, next, err := readName(b, at)
		if err != nil || next+4 > len(b) {
			return nil, errDNS
		}
		out = append(out, question{name, binary.BigEndian.Uint16(b[next:]), binary.BigEndian.Uint16(b[next+2:])})
		at = next + 4
	}
	return out, nil
}

// readName reads a name, which may go on somewhere earlier in the message, and
// says where the next field starts.
func readName(b []byte, at int) (string, int, error) {
	var name strings.Builder
	next, limit := 0, at
	for {
		if at >= len(b) || name.Len() > 255 {
			return "", 0, errDNS
		}
		n := int(b[at])
		switch {
		case n == 0:
			if next == 0 {
				next = at + 1
			}
			name.WriteByte(0)
			return name.String(), next, nil
		case n < 64:
			if at+1+n > len(b) {
				return "", 0, errDNS
			}
			name.Write(b[at : at+1+n])
			at += 1 + n
		case n >= 0xc0 && at+1 < len(b):
			to := (n&0x3f)<<8 | int(b[at+1])
			if to >= limit { // only backwards, so it ends
				return "", 0, errDNS
			}
			if next == 0 {
				next = at + 2
			}
			at, limit = to, to
		default:
			return "", 0, errDNS
		}
	}
}

// multicast opens the mDNS port on one interface, next to Avahi.
func multicast(ctx context.Context, link Link) (*net.UDPConn, error) {
	var failed error
	lc := net.ListenConfig{Control: func(_, _ string, c syscall.RawConn) error {
		err := c.Control(func(fd uintptr) {
			s := int(fd)
			group := &unix.IPv6Mreq{Multiaddr: mdnsGroup.As16(), Interface: uint32(link.Index)}
			failed = errors.Join(
				unix.SetsockoptInt(s, unix.SOL_SOCKET, unix.SO_REUSEADDR, 1),
				unix.SetsockoptInt(s, unix.SOL_SOCKET, unix.SO_REUSEPORT, 1),
				unix.SetsockoptInt(s, unix.IPPROTO_IPV6, unix.IPV6_V6ONLY, 1),
				unix.SetsockoptIPv6Mreq(s, unix.IPPROTO_IPV6, unix.IPV6_JOIN_GROUP, group),
				unix.SetsockoptInt(s, unix.IPPROTO_IPV6, unix.IPV6_MULTICAST_IF, link.Index),
				unix.SetsockoptInt(s, unix.IPPROTO_IPV6, unix.IPV6_MULTICAST_HOPS, 255),
				unix.SetsockoptInt(s, unix.IPPROTO_IPV6, unix.IPV6_MULTICAST_LOOP, 0),
			)
		})
		return errors.Join(err, failed)
	}}
	c, err := lc.ListenPacket(ctx, "udp6", fmt.Sprintf("[::]:%d", mdnsPort))
	if err != nil {
		return nil, err
	}
	return c.(*net.UDPConn), nil
}

// announce keeps this computer findable until ctx ends, then takes it back.
func announce(ctx context.Context, c *net.UDPConn, a announcement, log *slog.Logger) {
	defer c.Close()
	group := netip.AddrPortFrom(mdnsGroup.WithZone(a.link.zone()), mdnsPort)
	zones := []string{a.link.zone(), a.link.Name}
	go func() {
		b := make([]byte, 9000)
		for {
			n, from, err := c.ReadFromUDPAddrPort(b)
			if errors.Is(err, net.ErrClosed) {
				return
			}
			if err != nil {
				time.Sleep(100 * time.Millisecond)
				continue
			}
			if !slices.Contains(zones, from.Addr().Zone()) {
				continue // from another network
			}
			if reply, alone := a.answer(b[:n]); reply != nil {
				to := group
				if alone || from.Port() != mdnsPort {
					to = from
				}
				c.WriteToUDPAddrPort(reply, to)
			}
		}
	}()

	burst := a.link.Burst
	send := func(ctx context.Context, b []byte) {
		for i := range burst.Copies {
			if i > 0 && !sleep(ctx, burst.Apart) {
				return
			}
			if _, err := c.WriteToUDPAddrPort(b, group); err != nil {
				log.Debug("cannot announce over AWDL", "err", err)
				return
			}
		}
	}
	hello := a.message()
	for ctx.Err() == nil {
		send(ctx, hello)
		sleep(ctx, burst.Pause)
	}
	late, stop := context.WithTimeout(context.Background(), 2*time.Second)
	defer stop()
	send(late, a.goodbye())
}

// sleep reports whether it slept all the way.
func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}

// Burst is how to repeat announcements so that phones hear them.
type Burst struct {
	Copies       int
	Apart, Pause time.Duration
}

// Link is the network interface that reaches Apple devices.
type Link struct {
	Name  string
	Index int
	MAC   net.HardwareAddr
	Addr  netip.Addr // link-local
	Burst Burst
}

// zone names the interface by number. Names are looked up in a cache that can
// be a minute old, and the interface is a new one each time the radio starts.
func (l Link) zone() string { return strconv.Itoa(l.Index) }

// serviceID stays the same for as long as the radio's address does, so Apple
// devices see one computer after a restart and not two.
func (l Link) serviceID() string { return hex.EncodeToString(l.MAC) }

// peerAddr is the address of a device on the link: AirDrop derives it from the
// MAC address instead of asking around for it.
func (l Link) peerAddr(mac net.HardwareAddr) netip.AddrPort {
	var a [16]byte
	a[0], a[1] = 0xfe, 0x80
	copy(a[8:], []byte{mac[0] ^ 2, mac[1], mac[2], 0xff, 0xfe, mac[3], mac[4], mac[5]})
	return netip.AddrPortFrom(netip.AddrFrom16(a).WithZone(l.zone()), applePort)
}
