package airdrop

import (
	"encoding/binary"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"unicode/utf16"
)

// AirDrop's messages are binary property lists. Values are map[string]any,
// []any, string, []byte, int64, float64, bool and nil.

const (
	plistMagic = "bplist00"
	// The plist comes from anyone in radio range. Shared references let a
	// small one stand for a huge one, so what it decodes to is bounded too.
	maxPlistDepth   = 64
	maxPlistObjects = 200_000
	maxPlistBytes   = 32 << 20
)

var errPlist = errors.New("not a valid property list")

// encodePlist writes a property list. It takes only values this package
// builds itself, so an unknown type is a mistake in the code.
func encodePlist(v any) []byte {
	e := plistEncoder{strings: make(map[string]int)}
	e.add(v)
	refSize := intSize(uint64(len(e.objects)))
	out := []byte(plistMagic)
	offsets := make([]int, len(e.objects))
	for i, o := range e.objects {
		offsets[i] = len(out)
		out = append(out, o.head...)
		for _, ref := range o.refs {
			out = appendInt(out, uint64(ref), refSize)
		}
	}
	table := len(out)
	offsetSize := intSize(uint64(table))
	for _, o := range offsets {
		out = appendInt(out, uint64(o), offsetSize)
	}
	out = append(out, 0, 0, 0, 0, 0, 0, byte(offsetSize), byte(refSize))
	out = binary.BigEndian.AppendUint64(out, uint64(len(e.objects)))
	out = binary.BigEndian.AppendUint64(out, 0) // the top object
	return binary.BigEndian.AppendUint64(out, uint64(table))
}

type plistObject struct {
	head []byte
	refs []int
}

type plistEncoder struct {
	objects []plistObject
	strings map[string]int
}

func (e *plistEncoder) add(v any) int {
	if s, ok := v.(string); ok {
		if at, known := e.strings[s]; known {
			return at
		}
		e.strings[s] = len(e.objects)
	}
	at := len(e.objects)
	e.objects = append(e.objects, plistObject{})
	var o plistObject
	switch v := v.(type) {
	case bool:
		o.head = []byte{0x08}
		if v {
			o.head[0] = 0x09
		}
	case int:
		o.head = plistInt(int64(v))
	case int64:
		o.head = plistInt(v)
	case []byte:
		o.head = append(plistHead(0x40, len(v)), v...)
	case string:
		o.head = plistString(v)
	case []any:
		o.head = plistHead(0xa0, len(v))
		for _, x := range v {
			o.refs = append(o.refs, e.add(x))
		}
	case map[string]any:
		o.head = plistHead(0xd0, len(v))
		keys := slices.Sorted(maps.Keys(v))
		for _, k := range keys {
			o.refs = append(o.refs, e.add(k))
		}
		for _, k := range keys {
			o.refs = append(o.refs, e.add(v[k]))
		}
	default:
		panic(fmt.Sprintf("airdrop: no property list form for %T", v))
	}
	e.objects[at] = o
	return at
}

func plistHead(kind byte, n int) []byte {
	if n < 15 {
		return []byte{kind | byte(n)}
	}
	return append([]byte{kind | 0x0f}, plistInt(int64(n))...)
}

func plistInt(n int64) []byte {
	size := 8 // negative numbers are always eight bytes
	if n >= 0 {
		size = intSize(uint64(n))
	}
	return appendInt([]byte{0x10 | byte(math.Log2(float64(size)))}, uint64(n), size)
}

func plistString(s string) []byte {
	ascii := true
	for i := range len(s) {
		ascii = ascii && s[i] < 0x80
	}
	if ascii {
		return append(plistHead(0x50, len(s)), s...)
	}
	units := utf16.Encode([]rune(s))
	out := plistHead(0x60, len(units))
	for _, u := range units {
		out = binary.BigEndian.AppendUint16(out, u)
	}
	return out
}

func intSize(n uint64) int {
	switch {
	case n <= math.MaxUint8:
		return 1
	case n <= math.MaxUint16:
		return 2
	case n <= math.MaxUint32:
		return 4
	}
	return 8
}

func appendInt(b []byte, n uint64, size int) []byte {
	for i := size - 1; i >= 0; i-- {
		b = append(b, byte(n>>(8*i)))
	}
	return b
}

// decodePlist reads a property list from the other device.
func decodePlist(b []byte) (any, error) {
	const trailer = 32
	if len(b) < len(plistMagic)+trailer || string(b[:len(plistMagic)]) != plistMagic {
		return nil, errPlist
	}
	t := b[len(b)-trailer:]
	d := plistDecoder{
		data:       b[:len(b)-trailer],
		offsetSize: int(t[6]), refSize: int(t[7]),
		objects: maxPlistObjects, bytes: maxPlistBytes,
	}
	count, top, table := binary.BigEndian.Uint64(t[8:]), binary.BigEndian.Uint64(t[16:]), binary.BigEndian.Uint64(t[24:])
	size := uint64(len(d.data))
	if d.offsetSize < 1 || d.offsetSize > 8 || d.refSize < 1 || d.refSize > 8 ||
		table > size || count > (size-table)/uint64(d.offsetSize) {
		return nil, errPlist
	}
	d.table, d.count = int(table), count
	return d.object(top, 0)
}

type plistDecoder struct {
	data                       []byte
	table, offsetSize, refSize int
	count                      uint64
	objects, bytes             int // what is left of the limits
}

func (d *plistDecoder) object(ref uint64, depth int) (any, error) {
	d.objects--
	if ref >= d.count || depth > maxPlistDepth || d.objects < 0 {
		return nil, errPlist
	}
	at := readInt(d.data[d.table+int(ref)*d.offsetSize:][:d.offsetSize])
	if at >= uint64(d.table) {
		return nil, errPlist
	}
	marker, rest := d.data[at], d.data[at+1:d.table]
	kind, low := marker&0xf0, int(marker&0x0f)
	switch kind {
	case 0x00:
		switch marker {
		case 0x00:
			return nil, nil
		case 0x08, 0x09:
			return marker == 0x09, nil
		}
		return nil, errPlist
	case 0x10:
		n, _, err := takeInt(rest, low)
		return n, err
	case 0x20, 0x30:
		if low > 3 || len(rest) < 1<<low {
			return nil, errPlist
		}
		switch v := readInt(rest[:1<<low]); low {
		case 2:
			return float64(math.Float32frombits(uint32(v))), nil
		case 3:
			return math.Float64frombits(v), nil
		}
		return nil, errPlist
	case 0x80:
		if len(rest) < low+1 || low > 7 {
			return nil, errPlist
		}
		return int64(readInt(rest[:low+1])), nil
	}

	n := low
	if low == 0x0f {
		if len(rest) == 0 || rest[0]&0xf0 != 0x10 {
			return nil, errPlist
		}
		long, size, err := takeInt(rest[1:], int(rest[0]&0x0f))
		if err != nil || long < 0 || long > int64(len(d.data)) {
			return nil, errPlist
		}
		n, rest = int(long), rest[1+size:]
	}
	take := func(size int) ([]byte, error) {
		d.bytes -= size
		if size > len(rest) || d.bytes < 0 {
			return nil, errPlist
		}
		return rest[:size], nil
	}
	switch kind {
	case 0x40:
		b, err := take(n)
		return slices.Clone(b), err
	case 0x50:
		b, err := take(n)
		return string(b), err
	case 0x60:
		b, err := take(2 * n)
		if err != nil {
			return nil, err
		}
		units := make([]uint16, n)
		for i := range units {
			units[i] = binary.BigEndian.Uint16(b[2*i:])
		}
		return string(utf16.Decode(units)), nil
	case 0xa0, 0xc0:
		refs, err := take(n * d.refSize)
		if err != nil {
			return nil, err
		}
		var out []any
		for i := range n {
			v, err := d.object(readInt(refs[i*d.refSize:][:d.refSize]), depth+1)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	case 0xd0:
		refs, err := take(2 * n * d.refSize)
		if err != nil {
			return nil, err
		}
		out := make(map[string]any)
		for i := range n {
			k, err := d.object(readInt(refs[i*d.refSize:][:d.refSize]), depth+1)
			if err != nil {
				return nil, err
			}
			v, err := d.object(readInt(refs[(n+i)*d.refSize:][:d.refSize]), depth+1)
			if err != nil {
				return nil, err
			}
			key, ok := k.(string)
			if !ok {
				return nil, errPlist
			}
			out[key] = v
		}
		return out, nil
	}
	return nil, errPlist
}

// takeInt reads an integer of 1<<power bytes and says how many that was.
func takeInt(b []byte, power int) (int64, int, error) {
	if power > 4 || len(b) < 1<<power {
		return 0, 0, errPlist
	}
	size := 1 << power
	if power == 4 { // 128 bits: only the values that fit
		if readInt(b[:8]) != 0 {
			return 0, 0, errPlist
		}
		return int64(readInt(b[8:16])), size, nil
	}
	return int64(readInt(b[:size])), size, nil
}

func readInt(b []byte) uint64 {
	var n uint64
	for _, x := range b {
		n = n<<8 | uint64(x)
	}
	return n
}
