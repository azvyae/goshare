package nearby

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/azvyae/goshare/internal/pb/connections"
	"github.com/azvyae/goshare/internal/pb/securegcm"
	"github.com/azvyae/goshare/internal/pb/securemessage"
	"google.golang.org/protobuf/proto"
)

// errPlainDisconnect is returned when the peer says goodbye.
var errPlainDisconnect = errors.New("peer disconnected")

// secureChannel encrypts what goes out and decrypts what comes in. It can move
// to another transport half way, keeping its keys and counters.
type secureChannel struct {
	enc, dec cipher.Block
	signKey  []byte
	macKey   []byte

	recvSeq int32 // only the session loop reads

	mu      sync.Mutex // guards everything below, and the order of writes
	w       io.Writer
	sendSeq int32
	broken  error // a write that failed half way leaves the stream useless
	paused  bool
	queued  []*connections.OfflineFrame
}

func newSecureChannel(w io.Writer, k *sessionKeys) (*secureChannel, error) {
	enc, err := aes.NewCipher(k.encrypt)
	if err != nil {
		return nil, err
	}
	dec, err := aes.NewCipher(k.decrypt)
	if err != nil {
		return nil, err
	}
	return &secureChannel{enc: enc, dec: dec, signKey: k.sign, macKey: k.verify, w: w}, nil
}

var gcmMetadata = func() []byte {
	b, err := proto.Marshal(&securegcm.GcmMetadata{
		Type:    securegcm.Type_DEVICE_TO_DEVICE_MESSAGE.Enum(),
		Version: proto.Int32(1),
	})
	if err != nil {
		panic(err)
	}
	return b
}()

// send encrypts and writes one frame. While the channel is moving to another
// transport the frame waits, and goes out there.
func (c *secureChannel) send(f *connections.OfflineFrame) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.paused {
		c.queued = append(c.queued, f)
		return nil
	}
	return c.write(f)
}

// sendLast writes f to the current transport and holds back everything after.
func (c *secureChannel) sendLast(f *connections.OfflineFrame) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.paused = true
	return c.write(f)
}

// sendNow writes f to the current transport even while others are held back.
func (c *secureChannel) sendNow(f *connections.OfflineFrame) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.write(f)
}

// moveTo switches to a new transport and sends what was held back.
func (c *secureChannel) moveTo(w io.Writer) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.w, c.paused = w, false
	queued := c.queued
	c.queued = nil
	for _, f := range queued {
		if err := c.write(f); err != nil {
			return err
		}
	}
	return nil
}

func (c *secureChannel) write(f *connections.OfflineFrame) error {
	if c.broken != nil {
		return c.broken
	}
	inner, err := proto.Marshal(f)
	if err != nil {
		return err
	}
	c.sendSeq++
	body, err := proto.Marshal(&securegcm.DeviceToDeviceMessage{
		SequenceNumber: proto.Int32(c.sendSeq),
		Message:        inner,
	})
	if err != nil {
		return err
	}
	pad := aes.BlockSize - len(body)%aes.BlockSize
	for range pad {
		body = append(body, byte(pad))
	}
	iv := randomBytes(aes.BlockSize)
	cipher.NewCBCEncrypter(c.enc, iv).CryptBlocks(body, body)

	signed, err := proto.Marshal(&securemessage.HeaderAndBody{
		Header: &securemessage.Header{
			SignatureScheme:  securemessage.SigScheme_HMAC_SHA256.Enum(),
			EncryptionScheme: securemessage.EncScheme_AES_256_CBC.Enum(),
			Iv:               iv,
			PublicMetadata:   gcmMetadata,
		},
		Body: body,
	})
	if err != nil {
		return err
	}
	mac := hmac.New(sha256.New, c.signKey)
	mac.Write(signed)
	raw, err := proto.Marshal(&securemessage.SecureMessage{HeaderAndBody: signed, Signature: mac.Sum(nil)})
	if err != nil {
		return err
	}
	c.broken = writeFrame(c.w, raw)
	return c.broken
}

// open decrypts one frame and checks its place in the sequence.
func (c *secureChannel) open(raw []byte) (*connections.OfflineFrame, error) {
	var msg securemessage.SecureMessage
	if err := proto.Unmarshal(raw, &msg); err != nil {
		// Peers may sign off with an unencrypted disconnection.
		var plain connections.OfflineFrame
		if proto.Unmarshal(raw, &plain) == nil && plain.GetV1().GetType() == connections.V1Frame_DISCONNECTION {
			return nil, errPlainDisconnect
		}
		return nil, fmt.Errorf("secure message: %w", err)
	}
	mac := hmac.New(sha256.New, c.macKey)
	mac.Write(msg.GetHeaderAndBody())
	if !hmac.Equal(mac.Sum(nil), msg.GetSignature()) {
		return nil, errors.New("secure message: bad signature")
	}
	var hb securemessage.HeaderAndBody
	if err := proto.Unmarshal(msg.GetHeaderAndBody(), &hb); err != nil {
		return nil, fmt.Errorf("secure message: %w", err)
	}
	body, iv := hb.GetBody(), hb.GetHeader().GetIv()
	if len(iv) != aes.BlockSize || len(body) == 0 || len(body)%aes.BlockSize != 0 {
		return nil, errors.New("secure message: bad block size")
	}
	cipher.NewCBCDecrypter(c.dec, iv).CryptBlocks(body, body)
	pad := int(body[len(body)-1])
	if pad == 0 || pad > aes.BlockSize || pad > len(body) {
		return nil, errors.New("secure message: bad padding")
	}
	var d2d securegcm.DeviceToDeviceMessage
	if err := proto.Unmarshal(body[:len(body)-pad], &d2d); err != nil {
		return nil, fmt.Errorf("device message: %w", err)
	}
	c.recvSeq++
	if d2d.GetSequenceNumber() != c.recvSeq {
		return nil, fmt.Errorf("device message out of order: got %d, want %d", d2d.GetSequenceNumber(), c.recvSeq)
	}
	var f connections.OfflineFrame
	if err := proto.Unmarshal(d2d.GetMessage(), &f); err != nil {
		return nil, fmt.Errorf("offline frame: %w", err)
	}
	return &f, nil
}
