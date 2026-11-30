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
	"mime/multipart"
	"net"
	"net/http"
	"net/textproto"
	"os"
	"time"

	"github.com/hasankaradmir/karga-sdk/internal/archive"
	"github.com/hasankaradmir/karga-sdk/internal/wire"
	"github.com/hasankaradmir/karga-sdk/resource"
)

// Client talks to karga-server on a unix socket. It implements Remote.
type Client struct {
	socket    string
	hc        *http.Client
	timeout   time.Duration // of the calls that only read (WithTimeout)
	userAgent string
}

var _ Remote = (*Client)(nil)

// Option configures a Client.
type Option func(*Client)

// WithHTTPClient makes the client send its requests with hc. Its transport, when an
// *http.Transport, is copied and dials the socket; another RoundTripper is used as it is.
func WithHTTPClient(hc *http.Client) Option { return func(c *Client) { c.hc = hc } }

// WithTimeout bounds each call that only reads (List, Status, the gateway's reads, ...); 0, the
// default, does not. Deployments, uninstalls, streams and exec run as long as their context lets
// them.
func WithTimeout(d time.Duration) Option { return func(c *Client) { c.timeout = d } }

// WithUserAgent names the client in its requests' User-Agent (default "karga-sdk/<API version>").
func WithUserAgent(ua string) Option { return func(c *Client) { c.userAgent = ua } }

// FromEnv takes the socket from KARGA_SOCKET when NewClient was given none.
func FromEnv() Option {
	return func(c *Client) {
		if s := os.Getenv("KARGA_SOCKET"); c.socket == "" && s != "" {
			c.socket = s
		}
	}
}

// NewClient returns a client for the server listening on socket ("": DefaultSocket, or what
// FromEnv finds).
func NewClient(socket string, opts ...Option) *Client {
	c := &Client{socket: socket, userAgent: "karga-sdk/" + Version}
	for _, o := range opts {
		o(c)
	}
	if c.socket == "" {
		c.socket = DefaultSocket
	}
	dial := func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", c.socket)
	}
	switch t := c.hcTransport(); {
	case c.hc == nil:
		c.hc = &http.Client{Transport: &http.Transport{DialContext: dial, DisableCompression: true}}
	case t != nil:
		t = t.Clone()
		t.DialContext, t.DisableCompression = dial, true
		hc := *c.hc
		hc.Transport = t
		c.hc = &hc
	}
	return c
}

func (c *Client) hcTransport() *http.Transport {
	if c.hc == nil {
		return nil
	}
	if c.hc.Transport == nil {
		return http.DefaultTransport.(*http.Transport)
	}
	t, _ := c.hc.Transport.(*http.Transport)
	return t
}

// Socket is the socket the client connects to.
func (c *Client) Socket() string { return c.socket }

// Close closes the client's idle connections.
func (c *Client) Close() error {
	c.hc.CloseIdleConnections()
	return nil
}

func (c *Client) post(ctx context.Context, path string, body io.Reader, header http.Header) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://karga"+path, body)
	if err != nil {
		return nil, err
	}
	for k, v := range header {
		req.Header[k] = v
	}
	req.Header.Set(wire.Header, Version)
	req.Header.Set("User-Agent", c.userAgent)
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
		var e wire.ErrorResponse
		if err := json.NewDecoder(resp.Body).Decode(&e); err != nil || e.Error == "" {
			return nil, fmt.Errorf("karga-server: %s", resp.Status)
		}
		return nil, remote(e.Error, e.Code, Reason(e.Reason))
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
// read is call for a call that only reads: it is bounded by WithTimeout.
func read[Out any](ctx context.Context, c *Client, path string, in any) (Out, error) {
	if c.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.timeout)
		defer cancel()
	}
	return call[Out](ctx, c, path, in)
}

func do(ctx context.Context, c *Client, path string, in any) error {
	_, err := call[struct{}](ctx, c, path, in)
	return err
}

// Version returns the server's version.
func (c *Client) Version(ctx context.Context) (ServerVersion, error) {
	return read[ServerVersion](ctx, c, "/v1/server/version", struct{}{})
}

// maxPackageArchive bounds a package archive the client sends.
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

// deploy sends an install, upgrade (pkg, the package archive, as a multipart request) or rollback
// (pkg nil, as JSON) and follows its progress.
func (c *Client) deploy(ctx context.Context, path string, req any, pkg []byte, progress func(Event)) (*Result, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	var in io.Reader = bytes.NewReader(body)
	var header http.Header
	if pkg != nil {
		pr, pw := io.Pipe()
		mw := multipart.NewWriter(pw)
		header = http.Header{"Content-Type": {mw.FormDataContentType()}}
		go func() { pw.CloseWithError(writeDeploy(mw, body, pkg)) }()
		in = pr
	}
	resp, err := c.post(ctx, path, in, header)
	if err != nil {
		return nil, err
	}
	line, err := c.follow(resp, progress)
	if ctx.Err() != nil {
		return nil, fmt.Errorf("%w: %w", ErrDetached, ctx.Err())
	}
	return line.Result, err
}

// writeDeploy writes a multipart deploy request: the request, then the package archive.
func writeDeploy(mw *multipart.Writer, request, pkg []byte) error {
	w, err := mw.CreateFormField("request")
	if err == nil {
		_, err = w.Write(request)
	}
	if err == nil {
		w, err = mw.CreatePart(textproto.MIMEHeader{
			"Content-Disposition": {`form-data; name="package"; filename="package.tgz"`},
			"Content-Type":        {"application/gzip"},
		})
	}
	if err == nil {
		_, err = w.Write(pkg)
	}
	return errors.Join(err, mw.Close())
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
				return l, remote(l.Error, l.Code, Reason(l.Reason))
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
	return c.deploy(ctx, "/v1/release/install", wire.DeployRequest[InstallRequest]{Request: req}, pkg, progress)
}

// Upgrade implements Backend.
func (c *Client) Upgrade(ctx context.Context, req UpgradeRequest, progress func(Event)) (*Result, error) {
	pkg, err := packPackage(req.Package)
	if err != nil {
		return nil, err
	}
	return c.deploy(ctx, "/v1/release/upgrade", wire.DeployRequest[UpgradeRequest]{Request: req}, pkg, progress)
}

// Rollback implements Backend.
func (c *Client) Rollback(ctx context.Context, req RollbackRequest, progress func(Event)) (*Result, error) {
	return c.deploy(ctx, "/v1/release/rollback", wire.DeployRequest[RollbackRequest]{Request: req}, nil, progress)
}

// Uninstall implements Backend.
func (c *Client) Uninstall(ctx context.Context, req UninstallRequest) (*Result, error) {
	return call[*Result](ctx, c, "/v1/release/uninstall", req)
}

// List implements Backend.
func (c *Client) List(ctx context.Context) ([]Release, error) {
	return read[[]Release](ctx, c, "/v1/release/list", struct{}{})
}

// History implements Backend.
func (c *Client) History(ctx context.Context, req ReleaseRequest) ([]Revision, error) {
	return read[[]Revision](ctx, c, "/v1/release/history", req)
}

// Values implements Backend. Numbers keep their kind: an integer comes back an int64, not a
// float64 that YAML would print as 1e+06.
func (c *Client) Values(ctx context.Context, req ValuesRequest) (map[string]any, error) {
	raw, err := read[json.RawMessage](ctx, c, "/v1/release/values", req)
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
	return read[string](ctx, c, "/v1/release/notes", req)
}

// Manifest implements Backend.
func (c *Client) Manifest(ctx context.Context, req RevisionRequest) ([]resource.Resource, error) {
	docs, err := read[[]json.RawMessage](ctx, c, "/v1/release/manifest", req)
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
	return read[*StatusReport](ctx, c, "/v1/release/status", req)
}

// Diff implements Backend.
func (c *Client) Diff(ctx context.Context, req DiffRequest) (*RevisionDiff, error) {
	return read[*RevisionDiff](ctx, c, "/v1/release/diff", req)
}

// Resources implements Backend.
func (c *Client) Resources(ctx context.Context, req ReleaseRequest) ([]AppliedResource, error) {
	return read[[]AppliedResource](ctx, c, "/v1/release/resources", req)
}

// Events implements Backend.
func (c *Client) Events(ctx context.Context, req EventsRequest) ([]Operation, error) {
	return read[[]Operation](ctx, c, "/v1/release/events", req)
}

// WatchEvents implements Backend: fn gets each operation the server sends until ctx ends (nil), fn
// fails (its error) or the server stops (ErrDisconnected, or the error it sent).
func (c *Client) WatchEvents(ctx context.Context, req EventsRequest, fn func(Operation) error) error {
	body, err := json.Marshal(req)
	if err != nil {
		return err
	}
	resp, err := c.post(ctx, "/v1/release/events/watch", bytes.NewReader(body), nil)
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64<<10), maxLine)
	for sc.Scan() {
		var l wire.EventLine[Operation]
		if err := json.Unmarshal(sc.Bytes(), &l); err != nil {
			return fmt.Errorf("karga-server: %w", err)
		}
		if l.Error != "" {
			return remote(l.Error, l.Code, Reason(l.Reason))
		}
		if l.Operation != nil {
			if err := fn(*l.Operation); err != nil {
				return err
			}
		}
	}
	if ctx.Err() != nil {
		return nil
	}
	if err := sc.Err(); err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return fmt.Errorf("%w: %w", ErrDisconnected, err)
	}
	return ErrDisconnected
}

// Reconcile implements Backend.
func (c *Client) Reconcile(ctx context.Context, req ReconcileRequest) (*ReconcileResult, error) {
	return call[*ReconcileResult](ctx, c, "/v1/release/reconcile", req)
}

// Pause implements Backend.
func (c *Client) Pause(ctx context.Context, req ReleaseRequest) error {
	return do(ctx, c, "/v1/release/pause", req)
}

// Resume implements Backend.
func (c *Client) Resume(ctx context.Context, req ReleaseRequest) error {
	return do(ctx, c, "/v1/release/resume", req)
}
