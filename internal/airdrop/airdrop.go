// Package airdrop shares with iPhones, iPads and Macs over AirDrop: files and
// links, both ways, with devices that are visible to everyone.
//
// The protocol follows the specification that Owly's authors wrote down from
// what Apple devices do (docs/SPEC.md in https://github.com/t4t5/owly). On
// Linux, Owly's system service also runs the radio, see owly_linux.go.
package airdrop

import (
	"log/slog"
	"time"

	"github.com/azvyae/goshare/internal/nearby"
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
