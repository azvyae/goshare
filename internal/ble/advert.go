// Package ble makes this computer known to phones over Bluetooth, and receives
// from phones that are not on Wi-Fi yet when they pick it.
package ble

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"strconv"

	"github.com/azvyae/goshare/internal/nearby"
)

const (
	// uuidReceiver carries the advertisement of a device that can receive.
	uuidReceiver = "0000fef3-0000-1000-8000-00805f9b34fb"
	// uuidSender is the beacon of a device that wants to send. Phones make
	// themselves visible when they hear it.
	uuidSender = "0000fe2c-0000-1000-8000-00805f9b34fb"

	uuidAdvert = "00000000-0000-3000-8000-000000000000" // the full advertisement
	uuidWrite  = "00000100-0004-1000-8000-001a11000101" // phone to us
	uuidNotify = "00000100-0004-1000-8000-001a11000102" // us to phone
)

// senderBeacon says "someone nearby wants to share".
var senderBeacon = []byte{
	0xFC, 0x12, 0x8E, 0x01, 0x42, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0xBF, 0x2D, 0x5B, 0xA0, 0xE1, 0xD8, 0x75, 0x24, 0xCA, 0,
}

// appleCompany is Apple's number in Bluetooth advertisements.
const appleCompany = 0x004C

// appleBeacon says "someone nearby wants to AirDrop". Four hashes of the
// sender's contact details belong in it. Without any it wakes the devices that
// are visible to everyone, and tells nobody who we are.
func appleBeacon() []byte {
	b := make([]byte, 20)
	b[0], b[1] = 0x05, 18 // AirDrop, and the length of the rest
	b[2] = 0x40
	rand.Read(b[3:6]) // a new tag each time
	b[10] = 3         // version
	return b
}

// bloomFilter says that the advertisement behind the header is for the
// "NearbySharing" service: 80 bits, five of them set by a MurmurHash3 of the
// name. The name never changes, so neither does the filter.
var bloomFilter = [10]byte{0x20, 0x00, 0x00, 0x10, 0x02, 0x00, 0x00, 0x03, 0x00, 0x00}

// fullAdvert is what a phone reads from us once it has seen the header. It
// carries the name to show and the same ID as the mDNS announcement.
func fullAdvert(id nearby.EndpointID, d nearby.Device) []byte {
	info := nearby.EncodeEndpointInfo(d)
	inner := []byte{0x23} // version 1, point to point
	inner = append(inner, nearby.ServiceIDHash[:]...)
	inner = append(inner, id[:]...)
	inner = append(inner, byte(len(info)))
	inner = append(inner, info...)
	inner = append(inner, make([]byte, 6)...) // no Bluetooth Classic address
	inner = append(inner, 0, 0)               // no UWB address, no WebRTC

	out := []byte{0x48} // version 2, socket version 2
	out = append(out, nearby.ServiceIDHash[:]...)
	out = binary.BigEndian.AppendUint32(out, uint32(len(inner)))
	out = append(out, inner...)
	return append(out, deviceToken()...)
}

func deviceToken() []byte {
	var b [4]byte
	rand.Read(b[:])
	sum := sha256.Sum256([]byte(strconv.FormatUint(uint64(binary.BigEndian.Uint32(b[:])), 10)))
	return sum[:2]
}

// advertHeader is the part that is broadcast. A classic Bluetooth LE packet
// has 31 bytes, too few for a name, so it only says where to read the rest.
func advertHeader(full []byte) []byte {
	sum := sha256.Sum256(full)
	out := []byte{2<<5 | 1} // version 2, one advertisement to read
	out = append(out, bloomFilter[:]...)
	out = append(out, sum[:4]...)
	return append(out, 0, 0) // no L2CAP channel
}
