// Package wificard tells which Wi-Fi card is in this computer, and what is
// known about using it for AirDrop on Windows.
//
// AirDrop needs the card to listen and send outside of any network, which
// Windows' own drivers do not let programs do. So something else has to drive
// the card for as long as AirDrop is on, and which cards that works for is a
// short list.
package wificard

import (
	"fmt"
	"strings"
)

// Card is a Wi-Fi card on the PCI bus.
type Card struct {
	Name           string // as Windows shows it
	Vendor, Device string // four hexadecimal digits each, in lower case
	Instance       string // everything Windows knows it by
	Driver         string // version
}

// ID is the short form everyone uses, such as 10ec:c852.
func (c Card) ID() string { return c.Vendor + ":" + c.Device }

// Chance is how likely AirDrop is to work with a card, some day.
type Chance int

const (
	None   Chance = iota // nobody has found a way
	NoWay                // it would take a driver that does not exist yet
	Maybe                // a driver exists, but not tried on Windows
	Proven               // done before, with a real iPhone
)

// cards are the ones someone has written a driver for that runs outside of the
// system (https://github.com/OpenIPC/devourer). The first has shared files with
// an iPhone on Windows, both ways (https://github.com/raph559/winawdl).
var cards = map[string]Chance{
	"10ec:c852": Proven, // RTL8852CE
	"10ec:c821": Maybe,  // RTL8821CE
	"10ec:b822": Maybe,  // RTL8822BE
	"10ec:c822": Maybe,  // RTL8822CE
	"10ec:b852": Maybe,  // RTL8852BE
	"14c3:7961": Maybe,  // MT7921E
	"14c3:0616": Maybe,  // MT7922E
}

// Chance looks the card up.
func (c Card) Chance() Chance {
	if known, ok := cards[c.ID()]; ok {
		return known
	}
	if c.Vendor == "8086" { // Intel
		return NoWay
	}
	return None
}

// parseInstance reads the numbers out of an ID such as
// PCI\VEN_10EC&DEV_C852&SUBSYS_17AA88F1&REV_01\4&2C1F4BD3&0&00E0.
func parseInstance(s string) (vendor, device string, ok bool) {
	rest, ok := strings.CutPrefix(strings.ToLower(s), `pci\ven_`)
	if !ok || len(rest) < 13 || rest[4:9] != "&dev_" {
		return "", "", false
	}
	return rest[:4], rest[9:13], true
}

// Say describes the cards to the person at the computer.
func Say(cards []Card) string {
	const soon = "Not on Windows yet. "
	if len(cards) == 0 {
		return soon + "It would need a built-in Wi-Fi card, and this computer has none"
	}
	best := cards[0]
	for _, c := range cards[1:] {
		if c.Chance() > best.Chance() {
			best = c
		}
	}
	text := soon + fmt.Sprintf("This computer's card, %s (%s), ", best.Name, best.ID())
	switch best.Chance() {
	case Proven:
		return text + "can do it"
	case Maybe:
		return text + "may be able to"
	case NoWay:
		return text + "needs a driver that nobody has written so far"
	}
	return text + "is not one that is known to be able to"
}
