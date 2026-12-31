// Package engine runs sharing: it keeps this computer visible, takes incoming
// transfers, finds other devices and sends to them.
package engine

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"slices"
	"sync"
	"time"

	"github.com/azvyae/goshare/internal/airdrop"
	"github.com/azvyae/goshare/internal/ble"
	"github.com/azvyae/goshare/internal/config"
	"github.com/azvyae/goshare/internal/discovery"
	"github.com/azvyae/goshare/internal/nearby"
)

// VisibleFor is how long "visible for a while" lasts, as on Android.
const VisibleFor = 10 * time.Minute

// Direction of a transfer.
type Direction int

const (
	Receiving Direction = iota
	Sending
)

// Transfer is one transfer, as the user interface shows it.
type Transfer struct {
	ID        int
	Direction Direction
	nearby.Snapshot
}

// Handlers are called from the engine's goroutines, never at the same time for
// the same transfer.
type Handlers struct {
	Transfer func(Transfer)
	Peers    func([]discovery.Peer)
	// Status is called when something that affects being found changes.
	Status func(Status)
}

// Status is how well other devices can find this computer.
type Status struct {
	Visible   bool
	Until     time.Time // when visibility ends by itself; zero for never
	Network   error     // why devices on the network cannot find us
	Bluetooth ble.Status
	AirDrop   airdrop.Status
}

type control interface{ Cancel() }

// question is a transfer that waits for the user.
type question interface {
	control
	Accept()
	Reject()
}

// Engine is the running service.
type Engine struct {
	log   *slog.Logger
	store *config.Store
	on    Handlers

	id     nearby.EndpointID
	board  *nearby.Switchboard
	port   int
	ctx    context.Context
	adv    *discovery.Advertiser
	radio  *ble.Radio
	apple  *airdrop.Service
	listen net.Listener

	mu         sync.Mutex
	nextID     int
	running    map[int]control
	status     Status
	until      *time.Timer
	stopBrowse context.CancelFunc
	peers      [2][]discovery.Peer // over Quick Share, and over AirDrop
	reporting  sync.Mutex          // keeps reports about peers in order
	wg         sync.WaitGroup
}

func New(store *config.Store, log *slog.Logger, on Handlers) *Engine {
	return &Engine{
		log: log, store: store, on: on,
		id: nearby.NewEndpointID(), board: nearby.NewSwitchboard(), running: make(map[int]control),
	}
}

// Start opens the port and goes live. It returns once peers can connect.
func (e *Engine) Start(ctx context.Context) error {
	e.ctx = ctx
	port := e.store.Get().Port
	l, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil && port != 0 {
		e.log.Warn("port is taken, using another", "port", port, "err", err)
		l, err = net.Listen("tcp", ":0")
	}
	if err != nil {
		return err
	}
	e.listen = l
	e.port = l.Addr().(*net.TCPAddr).Port
	e.log.Info("listening", "port", e.port, "endpoint", e.id)

	e.adv = discovery.NewAdvertiser(e.log, func(err error) {
		e.setStatus(func(s *Status) { s.Network = err })
	})
	e.radio = ble.NewRadio(e.log)
	e.radio.OnConn = func(c net.Conn) { e.serve(c, &nearby.Upgrade{Board: e.board, Port: e.port}) }
	e.radio.OnSender = e.adv.Repeat
	e.radio.OnStatus = func(st ble.Status) { e.setStatus(func(s *Status) { s.Bluetooth = st }) }

	e.apple = airdrop.New(airdrop.Config{
		Log:  e.log,
		Name: func() string { return e.store.Get().DeviceName() },
		Dir:  func() string { return e.store.Get().DownloadDir() },
		Serve: func(in *airdrop.Inbound) {
			id := e.newID()
			in.OnUpdate = func(s nearby.Snapshot) { e.tell(Transfer{ID: id, Direction: Receiving, Snapshot: s}) }
			e.run(id, in, in.Run, e.log.With("over", "AirDrop"))
		},
		Busy:     func() bool { return len(e.overAirDrop()) > 0 },
		OnStatus: e.airDropChanged,
		OnPeers: func(found []airdrop.Peer) {
			var ps []discovery.Peer
			for _, p := range found {
				ps = append(ps, discovery.Peer{Device: p.Device, Addr: p.Addr, AirDrop: true})
			}
			e.setPeers(1, ps)
		},
	})

	e.keep("network announcement", e.adv.Run)
	e.keep("bluetooth", e.radio.Run)
	e.keep("AirDrop", e.apple.Run)
	e.wg.Go(e.acceptLoop)
	context.AfterFunc(ctx, func() { l.Close() })

	e.setStatus(func(s *Status) { s.Visible = e.store.Get().Visibility == config.Visible })
	e.publish()
	return nil
}

// Wait returns once everything has stopped after the context ended.
func (e *Engine) Wait() { e.wg.Wait() }

// keep restarts a part that stops by itself, such as when the system bus goes
// away during an upgrade.
func (e *Engine) keep(name string, run func(context.Context) error) {
	e.wg.Go(func() {
		for e.ctx.Err() == nil {
			err := run(e.ctx)
			if e.ctx.Err() != nil {
				return
			}
			e.log.Warn("restarting", "part", name, "err", err)
			select {
			case <-time.After(5 * time.Second):
			case <-e.ctx.Done():
				return
			}
			go e.publish()
		}
	})
}

func (e *Engine) setStatus(change func(*Status)) {
	e.mu.Lock()
	old := e.status
	change(&e.status)
	now := e.status
	e.mu.Unlock()
	if now != old {
		e.on.Status(now)
	}
}

func (e *Engine) self() nearby.Device {
	return nearby.Device{Name: e.store.Get().DeviceName(), Type: nearby.DeviceLaptop}
}

// publish shows or hides this computer, over the network and Bluetooth.
func (e *Engine) publish() {
	e.mu.Lock()
	visible := e.status.Visible
	e.mu.Unlock()
	if !visible {
		e.adv.Set(e.ctx, nil)
		e.radio.SetReceiver(nil)
		return
	}
	d := e.self()
	e.adv.Set(e.ctx, &discovery.Announcement{ID: e.id, Device: d, Port: e.port})
	e.radio.SetReceiver(&ble.Receiver{ID: e.id, Device: d})
}

// SetVisible shows or hides this computer until told otherwise.
func (e *Engine) SetVisible(on bool) error {
	v := config.Hidden
	if on {
		v = config.Visible
	}
	err := e.store.Update(func(s *config.Settings) { s.Visibility = v })
	e.show(on, 0)
	return err
}

// SetVisibleForAWhile shows this computer for ten minutes, then hides it.
func (e *Engine) SetVisibleForAWhile() error {
	err := e.store.Update(func(s *config.Settings) { s.Visibility = config.Hidden })
	e.show(true, VisibleFor)
	return err
}

func (e *Engine) show(on bool, d time.Duration) {
	e.mu.Lock()
	if e.until != nil {
		e.until.Stop()
		e.until = nil
	}
	var end time.Time
	if d > 0 {
		end = time.Now().Add(d)
		e.until = time.AfterFunc(d, func() { e.show(false, 0) })
	}
	e.mu.Unlock()
	e.setStatus(func(s *Status) { s.Visible, s.Until = on, end })
	e.publish()
}

// Rename announces this computer under its new name.
func (e *Engine) Rename(name string) error {
	err := e.store.Update(func(s *config.Settings) { s.Name = name })
	e.publish()
	return err
}

func (e *Engine) acceptLoop() {
	for {
		c, err := e.listen.Accept()
		if err != nil {
			if e.ctx.Err() != nil {
				return
			}
			e.log.Warn("accepting a connection", "err", err)
			time.Sleep(time.Second)
			continue
		}
		go e.serve(c, nil)
	}
}

// serve handles a connection a peer opened, from the network or Bluetooth.
func (e *Engine) serve(c net.Conn, up *nearby.Upgrade) {
	log := e.log.With("from", c.RemoteAddr().String())
	req, err := e.board.Route(c)
	if err != nil {
		log.Debug("connection dropped", "err", err)
		c.Close()
		return
	}
	if req == nil {
		return // it belongs to a transfer that moved here from Bluetooth
	}
	e.mu.Lock()
	visible := e.status.Visible
	e.mu.Unlock()
	if !visible {
		// It remembers us from before we were hidden.
		log.Info("connection refused while hidden")
		c.Close()
		return
	}
	id := e.newID()
	in := nearby.NewInbound(c, req, nearby.InboundConfig{
		Dir:      func() string { return e.store.Get().DownloadDir() },
		OnUpdate: func(s nearby.Snapshot) { e.tell(Transfer{ID: id, Direction: Receiving, Snapshot: s}) },
		Log:      log,
		Upgrade:  up,
	})
	e.run(id, in, in.Run, log)
}

// tell reports a transfer to the app, and keeps in the log how it ended.
func (e *Engine) tell(t Transfer) {
	if t.State.Over() {
		way := "receiving"
		if t.Direction == Sending {
			way = "sending"
		}
		e.log.Info("transfer over", "way", way, "result", t.State.String(), "items", len(t.Items), "bytes", t.Done, "of", t.Total)
	}
	e.on.Transfer(t)
}

func (e *Engine) newID() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.nextID++
	return e.nextID
}

func (e *Engine) run(id int, c control, run func(context.Context) error, log *slog.Logger) {
	e.mu.Lock()
	e.running[id] = c
	e.mu.Unlock()
	e.wg.Add(1)
	defer e.wg.Done()
	err := run(e.ctx)
	e.mu.Lock()
	delete(e.running, id)
	e.mu.Unlock()
	if err != nil {
		log.Warn("transfer ended", "err", err)
	}
}

// Send starts sending to a peer and returns the transfer's ID.
func (e *Engine) Send(p discovery.Peer, payload nearby.Payload) int {
	id := e.newID()
	log := e.log.With("to", p.Addr)
	if p.AirDrop {
		out, err := airdrop.NewOutbound(p.Addr, p.Device, payload, e.self(), log)
		if err != nil {
			go e.tell(Transfer{ID: id, Direction: Sending, Snapshot: nearby.Snapshot{State: nearby.Failed, Peer: p.Device, Err: err}})
			return id
		}
		out.OnUpdate = func(s nearby.Snapshot) { e.tell(Transfer{ID: id, Direction: Sending, Snapshot: s}) }
		e.mu.Lock()
		e.running[id] = out // from now on, for the beacon
		e.mu.Unlock()
		e.beacon()
		go func() {
			e.run(id, out, out.Run, log)
			e.beacon()
		}()
		return id
	}
	out := nearby.NewOutbound(p.Addr, p.Device, payload, nearby.OutboundConfig{
		Self: e.self(), ID: e.id, Log: log,
		OnUpdate: func(s nearby.Snapshot) { e.tell(Transfer{ID: id, Direction: Sending, Snapshot: s}) },
	})
	go e.run(id, out, out.Run, log)
	return id
}

func (e *Engine) find(id int) control {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.running[id]
}

// Accept, Reject and Cancel do nothing for a transfer that is already over.
func (e *Engine) Accept(id int) {
	if in, ok := e.find(id).(question); ok {
		in.Accept()
	}
}

func (e *Engine) Reject(id int) {
	if in, ok := e.find(id).(question); ok {
		in.Reject()
	}
}

func (e *Engine) Cancel(id int) {
	if c := e.find(id); c != nil {
		c.Cancel()
	}
}

// Busy reports whether a transfer is under way.
func (e *Engine) Busy() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.running) > 0
}

// SetAirDrop turns sharing with Apple devices on or off. It borrows the Wi-Fi
// card, so it is never on by itself. The status tells how it goes.
func (e *Engine) SetAirDrop(on bool) { e.apple.Set(on) }

// CheckAirDrop looks again whether AirDrop can be used here.
func (e *Engine) CheckAirDrop() { e.apple.Check() }

func (e *Engine) airDropChanged(s airdrop.Status) {
	e.setStatus(func(st *Status) { st.AirDrop = s })
	if s.State == airdrop.Stopping {
		for _, c := range e.overAirDrop() {
			c.Cancel()
		}
	}
	e.beacon()
}

// overAirDrop is the transfers with Apple devices.
func (e *Engine) overAirDrop() []control {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []control
	for _, c := range e.running {
		switch c.(type) {
		case *airdrop.Inbound, *airdrop.Outbound:
			out = append(out, c)
		}
	}
	return out
}

// beacon keeps Apple devices awake for as long as we need one: while looking
// for them, and until everything is sent.
func (e *Engine) beacon() {
	e.mu.Lock()
	wanted := e.stopBrowse != nil
	for _, c := range e.running {
		if _, ok := c.(*airdrop.Outbound); ok {
			wanted = true
		}
	}
	wanted = wanted && e.status.AirDrop.State == airdrop.On
	e.mu.Unlock()
	e.radio.SetApple(wanted)
}

// setPeers replaces the devices found one way and reports all of them.
func (e *Engine) setPeers(way int, ps []discovery.Peer) {
	e.reporting.Lock()
	defer e.reporting.Unlock()
	e.mu.Lock()
	e.peers[way] = ps
	all := slices.Concat(e.peers[0], e.peers[1])
	looking := e.stopBrowse != nil
	e.mu.Unlock()
	if looking {
		e.on.Peers(all)
	}
}

// Look starts or stops looking for devices to send to.
func (e *Engine) Look(on bool) {
	e.apple.Look(on)
	defer e.beacon()
	e.mu.Lock()
	defer e.mu.Unlock()
	if on == (e.stopBrowse != nil) {
		return
	}
	e.radio.SetSending(on)
	e.peers = [2][]discovery.Peer{}
	if !on {
		e.stopBrowse()
		e.stopBrowse = nil
		return
	}
	ctx, stop := context.WithCancel(e.ctx)
	e.stopBrowse = stop
	e.wg.Go(func() {
		for ctx.Err() == nil {
			err := discovery.Browse(ctx, e.log, func(p []discovery.Peer) {
				if ctx.Err() == nil {
					e.setPeers(0, p)
				}
			})
			if ctx.Err() != nil {
				return
			}
			e.log.Warn("looking for devices", "err", err)
			select {
			case <-time.After(3 * time.Second):
			case <-ctx.Done():
			}
		}
	})
}
