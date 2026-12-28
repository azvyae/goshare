package engine

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/azvyae/goshare/internal/ble"
	"github.com/azvyae/goshare/internal/config"
	"github.com/azvyae/goshare/internal/discovery"
	"github.com/azvyae/goshare/internal/nearby"
)

// These tests use the machine's real Avahi, Bluetooth and network. They only
// run when asked: GOSHARE_LIVE=1 go test ./internal/engine

func live(t *testing.T) {
	t.Helper()
	if os.Getenv("GOSHARE_LIVE") == "" {
		t.Skip("set GOSHARE_LIVE=1 to use the real network")
	}
	discovery.IncludeSelf = true
}

type side struct {
	*Engine
	dir       string
	transfers chan Transfer
	peers     chan []discovery.Peer
	status    chan Status
}

func startSide(t *testing.T, name string, visible bool) *side {
	t.Helper()
	s := &side{dir: t.TempDir(), transfers: make(chan Transfer, 1024), peers: make(chan []discovery.Peer, 64), status: make(chan Status, 64)}
	store, err := config.OpenAt(filepath.Join(t.TempDir(), "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	v := config.Hidden
	if visible {
		v = config.Visible
	}
	if err := store.Update(func(c *config.Settings) { c.Name, c.Visibility, c.Dir = name, v, s.dir }); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(t.Output(), &slog.HandlerOptions{Level: slog.LevelDebug}))
	s.Engine = New(store, log.With("side", name), Handlers{
		Transfer: func(tr Transfer) { s.transfers <- tr },
		Peers:    func(p []discovery.Peer) { s.peers <- p },
		Status:   func(st Status) { s.status <- st },
	})
	ctx, stop := context.WithCancel(context.Background())
	if err := s.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stop(); s.Wait() })
	return s
}

func (s *side) find(t *testing.T, name string) discovery.Peer {
	t.Helper()
	late := time.After(10 * time.Second)
	for {
		select {
		case ps := <-s.peers:
			for _, p := range ps {
				if p.Device.Name == name {
					return p
				}
			}
		case <-late:
			t.Fatalf("%s was not found", name)
		}
	}
}

func (s *side) until(t *testing.T, want nearby.State) Transfer {
	t.Helper()
	late := time.After(15 * time.Second)
	for {
		select {
		case tr := <-s.transfers:
			if tr.State == want {
				return tr
			}
			if tr.State.Over() {
				t.Fatalf("ended as %v: %v", tr.State, tr.Err)
			}
		case <-late:
			t.Fatalf("never became %v", want)
		}
	}
}

// Two engines find each other through Avahi and share a file.
func TestLiveShare(t *testing.T) {
	live(t)
	to := startSide(t, "GoShare test receiver", true)
	from := startSide(t, "GoShare test sender", false)
	from.Look(true)
	peer := from.find(t, "GoShare test receiver")
	if peer.ID != to.id || peer.Device.Type != nearby.DeviceLaptop {
		t.Errorf("found %+v", peer)
	}
	to.adv.Repeat()

	src := filepath.Join(t.TempDir(), "note.txt")
	os.WriteFile(src, []byte("hello"), 0o600)
	files, err := nearby.CollectFiles([]string{src})
	if err != nil {
		t.Fatal(err)
	}
	from.Send(peer, nearby.Payload{Files: files})
	to.Accept(to.until(t, nearby.AwaitingConsent).ID)
	to.until(t, nearby.Finished)
	from.until(t, nearby.Finished)
	if b, _ := os.ReadFile(filepath.Join(to.dir, "note.txt")); string(b) != "hello" {
		t.Errorf("got %q", b)
	}

	// Hiding takes the device off the list, and turns away one that still has
	// the address.
	to.SetVisible(false)
	from.Send(peer, nearby.Payload{Text: "too late"})
	from.until(t, nearby.Failed)
	late := time.After(10 * time.Second)
	for {
		select {
		case ps := <-from.peers:
			gone := true
			for _, p := range ps {
				gone = gone && p.ID != to.id
			}
			if gone {
				return
			}
		case <-late:
			t.Fatal("still listed after hiding")
		}
	}
}

// BlueZ takes our advertisement and GATT service.
func TestLiveBluetooth(t *testing.T) {
	live(t)
	s := startSide(t, "GoShare test receiver", true)
	late := time.After(5 * time.Second)
	for {
		select {
		case st := <-s.status:
			if st.Bluetooth == ble.StatusOn {
				time.Sleep(6 * time.Second) // long enough for one listening round
				return
			}
		case <-late:
			t.Skip("no Bluetooth on this machine")
		}
	}
}

// Another implementation, given as address:port, understands us up to the
// point where its user has to accept. Then we cancel.
func TestLiveInterop(t *testing.T) {
	live(t)
	addr := os.Getenv("GOSHARE_PEER")
	if addr == "" {
		t.Skip("set GOSHARE_PEER=address:port")
	}
	s := startSide(t, "GoShare test sender", false)
	id := s.Send(discovery.Peer{Addr: addr}, nearby.Payload{Text: "https://azvya.dev"})
	if tr := s.until(t, nearby.AwaitingConsent); len(tr.PIN) != 4 {
		t.Errorf("PIN = %q", tr.PIN)
	}
	time.Sleep(time.Second)
	s.Cancel(id)
	s.until(t, nearby.Cancelled)
}
