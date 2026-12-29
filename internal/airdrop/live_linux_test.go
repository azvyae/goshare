package airdrop

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azvyae/goshare/internal/nearby"
)

// These tests share files both ways with Owly, which is known to work with
// iPhones, over a virtual network cable instead of the radio. They need root
// and make network interfaces, so run them in a container, with the programs
// from Owly's package in a folder:
//
//	CGO_ENABLED=0 go test -c -o live/airdrop.test ./internal/airdrop
//	docker run --rm --privileged -v "$PWD/live:/live" -w /live -e GOSHARE_OWLY=/live archlinux:base-devel \
//		./airdrop.test -test.run Live -test.v

// owlyProgram is where to find one of Owly's programs.
func owlyProgram(t *testing.T, name string) string {
	dir := os.Getenv("GOSHARE_OWLY")
	if dir == "" {
		t.Skip("set GOSHARE_OWLY to the folder with owly and owlyd")
	}
	return filepath.Join(dir, name)
}

// cable connects this computer to another one, which is on the same machine but
// has a network of its own. The other end is called "far".
func cable(t *testing.T, name string, index int, mac string) (there func(...string) *exec.Cmd, far net.HardwareAddr) {
	t.Helper()
	other := exec.Command("unshare", "-n", "sleep", "300")
	if err := other.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { other.Process.Kill(); other.Wait() })
	time.Sleep(300 * time.Millisecond)
	pid := fmt.Sprint(other.Process.Pid)
	there = func(args ...string) *exec.Cmd {
		return exec.Command("nsenter", append([]string{"-t", pid, "-n"}, args...)...)
	}
	const setUp = "for f in all/disable_ipv6 default/disable_ipv6 default/accept_dad; do echo 0 > /proc/sys/net/ipv6/conf/$f; done"
	const farMAC = "02:00:00:00:00:02"
	for _, c := range []*exec.Cmd{
		exec.Command("sh", "-c", setUp), there("sh", "-c", setUp),
		exec.Command("ip", "link", "add", name, "index", fmt.Sprint(index), "address", mac, "type", "veth",
			"peer", "name", "far", "address", farMAC, "netns", pid),
		exec.Command("ip", "link", "set", name, "up"), there("ip", "link", "set", "far", "up"),
	} {
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%v: %v\n%s", c.Args, err, out)
		}
	}
	t.Cleanup(func() { exec.Command("ip", "link", "del", name).Run() })
	time.Sleep(time.Second)
	far, _ = net.ParseMAC(farMAC)
	return there, far
}

func loud() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

func TestLiveOwly(t *testing.T) {
	owly := owlyProgram(t, "owly")
	there, far := cable(t, "gs0", 50, "02:00:00:00:00:03")
	iface, err := net.InterfaceByName("gs0")
	if err != nil {
		t.Fatal(err)
	}
	link := Link{Name: iface.Name, Index: iface.Index, MAC: iface.HardwareAddr, Burst: Burst{Copies: 4, Apart: 16 * time.Millisecond, Pause: time.Second}}
	link.Addr = link.peerAddr(link.MAC).Addr().WithZone("")
	log := loud()

	photo := bytes.Repeat([]byte("not really a photo "), 100_000)
	src := t.TempDir()
	os.WriteFile(filepath.Join(src, "photo.jpg"), photo, 0o644)
	os.MkdirAll(filepath.Join(src, "Trip"), 0o755)
	os.WriteFile(filepath.Join(src, "Trip", "é.txt"), []byte("hello"), 0o644)
	check := func(dir string) {
		t.Helper()
		if b, err := os.ReadFile(filepath.Join(dir, "photo.jpg")); !bytes.Equal(b, photo) {
			t.Errorf("photo.jpg: %d bytes, %v", len(b), err)
		}
		if b, err := os.ReadFile(filepath.Join(dir, "Trip", "é.txt")); string(b) != "hello" {
			t.Errorf("é.txt: %q, %v", b, err)
		}
	}

	t.Run("from Owly", func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		dir := t.TempDir()
		srv, err := newServer(Config{
			Log: log, Name: func() string { return "GoShare here" }, Dir: func() string { return dir },
			Serve: func(in *Inbound) {
				in.OnUpdate = func(s nearby.Snapshot) { accept(in, s) }
				in.Run(ctx)
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		l, err := listen(ctx, link)
		if err != nil {
			t.Fatal(err)
		}
		c, err := multicast(ctx, link)
		if err != nil {
			t.Fatal(err)
		}
		over := make(chan struct{}, 2)
		go func() { srv.run(ctx, l); over <- struct{}{} }()
		go func() { announce(ctx, c, announcement{link, receivePort}, log); over <- struct{}{} }()
		defer func() { stop(); <-over; <-over }()

		out, err := there(owly, "send", "-i", "far", "--no-ble", "--to", "GoShare here", "--seconds", "10",
			filepath.Join(src, "photo.jpg"), filepath.Join(src, "Trip")).CombinedOutput()
		if err != nil || !strings.Contains(string(out), "delivered") {
			t.Fatalf("%v\n%s", err, out)
		}
		check(dir)
		out, err = there(owly, "send", "-i", "far", "--no-ble", "--to", "GoShare here", "--seconds", "10",
			"--url", "https://azvya.dev").CombinedOutput()
		if err != nil || !strings.Contains(string(out), "delivered") {
			t.Errorf("a link: %v\n%s", err, out)
		}
	})

	t.Run("to Owly", func(t *testing.T) {
		dir := t.TempDir()
		var said bytes.Buffer
		receive := there(owly, "receive", "-i", "far", "--accept", "--name", "Owly there", "--dir", dir)
		receive.Stdout, receive.Stderr = &said, &said
		receive.Env = append(os.Environ(), "XDG_STATE_HOME="+t.TempDir())
		if err := receive.Start(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
		addr := netip.AddrPortFrom(link.peerAddr(far).Addr(), receivePort)
		who, err := discover(t.Context(), addr)
		if err != nil || who.Name != "Owly there" {
			t.Fatalf("%+v, %v", who, err)
		}
		files, err := nearby.CollectFiles([]string{filepath.Join(src, "photo.jpg"), filepath.Join(src, "Trip")})
		if err != nil {
			t.Fatal(err)
		}
		if s := sendTo(t, addr.String(), nearby.Payload{Files: files}, nil); s.State != nearby.Finished {
			t.Errorf("%v: %v", s.State, s.Err)
		}
		if s := sendTo(t, addr.String(), nearby.Payload{Text: "https://azvya.dev"}, nil); s.State != nearby.Finished {
			t.Errorf("a link: %v: %v", s.State, s.Err)
		}
		time.Sleep(300 * time.Millisecond)
		receive.Process.Kill()
		receive.Wait()
		check(dir)
		if !strings.Contains(said.String(), "https://azvya.dev") {
			t.Error("the link did not arrive")
		}
		if t.Failed() {
			t.Log(said.String())
		}
	})
}

// TestLiveService runs all of AirDrop on this side, with owlyd's pretend radio.
func TestLiveService(t *testing.T) {
	owly, owlyd := owlyProgram(t, "owly"), owlyProgram(t, "owlyd")
	there, far := cable(t, "awdl0", 99, "02:00:00:00:00:01") // what the pretend radio says it has

	bus := exec.Command("dbus-daemon", "--session", "--nofork", "--address=unix:path="+filepath.Join(t.TempDir(), "bus"), "--print-address")
	stdout, err := bus.StdoutPipe()
	if err == nil {
		err = bus.Start()
	}
	if err != nil {
		t.Fatal(err)
	}
	defer func() { bus.Process.Kill(); bus.Wait() }()
	address, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	address = strings.TrimSpace(address)
	t.Setenv("DBUS_SYSTEM_BUS_ADDRESS", address)
	root := t.TempDir()
	control := filepath.Join(root, "owly-fake")
	os.MkdirAll(control, 0o755)
	os.WriteFile(filepath.Join(control, "peers"), []byte(far.String()+"\n"), 0o644)
	radio := exec.Command(owlyd, "--bus", address, "--fake", root)
	radio.Stderr = os.Stderr
	if err := radio.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { radio.Process.Kill(); radio.Wait() }()
	time.Sleep(500 * time.Millisecond)

	dir := t.TempDir()
	statuses, peers := make(chan Status, 100), make(chan []Peer, 100)
	ctx, stop := context.WithCancel(t.Context())
	s := New(Config{
		Log: loud(), Name: func() string { return "GoShare here" }, Dir: func() string { return dir },
		Serve: func(in *Inbound) {
			in.OnUpdate = func(s nearby.Snapshot) { accept(in, s) }
			in.Run(ctx)
		},
		Busy: func() bool { return false }, OnStatus: func(st Status) { statuses <- st }, OnPeers: func(p []Peer) { peers <- p },
	})
	over := make(chan struct{})
	go func() { s.Run(ctx); close(over) }()
	defer func() { stop(); <-over }()
	wait := func(want State) Status {
		t.Helper()
		late := time.After(10 * time.Second)
		for {
			select {
			case st := <-statuses:
				if st.State == want {
					return st
				}
			case <-late:
				t.Fatalf("no state %d", want)
			}
		}
	}
	wait(Off)
	s.Set(true)
	s.Look(true)
	wait(On)

	src := filepath.Join(t.TempDir(), "note.txt")
	os.WriteFile(src, []byte("hello"), 0o644)
	if out, err := there(owly, "send", "-i", "far", "--no-ble", "--to", "GoShare here", "--seconds", "10", src).CombinedOutput(); err != nil {
		t.Errorf("%v\n%s", err, out)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "note.txt")); string(b) != "hello" {
		t.Errorf("received %q", b)
	}

	// Like an iPhone, it has been heard for a while when it starts to answer.
	theirs := t.TempDir()
	receive := there(owly, "receive", "-i", "far", "--accept", "--name", "Owly there", "--dir", theirs, "--port", fmt.Sprint(applePort))
	receive.Env = append(os.Environ(), "XDG_STATE_HOME="+t.TempDir())
	if err := receive.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { receive.Process.Kill(); receive.Wait() }()
	var found []Peer
	for late := time.After(15 * time.Second); len(found) == 0; {
		select {
		case found = <-peers:
		case <-late:
			t.Fatal("nobody found")
		}
	}
	if len(found) != 1 || found[0].Device.Name != "Owly there" {
		t.Fatalf("found %+v", found)
	}
	if s := sendTo(t, found[0].Addr, nearby.Payload{Files: []nearby.OutFile{{Path: src, Size: 5}}}, nil); s.State != nearby.Finished {
		t.Errorf("%v: %v", s.State, s.Err)
	}
	if b, _ := os.ReadFile(filepath.Join(theirs, "note.txt")); string(b) != "hello" {
		t.Errorf("sent %q", b)
	}

	s.Set(false)
	if st := wait(Off); st.Problem != "" {
		t.Errorf("turned off with a problem: %s", st.Problem)
	}
	s.Set(true)
	wait(On)
	os.WriteFile(filepath.Join(control, "lose"), nil, 0o644)
	if st := wait(Off); st.Problem == "" {
		t.Error("losing the radio went unnoticed")
	}
	os.Remove(filepath.Join(control, "lose"))
	os.WriteFile(filepath.Join(control, "up.fail"), []byte("3 Wi-Fi is busy."), 0o644)
	s.Set(true)
	if st := wait(Off); st.Problem != "Wi-Fi is busy." {
		t.Errorf("problem: %q", st.Problem)
	}
	calls, _ := os.ReadFile(filepath.Join(control, "calls"))
	if got := strings.Fields(string(calls)); strings.Join(got, " ") != "up down up down up" {
		t.Errorf("the radio was asked: %q", calls)
	}
}
