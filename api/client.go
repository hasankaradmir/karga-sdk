package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/hasankaradmir/karga-sdk/internal/archive"
	"github.com/hasankaradmir/karga-sdk/resource"
)

// Client talks to karga-server on a unix socket. It implements Remote.
type Client struct {
	socket string
	hc     *http.Client
}

var _ Remote = (*Client)(nil)

// NewClient returns a client for the server listening on socket.
func NewClient(socket string) *Client {
	dial := func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}
	return &Client{socket: socket, hc: &http.Client{Transport: &http.Transport{DialContext: dial, DisableCompression: true}}}
}

func (c *Client) post(ctx context.Context, path string, body io.Reader, header http.Header) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://karga"+path, body)
	if err != nil {
		return nil, err
	}
	for k, v := range header {
		req.Header[k] = v
	}
	req.Header.Set(apiHeader, Version)
	resp, err := c.hc.Do(req)
	if err != nil {
		var op *net.OpError
		if errors.As(err, &op) && op.Op == "dial" {
			if errors.Is(err, fs.ErrPermission) {
				return nil, fmt.Errorf("%w on %s", fs.ErrPermission, c.socket)
			}
			return nil, fmt.Errorf("%w (no server on %s): start it with 'sudo systemctl start karga-server'", ErrNotRunning, c.socket)
		}
		return nil, transportErr(ctx, err)
	}
	if resp.StatusCode >= 400 {
		defer func() { _ = resp.Body.Close() }()
		var e errorResponse
		if err := json.NewDecoder(resp.Body).Decode(&e); err != nil || e.Error == "" {
			return nil, fmt.Errorf("karga-server: %s", resp.Status)
		}
		return nil, remote(e.Error, e.Code)
	}
	return resp, nil
}

// call posts in as JSON and decodes the response into out (nothing for struct{}).
func call[Out any](ctx context.Context, c *Client, path string, in any) (Out, error) {
	var out Out
	body, err := json.Marshal(in)
	if err != nil {
		return out, err
	}
	resp, err := c.post(ctx, path, bytes.NewReader(body), nil)
	if err != nil {
		return out, err
	}
	defer func() { _ = resp.Body.Close() }()
	if _, ok := any(out).(struct{}); ok {
		_, _ = io.Copy(io.Discard, resp.Body)
		return out, nil
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		var zero Out
		return zero, err
	}
	return out, nil
}

// do is call for operations that answer nothing.
func do(ctx context.Context, c *Client, path string, in any) error {
	_, err := call[struct{}](ctx, c, path, in)
	return err
}

// Version returns the server's version.
func (c *Client) Version(ctx context.Context) (ServerVersion, error) {
	return call[ServerVersion](ctx, c, "/v1/version", struct{}{})
}

// maxPackageArchive bounds a package archive the client sends: it travels base64-encoded in a
// request of at most 64 MiB.
const maxPackageArchive = 32 << 20

// packPackage reads a package directory or archive for the server.
func packPackage(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		// The server takes at most 64 MiB of request; a larger archive is refused here, unread.
		if info.Size() > maxPackageArchive {
			return nil, fmt.Errorf("%s: %d bytes; a package archive may have at most %d", path, info.Size(), maxPackageArchive)
		}
		return os.ReadFile(path)
	}
	var buf bytes.Buffer
	if err := archive.Pack(path, &buf, archive.DefaultLimits); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return buf.Bytes(), nil
}

func (c *Client) deploy(ctx context.Context, path string, req any, progress func(Event)) (*Result, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	resp, err := c.post(ctx, path, bytes.NewReader(body), nil)
	if err != nil {
		return nil, err
	}
	line, err := c.follow(resp, progress)
	if ctx.Err() != nil {
		return nil, fmt.Errorf("%w: %w", ErrDetached, ctx.Err())
	}
	return line.Result, err
}

// follow reads the progress lines of a deploy response until its outcome, the last line.
// Canceling the request's context closes resp's body, which ends the loop.
func (c *Client) follow(resp *http.Response, progress func(Event)) (deployLine, error) {
	defer func() { _ = resp.Body.Close() }()
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64<<10), maxLine)
	for sc.Scan() {
		var l deployLine
		if err := json.Unmarshal(sc.Bytes(), &l); err != nil {
			return deployLine{}, fmt.Errorf("karga-server: %w", err)
		}
		if l.Event != nil && progress != nil {
			progress(*l.Event)
		}
		if l.Done {
			if l.Error != "" {
				return l, remote(l.Error, l.Code)
			}
			return l, nil
		}
	}
	if err := sc.Err(); errors.Is(err, bufio.ErrTooLong) {
		return deployLine{}, fmt.Errorf("karga-server: a progress line is longer than %d bytes", maxLine)
	} else if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return deployLine{}, fmt.Errorf("%w: %w", ErrDisconnected, err)
	}
	return deployLine{}, ErrDisconnected
}

// transportErr says what a failed exchange with karga-server means: the caller stopped it (Ctrl-C)
// after the request went out, so what it asked for goes on (ErrDetached); or the server went away
// (ErrDisconnected). A deadline the caller set stays as it is.
func transportErr(ctx context.Context, err error) error {
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		return fmt.Errorf("%w: %w", ErrDetached, err)
	case ctx.Err() != nil:
		return err
	}
	return fmt.Errorf("%w: %w", ErrDisconnected, err)
}

// maxLine bounds one line of a deploy response.
const maxLine = 16 << 20

// Install implements Backend.
func (c *Client) Install(ctx context.Context, req InstallRequest, progress func(Event)) (*Result, error) {
	pkg, err := packPackage(req.Package)
	if err != nil {
		return nil, err
	}
	return c.deploy(ctx, "/v1/install", deployRequest[InstallRequest]{Request: req, Package: pkg}, progress)
}

// Upgrade implements Backend.
func (c *Client) Upgrade(ctx context.Context, req UpgradeRequest, progress func(Event)) (*Result, error) {
	pkg, err := packPackage(req.Package)
	if err != nil {
		return nil, err
	}
	return c.deploy(ctx, "/v1/upgrade", deployRequest[UpgradeRequest]{Request: req, Package: pkg}, progress)
}

// Rollback implements Backend.
func (c *Client) Rollback(ctx context.Context, req RollbackRequest, progress func(Event)) (*Result, error) {
	return c.deploy(ctx, "/v1/rollback", deployRequest[RollbackRequest]{Request: req}, progress)
}

// Uninstall implements Backend.
func (c *Client) Uninstall(ctx context.Context, req UninstallRequest) (*Result, error) {
	return call[*Result](ctx, c, "/v1/uninstall", req)
}

// List implements Backend.
func (c *Client) List(ctx context.Context) ([]Release, error) {
	return call[[]Release](ctx, c, "/v1/list", struct{}{})
}

// History implements Backend.
func (c *Client) History(ctx context.Context, req ReleaseRequest) ([]Revision, error) {
	return call[[]Revision](ctx, c, "/v1/history", req)
}

// Values implements Backend. Numbers keep their kind: an integer comes back an int64, not a
// float64 that YAML would print as 1e+06.
func (c *Client) Values(ctx context.Context, req ValuesRequest) (map[string]any, error) {
	raw, err := call[json.RawMessage](ctx, c, "/v1/values", req)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v map[string]any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	numbers(v) // in place: a map or list keeps its identity
	return v, nil
}

// numbers turns the json.Numbers of v into int64 where they are whole, float64 otherwise.
func numbers(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, x := range t {
			t[k] = numbers(x)
		}
	case []any:
		for i, x := range t {
			t[i] = numbers(x)
		}
	case json.Number:
		if n, err := t.Int64(); err == nil {
			return n
		}
		f, _ := t.Float64()
		return f
	}
	return v
}

// Notes implements Backend.
func (c *Client) Notes(ctx context.Context, req RevisionRequest) (string, error) {
	return call[string](ctx, c, "/v1/notes", req)
}

// Manifest implements Backend.
func (c *Client) Manifest(ctx context.Context, req RevisionRequest) ([]resource.Resource, error) {
	docs, err := call[[]json.RawMessage](ctx, c, "/v1/manifest", req)
	if err != nil {
		return nil, err
	}
	out := make([]resource.Resource, 0, len(docs))
	for _, d := range docs {
		r, err := resource.DecodeStored(d)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

// Status implements Backend.
func (c *Client) Status(ctx context.Context, req ReleaseRequest) (*StatusReport, error) {
	return call[*StatusReport](ctx, c, "/v1/status", req)
}

// Diff implements Backend.
func (c *Client) Diff(ctx context.Context, req DiffRequest) (*RevisionDiff, error) {
	return call[*RevisionDiff](ctx, c, "/v1/diff", req)
}

// Resources implements Backend.
func (c *Client) Resources(ctx context.Context, req ReleaseRequest) ([]AppliedResource, error) {
	return call[[]AppliedResource](ctx, c, "/v1/resources", req)
}

// Events implements Backend.
func (c *Client) Events(ctx context.Context, req EventsRequest) ([]Operation, error) {
	return call[[]Operation](ctx, c, "/v1/events", req)
}

// Reconcile implements Backend.
func (c *Client) Reconcile(ctx context.Context, req ReconcileRequest) (*ReconcileResult, error) {
	return call[*ReconcileResult](ctx, c, "/v1/reconcile", req)
}

// Pause implements Backend.
func (c *Client) Pause(ctx context.Context, req ReleaseRequest) error {
	return do(ctx, c, "/v1/pause", req)
}

// Resume implements Backend.
func (c *Client) Resume(ctx context.Context, req ReleaseRequest) error {
	return do(ctx, c, "/v1/resume", req)
}

// download copies a streamed response to w and returns the error the server put in its trailer,
// and its trailers (a result, for some).
func (c *Client) download(ctx context.Context, path string, in any, w io.Writer) (http.Header, error) {
	body, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	resp, err := c.post(ctx, path, bytes.NewReader(body), nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if _, err := io.Copy(w, resp.Body); err != nil {
		if ctx.Err() != nil {
			return nil, nil // the caller stopped (e.g. logs -f interrupted)
		}
		return nil, transportErr(ctx, err)
	}
	if msg := resp.Trailer.Get(trailerError); msg != "" {
		return resp.Trailer, remote(msg, resp.Trailer.Get(trailerCode))
	}
	return resp.Trailer, nil
}

// Logs implements Backend.
func (c *Client) Logs(ctx context.Context, req LogsRequest, w io.Writer) error {
	_, err := c.download(ctx, "/v1/logs", req, w)
	return err
}

// BackupVolume implements Backend. A copy that is complete comes with its result, also when the
// workloads did not get ready again (ErrNotReady); one the caller stopped returns ErrDetached.
func (c *Client) BackupVolume(ctx context.Context, req VolumeBackupRequest, w io.Writer) (*VolumeResult, error) {
	trailer, err := c.download(ctx, "/v1/volume/backup", req, w)
	if err == nil && trailer == nil { // the caller stopped: the file is cut short
		return nil, fmt.Errorf("%w: %w", ErrDetached, ctx.Err())
	}
	var res *VolumeResult
	if raw := trailer.Get(trailerResult); raw != "" {
		res = new(VolumeResult)
		if jerr := json.Unmarshal([]byte(raw), res); jerr != nil {
			return nil, errors.Join(err, fmt.Errorf("karga-server: result: %w", jerr))
		}
	}
	return res, err
}

// RestoreVolume implements Backend.
func (c *Client) RestoreVolume(ctx context.Context, req VolumeRestoreRequest, r io.Reader, progress func(Event)) (*VolumeResult, error) {
	q := url.Values{"release": {req.Release}, "volume": {req.Volume}, "name": {req.Name}, "force": {strconv.FormatBool(req.Force)},
		"merge": {strconv.FormatBool(req.Merge)}, "noRestorePoint": {strconv.FormatBool(req.NoRestorePoint)},
		"confirmed": {strconv.FormatBool(req.Confirmed)}}
	resp, err := c.post(ctx, "/v1/volume/restore?"+q.Encode(), r, http.Header{"Content-Type": {"application/gzip"}})
	if err != nil {
		return nil, err
	}
	line, err := c.follow(resp, progress)
	if ctx.Err() != nil {
		return nil, fmt.Errorf("%w: %w", ErrDetached, ctx.Err())
	}
	return line.Volume, err
}

// UndoRestoreVolume implements Backend.
func (c *Client) UndoRestoreVolume(ctx context.Context, req VolumeUndoRestoreRequest, progress func(Event)) (*VolumeResult, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	resp, err := c.post(ctx, "/v1/volume/undo-restore", bytes.NewReader(body), nil)
	if err != nil {
		return nil, err
	}
	line, err := c.follow(resp, progress)
	if ctx.Err() != nil {
		return nil, fmt.Errorf("%w: %w", ErrDetached, ctx.Err())
	}
	return line.Volume, err
}

// GatewayRoutes implements Backend.
func (c *Client) GatewayRoutes(ctx context.Context) ([]Exposed, error) {
	return call[[]Exposed](ctx, c, "/v1/gateway/routes", struct{}{})
}

// GatewayHealth implements Backend.
func (c *Client) GatewayHealth(ctx context.Context) (State, error) {
	return call[State](ctx, c, "/v1/gateway/health", struct{}{})
}

// GatewaySettings implements Backend.
func (c *Client) GatewaySettings(ctx context.Context) (Settings, map[string][]string, error) {
	out, err := call[gatewaySettings](ctx, c, "/v1/gateway/settings", struct{}{})
	return out.Settings, out.Users, err
}

// SetGatewayAccessLog implements Backend.
func (c *Client) SetGatewayAccessLog(ctx context.Context, req GatewayAccessLogRequest) error {
	return do(ctx, c, "/v1/gateway/access-log", req)
}

// SetGatewayListen implements Backend.
func (c *Client) SetGatewayListen(ctx context.Context, req GatewayListenRequest) error {
	return do(ctx, c, "/v1/gateway/listen", req)
}

// AddGatewayListener implements Backend.
func (c *Client) AddGatewayListener(ctx context.Context, l Listener) error {
	return do(ctx, c, "/v1/gateway/listeners/add", l)
}

// SetGatewayListener implements Backend.
func (c *Client) SetGatewayListener(ctx context.Context, req GatewayListenerSetRequest) error {
	return do(ctx, c, "/v1/gateway/listeners/set", req)
}

// DiffGateway implements Backend.
func (c *Client) DiffGateway(ctx context.Context, doc GatewayDocument) (GatewayPlan, error) {
	return call[GatewayPlan](ctx, c, "/v1/gateway/diff", doc)
}

// ApplyGateway implements Backend.
func (c *Client) ApplyGateway(ctx context.Context, req GatewayApplyRequest) (GatewayRevision, error) {
	return call[GatewayRevision](ctx, c, "/v1/gateway/apply", req)
}

// ExportGateway implements Backend.
func (c *Client) ExportGateway(ctx context.Context, req GatewayExportRequest) (GatewayDocument, error) {
	return call[GatewayDocument](ctx, c, "/v1/gateway/export", req)
}

// GatewayHistory implements Backend.
func (c *Client) GatewayHistory(ctx context.Context) ([]GatewayRevision, error) {
	return call[[]GatewayRevision](ctx, c, "/v1/gateway/history", struct{}{})
}

// RemoveGatewayListener implements Backend.
func (c *Client) RemoveGatewayListener(ctx context.Context, req GatewayListenerRequest) error {
	return do(ctx, c, "/v1/gateway/listeners/remove", req)
}

// Exec implements Backend: the connection is upgraded and the streams travel as frames.
func (c *Client) Exec(ctx context.Context, req ExecRequest) (int, error) {
	opts := req.ExecOptions
	body, err := json.Marshal(execRequest{Release: req.Release, Workload: req.Workload, Cmd: opts.Cmd, TTY: opts.TTY,
		Stdin: opts.Stdin != nil, Width: opts.Width, Height: opts.Height})
	if err != nil {
		return -1, err
	}
	resp, err := c.post(ctx, "/v1/exec", bytes.NewReader(body), http.Header{"Connection": {"Upgrade"}, "Upgrade": {"karga-exec"}})
	if err != nil {
		return -1, err
	}
	conn, ok := resp.Body.(io.ReadWriteCloser)
	if resp.StatusCode != http.StatusSwitchingProtocols || !ok {
		_ = resp.Body.Close()
		return -1, fmt.Errorf("karga-server: exec: %s", resp.Status)
	}
	defer func() { _ = conn.Close() }()
	out := &frameWriter{w: conn}
	if opts.Stdin != nil {
		go func() {
			_, _ = io.Copy(out.stream(frameStdin), opts.Stdin)
			_ = out.frame(frameStdinEOF, nil)
		}()
	}
	if opts.Resize != nil {
		go func() {
			for size := range opts.Resize {
				if out.frame(frameResize, resizePayload(size[0], size[1])) != nil {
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
		typ, p, err := readFrame(conn)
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
		case frameStdout:
			_, _ = stdout.Write(p)
		case frameStderr:
			_, _ = stderr.Write(p)
		case frameExit:
			return strconv.Atoi(strings.TrimSpace(string(p)))
		case frameError:
			var e errorResponse
			if json.Unmarshal(p, &e) != nil {
				return -1, errors.New(string(p))
			}
			return -1, remote(e.Error, e.Code)
		}
	}
}
