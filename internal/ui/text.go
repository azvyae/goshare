package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/azvyae/goshare/internal/airdrop"
	"github.com/azvyae/goshare/internal/engine"
	"github.com/azvyae/goshare/internal/nearby"
)

// size formats a number of bytes the way file managers do.
func size(n int64) string {
	if n < 1000 {
		return fmt.Sprintf("%d bytes", n)
	}
	f, unit := float64(n), 0
	for f >= 999.95 && unit < 4 {
		f /= 1000
		unit++
	}
	return fmt.Sprintf("%.1f %cB", f, " kMGT"[unit])
}

// what names the content of a transfer in a few words.
func what(items []nearby.Item) string {
	if len(items) == 1 {
		it := items[0]
		switch it.Kind {
		case nearby.KindWifi:
			return "Wi-Fi network " + it.Name
		case nearby.KindURL:
			return orElse(it.Text, orElse(it.Name, "a link"))
		case nearby.KindFile:
			return it.Name
		}
		return orElse(it.Name, "a text")
	}
	files := 0
	for _, it := range items {
		if it.Kind == nearby.KindFile {
			files++
		}
	}
	if files == len(items) {
		return fmt.Sprintf("%d files", files)
	}
	return fmt.Sprintf("%d items", len(items))
}

func orElse(s, other string) string {
	if s == "" {
		return other
	}
	return s
}

// detail is the second line of a transfer.
func detail(t engine.Transfer) string {
	who := t.Peer.DisplayName()
	files := isFiles(t.Items)
	switch t.State {
	case nearby.Connecting:
		return "Connecting to " + who + "…"
	case nearby.AwaitingConsent:
		if t.Direction == engine.Sending {
			return "Waiting for " + who + " to accept" + pin(" · ", t)
		}
		if files {
			return fmt.Sprintf("From %s · %s", who, size(t.Total)) + pin(" · ", t)
		}
		return "From " + who + pin(" · ", t)
	case nearby.Transferring:
		if t.Direction == engine.Sending {
			if t.Done >= t.Total {
				return "Finishing on " + who + "…"
			}
			return fmt.Sprintf("Sending to %s · %s of %s", who, size(t.Done), size(t.Total))
		}
		return fmt.Sprintf("Receiving from %s · %s of %s", who, size(t.Done), size(t.Total))
	case nearby.Finished:
		if t.Direction == engine.Sending {
			return "Sent to " + who
		}
		return "Received from " + who
	case nearby.Rejected:
		if t.Direction == engine.Sending {
			return who + " declined"
		}
		return "Declined, from " + who
	case nearby.Cancelled:
		return "Cancelled · " + who
	}
	why := "Something went wrong"
	if t.Err != nil {
		why = sentence(t.Err.Error())
	}
	return why + " · " + who
}

// pin is the number both screens show. AirDrop has none.
func pin(before string, t engine.Transfer) string {
	if t.PIN == "" {
		return ""
	}
	return before + "PIN " + t.PIN
}

func sentence(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func isFiles(items []nearby.Item) bool {
	for _, it := range items {
		if it.Kind == nearby.KindFile {
			return true
		}
	}
	return false
}

func iconFor(items []nearby.Item) string {
	if len(items) == 0 {
		return "text-x-generic-symbolic"
	}
	switch items[0].Kind {
	case nearby.KindWifi:
		return "network-wireless-symbolic"
	case nearby.KindURL:
		return "web-browser-symbolic"
	case nearby.KindFile:
		if len(items) > 1 {
			return "folder-symbolic"
		}
	}
	return "text-x-generic-symbolic"
}

func deviceIcon(t nearby.DeviceType) string {
	switch t {
	case nearby.DeviceTablet:
		return "tablet-symbolic"
	case nearby.DeviceLaptop:
		return "computer-symbolic"
	}
	return "phone-symbolic"
}

// button is one thing the user can do with a transfer.
type button struct {
	label     string
	action    string
	suggested bool
}

// buttons lists what makes sense right now, the main one last.
func buttons(t engine.Transfer) []button {
	switch t.State {
	case nearby.AwaitingConsent:
		if t.Direction == engine.Receiving {
			return []button{{label: "Decline", action: "decline"}, {label: "Accept", action: "accept", suggested: true}}
		}
		return []button{{label: "Cancel", action: "cancel"}}
	case nearby.Connecting, nearby.Transferring:
		return []button{{label: "Cancel", action: "cancel"}}
	case nearby.Finished:
		if t.Direction == engine.Sending {
			return nil
		}
		if isFiles(t.Items) {
			if len(t.Items) == 1 {
				return []button{{label: "Show", action: "show-file"}, {label: "Open", action: "open"}}
			}
			return []button{{label: "Show", action: "show-file"}}
		}
		if len(t.Items) == 1 && t.Items[0].Kind == nearby.KindURL {
			return []button{{label: "Copy", action: "copy"}, {label: "Open", action: "open"}}
		}
		return []button{{label: "Copy", action: "copy"}}
	}
	return nil
}

// copyText is what the Copy button puts on the clipboard.
func copyText(items []nearby.Item) string {
	var out []string
	for _, it := range items {
		switch {
		case it.Kind == nearby.KindWifi:
			out = append(out, it.Password)
		case it.Kind != nearby.KindFile:
			out = append(out, it.Text)
		}
	}
	return strings.Join(out, "\n")
}

// visibility describes who can find this computer.
func visibility(s engine.Status) string {
	switch {
	case !s.Visible:
		return "Phones nearby cannot find this computer"
	case !s.Until.IsZero():
		return "Phones nearby can find this computer until " + s.Until.Format(time.TimeOnly)[:5]
	}
	return "Phones nearby can find this computer"
}

// airDrop describes sharing with Apple devices.
func airDrop(s airdrop.Status) string {
	switch {
	case s.State == airdrop.Missing:
		return "To share with iPhone, iPad and Mac, install the GoShare package"
	case s.State == airdrop.Starting:
		return "Starting…"
	case s.State == airdrop.Stopping && s.PausesWiFi:
		return "Bringing Wi-Fi back…"
	case s.State == airdrop.Stopping:
		return "Stopping…"
	case s.State == airdrop.On:
		text := "iPhone, iPad and Mac can find this computer"
		if !s.Until.IsZero() {
			text += " until " + s.Until.Format(time.TimeOnly)[:5]
		}
		if s.PausesWiFi {
			text += ". Wi-Fi is paused"
		}
		return text
	case s.Problem != "":
		return sentence(s.Problem)
	case s.PausesWiFi:
		return "For iPhone, iPad and Mac. Pauses Wi-Fi for up to 10 minutes"
	}
	return "For iPhone, iPad and Mac"
}

// offerAirDrop is what looking for Apple devices means.
func offerAirDrop(s airdrop.Status) string {
	switch {
	case s.State == airdrop.Starting:
		return "Starting…"
	case s.PausesWiFi:
		return "Turns on AirDrop, which pauses Wi-Fi for up to 10 minutes"
	}
	return "Turns on AirDrop"
}

// howToAppear tells what to do on a device that does not show up.
func howToAppear(s airdrop.Status) string {
	const (
		android = "On an Android phone, open Quick Share settings and choose who can share with you: everyone"
		apple   = "On an iPhone, open Control Center and set AirDrop to Everyone for 10 Minutes"
	)
	switch {
	case s.State != airdrop.On:
		return android
	case s.PausesWiFi: // and with it the network Android phones are on
		return apple
	}
	return android + ". " + apple
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return line
}

func textKind(s string) nearby.ItemKind {
	if nearby.IsURL(s) {
		return nearby.KindURL
	}
	return nearby.KindText
}
