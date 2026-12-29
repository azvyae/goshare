package ui

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/azvyae/goshare/internal/airdrop"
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
		{engine.Transfer{Snapshot: nearby.Snapshot{State: nearby.AwaitingConsent, Peer: peer, Total: 2_000_000, Items: []nearby.Item{file}}},
			"a.jpg", "From Phone · 2.0 MB", "accept"}, // AirDrop has no PIN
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

func TestAirDropText(t *testing.T) {
	until := time.Date(2026, 12, 29, 14, 5, 0, 0, time.Local)
	for _, c := range []struct {
		s    airdrop.Status
		want string
	}{
		{airdrop.Status{State: airdrop.Missing}, "install the GoShare package"},
		{airdrop.Status{State: airdrop.Unsupported, Problem: "this card cannot."}, "This card cannot."},
		{airdrop.Status{State: airdrop.Off}, "For iPhone, iPad and Mac"},
		{airdrop.Status{State: airdrop.Off, PausesWiFi: true}, "Pauses Wi-Fi"},
		{airdrop.Status{State: airdrop.Off, Problem: "the radio was lost"}, "The radio was lost"},
		{airdrop.Status{State: airdrop.On, PausesWiFi: true, Until: until}, "until 14:05. Wi-Fi is paused"},
	} {
		if got := airDrop(c.s); !strings.Contains(got, c.want) {
			t.Errorf("%+v: %q does not say %q", c.s, got, c.want)
		}
	}
	if how := howToAppear(airdrop.Status{State: airdrop.On, PausesWiFi: true}); strings.Contains(how, "Android") {
		t.Error("told to look for Android phones without Wi-Fi")
	}
}
