package ui

import (
	"fmt"
	"strings"
	"time"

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
			return fmt.Sprintf("Waiting for %s to accept · PIN %s", who, t.PIN)
		}
		if files {
			return fmt.Sprintf("From %s · %s · PIN %s", who, size(t.Total), t.PIN)
		}
		return fmt.Sprintf("From %s · PIN %s", who, t.PIN)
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
