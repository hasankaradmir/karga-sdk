package api

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
)

// exec upgrades the connection and carries the command's streams as frames.
func (s *Server) exec(w http.ResponseWriter, r *http.Request) {
	var req execRequest
	if !s.decode(w, r, &req) {
		return
	}
	if err := validate(ExecRequest{Release: req.Release, Workload: req.Workload, ExecOptions: ExecOptions{Cmd: req.Cmd}}); err != nil {
		s.writeError(w, err)
		return
	}
	conn, buf, ok := s.upgradeExec(w)
	if !ok {
		return
	}
	defer func() { _ = conn.Close() }()
	out := &frameWriter{w: conn}
	// The request's context, with what the server put in it (who asked); the hijacked connection's
	// end cancels it through the input loop below.
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	var stdin *io.PipeWriter
	opts := ExecOptions{Cmd: req.Cmd, TTY: req.TTY, Width: req.Width, Height: req.Height,
		Stdout: out.stream(frameStdout), Stderr: out.stream(frameStderr)}
	if req.Stdin {
		pr, pw := io.Pipe()
		opts.Stdin, stdin = pr, pw
	}
	resize := make(chan [2]uint, 1)
	if req.TTY {
		opts.Resize = resize
	}
	go func() { // input from the client; a closed connection ends the command
		defer cancel()
		execInput(buf, stdin, resize, req.TTY)
	}()
	code, err := s.b.Exec(ctx, ExecRequest{Release: req.Release, Workload: req.Workload, ExecOptions: opts})
	if err != nil {
		code, reason, _ := s.codeOf(err)
		payload, _ := json.Marshal(errorResponse{Error: s.message(err), Code: code, Reason: reason})
		_ = out.frame(frameError, payload)
		return
	}
	_ = out.frame(frameExit, []byte(strconv.Itoa(code)))
}

// upgradeExec takes over the connection of an exec request and switches it to exec frames; it
// says why it could not (an error response), or returns the connection.
func (s *Server) upgradeExec(w http.ResponseWriter) (net.Conn, *bufio.ReadWriter, bool) {
	hj, ok := w.(http.Hijacker)
	if !ok {
		s.writeError(w, errors.New("exec: the connection cannot be upgraded"))
		return nil, nil, false
	}
	conn, buf, err := hj.Hijack()
	if err != nil {
		s.writeError(w, err)
		return nil, nil, false
	}
	if _, err := buf.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: karga-exec\r\nConnection: Upgrade\r\n\r\n"); err == nil {
		err = buf.Flush()
		if err == nil {
			return conn, buf, true
		}
	}
	_ = conn.Close()
	return nil, nil, false
}

// execInput passes the client's frames to the command: stdin (nil: none), its end, and terminal
// resizes (tty). It returns when the connection ends, which ends stdin with the error.
func execInput(buf *bufio.ReadWriter, stdin *io.PipeWriter, resize chan<- [2]uint, tty bool) {
	for {
		typ, p, err := readFrame(buf)
		if err != nil {
			if stdin != nil {
				_ = stdin.CloseWithError(err)
			}
			return
		}
		switch typ {
		case frameStdin:
			if stdin != nil {
				if _, err := stdin.Write(p); err != nil {
					return
				}
			}
		case frameStdinEOF:
			if stdin != nil {
				_ = stdin.Close()
			}
		case frameResize:
			if size, err := parseResize(p); err == nil && tty {
				select {
				case resize <- size:
				default:
				}
			}
		}
	}
}
