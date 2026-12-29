package ble

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/azvyae/goshare/internal/winrt/datasection"
	"github.com/azvyae/goshare/internal/winrt/radios"
	"github.com/azvyae/goshare/internal/winrt/session"
	"github.com/go-ole/go-ole"
	"github.com/saltosystems/winrt-go"
	"github.com/saltosystems/winrt-go/windows/devices/bluetooth"
	"github.com/saltosystems/winrt-go/windows/devices/bluetooth/advertisement"
	gatt "github.com/saltosystems/winrt-go/windows/devices/bluetooth/genericattributeprofile"
	"github.com/saltosystems/winrt-go/windows/foundation"
	"github.com/saltosystems/winrt-go/windows/foundation/collections"
	"github.com/saltosystems/winrt-go/windows/storage/streams"
)

const (
	// serviceData is the kind of advertisement data that a 16-bit service
	// number and its data are in.
	serviceData  = 0x16
	senderNumber = 0xFE2C

	// checkEvery is how often we look whether Bluetooth is on, and whether
	// Windows is still sending what we asked for.
	checkEvery = 10 * time.Second
	patience   = 10 * time.Second // for Windows to answer
)

// system is what the Radio needs of Windows.
type system struct{}

// Run keeps Bluetooth in the wanted state until ctx ends. It follows the
// adapter being switched off and on, unplugged, and reset by a suspend.
func (r *Radio) Run(ctx context.Context) error {
	// While this thread is part of the multithreaded apartment, so are all
	// others that have not chosen one: goroutines and Windows' own callbacks.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const multithreaded = 1
	if err := ole.RoInitialize(multithreaded); err != nil && !alreadyDone(err) {
		return err
	}
	defer ole.CoUninitialize()

	on := &onAir{radio: r, sessions: make(map[string]*gatt.GattSession)}
	r.weave = &weaveServer{log: r.Log, notify: on.notify, connected: on.connected, accept: r.OnConn}
	defer on.clear()

	var (
		status    = StatusUnknown
		scan      *scanner
		scanning  bool
		scanTimer = time.NewTimer(time.Second)
		check     = time.NewTicker(checkEvery)
		retry     <-chan time.Time
		senders   = make(chan struct{}, 1)
		heard     time.Time
	)
	defer scanTimer.Stop()
	defer check.Stop()
	defer func() {
		if scan != nil {
			scan.stop()
		}
	}()
	apply := func() {
		retry = nil
		st, err := adapterStatus(ctx)
		if err != nil {
			r.Log.Debug("cannot tell whether Bluetooth is on", "err", err)
		}
		if st != status {
			status = st
			r.OnStatus(st)
		}
		if st != StatusOn {
			on.clear()
			return
		}
		on.dropDead()
		if err := on.apply(ctx); err != nil {
			r.Log.Warn("Bluetooth is not fully set up", "err", err)
			retry = time.After(retryAfter)
		}
	}
	apply()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-r.wake:
			apply()
		case <-retry:
			apply()
		case <-check.C:
			if retry == nil {
				apply()
			}
		case <-scanTimer.C:
			r.mu.Lock()
			wanted := r.receiver != nil && !r.sending && !r.apple
			r.mu.Unlock()
			switch {
			case scanning:
				scan.stop()
				scanning = false
				scanTimer.Reset(scanEvery - scanFor)
			case wanted && status == StatusOn:
				err := guard(func() (err error) {
					if scan == nil {
						if scan, err = newScanner(senders); err != nil {
							return err
						}
					}
					return scan.watcher.Start()
				})
				if err != nil {
					r.Log.Debug("cannot listen for phones", "err", err)
				}
				scanning = err == nil
				scanTimer.Reset(scanFor)
			default:
				scanTimer.Reset(scanEvery)
			}
		case <-senders:
			if time.Since(heard) > heardAgain {
				r.Log.Debug("a phone nearby is looking for devices")
				r.OnSender()
			}
			heard = time.Now()
		}
	}
}

func alreadyDone(err error) bool {
	const falseButFine = 1
	var e *ole.OleError
	return errors.As(err, &e) && e.Code() == falseButFine
}

// guard turns a panic into an error. The bindings panic when this version of
// Windows does not have what they ask for.
func guard(f func() error) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("Windows does not have this: %v", p)
		}
	}()
	return f()
}

// await waits for Windows to finish something, and returns the result.
func await(ctx context.Context, op *foundation.IAsyncOperation, err error) (unsafe.Pointer, error) {
	if err != nil {
		return nil, err
	}
	defer op.Release()
	info := (*foundation.IAsyncInfo)(unsafe.Pointer(op.MustQueryInterface(ole.NewGUID(foundation.GUIDIAsyncInfo))))
	defer info.Release()
	ctx, stop := context.WithTimeout(ctx, patience)
	defer stop()
	for pause := time.Millisecond; ; pause = min(2*pause, 50*time.Millisecond) {
		status, err := info.GetStatus()
		if err != nil {
			return nil, err
		}
		switch status {
		case foundation.AsyncStatusCompleted:
			return op.GetResults()
		case foundation.AsyncStatusCanceled:
			return nil, context.Canceled
		case foundation.AsyncStatusError:
			code, err := info.GetErrorCode()
			if err != nil {
				return nil, err
			}
			return nil, ole.NewError(uintptr(uint32(code.Value)))
		}
		select {
		case <-time.After(pause):
		case <-ctx.Done():
			info.Cancel()
			return nil, ctx.Err()
		}
	}
}

func adapterStatus(ctx context.Context) (status Status, err error) {
	status = StatusMissing
	err = guard(func() error {
		op, err := radios.RadioGetRadiosAsync()
		result, err := await(ctx, op, err)
		if err != nil {
			return err
		}
		list := (*collections.IVectorView)(result)
		defer list.Release()
		n, err := list.GetSize()
		if err != nil {
			return err
		}
		for i := range n {
			p, err := list.GetAt(i)
			if err != nil {
				return err
			}
			radio := (*radios.Radio)(p)
			kind, err1 := radio.GetKind()
			state, err2 := radio.GetState()
			radio.Release()
			if err := errors.Join(err1, err2); err != nil {
				return err
			}
			if kind != radios.RadioKindBluetooth {
				continue
			}
			if state == radios.RadioStateOn {
				status = StatusOn
			} else {
				status = max(status, StatusOff)
			}
		}
		return nil
	})
	return status, err
}

// buffer copies bytes to where Windows wants them.
func buffer(b []byte) (*streams.IBuffer, error) {
	w, err := streams.NewDataWriter()
	if err != nil {
		return nil, err
	}
	defer w.Release()
	defer w.Close()
	if err := w.WriteBytes(uint32(len(b)), b); err != nil {
		return nil, err
	}
	return w.DetachBuffer()
}

func fromBuffer(b *streams.IBuffer) ([]byte, error) {
	defer b.Release()
	n, err := b.GetLength()
	if err != nil || n == 0 {
		return nil, err
	}
	rd, err := streams.DataReaderFromBuffer(b)
	if err != nil {
		return nil, err
	}
	defer rd.Release()
	return rd.ReadBytes(n)
}

// guid reads an ID in its usual form.
func guid(s string) syscall.GUID { return syscall.GUID(*ole.NewGUID(s)) }

// event is a handler for one kind of event. It lives as long as the app does.
func event(sender, args string, f func(args unsafe.Pointer)) *foundation.TypedEventHandler {
	iid := winrt.ParameterizedInstanceGUID(foundation.GUIDTypedEventHandler, sender, args)
	return foundation.NewTypedEventHandler(ole.NewGUID(iid), func(_ *foundation.TypedEventHandler, _, args unsafe.Pointer) {
		f(args)
	})
}

// scanner listens for phones that want to share.
type scanner struct {
	watcher *advertisement.BluetoothLEAdvertisementWatcher
}

func newScanner(heard chan<- struct{}) (*scanner, error) {
	w, err := advertisement.NewBluetoothLEAdvertisementWatcher()
	if err != nil {
		return nil, err
	}
	_, err = w.AddReceived(event(advertisement.SignatureBluetoothLEAdvertisementWatcher, advertisement.SignatureBluetoothLEAdvertisementReceivedEventArgs, func(args unsafe.Pointer) {
		err := guard(func() error {
			if isSenderBeacon((*advertisement.BluetoothLEAdvertisementReceivedEventArgs)(args)) {
				select {
				case heard <- struct{}{}:
				default:
				}
			}
			return nil
		})
		_ = err // an advertisement we cannot read is not one of ours
	}))
	return &scanner{w}, err
}

func (s *scanner) stop() { _ = guard(s.watcher.Stop) }

// isSenderBeacon recognises a device with a phone's "wants to share" beacon.
func isSenderBeacon(args *advertisement.BluetoothLEAdvertisementReceivedEventArgs) bool {
	ad, err := args.GetAdvertisement()
	if err != nil {
		return false
	}
	defer ad.Release()
	sections, err := ad.GetDataSections()
	if err != nil {
		return false
	}
	defer sections.Release()
	n, _ := sections.GetSize()
	for i := range n {
		p, err := sections.GetAt(i)
		if err != nil {
			return false
		}
		section := (*datasection.BluetoothLEAdvertisementDataSection)(p)
		kind, _ := section.GetDataType()
		var data []byte
		if kind == serviceData {
			if b, err := section.GetData(); err == nil {
				data, _ = fromBuffer(b)
			}
		}
		section.Release()
		if len(data) >= 2 && binary.LittleEndian.Uint16(data) == senderNumber {
			return true
		}
	}
	return false
}

// onAir is what Windows currently has from us.
type onAir struct {
	radio    *Radio
	provider *gatt.GattServiceProvider
	notifier *gatt.GattLocalCharacteristic
	receiver *Receiver
	sender   *advertisement.BluetoothLEAdvertisementPublisher
	apple    *advertisement.BluetoothLEAdvertisementPublisher

	mu       sync.Mutex
	sessions map[string]*gatt.GattSession // by device
}

func (o *onAir) clear() {
	o.hide()
	o.silence(&o.sender)
	o.silence(&o.apple)
	o.radio.weave.drop()
}

func (o *onAir) hide() {
	if o.receiver != nil {
		_ = guard(o.provider.StopAdvertising)
		o.receiver = nil
	}
}

func (o *onAir) silence(p **advertisement.BluetoothLEAdvertisementPublisher) {
	if *p != nil {
		_ = guard((*p).Stop)
		(*p).Release()
		*p = nil
	}
}

// dropDead forgets what Windows has stopped by itself, such as when Bluetooth
// was off for a moment, so that apply starts it again.
func (o *onAir) dropDead() {
	for _, p := range []**advertisement.BluetoothLEAdvertisementPublisher{&o.sender, &o.apple} {
		if *p == nil {
			continue
		}
		st, err := (*p).GetStatus()
		if err != nil || st == advertisement.BluetoothLEAdvertisementPublisherStatusStopped || st == advertisement.BluetoothLEAdvertisementPublisherStatusAborted {
			o.radio.Log.Debug("a Bluetooth beacon has stopped", "status", st, "err", err)
			o.silence(p)
		}
	}
	if o.receiver != nil {
		st, err := o.provider.GetAdvertisementStatus()
		if err != nil || st == gatt.GattServiceProviderAdvertisementStatusStopped || st == gatt.GattServiceProviderAdvertisementStatusAborted {
			o.radio.Log.Debug("no longer visible over Bluetooth", "status", st, "err", err)
			o.hide()
		}
	}
}

// apply brings Windows in line with what is wanted.
func (o *onAir) apply(ctx context.Context) error {
	r := o.radio
	r.mu.Lock()
	want, sending, apple := r.receiver, r.sending, r.apple
	r.mu.Unlock()
	var errs []error

	if o.receiver != nil && (want == nil || *want != *o.receiver) {
		o.hide()
	}
	if want != nil && o.receiver == nil {
		errs = append(errs, guard(func() error { return o.show(ctx, *want) }))
	}
	if !sending {
		o.silence(&o.sender)
	} else if o.sender == nil {
		errs = append(errs, guard(func() error {
			data := binary.LittleEndian.AppendUint16(nil, senderNumber)
			b, err := buffer(append(data, senderBeacon...))
			if err != nil {
				return err
			}
			defer b.Release()
			section, err := datasection.BluetoothLEAdvertisementDataSectionCreate(serviceData, b)
			if err != nil {
				return err
			}
			defer section.Release()
			o.sender, err = beacon((*advertisement.BluetoothLEAdvertisement).GetDataSections, unsafe.Pointer(section))
			return err
		}))
	}
	if !apple {
		o.silence(&o.apple)
	} else if o.apple == nil {
		errs = append(errs, guard(func() error {
			b, err := buffer(appleBeacon())
			if err != nil {
				return err
			}
			defer b.Release()
			data, err := advertisement.BluetoothLEManufacturerDataCreate(appleCompany, b)
			if err != nil {
				return err
			}
			defer data.Release()
			o.apple, err = beacon((*advertisement.BluetoothLEAdvertisement).GetManufacturerData, unsafe.Pointer(data))
			if err == nil {
				r.Log.Info("waking Apple devices over Bluetooth")
			}
			return err
		}))
	}
	return errors.Join(errs...)
}

// beacon starts an advertisement with one piece of data, in the list it
// belongs to.
func beacon(list func(*advertisement.BluetoothLEAdvertisement) (*collections.IVector, error), data unsafe.Pointer) (*advertisement.BluetoothLEAdvertisementPublisher, error) {
	p, err := advertisement.NewBluetoothLEAdvertisementPublisher()
	if err != nil {
		return nil, err
	}
	err = func() error {
		ad, err := p.GetAdvertisement()
		if err != nil {
			return err
		}
		defer ad.Release()
		v, err := list(ad)
		if err != nil {
			return err
		}
		defer v.Release()
		if err := v.Append(data); err != nil {
			return err
		}
		return p.Start()
	}()
	if err != nil {
		p.Release()
		return nil, err
	}
	return p, nil
}

// show makes us visible: the header is broadcast, the rest is for phones that
// connect to read.
func (o *onAir) show(ctx context.Context, want Receiver) error {
	if o.provider == nil {
		if err := o.serve(ctx); err != nil {
			return err
		}
	}
	full := fullAdvert(want.ID, want.Device)
	o.radio.mu.Lock()
	o.radio.full = full
	o.radio.mu.Unlock()

	params, err := gatt.NewGattServiceProviderAdvertisingParameters()
	if err != nil {
		return err
	}
	defer params.Release()
	header, err := buffer(advertHeader(full))
	if err != nil {
		return err
	}
	defer header.Release()
	err = errors.Join(params.SetIsConnectable(true), params.SetIsDiscoverable(true), params.SetServiceData(header))
	if err == nil {
		err = o.provider.StartAdvertisingWithParameters(params)
	}
	if err != nil {
		return err
	}
	o.receiver = &want
	o.radio.Log.Info("visible over Bluetooth")
	return nil
}

// serve offers the full advertisement to read, and the two halves of the Weave
// transport.
func (o *onAir) serve(ctx context.Context) error {
	op, err := gatt.GattServiceProviderCreateAsync(guid(uuidReceiver))
	p, err := await(ctx, op, err)
	if err != nil {
		return err
	}
	result := (*gatt.GattServiceProviderResult)(p)
	defer result.Release()
	if code, err := result.GetError(); err != nil || code != bluetooth.BluetoothErrorSuccess {
		return fmt.Errorf("Windows does not offer our Bluetooth service: error %d, %w", code, orUnknown(err))
	}
	provider, err := result.GetServiceProvider()
	if err != nil {
		return err
	}
	service, err := provider.GetService()
	if err != nil {
		return err
	}
	defer service.Release()
	add := func(uuid string, props gatt.GattCharacteristicProperties) (*gatt.GattLocalCharacteristic, error) {
		params, err := gatt.NewGattLocalCharacteristicParameters()
		if err != nil {
			return nil, err
		}
		defer params.Release()
		if err := params.SetCharacteristicProperties(props); err != nil {
			return nil, err
		}
		op, err := service.CreateCharacteristicAsync(guid(uuid), params)
		p, err := await(ctx, op, err)
		if err != nil {
			return nil, err
		}
		result := (*gatt.GattLocalCharacteristicResult)(p)
		defer result.Release()
		if code, err := result.GetError(); err != nil || code != bluetooth.BluetoothErrorSuccess {
			return nil, fmt.Errorf("Windows does not offer %s over Bluetooth: error %d, %w", uuid, code, orUnknown(err))
		}
		return result.GetCharacteristic()
	}
	advert, err := add(uuidAdvert, gatt.GattCharacteristicPropertiesRead)
	if err != nil {
		return err
	}
	// Only confirmed writes: they arrive one at a time and in order.
	write, err := add(uuidWrite, gatt.GattCharacteristicPropertiesWrite)
	if err != nil {
		return err
	}
	notify, err := add(uuidNotify, gatt.GattCharacteristicPropertiesNotify|gatt.GattCharacteristicPropertiesIndicate)
	if err != nil {
		return err
	}
	_, err1 := advert.AddReadRequested(event(gatt.SignatureGattLocalCharacteristic, gatt.SignatureGattReadRequestedEventArgs, o.readRequested))
	_, err2 := write.AddWriteRequested(event(gatt.SignatureGattLocalCharacteristic, gatt.SignatureGattWriteRequestedEventArgs, o.writeRequested))
	_, err3 := notify.AddSubscribedClientsChanged(event(gatt.SignatureGattLocalCharacteristic, "cinterface(IInspectable)", func(unsafe.Pointer) {
		_ = guard(func() error {
			list, err := notify.GetSubscribedClients()
			if err != nil {
				return err
			}
			defer list.Release()
			if n, err := list.GetSize(); err == nil && n == 0 {
				go o.radio.weave.drop()
			}
			return nil
		})
	}))
	if err := errors.Join(err1, err2, err3); err != nil {
		return err
	}
	o.provider, o.notifier = provider, notify
	return nil
}

func orUnknown(err error) error {
	if err == nil {
		return errors.New("no further details")
	}
	return err
}

// The two handlers below answer from a goroutine: the request itself has to be
// waited for, and Windows' thread is not ours to hold up.

func (o *onAir) readRequested(p unsafe.Pointer) {
	args := (*gatt.GattReadRequestedEventArgs)(p)
	args.AddRef()
	deferral, err := args.GetDeferral()
	if err != nil {
		args.Release()
		return
	}
	go func() {
		defer args.Release()
		defer deferral.Release()
		defer deferral.Complete()
		err := guard(func() error {
			op, err := args.GetRequestAsync()
			p, err := await(context.Background(), op, err)
			if err != nil || p == nil {
				return orUnknown(err)
			}
			request := (*gatt.GattReadRequest)(p)
			defer request.Release()
			at, err := request.GetOffset()
			if err != nil {
				return err
			}
			o.radio.mu.Lock()
			full := o.radio.full
			o.radio.mu.Unlock()
			b, err := buffer(full[min(int(at), len(full)):])
			if err != nil {
				return err
			}
			defer b.Release()
			return request.RespondWithValue(b)
		})
		if err != nil {
			o.radio.Log.Debug("cannot answer a phone over Bluetooth", "err", err)
		}
	}()
}

func (o *onAir) writeRequested(p unsafe.Pointer) {
	args := (*gatt.GattWriteRequestedEventArgs)(p)
	args.AddRef()
	deferral, err := args.GetDeferral()
	if err != nil {
		args.Release()
		return
	}
	go func() {
		defer args.Release()
		defer deferral.Release()
		defer deferral.Complete()
		err := guard(func() error {
			device, mtu, err := o.session(args)
			if err != nil {
				return err
			}
			op, err := args.GetRequestAsync()
			p, err := await(context.Background(), op, err)
			if err != nil || p == nil {
				return orUnknown(err)
			}
			request := (*gatt.GattWriteRequest)(p)
			defer request.Release()
			b, err := request.GetValue()
			if err != nil {
				return err
			}
			data, err := fromBuffer(b)
			if err != nil {
				return err
			}
			o.radio.weave.write(device, mtu, bytes.Clone(data))
			// The phone goes on once it hears this, which keeps its packets in
			// order and a fast one from getting ahead of us.
			return request.Respond()
		})
		if err != nil {
			o.radio.Log.Debug("cannot read from a phone over Bluetooth", "err", err)
		}
	}()
}

// session is who is writing, and what one packet on that link carries. It is
// kept to look up later whether the phone is still there.
func (o *onAir) session(args *gatt.GattWriteRequestedEventArgs) (device string, mtu int, err error) {
	s, err := args.GetSession()
	if err != nil {
		return "", 0, err
	}
	id, err := (*session.GattSession)(unsafe.Pointer(s)).GetDeviceId()
	if err != nil {
		s.Release()
		return "", 0, err
	}
	defer id.Release()
	if device, err = id.GetId(); err != nil {
		s.Release()
		return "", 0, err
	}
	size, _ := s.GetMaxPduSize()
	o.mu.Lock()
	defer o.mu.Unlock()
	if len(o.sessions) > 32 { // phones change their address all the time
		for k, old := range o.sessions {
			old.Release()
			delete(o.sessions, k)
		}
	}
	if old := o.sessions[device]; old != nil {
		old.Release()
	}
	o.sessions[device] = s
	return device, int(size), nil
}

func (o *onAir) connected(device string) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	s := o.sessions[device]
	if s == nil {
		return false
	}
	st, err := s.GetSessionStatus()
	return err == nil && st == gatt.GattSessionStatusActive
}

// notify returns once the packet is on its way.
func (o *onAir) notify(p []byte) error {
	return guard(func() error {
		b, err := buffer(p)
		if err != nil {
			return err
		}
		defer b.Release()
		op, err := o.notifier.NotifyValueAsync(b)
		result, err := await(context.Background(), op, err)
		if result != nil {
			(*collections.IVectorView)(result).Release()
		}
		return err
	})
}
