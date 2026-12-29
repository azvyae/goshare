package nearby

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"
	"unicode/utf8"
)

// ServiceType is the mDNS service Quick Share devices publish. The digits are
// the start of SHA-256("NearbySharing").
const ServiceType = "_FC9F5ED42C8A._tcp"

// ServiceIDHash is SHA-256("NearbySharing")[:3].
var ServiceIDHash = [3]byte{0xFC, 0x9F, 0x5E}

// pointToPoint is Nearby Connections version 1 with the point-to-point
// strategy, the first byte of both the mDNS name and the BLE advertisement.
const pointToPoint = 0x23

// DeviceType is the kind of device a peer says it is.
type DeviceType uint8

const (
	DeviceUnknown DeviceType = iota
	DevicePhone
	DeviceTablet
	DeviceLaptop
	DeviceCar
	DeviceFoldable
	DeviceXR
)

// Device is what a peer tells about itself.
type Device struct {
	Name string // empty when the peer hides it
	Type DeviceType
}

// DisplayName is the name, or a description for a peer that hides its name.
func (d Device) DisplayName() string {
	if d.Name != "" {
		return d.Name
	}
	switch d.Type {
	case DevicePhone, DeviceFoldable:
		return "Unnamed phone"
	case DeviceTablet:
		return "Unnamed tablet"
	case DeviceLaptop:
		return "Unnamed computer"
	}
	return "Unnamed device"
}

// EndpointID identifies one run of this app to its peers. The same ID goes out
// over mDNS and Bluetooth, so a phone sees one device and not two.
type EndpointID [4]byte

// NewEndpointID returns a random ID of four letters and digits.
func NewEndpointID() EndpointID {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	var id EndpointID
	raw := randomBytes(len(id))
	for i, b := range raw {
		id[i] = alphabet[int(b)%len(alphabet)]
	}
	return id
}

func (id EndpointID) String() string { return string(id[:]) }

// maxName keeps the name within the one length byte in front of it, and the
// whole endpoint info within the one length byte the BLE form gives it.
const maxName = 255 - 18

// EncodeEndpointInfo builds the endpoint info of a device visible to everyone:
// a flags byte, 16 bytes of salt and key (random, as we have no Google
// account), then the name.
func EncodeEndpointInfo(d Device) []byte {
	name := truncateUTF8(d.Name, maxName)
	out := make([]byte, 0, 18+len(name))
	out = append(out, byte(d.Type)<<1)
	out = append(out, randomBytes(16)...)
	out = append(out, byte(len(name)))
	return append(out, name...)
}

// DecodeEndpointInfo reads a peer's endpoint info. A device that is not visible
// to everyone sends 17 bytes and no name; that is a valid device, only unnamed.
func DecodeEndpointInfo(b []byte) (Device, error) {
	if len(b) < 17 {
		return Device{}, errors.New("endpoint info too short")
	}
	d := Device{Type: DeviceType(b[0] >> 1 & 7)}
	if len(b) > 18 {
		n := int(b[17])
		if 18+n > len(b) {
			return Device{}, errors.New("endpoint info shorter than its name")
		}
		d.Name = CleanName(string(b[18 : 18+n]))
	}
	return d, nil
}

// MDNSName is the mDNS instance name for an endpoint.
func MDNSName(id EndpointID) string {
	raw := append([]byte{pointToPoint}, id[:]...)
	raw = append(raw, ServiceIDHash[:]...)
	raw = append(raw, 0, 0)
	return base64.RawURLEncoding.EncodeToString(raw)
}

// ParseMDNSName reads the endpoint ID back out of an instance name.
func ParseMDNSName(name string) (EndpointID, bool) {
	var id EndpointID
	raw, err := decodeBase64(name)
	if err != nil || len(raw) < 8 || !bytes.Equal(raw[5:8], ServiceIDHash[:]) {
		return id, false
	}
	copy(id[:], raw[1:5])
	return id, true
}

// EncodeTXT and DecodeTXT convert endpoint info to and from its "n" TXT record.
func EncodeTXT(info []byte) string { return base64.RawURLEncoding.EncodeToString(info) }

func DecodeTXT(n string) (Device, error) {
	raw, err := decodeBase64(n)
	if err != nil {
		return Device{}, err
	}
	return DecodeEndpointInfo(raw)
}

func decodeBase64(s string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
}

// CleanName makes a peer-supplied name safe to show: valid UTF-8, without
// unsafe characters.
func CleanName(s string) string {
	s = strings.ToValidUTF8(s, "\uFFFD")
	s = strings.Map(func(r rune) rune {
		if UnsafeRune(r) {
			return -1
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}

// UnsafeRune is for control characters, and for those that change the direction
// of the text, which can make "photo\u202Egpj.exe" look like a picture.
func UnsafeRune(r rune) bool {
	return r < 0x20 || r == 0x7f || r >= 0x202A && r <= 0x202E || r >= 0x2066 && r <= 0x2069
}

func truncateUTF8(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	rand.Read(b) // never fails: crypto/rand aborts the program instead
	return b
}
