package mdns

import (
	"errors"
	"log/slog"
	"net"
	"net/netip"
	"slices"
	"sync"
	"time"

	"golang.org/x/net/ipv4"
)

const port = 5353

var group = net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: port}

// network is the mDNS port on every network this computer is on. Each gets a
// socket of its own, because what we say differs: our address there.
type network struct {
	log     *slog.Logger
	packets chan packet

	mu    sync.Mutex
	socks map[int]*socket // by interface
	wg    sync.WaitGroup
	done  chan struct{}
}

type packet struct {
	data []byte
	from sender
}

type sender struct {
	on   *socket
	addr netip.AddrPort
}

type socket struct {
	index int
	name  string
	addrs []netip.Addr
	conn  *net.UDPConn
	log   *slog.Logger
}

// loopback lets programs on this computer hear each other, for tests.
var loopback bool

func open(log *slog.Logger) *network {
	n := &network{log: log, packets: make(chan packet, 64), socks: make(map[int]*socket), done: make(chan struct{})}
	n.refresh()
	return n
}

func (n *network) close() {
	n.mu.Lock()
	close(n.done)
	for _, k := range n.socks {
		k.conn.Close()
	}
	n.mu.Unlock()
	n.wg.Wait()
}

func (n *network) list() []*socket {
	n.mu.Lock()
	defer n.mu.Unlock()
	out := make([]*socket, 0, len(n.socks))
	for _, k := range n.socks {
		out = append(out, k)
	}
	return out
}

// refresh follows networks coming and going, and returns the new ones.
func (n *network) refresh() []*socket {
	ifs, err := net.Interfaces()
	if err != nil {
		n.log.Debug("cannot list the networks", "err", err)
		return nil
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	present := make(map[int]bool)
	var fresh []*socket
	for _, i := range ifs {
		addrs := addresses(i)
		if len(addrs) == 0 {
			continue
		}
		if old := n.socks[i.Index]; old != nil {
			if slices.Equal(old.addrs, addrs) {
				present[i.Index] = true
				continue
			}
		}
		k, err := listen(i, addrs, n.log)
		if err != nil {
			n.log.Debug("no mDNS on this network", "interface", i.Name, "err", err)
			continue
		}
		if old := n.socks[i.Index]; old != nil {
			old.conn.Close()
		}
		n.socks[i.Index] = k
		present[i.Index] = true
		fresh = append(fresh, k)
		n.wg.Go(func() { n.read(k) })
		n.log.Debug("mDNS", "interface", i.Name, "addresses", addrs)
	}
	for index, k := range n.socks {
		if !present[index] {
			k.conn.Close()
			delete(n.socks, index)
		}
	}
	return fresh
}

// addresses are what others on this network can reach us at.
func addresses(i net.Interface) []netip.Addr {
	const need = net.FlagUp | net.FlagRunning | net.FlagMulticast
	if i.Flags&need != need || i.Flags&net.FlagLoopback != 0 {
		return nil
	}
	list, err := i.Addrs()
	if err != nil {
		return nil
	}
	var out []netip.Addr
	for _, a := range list {
		n, ok := a.(*net.IPNet)
		if !ok {
			continue
		}
		if ip, ok := netip.AddrFromSlice(n.IP); ok && ip.Unmap().Is4() {
			out = append(out, ip.Unmap())
		}
	}
	slices.SortFunc(out, netip.Addr.Compare)
	return out
}

func listen(i net.Interface, addrs []netip.Addr, log *slog.Logger) (*socket, error) {
	// It shares the port with the other mDNS programs on this computer, joins
	// the group on this interface and sends from it.
	c, err := net.ListenMulticastUDP("udp4", &i, &group)
	if err != nil {
		return nil, err
	}
	p := ipv4.NewPacketConn(c)
	err = p.SetMulticastTTL(255)
	if loopback {
		err = errors.Join(err, p.SetMulticastLoopback(true))
	}
	if err != nil {
		log.Debug("mDNS socket", "interface", i.Name, "err", err)
	}
	return &socket{index: i.Index, name: i.Name, addrs: addrs, conn: c, log: log}, nil
}

func (n *network) read(k *socket) {
	b := make([]byte, 9000)
	for {
		size, from, err := k.conn.ReadFromUDPAddrPort(b)
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			select {
			case <-time.After(100 * time.Millisecond):
				continue
			case <-n.done:
				return
			}
		}
		select {
		case n.packets <- packet{slices.Clone(b[:size]), sender{k, from}}:
		case <-n.done:
			return
		}
	}
}

func (k *socket) send(b []byte) {
	k.sendTo(b, group.AddrPort())
}

func (k *socket) sendTo(b []byte, to netip.AddrPort) {
	if len(b) == 0 {
		return
	}
	if _, err := k.conn.WriteToUDPAddrPort(b, netip.AddrPortFrom(to.Addr().Unmap(), to.Port())); err != nil {
		k.log.Debug("cannot send over mDNS", "interface", k.name, "err", err)
	}
}
