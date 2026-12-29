package main

import (
	"fmt"

	"github.com/azvyae/goshare/internal/wificard"
)

const specialUsage = `
  goshare-cli wifi                         say which Wi-Fi card this is, for AirDrop
`

// special is for commands that only exist on this system.
func special(cmd string) bool {
	if cmd != "wifi" {
		return false
	}
	cards, err := wificard.List()
	if err == nil {
		fmt.Println("AirDrop: " + wificard.Say(cards))
	}
	fmt.Print(wificard.Details())
	return true
}
