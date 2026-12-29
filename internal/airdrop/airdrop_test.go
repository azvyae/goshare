package airdrop

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/azvyae/goshare/internal/nearby"
)

// fromPython was written by Python's plistlib.
const fromPython = "62706c6973743030d80102030405060708090a0b13141516175342696754426c6f625546696c6573554974656d73544c6f6e67534e6567545265616c5a5472616e73666572494413000000012a05f200420102a10cd30d0e0f1011125f100f46696c6549734469726563746f72795846696c654e616d655846696c6553697a65086b0046006f0074006f002000e9002e00480045004900431200022a1da05f11012c78787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787878787813fffffffffffffffe233ff8000000000000d1181952696458413346333445303100080019001d00220028002e00330037003c0047005000530055005c006e0077008000810098009d009e01ce01d701e001e301e60000000000000201000000000000001a000000000000000000000000000001ef"

func TestPlist(t *testing.T) {
	want := map[string]any{
		"TransferID": map[string]any{"id": "A3F34E01"},
		"Files":      []any{map[string]any{"FileName": "Foto é.HEIC", "FileSize": int64(141853), "FileIsDirectory": false}},
		"Items":      []any(nil),
		"Big":        int64(5_000_000_000),
		"Neg":        int64(-2),
		"Blob":       []byte{1, 2},
		"Long":       strings.Repeat("x", 300),
	}
	raw, err := hex.DecodeString(fromPython)
	if err != nil {
		t.Fatal(err)
	}
	got, err := decodePlist(raw)
	if err != nil {
		t.Fatal(err)
	}
	d := got.(map[string]any)
	if d["Real"] != 1.5 {
		t.Errorf("Real = %v", d["Real"])
	}
	delete(d, "Real")
	if !reflect.DeepEqual(d, want) {
		t.Errorf("got %#v", d)
	}
	if got, err := decodePlist(encodePlist(want)); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("round trip: %#v, %v", got, err)
	}
	many := make([]any, 70_000) // needs references of more than two bytes
	for i := range many {
		many[i] = int64(i)
	}
	if got, err := decodePlist(encodePlist(many)); err != nil || !reflect.DeepEqual(got, many) {
		t.Errorf("a long list did not survive: %v", err)
	}
}

func TestPlistBombs(t *testing.T) {
	// Thirty arrays, each holding the next one twice: a billion objects.
	b := []byte(plistMagic)
	var offsets []byte
	for i := range 30 {
		offsets = append(offsets, byte(len(b)))
		b = append(b, 0xa2, byte(i+1), byte(i+1))
	}
	offsets = append(offsets, byte(len(b)))
	b = append(b, 0x09)
	table := len(b)
	b = append(b, offsets...)
	b = append(b, 0, 0, 0, 0, 0, 0, 1, 1)
	b = binary.BigEndian.AppendUint64(b, 31)
	b = binary.BigEndian.AppendUint64(b, 0)
	b = binary.BigEndian.AppendUint64(b, uint64(table))
	if _, err := decodePlist(b); err == nil {
		t.Error("a bomb was decoded")
	}
	b[len(plistMagic)+1] = 0 // the first array holds itself
	if _, err := decodePlist(b); err == nil {
		t.Error("a loop was decoded")
	}
}

func FuzzPlist(f *testing.F) {
	raw, _ := hex.DecodeString(fromPython)
	f.Add(raw)
	f.Fuzz(func(_ *testing.T, b []byte) { decodePlist(b) })
}

func FuzzQuestions(f *testing.F) {
	f.Add([]byte("\x00\x00\x00\x00\x00\x01\x00\x00\x00\x00\x00\x00\x08_airdrop\x04_tcp\x05local\x00\x00\x0c\x00\x01"))
	f.Fuzz(func(_ *testing.T, b []byte) { parseQuestions(b) })
}

func TestDVZip(t *testing.T) {
	want := bytes.Repeat([]byte("goshare "), 40_000)
	var stored bytes.Buffer
	w := newStoredWriter(&stored)
	for rest := want; len(rest) > 0; {
		n := min(len(rest), 7000)
		w.Write(rest[:n])
		rest = rest[n:]
	}
	w.flush()
	if int64(stored.Len()) != storedSize(int64(len(want))) {
		t.Errorf("%d bytes, announced %d", stored.Len(), storedSize(int64(len(want))))
	}
	var packed bytes.Buffer
	z := zlib.NewWriter(&packed)
	z.Write(want)
	z.Close()
	compressed := append(binary.BigEndian.AppendUint32(nil, uint32(packed.Len())), packed.Bytes()...)

	for name, stream := range map[string][]byte{
		"stored": stored.Bytes(), "compressed": compressed, "both": append(slices.Clone(compressed), stored.Bytes()...),
	} {
		got, err := io.ReadAll(&dvzipReader{r: bytes.NewReader(stream)})
		if err != nil || !bytes.HasPrefix(got, want) || len(got)%len(want) != 0 {
			t.Errorf("%s: %d bytes, %v", name, len(got), err)
		}
	}
	for name, stream := range map[string][]byte{
		"cut short": stored.Bytes()[:100], "empty chunk": {0, 0, 0, 0}, "huge chunk": {0x7f, 0xff, 0xff, 0xff}, "not zlib": {0, 0, 0, 2, 1, 2},
	} {
		if _, err := io.ReadAll(&dvzipReader{r: bytes.NewReader(stream)}); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

type packed struct {
	name string
	mode uint32
	data string
}

func archiveOf(entries ...packed) []byte {
	var b []byte
	for i, e := range entries {
		b = append(b, odcHeader(entry{name: e.name, mode: e.mode, size: int64(len(e.data))}, i)...)
		b = append(b, e.data...)
	}
	return append(b, odcHeader(entry{name: cpioEnd}, 0)...)
}

func extract(t *testing.T, files []offeredFile, archive []byte) (string, []nearby.Item, error) {
	t.Helper()
	dir := t.TempDir()
	x := extractor{files: files, dir: dir, onBytes: func(int64) {}}
	items, err := x.run(bytes.NewReader(archive))
	left, _ := os.ReadDir(dir)
	for _, e := range left {
		if strings.HasPrefix(e.Name(), ".goshare-") {
			t.Errorf("%s was left behind", e.Name())
		}
	}
	return dir, items, err
}

func TestExtract(t *testing.T) {
	const file, dir = modeFile | 0o644, modeDir | 0o755
	files := []offeredFile{{name: "a.jpg", path: "a.jpg", size: 1}, {name: "b.jpg", path: "wrap/b.jpg", size: 1}, {name: "Trip", path: "Trip", dir: true, size: 2}}
	root, items, err := extract(t, files, archiveOf(
		packed{".", dir, ""}, packed{"./a.jpg", file, "A"}, packed{"./._a.jpg", file, "meta"},
		packed{"./wrap", dir, ""}, packed{"./wrap/b.jpg", file, "B"},
		packed{"./Trip", dir, ""}, packed{"./Trip/day 1/c.txt", file, "C"}, packed{"./Trip/._x", file, "meta"}, packed{"./Trip/empty", dir, ""},
	))
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"a.jpg": "A", "b.jpg": "B", "Trip/day 1/c.txt": "C"} {
		if got, err := os.ReadFile(filepath.Join(root, name)); string(got) != want {
			t.Errorf("%s = %q, %v", name, got, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "Trip/empty")); err != nil {
		t.Error(err)
	}
	if len(items) != 3 || items[2].Path != filepath.Join(root, "Trip") {
		t.Errorf("items: %+v", items)
	}

	one := files[:1]
	for name, entries := range map[string][]packed{
		"goes up":          {{"./../a.jpg", file, "A"}},
		"absolute":         {{"/etc/a.jpg", file, "A"}},
		"not announced":    {{"./a.jpg", file, "A"}, {"./b.jpg", file, "B"}},
		"twice":            {{"./a.jpg", file, "A"}, {"./a.jpg", file, "B"}},
		"symbolic link":    {{"./a.jpg", 0o120777, "/etc/passwd"}},
		"device":           {{"./a.jpg", 0o020644, ""}},
		"folder for file":  {{"./a.jpg", dir, ""}},
		"missing":          {{".", dir, ""}},
		"far too much":     {{"./a.jpg", file, strings.Repeat("x", growthRoom+100)}},
		"hidden direction": {{"./a\u202e.jpg", file, "A"}},
	} {
		root, _, err := extract(t, one, archiveOf(entries...))
		if err == nil {
			t.Errorf("%s was accepted", name)
		}
		if left, _ := os.ReadDir(root); len(left) > 0 {
			t.Errorf("%s left %v", name, left)
		}
	}
	trip := files[2:]
	for name, entries := range map[string][]packed{
		"file over folder": {{"./Trip", file, "x"}},
		"out of a folder":  {{"./Trip/../../x", file, "x"}},
	} {
		if _, _, err := extract(t, trip, archiveOf(entries...)); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	whole := archiveOf(packed{"./a.jpg", file, "A"})
	if _, _, err := extract(t, one, whole[:len(whole)-5]); err == nil {
		t.Error("an archive without its end was accepted")
	}
}

func TestParseAsk(t *testing.T) {
	file := func(name, path string, dir bool) map[string]any {
		return map[string]any{"FileName": name, "FileBomPath": path, "FileIsDirectory": dir, "FileSize": 5}
	}
	for name, c := range map[string]struct {
		msg map[string]any
		ok  bool
	}{
		"a photo":          {map[string]any{"Files": []any{file("a.heic", "./a.heic", false)}, "Items": []any{}}, true},
		"photo in wrapper": {map[string]any{"Files": []any{file("a.heic", "./X/a.heic", false)}}, true},
		"link":             {map[string]any{"Items": []any{"https://azvya.dev"}}, true},
		"nothing":          {map[string]any{"Files": []any{}}, false},
		"both":             {map[string]any{"Files": []any{file("a", "./a", false)}, "Items": []any{"https://azvya.dev"}}, false},
		"other name":       {map[string]any{"Files": []any{file("a.jpg", "./evil.sh", false)}}, false},
		"goes up":          {map[string]any{"Files": []any{file("a", "../a", false)}}, false},
		"deep":             {map[string]any{"Files": []any{file("a", "./x/y/a", false)}}, false},
		"wrapped folder":   {map[string]any{"Files": []any{file("a", "./x/a", true)}}, false},
		"twice":            {map[string]any{"Files": []any{file("a", "./a", false), file("a", "./a", false)}}, false},
	} {
		if _, err := parseAsk(encodePlist(c.msg)); (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
	a, err := parseAsk(encodePlist(map[string]any{
		"SenderComputerName": "Phone\u202e\n", "SenderModelName": "iPhone17,1",
		"TransferID": map[string]any{"id": "ID"}, "Files": []any{file(".bashrc", "./.bashrc", false)},
	}))
	if err != nil || a.sender != (nearby.Device{Name: "Phone", Type: nearby.DevicePhone}) || a.transfer != "ID" || a.items()[0].Name != "bashrc" {
		t.Errorf("%+v, %v", a, err)
	}
}

func testLink() Link {
	return Link{
		Name: "awdl0", Index: 7, MAC: net.HardwareAddr{0xaa, 0xbb, 0xcc, 0xdd, 0xee, 1},
		Addr: netip.MustParseAddr("fe80::a8bb:ccff:fedd:ee01"), Burst: Burst{Copies: 1, Pause: time.Second},
	}
}

func TestAnnouncement(t *testing.T) {
	l := testLink()
	if got := l.peerAddr(l.MAC); got.Addr().WithZone("") != l.Addr || got.Port() != 8770 {
		t.Errorf("peer address %v", got)
	}
	a := announcement{l, receivePort}
	query := func(name string, kind, class uint16) []byte {
		b := []byte{0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0}
		b = append(b, name...)
		return binary.BigEndian.AppendUint16(binary.BigEndian.AppendUint16(b, kind), class)
	}
	reply, alone := a.answer(query(serviceName, typePTR, classIN))
	if alone || !bytes.Equal(reply, a.message()) {
		t.Errorf("asked for the service, got %x", reply)
	}
	if !bytes.Contains(reply, []byte("\x0caabbccddee01\x08_airdrop\x04_tcp\x05local\x00")) || !bytes.Contains(reply, []byte("\x09flags=137")) {
		t.Errorf("announcement: %q", reply)
	}
	if _, alone := a.answer(query(serviceName, typePTR, classIN|classFlush)); !alone {
		t.Error("a private question got a public answer")
	}
	if reply, _ := a.answer(query(dnsName("_ipp", "_tcp", "local"), typePTR, classIN)); reply != nil {
		t.Error("answered for a printer")
	}
	loop := []byte{0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0xc0, 12, 0, 12, 0, 1}
	if _, err := parseQuestions(loop); err == nil {
		t.Error("a name that points at itself was read")
	}
}

// receiver runs our server on this computer. answer decides about what comes in.
func receiver(t *testing.T, answer func(*Inbound, nearby.Snapshot)) (addr, dir string, updates chan nearby.Snapshot) {
	t.Helper()
	dir = t.TempDir()
	updates = make(chan nearby.Snapshot, 1000)
	ctx, stop := context.WithCancel(context.Background())
	srv, err := newServer(Config{
		Log: slog.New(slog.DiscardHandler), Name: func() string { return "Laptop" }, Dir: func() string { return dir },
		Serve: func(in *Inbound) {
			in.OnUpdate = func(s nearby.Snapshot) {
				updates <- s
				answer(in, s)
			}
			in.Run(ctx)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp6", "[::1]:0")
	if err != nil {
		t.Skip("no IPv6 here: ", err)
	}
	done := make(chan struct{})
	go func() { srv.run(ctx, l); close(done) }()
	t.Cleanup(func() { stop(); <-done })
	return l.Addr().String(), dir, updates
}

func accept(in *Inbound, s nearby.Snapshot) {
	if s.State == nearby.AwaitingConsent {
		in.Accept()
	}
}

func sendTo(t *testing.T, addr string, p nearby.Payload, onUpdate func(*Outbound, nearby.Snapshot)) nearby.Snapshot {
	t.Helper()
	out, err := NewOutbound(addr, nearby.Device{Name: "Laptop"}, p, nearby.Device{Name: "Other laptop"}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	var last nearby.Snapshot
	out.OnUpdate = func(s nearby.Snapshot) {
		last = s
		if onUpdate != nil {
			onUpdate(out, s)
		}
	}
	out.Run(t.Context())
	return last
}

func outcome(t *testing.T, updates <-chan nearby.Snapshot) nearby.Snapshot {
	t.Helper()
	late := time.After(10 * time.Second)
	for {
		select {
		case s := <-updates:
			if s.State.Over() {
				return s
			}
		case <-late:
			t.Fatal("the receiver did not finish")
		}
	}
}

func TestTransfer(t *testing.T) {
	addr, dir, updates := receiver(t, accept)
	who, err := discover(t.Context(), netip.MustParseAddrPort(addr))
	if err != nil || who.Name != "Laptop" {
		t.Fatalf("discover: %+v, %v", who, err)
	}

	src := t.TempDir()
	big := bytes.Repeat([]byte("0123456789abcdef"), 200_000)
	os.WriteFile(filepath.Join(src, "photo.jpg"), big, 0o644)
	os.MkdirAll(filepath.Join(src, "Trip", "day 1"), 0o755)
	os.WriteFile(filepath.Join(src, "Trip", "day 1", "é.txt"), []byte("hello"), 0o644)
	os.WriteFile(filepath.Join(src, "Trip", "empty"), nil, 0o644)
	os.WriteFile(filepath.Join(dir, "photo.jpg"), []byte("mine"), 0o644) // must stay
	files, err := nearby.CollectFiles([]string{filepath.Join(src, "photo.jpg"), filepath.Join(src, "Trip")})
	if err != nil {
		t.Fatal(err)
	}
	sent := sendTo(t, addr, nearby.Payload{Files: files}, nil)
	got := outcome(t, updates)
	if sent.State != nearby.Finished || got.State != nearby.Finished {
		t.Fatalf("sent: %v %v, received: %v %v", sent.State, sent.Err, got.State, got.Err)
	}
	if got.Peer.Name != "Other laptop" || len(got.Items) != 2 || got.Total != int64(len(big))+5 || got.Done != got.Total {
		t.Errorf("%+v", got)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "photo.jpg")); string(b) != "mine" {
		t.Error("a file was replaced")
	}
	if b, _ := os.ReadFile(got.Items[0].Path); !bytes.Equal(b, big) {
		t.Errorf("%s: %d bytes", got.Items[0].Path, len(b))
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "Trip", "day 1", "é.txt")); string(b) != "hello" {
		t.Errorf("é.txt = %q", b)
	}
	if _, err := os.Stat(filepath.Join(dir, "Trip", "empty")); err != nil {
		t.Error(err)
	}
}

func TestTextAndLinks(t *testing.T) {
	addr, _, updates := receiver(t, accept)
	if s := sendTo(t, addr, nearby.Payload{Text: "https://azvya.dev/x"}, nil); s.State != nearby.Finished {
		t.Fatalf("%v %v", s.State, s.Err)
	}
	got := outcome(t, updates)
	if len(got.Items) != 1 || got.Items[0].Kind != nearby.KindURL || got.Items[0].Text != "https://azvya.dev/x" {
		t.Errorf("%+v", got.Items)
	}
	if s := sendTo(t, addr, nearby.Payload{Text: "halo\nsemua"}, nil); s.State != nearby.Finished {
		t.Fatalf("%v %v", s.State, s.Err)
	}
	got = outcome(t, updates)
	if b, _ := os.ReadFile(got.Items[0].Path); string(b) != "halo\nsemua" {
		t.Errorf("%+v holds %q", got.Items, b)
	}
}

func TestNo(t *testing.T) {
	addr, _, updates := receiver(t, func(in *Inbound, s nearby.Snapshot) {
		if s.State == nearby.AwaitingConsent {
			in.Reject()
		}
	})
	if s := sendTo(t, addr, nearby.Payload{Text: "x"}, nil); s.State != nearby.Rejected {
		t.Errorf("sender: %v %v", s.State, s.Err)
	}
	if s := outcome(t, updates); s.State != nearby.Rejected {
		t.Errorf("receiver: %v %v", s.State, s.Err)
	}
}

func TestSenderLeaves(t *testing.T) {
	addr, _, updates := receiver(t, func(*Inbound, nearby.Snapshot) {})
	s := sendTo(t, addr, nearby.Payload{Text: "x"}, func(o *Outbound, s nearby.Snapshot) {
		if s.State == nearby.AwaitingConsent {
			o.Cancel()
		}
	})
	if s.State != nearby.Cancelled {
		t.Errorf("sender: %v %v", s.State, s.Err)
	}
	if s := outcome(t, updates); s.State != nearby.Cancelled {
		t.Errorf("receiver: %v %v", s.State, s.Err)
	}
}

func TestReceiverStops(t *testing.T) {
	addr, dir, updates := receiver(t, func(in *Inbound, s nearby.Snapshot) {
		accept(in, s)
		if s.State == nearby.Transferring {
			in.Cancel()
		}
	})
	path := filepath.Join(t.TempDir(), "big")
	f, _ := os.Create(path)
	f.Truncate(1 << 30)
	f.Close()
	s := sendTo(t, addr, nearby.Payload{Files: []nearby.OutFile{{Path: path, Size: 1 << 30}}}, nil)
	if s.State != nearby.Failed || !errors.Is(s.Err, nearby.ErrPeerLeft) {
		t.Errorf("sender: %v %v", s.State, s.Err)
	}
	if s := outcome(t, updates); s.State != nearby.Cancelled {
		t.Errorf("receiver: %v %v", s.State, s.Err)
	}
	if left, _ := os.ReadDir(dir); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
}

// TestLikeAnIPhone sends what an iPhone sends: no Host header, chunked bodies,
// gzip, a connection for /Discover left open, and no end to the upload.
func TestLikeAnIPhone(t *testing.T) {
	addr, dir, updates := receiver(t, accept)
	for range 10 { // more than one device may have
		p, _, err := dial(t.Context(), netip.MustParseAddrPort(addr))
		if err != nil {
			t.Fatal(err)
		}
		p.post("/Discover", "", encodePlist(map[string]any{}))
		if status, _, err := p.response(5 * time.Second); err != nil || status != http.StatusOK {
			t.Fatalf("/Discover: %d, %v", status, err)
		}
	}
	p, hangUp, err := dial(t.Context(), netip.MustParseAddrPort(addr))
	if err != nil {
		t.Fatal(err)
	}
	defer hangUp()
	chunked := func(path, headers string, body []byte, end string) {
		b := []byte("POST " + path + " HTTP/1.1\r\nTransfer-Encoding: chunked\r\n" + headers + "\r\n")
		for len(body) > 0 {
			n := min(len(body), 1000)
			b = append(b, strings.ToLower(hex.EncodeToString([]byte{byte(n >> 8), byte(n)}))+"\r\n"...)
			b = append(append(b, body[:n]...), "\r\n"...)
			body = body[n:]
		}
		p.tls.Write(append(b, end...))
	}
	msg := encodePlist(map[string]any{
		"TransferID": map[string]any{"id": "ABC"}, "SenderComputerName": "Jane’s iPhone", "SenderModelName": "iPhone17,1",
		"Files": []any{map[string]any{"FileName": "IMG_1.jpg", "FileBomPath": "./IMG_1.jpg", "FileSize": 3000}},
	})
	chunked("/Ask", "", msg, "0\r\n\r\n")
	if status, _, err := p.response(5 * time.Second); err != nil || status != http.StatusOK {
		t.Fatalf("/Ask: %d, %v", status, err)
	}
	photo := make([]byte, 3000)
	for i := range photo {
		photo[i] = byte(i * i >> 3)
	}
	var body bytes.Buffer
	z := gzip.NewWriter(&body)
	z.Write(archiveOf(packed{".", modeDir | 0o755, ""}, packed{"./IMG_1.jpg", modeFile | 0o644, string(photo)}))
	z.Close()
	chunked("/Upload", "TransferID: abc\r\nContent-Type: application/x-cpio\r\n", body.Bytes(), "")
	if status, _, err := p.response(5 * time.Second); err != nil || status != http.StatusOK {
		t.Fatalf("/Upload: %d, %v", status, err)
	}
	got := outcome(t, updates)
	if got.State != nearby.Finished || got.Peer.Type != nearby.DevicePhone {
		t.Errorf("%+v", got)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "IMG_1.jpg")); !bytes.Equal(b, photo) {
		t.Errorf("%d bytes arrived", len(b))
	}
}

func TestNoUploadWithoutConsent(t *testing.T) {
	addr, _, _ := receiver(t, accept)
	for _, path := range []string{"/Upload", "/Hello", "/"} {
		p, hangUp, err := dial(t.Context(), netip.MustParseAddrPort(addr))
		if err != nil {
			t.Fatal(err)
		}
		p.post(path, "", encodePlist(map[string]any{}))
		if status, _, err := p.response(5 * time.Second); err != nil || status != http.StatusBadRequest {
			t.Errorf("%s: %d, %v", path, status, err)
		}
		hangUp()
	}
}
