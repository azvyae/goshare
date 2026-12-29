package ble

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/azvyae/goshare/internal/nearby"
	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/prop"
)

const (
	bluez       = "org.bluez"
	ifAdapter   = bluez + ".Adapter1"
	ifDevice    = bluez + ".Device1"
	ifAdverts   = bluez + ".LEAdvertisingManager1"
	ifAdvert    = bluez + ".LEAdvertisement1"
	ifGatt      = bluez + ".GattManager1"
	ifService   = bluez + ".GattService1"
	ifChar      = bluez + ".GattCharacteristic1"
	ifProps     = "org.freedesktop.DBus.Properties"
	ifObjects   = "org.freedesktop.DBus.ObjectManager"
	propsSignal = ifProps + ".PropertiesChanged"

	root         = dbus.ObjectPath("/dev/azvya/GoShare")
	pathReceiver = root + "/receiver"
	pathSender   = root + "/sender"
	pathApple    = root + "/apple"
	pathApp      = root + "/gatt"
	pathService  = pathApp + "/service0"
	pathAdvert   = pathService + "/char0"
	pathWrite    = pathService + "/char1"
	pathNotify   = pathService + "/char2"

	// Listening for phones takes the radio away from other devices: while a
	// scan runs, a sleeping keyboard or mouse cannot reconnect. So it is a
	// short look now and then, never a scan that stays on.
	scanFor   = 3 * time.Second
	scanEvery = 15 * time.Second
	// heardAgain is how long a phone's beacon counts as the same one.
	heardAgain = 10 * time.Second

	retryAfter = 10 * time.Second
)

// Receiver is what phones see of us over Bluetooth.
type Receiver struct {
	ID     nearby.EndpointID
	Device nearby.Device
}

// Status is what the user may need to know about Bluetooth.
type Status int

const (
	StatusUnknown Status = iota
	StatusMissing        // no adapter
	StatusOff
	StatusOn
)

// Radio runs everything Bluetooth. All of it is optional: without Bluetooth
// phones on the same network still find us.
type Radio struct {
	Log *slog.Logger
	// OnConn gets connections from phones that reached us over Bluetooth.
	OnConn func(net.Conn)
	// OnSender is called when a phone nearby starts looking for devices.
	OnSender func()
	OnStatus func(Status)

	mu       sync.Mutex
	receiver *Receiver
	sending  bool
	apple    bool
	full     []byte // advertisement being served

	wake  chan struct{}
	conn  *dbus.Conn
	weave *weaveServer
}

func NewRadio(log *slog.Logger) *Radio {
	return &Radio{Log: log, wake: make(chan struct{}, 1)}
}

// SetReceiver makes us visible to phones, or hides us when r is nil.
func (r *Radio) SetReceiver(rc *Receiver) {
	r.mu.Lock()
	r.receiver = rc
	r.mu.Unlock()
	r.poke()
}

// SetSending turns the beacon on that makes phones show themselves.
func (r *Radio) SetSending(on bool) {
	r.mu.Lock()
	r.sending = on
	r.mu.Unlock()
	r.poke()
}

// SetApple turns the beacon on that wakes AirDrop on iPhones, iPads and Macs.
// Without it they do not answer.
func (r *Radio) SetApple(on bool) {
	r.mu.Lock()
	changed := r.apple != on
	r.apple = on
	r.mu.Unlock()
	if changed {
		r.poke()
	}
}

func (r *Radio) poke() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

// Run keeps Bluetooth in the wanted state until ctx ends. It follows the
// adapter being switched off and on, unplugged, and reset by a suspend.
func (r *Radio) Run(ctx context.Context) error {
	conn, err := dbus.ConnectSystemBus(dbus.WithSignalHandler(dbus.NewSequentialSignalHandler()))
	if err != nil {
		return err
	}
	defer conn.Close() // BlueZ drops everything we registered with it
	r.conn = conn
	signals := make(chan *dbus.Signal, 256)
	for _, m := range [][]dbus.MatchOption{
		{dbus.WithMatchSender(bluez), dbus.WithMatchInterface(ifObjects)},
		{dbus.WithMatchSender(bluez), dbus.WithMatchInterface(ifProps), dbus.WithMatchArg(0, ifAdapter)},
		{dbus.WithMatchInterface("org.freedesktop.DBus"), dbus.WithMatchMember("NameOwnerChanged"), dbus.WithMatchArg(0, bluez)},
		{dbus.WithMatchInterface("org.freedesktop.login1.Manager"), dbus.WithMatchMember("PrepareForSleep")},
	} {
		if err := conn.AddMatchSignal(m...); err != nil {
			return err
		}
	}
	conn.Signal(signals)
	if err := r.export(); err != nil {
		return err
	}

	var (
		on        = &onAir{radio: r}
		status    = StatusUnknown
		scanTimer = time.NewTimer(time.Second)
		scanning  bool
		heard     time.Time
		retry     <-chan time.Time
	)
	defer scanTimer.Stop()
	apply := func(fresh bool) {
		retry = nil
		if fresh {
			on.forget()
			scanning = false
		}
		adapter, st := r.findAdapter(ctx)
		if st != status {
			status = st
			r.OnStatus(st)
		}
		if st != StatusOn {
			on.forget()
			return
		}
		if err := on.apply(ctx, adapter); err != nil {
			r.Log.Warn("Bluetooth is not fully set up", "err", err)
			retry = time.After(retryAfter)
		}
	}
	apply(true)
	for {
		select {
		case <-ctx.Done():
			if scanning {
				r.stopScan(on.adapter)
			}
			on.clear()
			return nil
		case <-r.wake:
			apply(false)
		case <-retry:
			apply(false)
		case <-scanTimer.C:
			r.mu.Lock()
			wanted := r.receiver != nil && !r.sending && !r.apple
			r.mu.Unlock()
			switch {
			case scanning:
				r.stopScan(on.adapter)
				scanning = false
				scanTimer.Reset(scanEvery - scanFor)
			case wanted && on.adapter != "":
				scanning = r.startScan(on.adapter)
				scanTimer.Reset(scanFor)
			default:
				scanTimer.Reset(scanEvery)
			}
		case s := <-signals:
			if s == nil {
				return errors.New("lost the system bus")
			}
			switch {
			case s.Name == "org.freedesktop.login1.Manager.PrepareForSleep":
				if len(s.Body) == 1 && s.Body[0] == false {
					apply(true)
				}
			case s.Name == "org.freedesktop.DBus.NameOwnerChanged":
				apply(true)
			case isSenderBeacon(s):
				if time.Since(heard) > heardAgain {
					r.Log.Debug("a phone nearby is looking for devices")
					r.OnSender()
				}
				heard = time.Now()
			case adapterChanged(s):
				apply(true)
			}
		}
	}
}

// adapterChanged is for adapters coming, going and being switched on or off.
func adapterChanged(s *dbus.Signal) bool {
	switch s.Name {
	case propsSignal:
		if len(s.Body) < 2 || s.Body[0] != ifAdapter {
			return false
		}
		changed, _ := s.Body[1].(map[string]dbus.Variant)
		_, ok := changed["Powered"]
		return ok
	case ifObjects + ".InterfacesAdded":
		if len(s.Body) < 2 {
			return false
		}
		added, _ := s.Body[1].(map[string]map[string]dbus.Variant)
		_, ok := added[ifAdapter]
		return ok
	case ifObjects + ".InterfacesRemoved":
		if len(s.Body) < 2 {
			return false
		}
		removed, _ := s.Body[1].([]string)
		for _, i := range removed {
			if i == ifAdapter {
				return true
			}
		}
	}
	return false
}

// isSenderBeacon recognises a device with a phone's "wants to share" beacon.
func isSenderBeacon(s *dbus.Signal) bool {
	if len(s.Body) < 2 {
		return false
	}
	var props map[string]dbus.Variant
	switch s.Name {
	case ifObjects + ".InterfacesAdded":
		added, _ := s.Body[1].(map[string]map[string]dbus.Variant)
		props = added[ifDevice]
	case propsSignal:
		if s.Body[0] == ifDevice {
			props, _ = s.Body[1].(map[string]dbus.Variant)
		}
	}
	data, _ := props["ServiceData"].Value().(map[string]dbus.Variant)
	_, ok := data[uuidSender]
	return ok
}

func (r *Radio) findAdapter(ctx context.Context) (dbus.ObjectPath, Status) {
	var objects map[dbus.ObjectPath]map[string]map[string]dbus.Variant
	if err := r.conn.Object(bluez, "/").CallWithContext(ctx, ifObjects+".GetManagedObjects", dbus.FlagNoAutoStart).Store(&objects); err != nil {
		return "", StatusMissing
	}
	best, status := dbus.ObjectPath(""), StatusMissing
	for path, ifs := range objects {
		a, ok := ifs[ifAdapter]
		if !ok || ifs[ifAdverts] == nil || ifs[ifGatt] == nil {
			continue
		}
		st := StatusOff
		if on, _ := a["Powered"].Value().(bool); on {
			st = StatusOn
		}
		if st > status || st == status && path < best {
			best, status = path, st
		}
	}
	return best, status
}

var deviceProps = []dbus.MatchOption{
	dbus.WithMatchSender(bluez), dbus.WithMatchInterface(ifProps), dbus.WithMatchArg(0, ifDevice),
}

func (r *Radio) startScan(adapter dbus.ObjectPath) bool {
	a := r.conn.Object(bluez, adapter)
	if err := r.conn.AddMatchSignal(deviceProps...); err != nil {
		return false
	}
	err := a.Call(ifAdapter+".SetDiscoveryFilter", 0, map[string]any{"Transport": "le", "DuplicateData": true}).Err
	if err == nil {
		err = a.Call(ifAdapter+".StartDiscovery", 0).Err
	}
	if err != nil {
		r.Log.Debug("cannot listen for phones", "err", err)
		r.conn.RemoveMatchSignal(deviceProps...)
		return false
	}
	return true
}

func (r *Radio) stopScan(adapter dbus.ObjectPath) {
	r.conn.Object(bluez, adapter).Call(ifAdapter+".StopDiscovery", 0)
	r.conn.RemoveMatchSignal(deviceProps...)
}

// onAir is what BlueZ currently has from us.
type onAir struct {
	radio    *Radio
	adapter  dbus.ObjectPath
	gatt     bool
	receiver *Receiver
	sending  bool
	apple    bool
}

// forget is for when BlueZ has lost our registrations, or may have. Asking to
// remove what is not there does no harm.
func (o *onAir) forget() {
	o.clear()
	o.radio.weave.drop()
	*o = onAir{radio: o.radio}
}

func (o *onAir) clear() {
	if o.adapter == "" {
		return
	}
	a := o.radio.conn.Object(bluez, o.adapter)
	if o.receiver != nil {
		a.Call(ifAdverts+".UnregisterAdvertisement", 0, pathReceiver)
		o.receiver = nil
	}
	if o.sending {
		a.Call(ifAdverts+".UnregisterAdvertisement", 0, pathSender)
		o.sending = false
	}
	if o.apple {
		a.Call(ifAdverts+".UnregisterAdvertisement", 0, pathApple)
		o.apple = false
	}
	if o.gatt {
		a.Call(ifGatt+".UnregisterApplication", 0, pathApp)
		o.gatt = false
	}
}

// apply brings BlueZ in line with what is wanted.
func (o *onAir) apply(ctx context.Context, adapter dbus.ObjectPath) error {
	if o.adapter != adapter {
		o.forget()
		o.adapter = adapter
	}
	r := o.radio
	r.mu.Lock()
	want, sending, apple := r.receiver, r.sending, r.apple
	r.mu.Unlock()
	a := r.conn.Object(bluez, adapter)
	none := map[string]dbus.Variant{}
	var errs []error

	if o.receiver != nil && (want == nil || *want != *o.receiver) {
		a.CallWithContext(ctx, ifAdverts+".UnregisterAdvertisement", 0, pathReceiver)
		o.receiver = nil
	}
	if want != nil && !o.gatt {
		if err := a.CallWithContext(ctx, ifGatt+".RegisterApplication", 0, pathApp, none).Err; err != nil {
			errs = append(errs, err)
		} else {
			o.gatt = true
		}
	}
	if want != nil && o.gatt && o.receiver == nil {
		full := fullAdvert(want.ID, want.Device)
		r.mu.Lock()
		r.full = full
		r.mu.Unlock()
		err := r.exportAdvert(pathReceiver, map[string]*prop.Prop{
			"Type":         {Value: "peripheral"},
			"ServiceUUIDs": {Value: []string{uuidReceiver}},
			"ServiceData":  {Value: map[string]dbus.Variant{uuidReceiver: dbus.MakeVariant(advertHeader(full))}},
			"Discoverable": {Value: true},
		})
		if err == nil {
			err = a.CallWithContext(ctx, ifAdverts+".RegisterAdvertisement", 0, pathReceiver, none).Err
		}
		if err != nil {
			errs = append(errs, err)
		} else {
			copied := *want
			o.receiver = &copied
			r.Log.Info("visible over Bluetooth", "adapter", adapter)
		}
	}
	if o.sending && !sending {
		a.CallWithContext(ctx, ifAdverts+".UnregisterAdvertisement", 0, pathSender)
		o.sending = false
	}
	if sending && !o.sending {
		err := r.exportAdvert(pathSender, map[string]*prop.Prop{
			"Type":        {Value: "broadcast"},
			"ServiceData": {Value: map[string]dbus.Variant{uuidSender: dbus.MakeVariant(senderBeacon)}},
		})
		if err == nil {
			err = a.CallWithContext(ctx, ifAdverts+".RegisterAdvertisement", 0, pathSender, none).Err
		}
		if err != nil {
			errs = append(errs, err)
		} else {
			o.sending = true
		}
	}
	if o.apple && !apple {
		a.CallWithContext(ctx, ifAdverts+".UnregisterAdvertisement", 0, pathApple)
		o.apple = false
	}
	if apple && !o.apple {
		err := r.exportAdvert(pathApple, map[string]*prop.Prop{
			"Type":             {Value: "peripheral"},
			"ManufacturerData": {Value: map[uint16]dbus.Variant{appleCompany: dbus.MakeVariant(appleBeacon())}},
			"MinInterval":      {Value: uint32(100)}, // milliseconds, as Apple devices do
			"MaxInterval":      {Value: uint32(100)},
		})
		if err == nil {
			err = a.CallWithContext(ctx, ifAdverts+".RegisterAdvertisement", 0, pathApple, none).Err
		}
		if err != nil {
			errs = append(errs, err)
		} else {
			o.apple = true
			r.Log.Info("waking Apple devices over Bluetooth", "adapter", adapter)
		}
	}
	return errors.Join(errs...)
}

// advert is the object BlueZ calls when it drops an advertisement itself.
type advert struct{}

func (advert) Release() *dbus.Error { return nil }

func (r *Radio) exportAdvert(path dbus.ObjectPath, props map[string]*prop.Prop) error {
	if err := r.conn.Export(advert{}, path, ifAdvert); err != nil {
		return err
	}
	_, err := prop.Export(r.conn, path, prop.Map{ifAdvert: props})
	return err
}

// export puts the GATT service on the bus: the full advertisement to read, and
// the two halves of the Weave transport.
func (r *Radio) export() error {
	r.weave = &weaveServer{
		log: r.Log,
		notify: func(p []byte) error {
			return r.conn.Emit(pathNotify, propsSignal, ifChar, map[string]dbus.Variant{"Value": dbus.MakeVariant(p)}, []string{})
		},
		connected: func(device string) bool {
			v, err := r.conn.Object(bluez, dbus.ObjectPath(device)).GetProperty(ifDevice + ".Connected")
			on, _ := v.Value().(bool)
			return err == nil && on
		},
		accept: r.OnConn,
	}
	objects := map[dbus.ObjectPath]prop.Map{
		pathService: {ifService: {"UUID": {Value: uuidReceiver}, "Primary": {Value: true}}},
		pathAdvert:  {ifChar: charProps(uuidAdvert, "read")},
		// Only confirmed writes: they arrive one at a time and in order.
		pathWrite:  {ifChar: charProps(uuidWrite, "write")},
		pathNotify: {ifChar: charProps(uuidNotify, "notify", "indicate")},
	}
	managed := make(managedObjects)
	for path, m := range objects {
		if _, err := prop.Export(r.conn, path, m); err != nil {
			return err
		}
		managed[path] = make(map[string]map[string]dbus.Variant)
		for iface, props := range m {
			managed[path][iface] = make(map[string]dbus.Variant)
			for name, p := range props {
				managed[path][iface][name] = dbus.MakeVariant(p.Value)
			}
		}
	}
	return errors.Join(
		r.conn.Export(managed, pathApp, ifObjects),
		r.conn.Export(advertChar{r}, pathAdvert, ifChar),
		r.conn.Export(writeChar{r}, pathWrite, ifChar),
		r.conn.Export(notifyChar{r}, pathNotify, ifChar),
	)
}

func charProps(uuid string, flags ...string) map[string]*prop.Prop {
	return map[string]*prop.Prop{"UUID": {Value: uuid}, "Service": {Value: pathService}, "Flags": {Value: flags}}
}

type managedObjects map[dbus.ObjectPath]map[string]map[string]dbus.Variant

func (m managedObjects) GetManagedObjects() (managedObjects, *dbus.Error) { return m, nil }

type options map[string]dbus.Variant

func (o options) device() string {
	p, _ := o["device"].Value().(dbus.ObjectPath)
	return string(p)
}

func (o options) number(key string) int {
	n, _ := o[key].Value().(uint16)
	return int(n)
}

type advertChar struct{ r *Radio }

func (c advertChar) ReadValue(o options) ([]byte, *dbus.Error) {
	c.r.mu.Lock()
	full := c.r.full
	c.r.mu.Unlock()
	return full[min(o.number("offset"), len(full)):], nil
}

type writeChar struct{ r *Radio }

func (c writeChar) WriteValue(value []byte, o options) *dbus.Error {
	c.r.weave.write(o.device(), o.number("mtu"), value)
	return nil
}

type notifyChar struct{ r *Radio }

func (notifyChar) StartNotify() *dbus.Error { return nil }
func (notifyChar) Confirm() *dbus.Error     { return nil }

func (c notifyChar) StopNotify() *dbus.Error {
	c.r.weave.drop()
	return nil
}
