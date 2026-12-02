package server

import (
	"bufio"
	"bytes"
	"io"
	"testing"

	"github.com/hasankaradmir/karga-sdk/internal/wire"
)

// execInput passes stdin, its end and resizes (with a terminal only) to the command, and ends stdin
// with the connection's error.
func TestExecInput(t *testing.T) {
	frames := func(fs ...[2]any) *bufio.ReadWriter {
		var b bytes.Buffer
		w := &wire.FrameWriter{W: &b}
		for _, f := range fs {
			if err := w.Frame(f[0].(byte), f[1].([]byte)); err != nil {
				t.Fatal(err)
			}
		}
		return bufio.NewReadWriter(bufio.NewReader(&b), bufio.NewWriter(io.Discard))
	}
	resize := [2]any{wire.FrameResize, wire.ResizePayload(80, 24)}

	// stdin, a resize, its end: the command reads the input to EOF and gets the size.
	pr, pw := io.Pipe()
	sizes := make(chan [2]uint, 1)
	read := make(chan string)
	go func() { b, _ := io.ReadAll(pr); read <- string(b) }()
	execInput(frames([2]any{wire.FrameStdin, []byte("hello ")}, [2]any{wire.FrameStdin, []byte("world")}, resize,
		[2]any{wire.FrameStdinEOF, []byte(nil)}), pw, sizes, true)
	if got := <-read; got != "hello world" {
		t.Errorf("stdin: %q", got)
	}
	if size := <-sizes; size != [2]uint{80, 24} {
		t.Errorf("resize: %v", size)
	}

	// Without a terminal a resize is dropped; without stdin, input is dropped.
	sizes = make(chan [2]uint, 1)
	execInput(frames(resize, [2]any{wire.FrameStdin, []byte("x")}, [2]any{wire.FrameStdinEOF, []byte(nil)}), nil, sizes, false)
	if len(sizes) != 0 {
		t.Error("a resize without a terminal")
	}

	// The connection ends before stdin's end: stdin ends with the connection's error (a clean end
	// is EOF, so the command reads to its end).
	pr, pw = io.Pipe()
	go execInput(frames([2]any{wire.FrameStdin, []byte("partial")}), pw, sizes, true)
	if b, err := io.ReadAll(pr); string(b) != "partial" || err != nil {
		t.Errorf("connection ended: %q %v", b, err)
	}
	cut := frames([2]any{wire.FrameStdin, []byte("partial")})
	pr, pw = io.Pipe()
	go execInput(bufio.NewReadWriter(bufio.NewReader(io.MultiReader(cut, bytes.NewReader([]byte{wire.FrameStdin, 0, 0}))), cut.Writer), pw, sizes, true)
	if b, err := io.ReadAll(pr); string(b) != "partial" || err == nil {
		t.Errorf("connection cut mid-frame: %q %v", b, err)
	}
}
