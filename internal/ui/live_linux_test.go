package ui

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"codeberg.org/puregotk/puregotk/v4/adw"
	"codeberg.org/puregotk/puregotk/v4/gdk"
	"codeberg.org/puregotk/puregotk/v4/gtk"
	"github.com/azvyae/goshare/internal/airdrop"
	"github.com/azvyae/goshare/internal/ble"
	"github.com/azvyae/goshare/internal/config"
	"github.com/azvyae/goshare/internal/discovery"
	"github.com/azvyae/goshare/internal/engine"
	"github.com/azvyae/goshare/internal/nearby"
)

var onMain = make(chan func() int)

// GTK wants the main thread, which only TestMain has.
func TestMain(m *testing.M) {
	done := make(chan int)
	go func() { done <- m.Run() }()
	for {
		select {
		case f := <-onMain:
			f()
		case code := <-done:
			os.Exit(code)
		}
	}
}

// TestLivePictures saves pictures of every page, filled with made-up data:
// GOSHARE_PICTURES=folder go test ./internal/ui -run Pictures
func TestLivePictures(t *testing.T) {
	dir := os.Getenv("GOSHARE_PICTURES")
	if dir == "" {
		t.Skip("set GOSHARE_PICTURES to a folder")
	}
	store, err := config.OpenAt(filepath.Join(t.TempDir(), "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	store.Update(func(s *config.Settings) { s.Name, s.Visibility = "Laptop", config.Hidden })
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	a := newApp(false, store, log)

	at := func(f func()) {
		done := make(chan struct{})
		a.do(func() { f(); close(done) })
		<-done
	}
	picture := func(name string) {
		time.Sleep(900 * time.Millisecond) // let animations finish
		at(func() { save(t, a.win, filepath.Join(dir, name+".png")) })
	}
	go func() {
		time.Sleep(time.Second)
		phone, tablet := nearby.Device{Name: "Phone", Type: nearby.DevicePhone}, nearby.Device{Name: "Tablet <b>1</b> & co", Type: nearby.DeviceTablet}
		photo := nearby.Item{Kind: nearby.KindFile, Name: "IMG_2051.jpg", Size: 4_200_000, Path: "/tmp/x.jpg"}
		link := nearby.Item{Kind: nearby.KindURL, Name: "azvya.dev", Text: "https://azvya.dev/projects/goshare"}
		visible := engine.Status{Visible: true, Bluetooth: ble.StatusOn, AirDrop: airdrop.Status{State: airdrop.Off, PausesWiFi: true}}
		withAirDrop := visible
		withAirDrop.AirDrop = airdrop.Status{State: airdrop.On, PausesWiFi: true, Until: time.Date(2026, 12, 29, 14, 5, 0, 0, time.Local)}
		at(func() {
			adw.StyleManagerGetDefault().SetColorScheme(adw.ColorSchemeForceLightValue)
			a.statusChanged(visible)
		})
		picture("1-empty")
		at(func() {
			a.transferChanged(engine.Transfer{ID: 1, Snapshot: nearby.Snapshot{State: nearby.Failed, Err: errors.New("the other device disconnected"), Peer: phone, Items: []nearby.Item{photo}}})
			a.transferChanged(engine.Transfer{ID: 2, Snapshot: nearby.Snapshot{State: nearby.Finished, Peer: phone, Items: []nearby.Item{link}}})
			a.transferChanged(engine.Transfer{ID: 3, Snapshot: nearby.Snapshot{State: nearby.Finished, Peer: phone, Items: []nearby.Item{photo}}})
			a.transferChanged(engine.Transfer{ID: 4, Direction: engine.Sending, Snapshot: nearby.Snapshot{State: nearby.Transferring, Done: 37_000_000, Total: 120_000_000, Peer: tablet, Items: []nearby.Item{photo, photo, photo}}})
			a.transferChanged(engine.Transfer{ID: 5, Snapshot: nearby.Snapshot{State: nearby.AwaitingConsent, PIN: "9251", Total: 12_600_000, Peer: phone, Items: []nearby.Item{photo, photo}}})
		})
		picture("2-transfers")
		at(func() {
			a.payload = nearby.Payload{Files: []nearby.OutFile{{Path: "/tmp/Laporan Desember.pdf", Size: 1_830_000}}}
			a.win.showSendPage()
			off := visible
			off.Bluetooth = ble.StatusOff
			a.statusChanged(off)
		})
		picture("3-looking")
		at(func() {
			a.statusChanged(withAirDrop)
		})
		picture("3b-looking-airdrop")
		at(func() {
			a.peersChanged([]discovery.Peer{{Device: nearby.Device{Name: "iPhone", Type: nearby.DevicePhone}, Addr: "[fe80::1%7]:8770", AirDrop: true}, {Device: phone, Addr: "192.168.1.7:53601"}, {Device: tablet, Addr: "192.168.1.8:1"}, {Device: nearby.Device{Type: nearby.DevicePhone}, Addr: "192.168.1.9:1"}})
		})
		picture("4-devices")
		at(func() { a.win.nav.Pop() })
		picture("4b-airdrop-on")
		at(func() {
			a.statusChanged(engine.Status{Visible: true, Bluetooth: ble.StatusOn, AirDrop: airdrop.Status{State: airdrop.Missing}})
		})
		picture("4c-no-owly")
		at(func() { a.statusChanged(visible); a.win.preferences() })
		picture("5-preferences")
		at(func() {
			adw.StyleManagerGetDefault().SetColorScheme(adw.ColorSchemeForceDarkValue)
			a.win.GetVisibleDialog().Close()
		})
		picture("6-dark")
		at(func() { a.win.askText() })
		picture("7-text")
		at(func() { a.win.GetVisibleDialog().Close(); a.win.about() })
		picture("8-about")
		at(a.Quit)
	}()
	code := make(chan int)
	onMain <- func() int { c := a.run([]string{"goshare"}); go func() { code <- c }(); return c }
	if c := <-code; c != 0 {
		t.Errorf("exit code %d", c)
	}
}

func save(t *testing.T, w *window, path string) {
	width, height := w.GetWidth(), w.GetHeight()
	snap := gtk.NewSnapshot()
	gtk.NewWidgetPaintable(&w.Widget).Snapshot(&gdk.Snapshot{Object: snap.Object}, float64(width), float64(height))
	node := snap.ToNode()
	if node == nil {
		t.Errorf("%s: nothing drawn", path)
		return
	}
	if !w.GetRenderer().RenderTexture(node, nil).SaveToPng(path) {
		t.Errorf("cannot save %s", path)
	}
}
