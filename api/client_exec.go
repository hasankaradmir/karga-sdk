package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/hasankaradmir/karga-sdk/internal/wire"
)

// Exec implements Backend: the connection is upgraded and the streams travel as frames.
func (c *Client) Exec(ctx context.Context, req ExecRequest) (int, error) {
	opts := req.ExecOptions
	body, err := json.Marshal(wire.ExecRequest{Release: req.Release, Workload: req.Workload, Cmd: opts.Cmd, TTY: opts.TTY,
		Stdin: opts.Stdin != nil, Width: opts.Width, Height: opts.Height})
	if err != nil {
		return -1, err
	}
	resp, err := c.post(ctx, "/v1/release/exec", bytes.NewReader(body), http.Header{"Connection": {"Upgrade"}, "Upgrade": {"karga-exec"}})
	if err != nil {
		return -1, err
	}
	conn, ok := resp.Body.(io.ReadWriteCloser)
	if resp.StatusCode != http.StatusSwitchingProtocols || !ok {
		_ = resp.Body.Close()
		return -1, fmt.Errorf("karga-server: exec: %s", resp.Status)
	}
	defer func() { _ = conn.Close() }()
	out := &wire.FrameWriter{W: conn}
	if opts.Stdin != nil {
		go func() {
			_, _ = io.Copy(out.Stream(wire.FrameStdin), opts.Stdin)
			_ = out.Frame(wire.FrameStdinEOF, nil)
		}()
	}
	if opts.Resize != nil {
		go func() {
			for size := range opts.Resize {
				if out.Frame(wire.FrameResize, wire.ResizePayload(size[0], size[1])) != nil {
					return
				}
			}
		}()
	}
	// Canceling ctx ends the command's session; stop releases the watch when Exec returns.
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	return execOutput(ctx, conn, opts.Stdout, opts.Stderr)
}

// execOutput writes the command's output frames to stdout and stderr (nil: discarded) until its
// exit code, or the error that ended it, arrives.
func execOutput(ctx context.Context, conn io.Reader, stdout, stderr io.Writer) (int, error) {
	if stdout == nil {
		stdout = io.Discard
	}
	if stderr == nil {
		stderr = io.Discard
	}
	for {
		typ, p, err := wire.ReadFrame(conn)
		if err != nil && ctx.Err() == nil { // no exit frame: the server went away
			err = transportErr(ctx, err)
		}
		if err != nil {
			if ctx.Err() != nil {
				return -1, ctx.Err()
			}
			return -1, fmt.Errorf("exec: %w", err)
		}
		switch typ {
		case wire.FrameStdout:
			_, _ = stdout.Write(p)
		case wire.FrameStderr:
			_, _ = stderr.Write(p)
		case wire.FrameExit:
			return strconv.Atoi(strings.TrimSpace(string(p)))
		case wire.FrameError:
			var e wire.ErrorResponse
			if json.Unmarshal(p, &e) != nil {
				return -1, errors.New(string(p))
			}
			return -1, remote(e.Error, e.Code, Reason(e.Reason))
		}
	}
}
