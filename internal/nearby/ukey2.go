package nearby

import (
	"bytes"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"

	"github.com/azvyae/goshare/internal/pb/securegcm"
	"github.com/azvyae/goshare/internal/pb/securemessage"
	"google.golang.org/protobuf/proto"
)

// nextProtocol is the only record layer Quick Share uses after UKEY2.
const nextProtocol = "AES_256_CBC-HMAC_SHA256"

// sessionKeys is what the handshake produces.
type sessionKeys struct {
	encrypt, sign   []byte // for what we send
	decrypt, verify []byte // for what we receive
	pin             string // the four digits both screens show
}

// ukey2Server answers a peer that connected to us.
func ukey2Server(rw io.ReadWriter) (*sessionKeys, error) {
	clientInitRaw, err := readFrame(rw)
	if err != nil {
		return nil, fmt.Errorf("reading client init: %w", err)
	}
	var init securegcm.Ukey2ClientInit
	if err := openUkey2(rw, clientInitRaw, securegcm.Ukey2Message_CLIENT_INIT, &init); err != nil {
		return nil, err
	}
	if init.GetVersion() != 1 {
		return nil, alert(rw, securegcm.Ukey2Alert_BAD_VERSION, "unsupported version")
	}
	if len(init.GetRandom()) != 32 {
		return nil, alert(rw, securegcm.Ukey2Alert_BAD_RANDOM, "bad random")
	}
	var commitment []byte
	for _, c := range init.GetCipherCommitments() {
		if c.GetHandshakeCipher() == securegcm.Ukey2HandshakeCipher_P256_SHA512 {
			commitment = c.GetCommitment()
			break
		}
	}
	if commitment == nil {
		return nil, alert(rw, securegcm.Ukey2Alert_BAD_HANDSHAKE_CIPHER, "no common handshake cipher")
	}
	if p := init.GetNextProtocol(); p != nextProtocol {
		return nil, alert(rw, securegcm.Ukey2Alert_BAD_NEXT_PROTOCOL, fmt.Sprintf("unsupported next protocol %q", p))
	}

	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	serverInitRaw, err := packUkey2(securegcm.Ukey2Message_SERVER_INIT, &securegcm.Ukey2ServerInit{
		Version:         proto.Int32(1),
		Random:          randomBytes(32),
		HandshakeCipher: securegcm.Ukey2HandshakeCipher_P256_SHA512.Enum(),
		PublicKey:       marshalPublicKey(key.PublicKey()),
	})
	if err != nil {
		return nil, err
	}
	if err := writeFrame(rw, serverInitRaw); err != nil {
		return nil, err
	}

	finishRaw, err := readFrame(rw)
	if err != nil {
		return nil, fmt.Errorf("reading client finish: %w", err)
	}
	// The client committed to this message before it saw our key. Checking it
	// is what makes the PIN mean something.
	sum := sha512.Sum512(finishRaw)
	if subtle.ConstantTimeCompare(sum[:], commitment) != 1 {
		return nil, errors.New("ukey2: client finish does not match its commitment")
	}
	var finish securegcm.Ukey2ClientFinished
	if err := openUkey2(rw, finishRaw, securegcm.Ukey2Message_CLIENT_FINISH, &finish); err != nil {
		return nil, err
	}
	peer, err := parsePublicKey(finish.GetPublicKey())
	if err != nil {
		return nil, err
	}
	return deriveKeys(key, peer, clientInitRaw, serverInitRaw, true)
}

// ukey2Client starts the handshake with a peer we connected to.
func ukey2Client(rw io.ReadWriter) (*sessionKeys, error) {
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	finishRaw, err := packUkey2(securegcm.Ukey2Message_CLIENT_FINISH, &securegcm.Ukey2ClientFinished{
		PublicKey: marshalPublicKey(key.PublicKey()),
	})
	if err != nil {
		return nil, err
	}
	sum := sha512.Sum512(finishRaw)
	clientInitRaw, err := packUkey2(securegcm.Ukey2Message_CLIENT_INIT, &securegcm.Ukey2ClientInit{
		Version:      proto.Int32(1),
		Random:       randomBytes(32),
		NextProtocol: proto.String(nextProtocol),
		CipherCommitments: []*securegcm.Ukey2ClientInit_CipherCommitment{{
			HandshakeCipher: securegcm.Ukey2HandshakeCipher_P256_SHA512.Enum(),
			Commitment:      sum[:],
		}},
	})
	if err != nil {
		return nil, err
	}
	if err := writeFrame(rw, clientInitRaw); err != nil {
		return nil, err
	}

	serverInitRaw, err := readFrame(rw)
	if err != nil {
		return nil, fmt.Errorf("reading server init: %w", err)
	}
	var init securegcm.Ukey2ServerInit
	if err := openUkey2(rw, serverInitRaw, securegcm.Ukey2Message_SERVER_INIT, &init); err != nil {
		return nil, err
	}
	if init.GetVersion() != 1 {
		return nil, alert(rw, securegcm.Ukey2Alert_BAD_VERSION, "unsupported version")
	}
	if len(init.GetRandom()) != 32 {
		return nil, alert(rw, securegcm.Ukey2Alert_BAD_RANDOM, "bad random")
	}
	if init.GetHandshakeCipher() != securegcm.Ukey2HandshakeCipher_P256_SHA512 {
		return nil, alert(rw, securegcm.Ukey2Alert_BAD_HANDSHAKE_CIPHER, "unexpected handshake cipher")
	}
	peer, err := parsePublicKey(init.GetPublicKey())
	if err != nil {
		return nil, err
	}
	if err := writeFrame(rw, finishRaw); err != nil {
		return nil, err
	}
	return deriveKeys(key, peer, clientInitRaw, serverInitRaw, false)
}

func packUkey2(t securegcm.Ukey2Message_Type, m proto.Message) ([]byte, error) {
	data, err := proto.Marshal(m)
	if err != nil {
		return nil, err
	}
	return proto.Marshal(&securegcm.Ukey2Message{MessageType: t.Enum(), MessageData: data})
}

// openUkey2 unwraps a handshake message, telling the peer when it is not the
// one expected.
func openUkey2(w io.Writer, raw []byte, want securegcm.Ukey2Message_Type, out proto.Message) error {
	var msg securegcm.Ukey2Message
	if err := proto.Unmarshal(raw, &msg); err != nil {
		return alert(w, securegcm.Ukey2Alert_BAD_MESSAGE, "undecodable message")
	}
	if msg.GetMessageType() == securegcm.Ukey2Message_ALERT {
		var a securegcm.Ukey2Alert
		_ = proto.Unmarshal(msg.GetMessageData(), &a)
		return fmt.Errorf("ukey2: peer refused the handshake: %v %s", a.GetType(), a.GetErrorMessage())
	}
	if msg.GetMessageType() != want {
		return alert(w, securegcm.Ukey2Alert_BAD_MESSAGE_TYPE, fmt.Sprintf("got %v, want %v", msg.GetMessageType(), want))
	}
	if err := proto.Unmarshal(msg.GetMessageData(), out); err != nil {
		return alert(w, securegcm.Ukey2Alert_BAD_MESSAGE_DATA, "undecodable message data")
	}
	return nil
}

func alert(w io.Writer, t securegcm.Ukey2Alert_AlertType, why string) error {
	if raw, err := packUkey2(securegcm.Ukey2Message_ALERT, &securegcm.Ukey2Alert{Type: t.Enum()}); err == nil {
		_ = writeFrame(w, raw)
	}
	return errors.New("ukey2: " + why)
}

// marshalPublicKey encodes a key the way Java's BigInteger does: the shortest
// big-endian form with a leading zero when the top bit is set.
func marshalPublicKey(k *ecdh.PublicKey) []byte {
	raw := k.Bytes() // 0x04 || X || Y
	out, err := proto.Marshal(&securemessage.GenericPublicKey{
		Type: securemessage.PublicKeyType_EC_P256.Enum(),
		EcP256PublicKey: &securemessage.EcP256PublicKey{
			X: signedBytes(raw[1:33]),
			Y: signedBytes(raw[33:65]),
		},
	})
	if err != nil {
		panic(err) // fixed message with every required field set
	}
	return out
}

func signedBytes(b []byte) []byte {
	b = bytes.TrimLeft(b, "\x00")
	if len(b) == 0 || b[0]&0x80 != 0 {
		return append([]byte{0}, b...)
	}
	return b
}

func parsePublicKey(raw []byte) (*ecdh.PublicKey, error) {
	var g securemessage.GenericPublicKey
	if err := proto.Unmarshal(raw, &g); err != nil {
		return nil, fmt.Errorf("ukey2: peer key: %w", err)
	}
	p := g.GetEcP256PublicKey()
	if p == nil {
		return nil, errors.New("ukey2: peer key is not P-256")
	}
	point := make([]byte, 65)
	point[0] = 4
	// A coordinate may arrive shorter than 32 bytes: about one key in 128 has
	// one starting with a zero byte, which the encoding drops.
	if !leftPad(point[1:33], p.GetX()) || !leftPad(point[33:65], p.GetY()) {
		return nil, errors.New("ukey2: peer key coordinate too long")
	}
	k, err := ecdh.P256().NewPublicKey(point)
	if err != nil {
		return nil, fmt.Errorf("ukey2: peer key: %w", err)
	}
	return k, nil
}

func leftPad(dst, src []byte) bool {
	src = bytes.TrimLeft(src, "\x00")
	if len(src) > len(dst) {
		return false
	}
	copy(dst[len(dst)-len(src):], src)
	return true
}

var (
	saltD2D    = sha256.Sum256([]byte("D2D"))
	saltSecure = sha256.Sum256([]byte("SecureMessage"))
)

func deriveKeys(key *ecdh.PrivateKey, peer *ecdh.PublicKey, clientInit, serverInit []byte, server bool) (*sessionKeys, error) {
	shared, err := key.ECDH(peer)
	if err != nil {
		return nil, fmt.Errorf("ukey2: %w", err)
	}
	secret := sha256.Sum256(shared)
	transcript := string(clientInit) + string(serverInit)

	var failed error
	derive := func(secret, salt []byte, info string) []byte {
		out, err := hkdf.Key(sha256.New, secret, salt, info, 32)
		if err != nil {
			failed = err
		}
		return out
	}
	auth := derive(secret[:], []byte("UKEY2 v1 auth"), transcript)
	next := derive(secret[:], []byte("UKEY2 v1 next"), transcript)
	client := derive(next, saltD2D[:], "client")
	srv := derive(next, saltD2D[:], "server")

	ours, theirs := client, srv
	if server {
		ours, theirs = srv, client
	}
	k := &sessionKeys{
		encrypt: derive(ours, saltSecure[:], "ENC:2"),
		sign:    derive(ours, saltSecure[:], "SIG:1"),
		decrypt: derive(theirs, saltSecure[:], "ENC:2"),
		verify:  derive(theirs, saltSecure[:], "SIG:1"),
		pin:     pinFromAuth(auth),
	}
	return k, failed
}

// pinFromAuth is the hash Quick Share shows as four digits on both screens.
func pinFromAuth(auth []byte) string {
	const modulo, base = 9973, 31
	hash, mult := 0, 1
	for _, b := range auth {
		hash = (hash + int(int8(b))*mult) % modulo
		mult = mult * base % modulo
	}
	if hash < 0 {
		hash = -hash
	}
	return fmt.Sprintf("%04d", hash)
}
