package wire

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sync"
)

// exec streams travel in frames over the upgraded connection: a type byte, a 4-byte big-endian
// length and the payload.
const (
	FrameStdin    byte = iota // client -> server: input
	FrameStdinEOF             // client -> server: no more input
	FrameResize               // client -> server: width, height (uint32 each)
	FrameStdout               // server -> client
	FrameStderr               // server -> client
	FrameExit                 // server -> client: exit code in decimal; last frame
	FrameError                // server -> client: errorResponse as JSON; last frame
)

// MaxFrame bounds a frame so a broken peer cannot make the other side allocate without limit.
const MaxFrame = 1 << 20

// FrameWriter writes frames to W, one at a time.
type FrameWriter struct {
	mu sync.Mutex
	W  io.Writer
}

// Frame writes one frame of type typ.
func (f *FrameWriter) Frame(typ byte, payload []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	var h [5]byte
	h[0] = typ
	binary.BigEndian.PutUint32(h[1:], uint32(len(payload)))
	if _, err := f.W.Write(h[:]); err != nil {
		return err
	}
	_, err := f.W.Write(payload)
	return err
}

// Stream is an io.Writer that sends what it gets as frames of one type.
func (f *FrameWriter) Stream(typ byte) io.Writer {
	return WriterFunc(func(p []byte) (int, error) {
		for rest := p; len(rest) > 0; {
			n := min(len(rest), MaxFrame)
			if err := f.Frame(typ, rest[:n]); err != nil {
				return len(p) - len(rest), err
			}
			rest = rest[n:]
		}
		return len(p), nil
	})
}

// WriterFunc is an io.Writer.
type WriterFunc func([]byte) (int, error)

func (f WriterFunc) Write(p []byte) (int, error) { return f(p) }

// ReadFrame reads one frame: its type and payload.
func ReadFrame(r io.Reader) (byte, []byte, error) {
	var h [5]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return 0, nil, err
	}
	n := binary.BigEndian.Uint32(h[1:])
	if n > MaxFrame {
		return 0, nil, fmt.Errorf("exec: frame of %d bytes", n)
	}
	p := make([]byte, n)
	if _, err := io.ReadFull(r, p); err != nil {
		return 0, nil, err
	}
	return h[0], p, nil
}

// ResizePayload is a FrameResize payload.
func ResizePayload(w, h uint) []byte {
	var p [8]byte
	binary.BigEndian.PutUint32(p[:4], uint32(w))
	binary.BigEndian.PutUint32(p[4:], uint32(h))
	return p[:]
}

// ParseResize reads a FrameResize payload: width, height.
func ParseResize(p []byte) ([2]uint, error) {
	if len(p) != 8 {
		return [2]uint{}, errors.New("exec: bad resize frame")
	}
	return [2]uint{uint(binary.BigEndian.Uint32(p[:4])), uint(binary.BigEndian.Uint32(p[4:]))}, nil
}
