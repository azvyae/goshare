package ui

import (
	"errors"
	"testing"

	"github.com/azvyae/goshare/internal/engine"
	"github.com/azvyae/goshare/internal/nearby"
)

func TestSize(t *testing.T) {
	for n, want := range map[int64]string{0: "0 bytes", 999: "999 bytes", 1000: "1.0 kB", 1536000: "1.5 MB", 999_960: "1.0 MB", 4 << 30: "4.3 GB"} {
		if got := size(n); got != want {
			t.Errorf("size(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestTransferText(t *testing.T) {
	file := nearby.Item{Kind: nearby.KindFile, Name: "a.jpg", Size: 2_000_000}
	link := nearby.Item{Kind: nearby.KindURL, Name: "azvya.dev", Text: "https://azvya.dev"}
	peer := nearby.Device{Name: "Phone"}
	for _, c := range []struct {
		t          engine.Transfer
		what, more string
		mainAction string
	}{
		{engine.Transfer{Snapshot: nearby.Snapshot{State: nearby.AwaitingConsent, Peer: peer, PIN: "1234", Total: 2_000_000, Items: []nearby.Item{file}}},
			"a.jpg", "From Phone · 2.0 MB · PIN 1234", "accept"},
		{engine.Transfer{Direction: engine.Sending, Snapshot: nearby.Snapshot{State: nearby.Transferring, Peer: peer, Done: 1_000_000, Total: 4_000_000, Items: []nearby.Item{file, file}}},
			"2 files", "Sending to Phone · 1.0 MB of 4.0 MB", "cancel"},
		{engine.Transfer{Snapshot: nearby.Snapshot{State: nearby.Finished, Peer: peer, Items: []nearby.Item{link}}},
			"https://azvya.dev", "Received from Phone", "open"},
		{engine.Transfer{Snapshot: nearby.Snapshot{State: nearby.Failed, Err: errors.New("the disk is full"), Items: []nearby.Item{file}}},
			"a.jpg", "The disk is full · Unnamed device", ""},
	} {
		if got := what(c.t.Items); got != c.what {
			t.Errorf("what = %q, want %q", got, c.what)
		}
		if got := detail(c.t); got != c.more {
			t.Errorf("detail = %q, want %q", got, c.more)
		}
		main := ""
		if b := buttons(c.t); len(b) > 0 {
			main = b[len(b)-1].action
		}
		if main != c.mainAction {
			t.Errorf("main action = %q, want %q", main, c.mainAction)
		}
	}
}
