// Package discovery finds Quick Share devices on the local network and makes
// this computer findable, through the system's Avahi daemon.
//
// Avahi already owns mDNS on the machine: it answers on every network, follows
// Wi-Fi changes and says goodbye properly. A second responder inside this app
// would compete with it for the same port.
package discovery

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/netip"
	"sort"
	"strings"
	"time"

	"github.com/azvyae/goshare/internal/nearby"
	"github.com/godbus/dbus/v5"
)

const (
	avahi       = "org.freedesktop.Avahi"
	avahiServer = avahi + ".Server"
	avahiGroup  = avahi + ".EntryGroup"

	anyInterface = int32(-1)
	anyProtocol  = int32(-1)
	ipv4         = int32(0)

	resultLocal = uint32(8) // published by this machine

	retryAfter = 5 * time.Second
)

// IncludeSelf also lists devices on this computer, for tests.
var IncludeSelf bool

// ErrNoAvahi means neither finding nor being found can work over Wi-Fi.
var ErrNoAvahi = errors.New("the Avahi service is not running")

// connect opens a bus connection of our own, with signals in order.
func connect(signals chan *dbus.Signal, rules ...[]dbus.MatchOption) (*dbus.Conn, error) {
	conn, err := dbus.ConnectSystemBus(dbus.WithSignalHandler(dbus.NewSequentialSignalHandler()))
	if err != nil {
		return nil, err
	}
	for _, r := range rules {
		if err := conn.AddMatchSignal(r...); err != nil {
			conn.Close()
			return nil, err
		}
	}
	conn.Signal(signals)
	return conn, nil
}

var avahiRestarts = []dbus.MatchOption{
	dbus.WithMatchInterface("org.freedesktop.DBus"),
	dbus.WithMatchMember("NameOwnerChanged"),
	dbus.WithMatchArg(0, avahi),
}

// Announcement is what other devices see of us.
type Announcement struct {
	ID     nearby.EndpointID
	Device nearby.Device
	Port   int
}

// Advertiser publishes this computer.
type Advertiser struct {
	Log *slog.Logger
	// OnError reports a problem with publishing, or nil once it works.
	OnError func(error)

	want   chan *Announcement
	repeat chan struct{}
}

func NewAdvertiser(log *slog.Logger, onError func(error)) *Advertiser {
	return &Advertiser{Log: log, OnError: onError, want: make(chan *Announcement), repeat: make(chan struct{}, 1)}
}

// Set changes what is announced; nil hides this computer.
func (a *Advertiser) Set(ctx context.Context, an *Announcement) {
	select {
	case a.want <- an:
	case <-ctx.Done():
	}
}

// Repeat announces again right away. A phone that just started looking may
// have missed the announcement from when we became visible.
func (a *Advertiser) Repeat() {
	select {
	case a.repeat <- struct{}{}:
	default:
	}
}

// Run keeps the announcement in place until ctx ends.
func (a *Advertiser) Run(ctx context.Context) error {
	signals := make(chan *dbus.Signal, 16)
	conn, err := connect(signals, avahiRestarts)
	if err != nil {
		return err
	}
	defer conn.Close()

	var (
		want  *Announcement
		group dbus.BusObject
		retry <-chan time.Time
	)
	withdraw := func() {
		if group != nil {
			group.Call(avahiGroup+".Free", 0)
			group = nil
		}
	}
	defer withdraw()
	publish := func() {
		withdraw()
		retry = nil
		if want == nil {
			a.OnError(nil)
			return
		}
		g, err := a.publish(ctx, conn, want)
		if err != nil {
			a.Log.Warn("cannot announce over mDNS", "err", err)
			retry = time.After(retryAfter)
		}
		group = g
		a.OnError(err)
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case want = <-a.want:
			publish()
		case <-retry:
			publish()
		case <-a.repeat:
			if group == nil || want == nil {
				continue
			}
			// A changed record is announced at once, and the salt in ours
			// changes every time.
			err := group.CallWithContext(ctx, avahiGroup+".UpdateServiceTxt", 0, anyInterface, anyProtocol, uint32(0),
				nearby.MDNSName(want.ID), nearby.ServiceType, "", txt(want.Device)).Err
			if err != nil {
				publish()
			}
		case s := <-signals:
			if s == nil {
				return errors.New("lost the system bus")
			}
			if len(s.Body) == 3 && s.Body[2] != "" && want != nil { // Avahi is back
				group = nil
				publish()
			}
		}
	}
}

func txt(d nearby.Device) [][]byte {
	return [][]byte{[]byte("n=" + nearby.EncodeTXT(nearby.EncodeEndpointInfo(d)))}
}

func (a *Advertiser) publish(ctx context.Context, conn *dbus.Conn, an *Announcement) (dbus.BusObject, error) {
	var path dbus.ObjectPath
	if err := conn.Object(avahi, "/").CallWithContext(ctx, avahiServer+".EntryGroupNew", 0).Store(&path); err != nil {
		return nil, avahiError(err)
	}
	g := conn.Object(avahi, path)
	err := g.CallWithContext(ctx, avahiGroup+".AddService", 0, anyInterface, anyProtocol, uint32(0),
		nearby.MDNSName(an.ID), nearby.ServiceType, "", "", uint16(an.Port), txt(an.Device)).Err
	if err == nil {
		err = g.CallWithContext(ctx, avahiGroup+".Commit", 0).Err
	}
	if err != nil {
		g.Call(avahiGroup+".Free", 0)
		return nil, avahiError(err)
	}
	return g, nil
}

func avahiError(err error) error {
	var e dbus.Error
	if errors.As(err, &e) && (e.Name == "org.freedesktop.DBus.Error.ServiceUnknown" || e.Name == "org.freedesktop.DBus.Error.NameHasNoOwner" ||
		strings.HasPrefix(e.Name, "org.freedesktop.systemd1.")) {
		return ErrNoAvahi
	}
	return err
}

// Peer is a device we can send to.
type Peer struct {
	ID     nearby.EndpointID
	Device nearby.Device
	Addr   string // host:port
	// AirDrop is for Apple devices, which speak that instead of Quick Share.
	AirDrop bool
}

// Browse reports the devices on the network whenever they change, until ctx
// ends.
func Browse(ctx context.Context, log *slog.Logger, onChange func([]Peer)) error {
	signals := make(chan *dbus.Signal, 64)
	conn, err := connect(signals,
		[]dbus.MatchOption{dbus.WithMatchSender(avahi), dbus.WithMatchInterface(avahi + ".ServiceBrowser")},
		[]dbus.MatchOption{dbus.WithMatchSender(avahi), dbus.WithMatchInterface(avahi + ".ServiceResolver")},
		avahiRestarts,
	)
	if err != nil {
		return err
	}
	defer conn.Close() // Avahi frees our browser and resolvers with it

	b := &browser{conn: conn, log: log, found: make(map[itemKey]*item)}
	start := func() error {
		b.found = make(map[itemKey]*item)
		return avahiError(conn.Object(avahi, "/").CallWithContext(ctx, avahiServer+".ServiceBrowserNew", 0,
			anyInterface, anyProtocol, nearby.ServiceType, "", uint32(0)).Err)
	}
	if err := start(); err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case s := <-signals:
			if s == nil {
				return errors.New("lost the system bus")
			}
			if s.Name == "org.freedesktop.DBus.NameOwnerChanged" {
				if len(s.Body) == 3 && s.Body[2] != "" {
					if err := start(); err != nil {
						return err
					}
					onChange(nil)
				}
				continue
			}
			if b.handle(ctx, s) {
				onChange(b.peers())
			}
		}
	}
}

type itemKey struct {
	iface, proto int32
	name         string
}

type item struct {
	resolver dbus.ObjectPath
	peer     *Peer
	seen     int // order of appearance, so the newest wins
}

type browser struct {
	conn  *dbus.Conn
	log   *slog.Logger
	found map[itemKey]*item
	count int
}

// handle takes in one signal and reports whether the peers changed.
func (b *browser) handle(ctx context.Context, s *dbus.Signal) bool {
	switch s.Name {
	case avahi + ".ServiceBrowser.ItemNew":
		var (
			k            itemKey
			kind, domain string
			flags        uint32
			resolver     dbus.ObjectPath
		)
		if dbus.Store(s.Body, &k.iface, &k.proto, &k.name, &kind, &domain, &flags) != nil || flags&resultLocal != 0 && !IncludeSelf {
			return false
		}
		// Addresses are always IPv4: a link-local IPv6 one is no use without
		// knowing the interface, and every Quick Share device has IPv4.
		err := b.conn.Object(avahi, "/").CallWithContext(ctx, avahiServer+".ServiceResolverNew", 0,
			k.iface, k.proto, k.name, kind, domain, ipv4, uint32(0)).Store(&resolver)
		if err != nil {
			b.log.Debug("cannot resolve", "name", k.name, "err", err)
			return false
		}
		b.found[k] = &item{resolver: resolver}

	case avahi + ".ServiceBrowser.ItemRemove":
		var k itemKey
		if len(s.Body) < 3 || dbus.Store(s.Body[:3], &k.iface, &k.proto, &k.name) != nil {
			return false
		}
		it := b.found[k]
		if it == nil {
			return false
		}
		delete(b.found, k)
		b.conn.Object(avahi, it.resolver).Go(avahi+".ServiceResolver.Free", dbus.FlagNoReplyExpected, nil)
		return it.peer != nil

	case avahi + ".ServiceResolver.Found":
		var (
			k                           itemKey
			kind, domain, host, address string
			aproto                      int32
			port                        uint16
			records                     [][]byte
			flags                       uint32
		)
		if dbus.Store(s.Body, &k.iface, &k.proto, &k.name, &kind, &domain, &host, &aproto, &address, &port, &records, &flags) != nil {
			return false
		}
		it := b.found[k]
		if it == nil || isOwnAddress(address) && !IncludeSelf {
			return false
		}
		p := parsePeer(k.name, address, port, records)
		if p == nil {
			b.log.Debug("not a usable Quick Share device", "name", k.name, "address", address)
			return false
		}
		b.count++
		changed := it.peer == nil || *it.peer != *p
		it.peer, it.seen = p, b.count
		return changed
	}
	return false
}

func parsePeer(name, address string, port uint16, records [][]byte) *Peer {
	id, ok := nearby.ParseMDNSName(name)
	addr, err := netip.ParseAddr(address)
	if !ok || err != nil || port == 0 {
		return nil
	}
	for _, r := range records {
		n, ok := strings.CutPrefix(string(r), "n=")
		if !ok {
			continue
		}
		d, err := nearby.DecodeTXT(n)
		if err != nil {
			return nil
		}
		return &Peer{ID: id, Device: d, Addr: netip.AddrPortFrom(addr, port).String()}
	}
	return nil
}

// peers lists each device once. A device shows up per network and protocol,
// and a phone that changed its ID stays around under the old one for a while.
func (b *browser) peers() []Peer {
	items := make([]*item, 0, len(b.found))
	for _, it := range b.found {
		if it.peer != nil {
			items = append(items, it)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].seen > items[j].seen })
	ids, addrs := make(map[nearby.EndpointID]bool), make(map[string]bool)
	var out []Peer
	for _, it := range items {
		if ids[it.peer.ID] || addrs[it.peer.Addr] {
			continue
		}
		ids[it.peer.ID], addrs[it.peer.Addr] = true, true
		out = append(out, *it.peer)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i].Device.DisplayName(), out[j].Device.DisplayName()
		if a != b {
			return a < b
		}
		return out[i].Addr < out[j].Addr
	})
	return out
}

func isOwnAddress(address string) bool {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.String() == address {
			return true
		}
	}
	return false
}
