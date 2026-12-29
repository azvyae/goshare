// Package airdrop shares with iPhones, iPads and Macs over AirDrop: files and
// links, both ways, with devices that are visible to everyone.
//
// The protocol follows the specification that Owly's authors wrote down from
// what Apple devices do (docs/SPEC.md in https://github.com/t4t5/owly). Owly's
// system service also runs the radio, see owly.go.
package airdrop

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/azvyae/goshare/internal/nearby"
	"github.com/godbus/dbus/v5"
)

const (
	// onFor is how long AirDrop stays on where it takes Wi-Fi away. An iPhone
	// is visible to everyone for as long.
	onFor = 10 * time.Minute
	// leaseLimit gives Wi-Fi back even if this program hangs.
	leaseLimit = time.Hour

	lookEvery = 500 * time.Millisecond
	knockTime = 5 * time.Second
	// goneAfter is how long a device stays on the list without being heard.
	// iPhones are quiet for seconds at a time.
	goneAfter = 15 * time.Second
	maxPeers  = 32
)

// State is whether Apple devices can be reached.
type State int

const (
	Unknown     State = iota
	Missing           // Owly is not installed
	Unsupported       // not with this Wi-Fi card
	Off
	Starting
	On
	Stopping
)

// Status is what the user may need to know.
type Status struct {
	State State
	// PausesWiFi is for cards that cannot do Wi-Fi and AirDrop at once.
	PausesWiFi bool
	Until      time.Time // when it ends by itself; zero for never
	Problem    string    // why it does not work, or stopped
}

// Peer is an Apple device we can send to.
type Peer struct {
	Device nearby.Device
	Addr   string
}

// Config is what AirDrop needs from the rest of the app.
type Config struct {
	Log  *slog.Logger
	Name func() string // of this computer
	Dir  func() string // the download folder
	// Serve runs a transfer that comes in, until it is over.
	Serve func(*Inbound)
	// Busy reports whether a transfer is under way, which keeps AirDrop on.
	Busy     func() bool
	OnStatus func(Status)
	OnPeers  func([]Peer)
}

// Service turns AirDrop on and off.
type Service struct {
	cfg Config

	mu      sync.Mutex
	wanted  bool
	looking bool
	looks   int // how many times someone started looking
	status  Status

	wake  chan struct{} // wanted changed
	check chan struct{}
}

func New(cfg Config) *Service {
	return &Service{cfg: cfg, wake: make(chan struct{}, 1), check: make(chan struct{}, 1)}
}

// Set turns AirDrop on or off. OnStatus tells how that goes.
func (s *Service) Set(on bool) {
	s.mu.Lock()
	s.wanted = on
	s.mu.Unlock()
	offer(s.wake, struct{}{})
}

// Look starts or stops looking for devices to send to, while AirDrop is on.
func (s *Service) Look(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if on && !s.looking {
		s.looks++
	}
	s.looking = on
}

// Check looks again whether Owly is installed.
func (s *Service) Check() { offer(s.check, struct{}{}) }

func (s *Service) isWanted() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.wanted
}

func (s *Service) isLooking() (on bool, looks int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.looking, s.looks
}

func (s *Service) setStatus(change func(*Status)) {
	s.mu.Lock()
	old := s.status
	change(&s.status)
	now := s.status
	s.mu.Unlock()
	if now != old {
		s.cfg.OnStatus(now)
	}
}

// Run does the work until ctx ends.
func (s *Service) Run(ctx context.Context) error {
	conn, err := dbus.ConnectSystemBus(dbus.WithSignalHandler(dbus.NewSequentialSignalHandler()))
	if err != nil {
		return err
	}
	defer conn.Close() // owlyd takes the Wi-Fi card back with it
	signals := make(chan *dbus.Signal, 16)
	for _, m := range [][]dbus.MatchOption{
		{dbus.WithMatchSender(owly), dbus.WithMatchInterface(owlyRadio), dbus.WithMatchMember("StateChanged")},
		{dbus.WithMatchInterface(busName), dbus.WithMatchMember("NameOwnerChanged"), dbus.WithMatchArg(0, owly)},
		{dbus.WithMatchInterface(busName), dbus.WithMatchMember("ActivatableServicesChanged")},
	} {
		if err := conn.AddMatchSignal(m...); err != nil {
			return err
		}
	}
	conn.Signal(signals)
	o := owlyClient{conn}

	s.look(ctx, o)
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-s.check:
			s.look(ctx, o)
		case <-s.wake:
			if !s.isWanted() {
				continue
			}
			problem := s.session(ctx, o, signals)
			s.mu.Lock()
			s.wanted = false
			s.mu.Unlock()
			if problem != nil {
				s.cfg.Log.Warn("AirDrop stopped", "err", problem)
			}
			s.setStatus(func(st *Status) {
				if st.State >= Off {
					st.State, st.Until = Off, time.Time{}
				}
				st.Problem = ""
				if problem != nil {
					st.Problem = problem.Error()
				}
			})
		case sig := <-signals:
			if sig == nil {
				return errors.New("lost the system bus")
			}
			if sig.Name == busName+".ActivatableServicesChanged" {
				s.look(ctx, o)
			}
		}
	}
}

// look finds out whether AirDrop can be turned on at all.
func (s *Service) look(ctx context.Context, o owlyClient) {
	if !o.installed(ctx) {
		s.setStatus(func(st *Status) { *st = Status{State: Missing} })
		return
	}
	s.mu.Lock()
	known := s.status.State >= Off
	s.mu.Unlock()
	if known {
		return
	}
	r, err := o.probe(ctx)
	if err != nil {
		s.cfg.Log.Warn("cannot ask Owly about the Wi-Fi card", "err", err)
		s.setStatus(func(st *Status) { *st = Status{State: Unsupported, Problem: err.Error()} })
		return
	}
	say, forGood := r.obstacle()
	if forGood {
		s.setStatus(func(st *Status) { *st = Status{State: Unsupported, Problem: say} })
		return
	}
	s.cfg.Log.Info("AirDrop is available", "mode", r.Mode, "channel", r.Channel, "issues", r.Issues)
	s.setStatus(func(st *Status) { *st = Status{State: Off, PausesWiFi: r.pausesWiFi()} })
}

// session is one time of being on, from borrowing the Wi-Fi card to giving it
// back. It returns why it ended, or nil when that was the plan.
func (s *Service) session(ctx context.Context, o owlyClient, signals <-chan *dbus.Signal) error {
	s.setStatus(func(st *Status) { st.State, st.Problem = Starting, "" })
	r, err := o.probe(ctx) // it depends on whether Wi-Fi is connected right now
	if err != nil {
		return err
	}
	if say, _ := r.obstacle(); say != "" {
		return errors.New(say)
	}
	pauses, limit := r.pausesWiFi(), time.Duration(0)
	var before []wifiConnection
	if pauses {
		limit, before = leaseLimit, activeWiFi(o.conn)
	}
	srv, err := newServer(s.cfg)
	if err != nil {
		return err
	}
	lease, link, err := o.acquire(ctx, limit)
	if err != nil {
		return err
	}
	s.cfg.Log.Info("AirDrop is on", "mode", r.Mode, "interface", link.Name, "address", link.Addr)
	lost := false
	defer func() {
		if !lost {
			if err := o.release(lease); err != nil {
				s.cfg.Log.Warn("giving the Wi-Fi card back", "err", err)
			}
		}
		if err := restoreWiFi(o.conn, before); err != nil {
			s.cfg.Log.Warn("bringing Wi-Fi back", "err", err)
		}
	}()

	work, stop := context.WithCancel(ctx)
	var wg sync.WaitGroup
	defer func() {
		s.setStatus(func(st *Status) { st.State, st.Until = Stopping, time.Time{} })
		stop()
		wg.Wait()
	}()
	listener, err := listen(work, link)
	if err != nil {
		return err
	}
	wg.Go(func() { srv.run(work, listener) })
	port, err := multicast(work, link)
	if err != nil {
		return err
	}
	wg.Go(func() { announce(work, port, announcement{link, receivePort}, s.cfg.Log) })
	wg.Go(func() { s.browse(work, o, link) })

	var until time.Time
	var timer <-chan time.Time
	if pauses {
		until, timer = time.Now().Add(onFor), time.After(onFor)
	}
	s.setStatus(func(st *Status) { *st = Status{State: On, PausesWiFi: pauses, Until: until} })
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-s.wake:
			if !s.isWanted() {
				return nil
			}
		case <-timer:
			if !s.cfg.Busy() {
				return nil
			}
			timer = time.After(5 * time.Second)
		case sig := <-signals:
			if sig == nil {
				lost = true
				return errors.New("lost the system bus")
			}
			switch {
			case sig.Name == owlyRadio+".StateChanged":
				var (
					id            uint64
					state, reason string
				)
				if dbus.Store(sig.Body, &id, &state, &reason) == nil && id == lease && state == "idle" {
					lost = true
					return errors.New("the Wi-Fi card stopped doing AirDrop: " + strings.TrimPrefix(reason, "lost: "))
				}
			case sig.Name == busName+".NameOwnerChanged" && len(sig.Body) == 3 && sig.Body[2] == "":
				lost = true
				return errors.New("Owly's radio service stopped")
			}
		}
	}
}

// listen opens our port on the link, whose address can take a moment.
func listen(ctx context.Context, l Link) (net.Listener, error) {
	addr := netip.AddrPortFrom(l.Addr.WithZone(l.zone()), receivePort).String()
	var err error
	for range 10 {
		var lc net.ListenConfig
		var ln net.Listener
		if ln, err = lc.Listen(ctx, "tcp6", addr); err == nil {
			return ln, nil
		}
		if !sleep(ctx, 200*time.Millisecond) {
			break
		}
	}
	return nil, err
}

// sighting is a device the radio hears.
type sighting struct {
	peer  *Peer // once it has answered
	heard time.Time
	busy  bool
}

// browse finds devices by asking each one the radio hears for its name. Their
// announcements do not make it through to here. An iPhone only answers once our
// Bluetooth beacon has woken it, so it is asked again and again.
func (s *Service) browse(ctx context.Context, o owlyClient, link Link) {
	var (
		mu     sync.Mutex
		seen   = make(map[string]*sighting)
		shown  []Peer
		look   int
		knocks sync.WaitGroup
	)
	defer knocks.Wait()
	defer s.cfg.OnPeers(nil)
	for ; ; sleep(ctx, lookEvery) {
		if ctx.Err() != nil {
			return
		}
		on, looks := s.isLooking()
		if !on || looks != look { // whoever looks starts with an empty list
			look, shown = looks, nil
			mu.Lock()
			clear(seen)
			mu.Unlock()
		}
		if !on {
			continue
		}
		if macs, err := o.peers(ctx); err != nil {
			s.cfg.Log.Debug("cannot ask which Apple devices are near", "err", err)
		} else {
			mu.Lock()
			now := time.Now()
			for _, mac := range macs[:min(len(macs), maxPeers)] {
				key := string(mac)
				it := seen[key]
				if it == nil {
					it = &sighting{}
					seen[key] = it
				}
				it.heard = now
				if it.peer != nil || it.busy {
					continue
				}
				it.busy = true
				knocks.Go(func() {
					ctx, stop := context.WithTimeout(ctx, knockTime)
					defer stop()
					addr := link.peerAddr(mac)
					who, err := discover(ctx, addr)
					mu.Lock()
					defer mu.Unlock()
					it.busy = false
					if err != nil {
						s.cfg.Log.Debug("an Apple device does not answer", "address", mac.String(), "err", err)
						return
					}
					it.peer = &Peer{Device: who, Addr: addr.String()}
				})
			}
			maps.DeleteFunc(seen, func(_ string, it *sighting) bool { return now.Sub(it.heard) > goneAfter })
			mu.Unlock()
		}
		mu.Lock()
		list := listed(seen)
		mu.Unlock()
		if !slices.Equal(list, shown) {
			shown = list
			s.cfg.OnPeers(slices.Clone(list))
		}
	}
}

// listed is who can be sent to. Apple devices change their address now and
// then, so of two with one name the one heard last counts.
func listed(seen map[string]*sighting) []Peer {
	latest := make(map[string]*sighting)
	for _, it := range seen {
		if it.peer == nil {
			continue
		}
		if old := latest[it.peer.Device.Name]; old == nil || it.heard.After(old.heard) {
			latest[it.peer.Device.Name] = it
		}
	}
	var out []Peer
	for _, name := range slices.Sorted(maps.Keys(latest)) {
		out = append(out, *latest[name].peer)
	}
	return out
}
