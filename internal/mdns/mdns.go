// Package mdns announces a service on the local network and finds others, for
// systems without a daemon that does it for every program, such as Avahi. It
// covers what Quick Share needs of RFC 6762 and 6763: one service type, IPv4.
package mdns

import (
	"cmp"
	"context"
	"log/slog"
	"maps"
	"math/rand/v2"
	"net/netip"
	"slices"
	"strings"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

const (
	hostTTL  = 120  // seconds, for what changes with the address
	otherTTL = 4500 // for the rest

	cacheFlush = 1 << 15 // in a record: "this replaces what you know"
	unicast    = 1 << 15 // in a question: "answer only me"

	// refreshEvery is how soon a new network is noticed.
	refreshEvery = 5 * time.Second
	// replyPause keeps one network from hearing the same answer all the time.
	replyPause = time.Second
	// longestPause is between two questions while someone is looking.
	longestPause = 10 * time.Second

	maxServices = 256
)

// Service is what a device announces.
type Service struct {
	Instance string // any text, up to 63 bytes
	Type     string // such as "_http._tcp"
	Port     uint16
	TXT      []string // key=value
}

// Found is a service on the network.
type Found struct {
	Instance string
	Addr     netip.AddrPort
	TXT      []string
}

// Advertise announces a service on every network until ctx ends, and then
// takes it back. Each value from repeat replaces the TXT record and announces
// it again. The name of the service has to be one nobody else would pick: this
// does not check whether it is taken.
func Advertise(ctx context.Context, log *slog.Logger, s Service, repeat <-chan []string) error {
	n := open(log)
	defer n.close()
	a, err := newAnswers(s)
	if err != nil {
		return err
	}
	said := make(map[int]time.Time) // when each network last heard it all
	say := func(socks []*socket, ttl bool) {
		for _, k := range socks {
			k.send(a.all(k.addrs, ttl))
			said[k.index] = time.Now()
		}
	}
	defer func() { say(n.list(), false) }()

	// The first announcement goes out three times, in case it gets lost.
	again := time.NewTimer(0)
	defer again.Stop()
	left := 3
	refresh := time.NewTicker(refreshEvery)
	defer refresh.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-again.C:
			say(n.list(), true)
			if left--; left > 0 {
				again.Reset(time.Second)
			}
		case <-refresh.C:
			say(n.refresh(), true)
		case txt := <-repeat:
			s.TXT = txt
			next, err := newAnswers(s)
			if err != nil {
				return err
			}
			a = next
			left = 2
			again.Reset(0)
		case p := <-n.packets:
			reply, alone := a.answer(p.data, p.from.on.addrs)
			switch {
			case reply == nil:
			case alone || p.from.addr.Port() != port:
				p.from.on.sendTo(reply, p.from.addr)
			case time.Since(said[p.from.on.index]) > replyPause:
				p.from.on.send(reply)
				said[p.from.on.index] = time.Now()
			}
		}
	}
}

// answers are the records of one service.
type answers struct {
	service, instance, host dnsmessage.Name
	port                    uint16
	txt                     []string
}

func newAnswers(s Service) (*answers, error) {
	a := &answers{port: s.Port, txt: s.TXT}
	if len(a.txt) == 0 {
		a.txt = []string{""}
	}
	var err error
	if a.service, err = dnsmessage.NewName(s.Type + ".local."); err != nil {
		return nil, err
	}
	if a.instance, err = dnsmessage.NewName(s.Instance + "." + s.Type + ".local."); err != nil {
		return nil, err
	}
	a.host, err = dnsmessage.NewName(strings.ToLower(hostName(s.Instance)) + ".local.")
	return a, err
}

// hostName is a name for this computer that no other mDNS program on it uses.
func hostName(instance string) string {
	return "goshare-" + strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, instance)
}

// all is the whole announcement. Without a time to live it takes it back.
func (a *answers) all(addrs []netip.Addr, alive bool) []byte {
	return a.message([]bool{true, true, true, true}, addrs, alive)
}

// message holds the wanted ones of the pointer, the port, the text and the
// addresses.
func (a *answers) message(want []bool, addrs []netip.Addr, alive bool) []byte {
	ttl := func(seconds uint32) uint32 {
		if !alive {
			return 0
		}
		return seconds
	}
	b := dnsmessage.NewBuilder(nil, dnsmessage.Header{Response: true, Authoritative: true})
	b.EnableCompression()
	b.StartAnswers()
	head := func(name dnsmessage.Name, class dnsmessage.Class, seconds uint32) dnsmessage.ResourceHeader {
		return dnsmessage.ResourceHeader{Name: name, Class: class, TTL: ttl(seconds)}
	}
	const own = dnsmessage.ClassINET | cacheFlush
	if want[0] {
		b.PTRResource(head(a.service, dnsmessage.ClassINET, otherTTL), dnsmessage.PTRResource{PTR: a.instance})
	}
	if want[1] {
		b.SRVResource(head(a.instance, own, hostTTL), dnsmessage.SRVResource{Port: a.port, Target: a.host})
	}
	if want[2] {
		b.TXTResource(head(a.instance, own, otherTTL), dnsmessage.TXTResource{TXT: a.txt})
	}
	if want[3] {
		for _, ip := range addrs {
			b.AResource(head(a.host, own, hostTTL), dnsmessage.AResource{A: ip.As4()})
		}
	}
	out, err := b.Finish()
	if err != nil {
		return nil // only when the text is far too long
	}
	return out
}

// answer is what to say to a question, or nil when it is not about us. alone
// says that only the one asking wants to know.
func (a *answers) answer(packet []byte, addrs []netip.Addr) (reply []byte, alone bool) {
	var p dnsmessage.Parser
	h, err := p.Start(packet)
	if err != nil || h.Response {
		return nil, false
	}
	want := make([]bool, 4)
	alone = true
	for range 32 {
		q, err := p.Question()
		if err != nil {
			break
		}
		asks := func(name dnsmessage.Name, kind dnsmessage.Type) bool {
			return strings.EqualFold(q.Name.String(), name.String()) && (q.Type == kind || q.Type == dnsmessage.TypeALL)
		}
		hit := false
		for i, r := range []struct {
			name dnsmessage.Name
			kind dnsmessage.Type
		}{{a.service, dnsmessage.TypePTR}, {a.instance, dnsmessage.TypeSRV}, {a.instance, dnsmessage.TypeTXT}, {a.host, dnsmessage.TypeA}} {
			if asks(r.name, r.kind) {
				want[i], hit = true, true
			}
		}
		if hit && q.Class&unicast == 0 {
			alone = false
		}
	}
	if !slices.Contains(want, true) {
		return nil, false
	}
	if want[0] { // whoever finds us wants the rest next
		want = []bool{true, true, true, true}
	}
	if want[1] {
		want[3] = true
	}
	return a.message(want, addrs, true), alone
}

// Browse reports the services of one type whenever they change, the newest
// first, until ctx ends.
func Browse(ctx context.Context, log *slog.Logger, kind string, onChange func([]Found)) error {
	n := open(log)
	defer n.close()
	c, err := newCache(kind)
	if err != nil {
		return err
	}
	pause := time.Second
	// Not everyone who starts at the same moment should ask at the same moment.
	ask := time.NewTimer(time.Duration(20+rand.IntN(100)) * time.Millisecond)
	defer ask.Stop()
	refresh := time.NewTicker(refreshEvery)
	defer refresh.Stop()
	var shown []Found
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ask.C:
			for _, k := range n.list() {
				k.send(question(dnsmessage.Question{Name: c.service, Type: dnsmessage.TypePTR, Class: dnsmessage.ClassINET}))
			}
			ask.Reset(pause)
			pause = min(2*pause, longestPause)
		case <-refresh.C:
			for _, k := range n.refresh() {
				k.send(question(dnsmessage.Question{Name: c.service, Type: dnsmessage.TypePTR, Class: dnsmessage.ClassINET}))
			}
		case p := <-n.packets:
			if missing := c.take(p.data, p.from.on.index, time.Now()); len(missing) > 0 {
				p.from.on.send(question(missing...))
			}
		}
		if now := c.found(time.Now()); !slices.EqualFunc(now, shown, same) {
			shown = now
			onChange(slices.Clone(now))
		}
	}
}

func same(a, b Found) bool {
	return a.Instance == b.Instance && a.Addr == b.Addr && slices.Equal(a.TXT, b.TXT)
}

func question(qs ...dnsmessage.Question) []byte {
	b := dnsmessage.NewBuilder(nil, dnsmessage.Header{})
	b.EnableCompression()
	b.StartQuestions()
	for _, q := range qs {
		b.Question(q)
	}
	out, err := b.Finish()
	if err != nil {
		return nil
	}
	return out
}

// cache is what the network has told us. Names are kept in lower case, since
// they mean the same in any.
type cache struct {
	service dnsmessage.Name
	suffix  string
	entries map[key]*entry
	hosts   map[key]host
	count   int
}

// key is a name on one network: the same device can be on two.
type key struct {
	index int
	name  string
}

type entry struct {
	instance       string
	until          time.Time // of the pointer to it
	port           uint16
	host           string
	txt            []string
	hasSRV, hasTXT bool
	asked          time.Time
	order          int // of appearance
}

type host struct {
	addr  netip.Addr
	until time.Time
}

func newCache(kind string) (*cache, error) {
	name, err := dnsmessage.NewName(kind + ".local.")
	return &cache{service: name, suffix: strings.ToLower("." + kind + ".local."),
		entries: make(map[key]*entry), hosts: make(map[key]host)}, err
}

// take learns from a packet and returns what still has to be asked.
func (c *cache) take(packet []byte, index int, now time.Time) []dnsmessage.Question {
	var p dnsmessage.Parser
	h, err := p.Start(packet)
	if err != nil || !h.Response || p.SkipAllQuestions() != nil {
		return nil
	}
	var records []dnsmessage.Resource
	for _, section := range []struct {
		next func() (dnsmessage.Resource, error)
		skip func() error
	}{{p.Answer, p.SkipAnswer}, {p.Authority, p.SkipAuthority}, {p.Additional, p.SkipAdditional}} {
		for range 256 {
			r, err := section.next()
			if err == dnsmessage.ErrSectionDone {
				break
			}
			if err != nil { // such as a type the parser does not know
				if section.skip() != nil {
					break
				}
				continue
			}
			records = append(records, r)
		}
	}
	until := func(r dnsmessage.Resource) time.Time {
		return now.Add(time.Duration(min(r.Header.TTL, 86400)) * time.Second)
	}
	at := func(name string) *entry {
		k := key{index, strings.ToLower(name)}
		e := c.entries[k]
		if e == nil && strings.HasSuffix(k.name, c.suffix) && len(k.name) > len(c.suffix) && len(c.entries) < maxServices {
			c.count++
			e = &entry{instance: name[:len(name)-len(c.suffix)], order: c.count}
			c.entries[k] = e
		}
		return e
	}
	for _, r := range records {
		name := r.Header.Name.String()
		switch body := r.Body.(type) {
		case *dnsmessage.PTRResource:
			if !strings.EqualFold(name, c.service.String()) {
				continue
			}
			if r.Header.TTL == 0 {
				delete(c.entries, key{index, strings.ToLower(body.PTR.String())})
			} else if e := at(body.PTR.String()); e != nil {
				e.until = until(r)
			}
		case *dnsmessage.SRVResource:
			if r.Header.TTL == 0 {
				delete(c.entries, key{index, strings.ToLower(name)})
			} else if e := at(name); e != nil {
				moved := e.hasSRV && (e.port != body.Port || !strings.EqualFold(e.host, body.Target.String()))
				if moved { // the newest counts when a device shows up twice
					c.count++
					e.order = c.count
				}
				e.port, e.host, e.hasSRV = body.Port, strings.ToLower(body.Target.String()), true
			}
		case *dnsmessage.TXTResource:
			if r.Header.TTL == 0 {
				continue
			}
			if e := at(name); e != nil {
				e.txt, e.hasTXT = slices.Clone(body.TXT), true
			}
		case *dnsmessage.AResource:
			k := key{index, strings.ToLower(name)}
			if _, known := c.hosts[k]; known || len(c.hosts) < maxServices {
				c.hosts[k] = host{netip.AddrFrom4(body.A), until(r)}
			}
		}
	}

	var missing []dnsmessage.Question
	want := func(name string, kinds ...dnsmessage.Type) {
		if n, err := dnsmessage.NewName(name); err == nil && len(missing) < 16 {
			for _, kind := range kinds {
				missing = append(missing, dnsmessage.Question{Name: n, Type: kind, Class: dnsmessage.ClassINET})
			}
		}
	}
	for k, e := range c.entries {
		if k.index != index || !now.Before(e.until) || now.Sub(e.asked) < time.Second {
			continue
		}
		before := len(missing)
		if !e.hasSRV || !e.hasTXT {
			want(e.instance+c.suffix, dnsmessage.TypeSRV, dnsmessage.TypeTXT)
		} else if h, ok := c.hosts[key{index, e.host}]; !ok || !now.Before(h.until) {
			want(e.host, dnsmessage.TypeA)
		}
		if len(missing) > before {
			e.asked = now
		}
	}
	return missing
}

// found lists what is known well enough to connect to, the newest first.
func (c *cache) found(now time.Time) []Found {
	maps.DeleteFunc(c.entries, func(_ key, e *entry) bool { return !e.until.IsZero() && !now.Before(e.until) })
	maps.DeleteFunc(c.hosts, func(_ key, h host) bool { return !now.Before(h.until) })
	type ranked struct {
		Found
		order int
	}
	var list []ranked
	for k, e := range c.entries {
		h, ok := c.hosts[key{k.index, e.host}]
		if e.until.IsZero() || !e.hasSRV || !e.hasTXT || !ok {
			continue
		}
		list = append(list, ranked{Found{e.instance, netip.AddrPortFrom(h.addr, e.port), e.txt}, e.order})
	}
	slices.SortFunc(list, func(a, b ranked) int { return cmp.Compare(b.order, a.order) })
	out := make([]Found, len(list))
	for i, r := range list {
		out[i] = r.Found
	}
	return out
}
