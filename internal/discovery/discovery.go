// Package discovery finds Quick Share devices on the local network and makes
// this computer findable.
package discovery

import (
	"context"
	"log/slog"
	"net"
	"net/netip"
	"sort"
	"strings"
	"time"

	"github.com/azvyae/goshare/internal/nearby"
)

const retryAfter = 5 * time.Second

// IncludeSelf also lists devices on this computer, for tests.
var IncludeSelf bool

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

// txt is the one TXT record of a device. The salt in it is new every time.
func txt(d nearby.Device) string {
	return "n=" + nearby.EncodeTXT(nearby.EncodeEndpointInfo(d))
}

// Peer is a device we can send to.
type Peer struct {
	ID     nearby.EndpointID
	Device nearby.Device
	Addr   string // host:port
	// AirDrop is for Apple devices, which speak that instead of Quick Share.
	AirDrop bool
}

func parsePeer(name, address string, port uint16, records []string) *Peer {
	id, ok := nearby.ParseMDNSName(name)
	addr, err := netip.ParseAddr(address)
	if !ok || err != nil || port == 0 {
		return nil
	}
	for _, r := range records {
		n, ok := strings.CutPrefix(r, "n=")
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

// onceEach sorts devices by name and lists each once. A device shows up per
// network and protocol, and a phone that changed its ID stays around under the
// old one for a while, so the newest have to come first.
func onceEach(found []Peer) []Peer {
	ids, addrs := make(map[nearby.EndpointID]bool), make(map[string]bool)
	var out []Peer
	for _, p := range found {
		if ids[p.ID] || addrs[p.Addr] {
			continue
		}
		ids[p.ID], addrs[p.Addr] = true, true
		out = append(out, p)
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
