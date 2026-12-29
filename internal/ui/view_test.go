package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azvyae/goshare/internal/airdrop"
	"github.com/azvyae/goshare/internal/ble"
	"github.com/azvyae/goshare/internal/discovery"
	"github.com/azvyae/goshare/internal/engine"
	"github.com/azvyae/goshare/internal/nearby"
)

// sample is a window with made-up content.
func sample(page string) view {
	phone, tablet := nearby.Device{Name: "Phone", Type: nearby.DevicePhone}, nearby.Device{Name: "Tablet <b>1</b> & co", Type: nearby.DeviceTablet}
	photo := nearby.Item{Kind: nearby.KindFile, Name: "IMG_2051.jpg", Size: 4_200_000, Path: "x.jpg"}
	status := engine.Status{Visible: true, Bluetooth: ble.StatusOn, AirDrop: airdrop.Status{State: airdrop.Unsupported,
		Problem: "AirDrop is not in GoShare for Windows yet. Your card, Realtek RTL8852CE WiFi 6E PCI-E NIC (10ec:c852), can do it"}}
	transfers := map[int]engine.Transfer{
		1: {ID: 1, Snapshot: nearby.Snapshot{State: nearby.Finished, Peer: phone, Items: []nearby.Item{{Kind: nearby.KindURL, Text: "https://azvya.dev/projects/goshare"}}}},
		2: {ID: 2, Direction: engine.Sending, Snapshot: nearby.Snapshot{State: nearby.Transferring, Peer: tablet, Items: []nearby.Item{photo, photo, photo}, Done: 31_000_000, Total: 84_000_000}},
		3: {ID: 3, Snapshot: nearby.Snapshot{State: nearby.AwaitingConsent, Peer: phone, PIN: "9251", Items: []nearby.Item{photo, photo}, Total: 8_400_000}},
	}
	v := view{Page: page, Name: "Desk Computer", Visible: visibleOf(status), Visibility: visibility(status), Problem: problem(status),
		AirDrop: airDropOf(status.AirDrop), Transfers: rowsOf(transfers), Version: "0.3.0",
		Settings: settingsView{Folder: `C:\Users\Someone\Downloads`, Login: true}}
	v.Send = sendOf(nearby.Payload{Files: []nearby.OutFile{{Path: "report.pdf", Size: 1_200_000}}},
		[]discovery.Peer{{Device: phone, Addr: "192.168.1.20:4000"}, {Device: tablet, Addr: "192.168.1.21:4000"}, {Addr: "192.168.1.22:4000"}}, status)
	return v
}

func TestView(t *testing.T) {
	v := sample("main")
	if len(v.Transfers) != 3 || v.Transfers[0].ID != 3 || v.Transfers[0].Progress != -1 || v.Transfers[1].Progress < 0.3 {
		t.Errorf("transfers: %+v", v.Transfers)
	}
	if b := v.Transfers[0].Buttons; len(b) != 2 || b[1].Action != "accept" || !b[1].Main {
		t.Errorf("buttons: %+v", b)
	}
	if !v.AirDrop.Details || v.AirDrop.Can || !v.AirDrop.Known {
		t.Errorf("AirDrop: %+v", v.AirDrop)
	}
	if v.Send.Peers[2].Detail != "192.168.1.22:4000" || v.Send.Offer != "" {
		t.Errorf("send: %+v", v.Send)
	}
}

// TestPage writes the page of the Windows version with made-up content, to
// look at in any browser: GOSHARE_PAGE=folder go test ./internal/ui -run Page
func TestPage(t *testing.T) {
	dir := os.Getenv("GOSHARE_PAGE")
	if dir == "" {
		t.Skip("set GOSHARE_PAGE to a folder")
	}
	page, err := os.ReadFile("page.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"main", "send"} {
		data, err := json.Marshal(sample(name))
		if err != nil {
			t.Fatal(err)
		}
		filled := strings.Replace(string(page), "</html>", "<script>GoShare.render("+string(data)+")</script></html>", 1)
		if err := os.WriteFile(filepath.Join(dir, name+".html"), []byte(filled), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
