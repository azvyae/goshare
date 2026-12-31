package airdrop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

// AirDrop does not use the Wi-Fi network but a link of Apple's own, AWDL. Owly
// (https://github.com/t4t5/owly) runs that on Linux: its system service owlyd
// lends us the Wi-Fi card and hands over a network interface that reaches
// Apple devices.

const (
	owly      = "io.github.t4t5.Owly"
	owlyPath  = "/io/github/t4t5/Owly"
	owlyRadio = owly + ".Radio1"

	busName = "org.freedesktop.DBus"
	busPath = "/org/freedesktop/DBus"
)

// report is what Owly knows about this computer's Wi-Fi card.
type report struct {
	Mode    string `json:"mode"`
	Channel int    `json:"channel"`
	Missing []struct {
		ID  string `json:"id"` // hardware, backend, or radio
		Say string `json:"say"`
	} `json:"missing"`
	Issues []string `json:"issues"`
}

// pausesWiFi is for cards that cannot do both at once.
func (r report) pausesWiFi() bool { return r.Mode == "exclusive" || r.Mode == "active-monitor" }

// obstacle is what keeps AirDrop from working, if anything. Something the user
// can change, such as Wi-Fi being off, is not for good.
func (r report) obstacle() (say string, forGood bool) {
	for _, m := range r.Missing {
		return m.Say, m.ID != "radio"
	}
	return "", false
}

// owlyClient talks to owlyd.
type owlyClient struct{ conn *dbus.Conn }

func (o owlyClient) radio() dbus.BusObject { return o.conn.Object(owly, owlyPath) }

// installed asks the bus, which leaves owlyd asleep.
func (o owlyClient) installed(ctx context.Context) bool {
	bus := o.conn.Object(busName, busPath)
	for _, method := range []string{".ListActivatableNames", ".ListNames"} {
		var names []string
		if bus.CallWithContext(ctx, busName+method, 0).Store(&names) == nil && slices.Contains(names, owly) {
			return true
		}
	}
	return false
}

func (o owlyClient) probe(ctx context.Context) (report, error) {
	ctx, stop := context.WithTimeout(ctx, 10*time.Second)
	defer stop()
	var (
		raw string
		r   report
	)
	if err := o.radio().CallWithContext(ctx, owlyRadio+".Probe", 0).Store(&raw); err != nil {
		return r, plainError(err)
	}
	return r, json.Unmarshal([]byte(raw), &r)
}

// acquire borrows the Wi-Fi card. It comes back when we release it, when the
// time is up, or when this program ends in any way.
func (o owlyClient) acquire(ctx context.Context, limit time.Duration) (lease uint64, l Link, err error) {
	ctx, stop := context.WithTimeout(ctx, 2*time.Minute) // the user may have to type a password
	defer stop()
	var d map[string]dbus.Variant
	if err := o.radio().CallWithContext(ctx, owlyRadio+".Acquire", dbus.FlagAllowInteractiveAuthorization, uint32(limit/time.Second)).Store(&lease, &d); err != nil {
		return 0, l, plainError(err)
	}
	if l, err = parseLink(d); err != nil {
		o.release(lease)
		return 0, l, err
	}
	return lease, l, nil
}

func parseLink(d map[string]dbus.Variant) (Link, error) {
	var (
		l         Link
		mac, addr string
		index     uint32
	)
	err := errors.Join(d["interface"].Store(&l.Name), d["index"].Store(&index), d["mac"].Store(&mac), d["address"].Store(&addr))
	if err != nil {
		return l, fmt.Errorf("Owly's answer makes no sense: %w", err)
	}
	l.Index = int(index)
	if l.MAC, err = net.ParseMAC(mac); err != nil {
		return l, err
	}
	if len(l.MAC) != 6 {
		return l, fmt.Errorf("not a Wi-Fi address: %s", mac)
	}
	if l.Addr, err = netip.ParseAddr(addr); err != nil {
		return l, err
	}
	l.Burst = Burst{Copies: 1, Pause: 3 * time.Second}
	var b struct{ Copies, Apart, Pause uint32 }
	if v, ok := d["announce"]; ok && v.Store(&b) == nil && b.Copies > 0 {
		l.Burst = Burst{
			Copies: int(min(b.Copies, 256)),
			Apart:  time.Duration(b.Apart) * time.Microsecond,
			Pause:  max(time.Duration(b.Pause)*time.Microsecond, 100*time.Millisecond),
		}
	}
	return l, nil
}

// release returns once Wi-Fi is back.
func (o owlyClient) release(lease uint64) error {
	ctx, stop := context.WithTimeout(context.Background(), 30*time.Second)
	defer stop()
	return plainError(o.radio().CallWithContext(ctx, owlyRadio+".Release", 0, lease).Err)
}

// peers are the Apple devices the radio hears right now.
func (o owlyClient) peers(ctx context.Context) ([]net.HardwareAddr, error) {
	ctx, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	var v dbus.Variant
	if err := o.radio().CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", 0, owlyRadio, "Peers").Store(&v); err != nil {
		return nil, err
	}
	var list []map[string]dbus.Variant
	if err := v.Store(&list); err != nil {
		return nil, err
	}
	var out []net.HardwareAddr
	for _, p := range list {
		text, _ := p["mac"].Value().(string)
		if mac, err := net.ParseMAC(text); err == nil && len(mac) == 6 {
			out = append(out, mac)
		}
	}
	return out, nil
}

// plainError keeps the sentence of Owly's own errors, which are written for
// the person at the computer.
func plainError(err error) error {
	var e dbus.Error
	if errors.As(err, &e) && strings.HasPrefix(e.Name, owly+".Error.") && len(e.Body) > 0 {
		if say, ok := e.Body[0].(string); ok && say != "" {
			return errors.New(say)
		}
	}
	return err
}

// Owly brings Wi-Fi back as the system. A network whose password only this
// user has stays down then, so we look, and bring it back as this user.

const (
	nm       = "org.freedesktop.NetworkManager"
	nmPath   = "/org/freedesktop/NetworkManager"
	nmActive = nm + ".Connection.Active"
)

// wifiConnection is a Wi-Fi network this computer is on.
type wifiConnection struct{ profile, device dbus.ObjectPath }

func activeWiFi(conn *dbus.Conn) []wifiConnection {
	v, err := conn.Object(nm, nmPath).GetProperty(nm + ".ActiveConnections")
	paths, _ := v.Value().([]dbus.ObjectPath)
	if err != nil {
		return nil // no NetworkManager
	}
	var out []wifiConnection
	for _, p := range paths {
		var all map[string]dbus.Variant
		if conn.Object(nm, p).Call("org.freedesktop.DBus.Properties.GetAll", 0, nmActive).Store(&all) != nil {
			continue
		}
		kind, _ := all["Type"].Value().(string)
		profile, _ := all["Connection"].Value().(dbus.ObjectPath)
		devices, _ := all["Devices"].Value().([]dbus.ObjectPath)
		if kind == "802-11-wireless" && len(devices) > 0 {
			out = append(out, wifiConnection{profile, devices[0]})
		}
	}
	return out
}

func restoreWiFi(conn *dbus.Conn, before []wifiConnection) error {
	now := activeWiFi(conn)
	var errs []error
	for _, c := range before {
		if !slices.ContainsFunc(now, func(n wifiConnection) bool { return n.device == c.device }) {
			errs = append(errs, conn.Object(nm, nmPath).Call(nm+".ActivateConnection", 0, c.profile, c.device, dbus.ObjectPath("/")).Err)
		}
	}
	return errors.Join(errs...)
}
