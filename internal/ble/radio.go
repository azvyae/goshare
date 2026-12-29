package ble

import (
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/azvyae/goshare/internal/nearby"
)

const (
	// Listening for phones takes the radio away from other devices: while a
	// scan runs, a sleeping keyboard or mouse cannot reconnect. So it is a
	// short look now and then, never a scan that stays on.
	scanFor   = 3 * time.Second
	scanEvery = 15 * time.Second
	// heardAgain is how long a phone's beacon counts as the same one.
	heardAgain = 10 * time.Second

	retryAfter = 10 * time.Second
)

// Receiver is what phones see of us over Bluetooth.
type Receiver struct {
	ID     nearby.EndpointID
	Device nearby.Device
}

// Status is what the user may need to know about Bluetooth.
type Status int

const (
	StatusUnknown Status = iota
	StatusMissing        // no adapter
	StatusOff
	StatusOn
)

// Radio runs everything Bluetooth. All of it is optional: without Bluetooth
// phones on the same network still find us.
type Radio struct {
	Log *slog.Logger
	// OnConn gets connections from phones that reached us over Bluetooth.
	OnConn func(net.Conn)
	// OnSender is called when a phone nearby starts looking for devices.
	OnSender func()
	OnStatus func(Status)

	mu       sync.Mutex
	receiver *Receiver
	sending  bool
	apple    bool
	full     []byte // advertisement being served

	wake  chan struct{}
	weave *weaveServer
	system
}

func NewRadio(log *slog.Logger) *Radio {
	return &Radio{Log: log, wake: make(chan struct{}, 1)}
}

// SetReceiver makes us visible to phones, or hides us when r is nil.
func (r *Radio) SetReceiver(rc *Receiver) {
	r.mu.Lock()
	r.receiver = rc
	r.mu.Unlock()
	r.poke()
}

// SetSending turns the beacon on that makes phones show themselves.
func (r *Radio) SetSending(on bool) {
	r.mu.Lock()
	r.sending = on
	r.mu.Unlock()
	r.poke()
}

// SetApple turns the beacon on that wakes AirDrop on iPhones, iPads and Macs.
// Without it they do not answer.
func (r *Radio) SetApple(on bool) {
	r.mu.Lock()
	changed := r.apple != on
	r.apple = on
	r.mu.Unlock()
	if changed {
		r.poke()
	}
}

func (r *Radio) poke() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}
