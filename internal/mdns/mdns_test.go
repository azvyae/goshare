package mdns

import (
	"context"
	"log/slog"
	"net/netip"
	"slices"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

const kind = "_goshare-test._tcp"

var home = []netip.Addr{netip.MustParseAddr("192.168.1.5")}

func ask(t *testing.T, name string, kind dnsmessage.Type, class dnsmessage.Class) []byte {
	t.Helper()
	n, err := dnsmessage.NewName(name)
	if err != nil {
		t.Fatal(err)
	}
	return question(dnsmessage.Question{Name: n, Type: kind, Class: class})
}

func TestAnswer(t *testing.T) {
	a, err := newAnswers(Service{Instance: "Ab-_9", Type: kind, Port: 8080, TXT: []string{"n=x"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name          string
		kind          dnsmessage.Type
		class         dnsmessage.Class
		answers       bool
		alone, usable bool
	}{
		{kind + ".local.", dnsmessage.TypePTR, dnsmessage.ClassINET, true, false, true},
		{"_GOSHARE-test._tcp.local.", dnsmessage.TypePTR, dnsmessage.ClassINET | unicast, true, true, true},
		{"ab-_9." + kind + ".local.", dnsmessage.TypeSRV, dnsmessage.ClassINET, true, false, false},
		{"goshare-ab9.local.", dnsmessage.TypeA, dnsmessage.ClassINET, true, false, false},
		{"_other._tcp.local.", dnsmessage.TypePTR, dnsmessage.ClassINET, false, false, false},
	} {
		reply, alone := a.answer(ask(t, c.name, c.kind, c.class), home)
		if (reply != nil) != c.answers || reply != nil && alone != c.alone {
			t.Errorf("%s %v: %d bytes, alone %v", c.name, c.kind, len(reply), alone)
		}
		known, _ := newCache(kind)
		known.take(reply, 1, time.Now())
		want := []Found{{Instance: "Ab-_9", Addr: netip.MustParseAddrPort("192.168.1.5:8080"), TXT: []string{"n=x"}}}
		if got := known.found(time.Now()); c.usable && !slices.EqualFunc(got, want, same) || !c.usable && len(got) > 0 {
			t.Errorf("%s %v: found %+v", c.name, c.kind, got)
		}
	}
	if reply, _ := a.answer(a.all(home, true), home); reply != nil {
		t.Error("answered an answer")
	}
}

func TestCache(t *testing.T) {
	a, _ := newAnswers(Service{Instance: "phone", Type: kind, Port: 1, TXT: []string{"n=x"}})
	c, _ := newCache(kind)
	now := time.Now()

	// Some devices only say their name, and have to be asked for the rest.
	missing := c.take(a.message([]bool{true, false, false, false}, home, true), 1, now)
	if len(missing) != 2 || missing[0].Type != dnsmessage.TypeSRV || len(c.found(now)) != 0 {
		t.Fatalf("asks %+v, found %+v", missing, c.found(now))
	}
	missing = c.take(a.message([]bool{false, true, true, false}, home, true), 1, now.Add(2*time.Second))
	if len(missing) != 1 || missing[0].Type != dnsmessage.TypeA {
		t.Fatalf("asks %+v", missing)
	}
	c.take(a.message([]bool{false, false, false, true}, home, true), 1, now)
	if len(c.found(now)) != 1 {
		t.Fatal("not found with everything known")
	}
	if c.take(a.message([]bool{false, false, false, true}, home, true), 2, now); len(c.found(now)) != 1 {
		t.Error("mixed up two networks")
	}
	if got := c.found(now.Add(hostTTL * time.Second)); len(got) != 0 {
		t.Error("still there after its time")
	}

	c.take(a.all(home, true), 1, now)
	if c.take(a.all(home, false), 1, now); len(c.found(now)) != 0 {
		t.Error("still there after saying goodbye")
	}
	for _, junk := range [][]byte{nil, {1, 2, 3}, make([]byte, 12), a.all(home, true)[:40]} {
		c.take(junk, 1, now)
		a.answer(junk, home)
	}
}

// Two of us on one computer, over the real network interfaces.
func TestLive(t *testing.T) {
	loopback = true
	defer func() { loopback = false }()
	n := open(slog.Default())
	networks := len(n.list())
	n.close()
	if networks == 0 {
		t.Skip("no network")
	}
	ctx, stop := context.WithTimeout(t.Context(), 10*time.Second)
	defer stop()
	life, leave := context.WithCancel(ctx)
	texts := make(chan []string, 1)
	gone := make(chan error, 1)
	go func() {
		gone <- Advertise(life, slog.Default(), Service{Instance: "live-test", Type: kind, Port: 4242, TXT: []string{"n=1"}}, texts)
	}()
	changes := make(chan []Found, 64)
	go Browse(ctx, slog.Default(), kind, func(f []Found) { changes <- f })
	until := func(what string, ok func([]Found) bool) {
		t.Helper()
		for {
			select {
			case f := <-changes:
				if ok(f) {
					return
				}
			case <-ctx.Done():
				t.Fatal("never saw it " + what)
			}
		}
	}
	has := func(text string) func([]Found) bool {
		return func(f []Found) bool {
			return slices.ContainsFunc(f, func(f Found) bool { return f.Addr.Port() == 4242 && slices.Equal(f.TXT, []string{text}) })
		}
	}
	until("appear", has("n=1"))
	texts <- []string{"n=2"}
	until("change", has("n=2"))
	leave()
	if err := <-gone; err != nil {
		t.Error(err)
	}
	until("leave", func(f []Found) bool { return len(f) == 0 })
}
