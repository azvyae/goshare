// Package nearby speaks the Quick Share protocol: Nearby Connections framing,
// the UKEY2 handshake, the encrypted channel and the sharing messages on top.
package nearby

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// maxFrame is the largest frame accepted from a peer. Payload chunks are far
// smaller; the bound stops a peer from making us allocate without limit.
const maxFrame = 5 << 20

var errFrameSize = errors.New("frame size out of range")

// readFrame reads one frame: a 4-byte big-endian length, then the body.
func readFrame(r io.Reader) ([]byte, error) {
	var head [4]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return nil, err
	}
	n := binary.BigEndian.Uint32(head[:])
	if n == 0 || n > maxFrame {
		return nil, fmt.Errorf("%w: %d bytes", errFrameSize, n)
	}
	body := make([]byte, n)
	if _, err := io.ReadFull(r, body); err != nil {
		if errors.Is(err, io.EOF) {
			err = io.ErrUnexpectedEOF
		}
		return nil, err
	}
	return body, nil
}

// writeFrame writes length and body in a single call, so a frame is never
// split over two packets for no reason.
func writeFrame(w io.Writer, body []byte) error {
	buf := make([]byte, 4+len(body))
	binary.BigEndian.PutUint32(buf, uint32(len(body)))
	copy(buf[4:], body)
	_, err := w.Write(buf)
	return err
}
