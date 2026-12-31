package discovery

import (
	"context"
	"log/slog"
	"time"

	"github.com/azvyae/goshare/internal/mdns"
	"github.com/azvyae/goshare/internal/nearby"
)

// Windows has an mDNS service, but programs can only register names of the
// computer itself with it and never hear when a device goes away, so GoShare
// speaks mDNS itself, next to it on the same port.

// Run keeps the announcement in place until ctx ends.
func (a *Advertiser) Run(ctx context.Context) error {
	var (
		want     *Announcement
		withdraw = func() {}
		texts    chan []string
		ended    = make(chan error, 1)
		retry    <-chan time.Time
	)
	defer func() { withdraw() }()
	publish := func() {
		withdraw()
		withdraw, retry = func() {}, nil
		if want == nil {
			a.OnError(nil)
			return
		}
		work, stop := context.WithCancel(ctx)
		done := make(chan struct{})
		s := mdns.Service{Instance: nearby.MDNSName(want.ID), Type: nearby.ServiceType, Port: uint16(want.Port), TXT: []string{txt(want.Device)}}
		texts = make(chan []string, 1)
		go func(texts <-chan []string) {
			defer close(done)
			if err := mdns.Advertise(work, a.Log, s, texts); err != nil && work.Err() == nil {
				ended <- err
			}
		}(texts)
		withdraw = func() { stop(); <-done }
		a.OnError(nil)
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case want = <-a.want:
			publish()
		case <-retry:
			publish()
		case err := <-ended:
			a.Log.Warn("cannot announce over mDNS", "err", err)
			a.OnError(err)
			retry = time.After(retryAfter)
		case <-a.repeat:
			if want != nil && texts != nil {
				select {
				case texts <- []string{txt(want.Device)}:
				default:
				}
			}
		}
	}
}

// Browse reports the devices on the network whenever they change, until ctx
// ends.
func Browse(ctx context.Context, log *slog.Logger, onChange func([]Peer)) error {
	return mdns.Browse(ctx, log, nearby.ServiceType, func(found []mdns.Found) {
		var ps []Peer
		for _, f := range found {
			address := f.Addr.Addr().String()
			if isOwnAddress(address) && !IncludeSelf {
				continue
			}
			if p := parsePeer(f.Instance, address, f.Addr.Port(), f.TXT); p != nil {
				ps = append(ps, *p)
			} else {
				log.Debug("not a usable Quick Share device", "name", f.Instance, "address", address)
			}
		}
		onChange(onceEach(ps))
	})
}
