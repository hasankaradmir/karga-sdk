// Package server serves an api.Backend over HTTP, for api.Client: karga-server uses it, and so can
// a test of a client (api/apitest). A client needs only package api.
package server

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/hasankaradmir/karga-sdk/api"
	"github.com/hasankaradmir/karga-sdk/internal/wire"
)

// Server serves a Backend over HTTP.
type Server struct {
	b       api.Backend
	version string
	opts    Options
	mux     *http.ServeMux
}

// Options tune a Server; zero values use the defaults.
type Options struct {
	// MaxRequest bounds request bodies other than volume restores (default 64 MiB: a package archive
	// is the largest).
	MaxRequest int64
	// TempDir holds uploaded packages and volume backups while they are used (default os.TempDir()).
	TempDir string
	// MaxRestore bounds an uploaded volume backup (default 16 GiB).
	MaxRestore int64
	// Classify returns the kind (ErrNotFound, ErrConflict, ErrInvalid, ...) of an error the Backend
	// returned that does not wrap one already, with its reason (WithReason), or nil: the client
	// then sees an internal error.
	Classify func(error) error
	// Redact, if set, masks secret values in every error message the server sends.
	Redact func(string) string
}

// New serves b; version is reported to clients.
func New(b api.Backend, version string, opts Options) *Server {
	if opts.MaxRequest == 0 {
		opts.MaxRequest = 64 << 20
	}
	if opts.MaxRestore == 0 {
		opts.MaxRestore = 16 << 30
	}
	if opts.Redact == nil {
		opts.Redact = func(s string) string { return s }
	}
	if opts.Classify == nil {
		opts.Classify = func(error) error { return nil }
	}
	s := &Server{b: b, version: version, opts: opts, mux: http.NewServeMux()}
	s.mux.HandleFunc("POST /v1/server/version", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, api.ServerVersion{Version: s.version, API: api.Version})
	})
	s.mux.HandleFunc("POST /v1/release/install", deploy(s, func(ctx context.Context, req api.InstallRequest, pkg string, progress func(api.Event)) (*api.Result, error) {
		req.Package = pkg
		return b.Install(ctx, req, progress)
	}))
	s.mux.HandleFunc("POST /v1/release/upgrade", deploy(s, func(ctx context.Context, req api.UpgradeRequest, pkg string, progress func(api.Event)) (*api.Result, error) {
		req.Package = pkg
		return b.Upgrade(ctx, req, progress)
	}))
	s.mux.HandleFunc("POST /v1/release/rollback", deploy(s, func(ctx context.Context, req api.RollbackRequest, _ string, progress func(api.Event)) (*api.Result, error) {
		return b.Rollback(ctx, req, progress)
	}))
	s.mux.HandleFunc("POST /v1/release/uninstall", mutation(s, b.Uninstall))
	s.mux.HandleFunc("POST /v1/release/list", handle(s, func(ctx context.Context, _ struct{}) ([]api.Release, error) { return b.List(ctx) }))
	s.mux.HandleFunc("POST /v1/release/history", handle(s, b.History))
	s.mux.HandleFunc("POST /v1/release/values", handle(s, b.Values))
	s.mux.HandleFunc("POST /v1/release/notes", handle(s, b.Notes))
	s.mux.HandleFunc("POST /v1/release/manifest", handle(s, b.Manifest))
	s.mux.HandleFunc("POST /v1/release/status", handle(s, b.Status))
	s.mux.HandleFunc("POST /v1/release/diff", handle(s, b.Diff))
	s.mux.HandleFunc("POST /v1/release/resources", handle(s, b.Resources))
	s.mux.HandleFunc("POST /v1/release/events", handle(s, b.Events))
	s.mux.HandleFunc("POST /v1/release/events/watch", s.watchEvents)
	s.mux.HandleFunc("POST /v1/release/reconcile", mutation(s, b.Reconcile))
	s.mux.HandleFunc("POST /v1/release/pause", mutation(s, noResult(b.Pause)))
	s.mux.HandleFunc("POST /v1/release/resume", mutation(s, noResult(b.Resume)))
	s.mux.HandleFunc("POST /v1/gateway/routes", handle(s, func(ctx context.Context, _ struct{}) ([]api.Exposed, error) { return b.ListGatewayRoutes(ctx) }))
	s.mux.HandleFunc("POST /v1/gateway/health", handle(s, func(ctx context.Context, _ struct{}) (api.GatewayState, error) { return b.GetGatewayHealth(ctx) }))
	s.mux.HandleFunc("POST /v1/gateway/settings", handle(s, func(ctx context.Context, _ struct{}) (api.GatewaySettings, error) { return b.GetGatewaySettings(ctx) }))
	s.mux.HandleFunc("POST /v1/gateway/diff", handle(s, b.DiffGateway))
	s.mux.HandleFunc("POST /v1/gateway/apply", mutation(s, b.ApplyGateway))
	s.mux.HandleFunc("POST /v1/gateway/get", handle(s, b.GetGateway))
	s.mux.HandleFunc("POST /v1/gateway/history", handle(s, func(ctx context.Context, _ struct{}) ([]api.GatewayRevision, error) { return b.ListGatewayHistory(ctx) }))
	s.mux.HandleFunc("POST /v1/release/logs", s.logs)
	s.mux.HandleFunc("POST /v1/release/exec", s.exec)
	s.mux.HandleFunc("POST /v1/volume/backup", s.volumeBackup)
	s.mux.HandleFunc("POST /v1/volume/restore", s.volumeRestore)
	s.mux.HandleFunc("POST /v1/volume/undo-restore", s.volumeUndoRestore)
	return s
}

// ServeHTTP implements http.Handler. It refuses clients of another Major API version;
// /v1/version answers every client.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if got := r.Header.Get(wire.Header); !api.Compatible(got) && r.URL.Path != "/v1/server/version" {
		s.writeError(w, apiMismatch(got))
		return
	}
	if _, pattern := s.mux.Handler(r); pattern == "" {
		if s.knows(r) {
			// Every endpoint takes POST: another method is the client's mistake, not an old server.
			w.Header().Set("Allow", http.MethodPost)
			code, _ := api.KindCode(api.ErrInvalid)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusMethodNotAllowed)
			_ = json.NewEncoder(w).Encode(wire.ErrorResponse{Error: fmt.Sprintf("%s: use POST for %s", api.ErrInvalid, r.URL.Path), Code: code})
			return
		}
		s.writeError(w, fmt.Errorf("%w: karga-server (API %s) does not know %s; upgrade karga-server", api.ErrIncompatible, api.Version, r.URL.Path))
		return
	}
	s.mux.ServeHTTP(w, r)
}

// knows reports whether r's path is an endpoint when asked with POST.
func (s *Server) knows(r *http.Request) bool {
	if r.Method == http.MethodPost {
		return false
	}
	post := r.Clone(r.Context())
	post.Method = http.MethodPost
	_, pattern := s.mux.Handler(post)
	return pattern != ""
}

func apiMismatch(client string) error {
	upgrade := "karga"
	if n, _ := strconv.Atoi(strings.SplitN(client, ".", 2)[0]); n > api.Major {
		upgrade = "karga-server"
	}
	if client == "" {
		client = "none"
	}
	return fmt.Errorf("%w: karga speaks API %s, karga-server API %s: upgrade %s", api.ErrIncompatible, client, api.Version, upgrade)
}

type clientKey struct{}

// detach returns a context that goes on when the client goes away, carrying the client's for
// ClientContext.
func detach(ctx context.Context) context.Context {
	return context.WithValue(context.WithoutCancel(ctx), clientKey{}, ctx)
}

// ClientContext returns the context of the client's request. A Backend's mutation runs on a context
// the client's going away does not cancel, so nothing is left half done; what only waits before it
// changes anything (for a release's lock, say) can stop when the client's is done instead. For a
// context that is not a mutation's, it returns ctx.
func ClientContext(ctx context.Context) context.Context {
	if c, ok := ctx.Value(clientKey{}).(context.Context); ok {
		return c
	}
	return ctx
}

// mutation is handle for requests that change something: they go on to the end when the client
// goes away (Ctrl-C, a broken connection), so nothing is left half done because of the client.
func mutation[Req, Out any](s *Server, fn func(context.Context, Req) (Out, error)) http.HandlerFunc {
	return handle(s, func(ctx context.Context, req Req) (Out, error) { return fn(detach(ctx), req) })
}

// handle serves a JSON endpoint: it decodes and validates the request, calls fn and writes its
// answer or its error.
func handle[Req, Out any](s *Server, fn func(context.Context, Req) (Out, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req Req
		if !s.decode(w, r, &req) {
			return
		}
		out, err := fn(r.Context(), req)
		if err != nil {
			s.writeError(w, err)
			return
		}
		writeJSON(w, out)
	}
}

// noResult adapts an operation that answers nothing to handle.
func noResult[Req any](fn func(context.Context, Req) error) func(context.Context, Req) (struct{}, error) {
	return func(ctx context.Context, req Req) (struct{}, error) { return struct{}{}, fn(ctx, req) }
}

// decode reads the JSON request body into v; on failure it answers the request and returns false.
// An empty body leaves v as it is.
func (s *Server) decode(w http.ResponseWriter, r *http.Request, v any) bool {
	return s.decodeFrom(w, r.Body, v)
}

// decodeFrom decodes v from body as decode does.
func (s *Server) decodeFrom(w http.ResponseWriter, body io.Reader, v any) bool {
	dec := json.NewDecoder(io.LimitReader(body, s.opts.MaxRequest))
	// A field this server does not know comes from a newer client: say so rather than ignore it.
	dec.DisallowUnknownFields()
	err := dec.Decode(v)
	if err == nil || errors.Is(err, io.EOF) {
		if err := validate(v); err != nil {
			s.writeError(w, err)
			return false
		}
		return true
	}
	if strings.HasPrefix(err.Error(), "json: unknown field ") {
		s.writeError(w, fmt.Errorf("%w: karga-server (API %s) does not know request field %s; upgrade karga-server",
			api.ErrIncompatible, api.Version, strings.TrimPrefix(err.Error(), "json: unknown field ")))
		return false
	}
	if errors.Is(err, io.ErrUnexpectedEOF) {
		err = fmt.Errorf("request larger than %d bytes or cut short", s.opts.MaxRequest)
	}
	s.writeError(w, fmt.Errorf("%w: %w", api.ErrInvalid, err))
	return false
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// message is what the client is told of err, secret values masked.
func (s *Server) message(err error) string { return s.opts.Redact(err.Error()) }

// codeOf is the error code, reason and HTTP status the client gets for err.
func (s *Server) codeOf(err error) (string, api.Reason, int) {
	code, status := api.KindCode(err)
	reason := api.ReasonOf(err)
	if code == "internal" {
		if kind := s.opts.Classify(err); kind != nil {
			code, status = api.KindCode(kind)
			reason = cmp.Or(reason, api.ReasonOf(kind))
		}
	}
	return code, reason, status
}

func (s *Server) writeError(w http.ResponseWriter, err error) {
	code, reason, status := s.codeOf(err)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(wire.ErrorResponse{Error: s.message(err), Code: code, Reason: string(reason)})
}

// deployLine is a line of a deploy response.
type deployLine = wire.DeployLine[api.Event, api.Result, api.VolumeResult]

// deploy serves an install, upgrade or rollback, streaming progress events as JSON lines.
func deploy[Req any](s *Server, fn func(ctx context.Context, req Req, pkg string, progress func(api.Event)) (*api.Result, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req wire.DeployRequest[Req]
		var pkgPath string
		if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt == "multipart/form-data" {
			dir, err := os.MkdirTemp(s.opts.TempDir, "karga-package-")
			if err != nil {
				s.writeError(w, err)
				return
			}
			defer func() { _ = os.RemoveAll(dir) }()
			pkgPath = filepath.Join(dir, "package.tgz")
			if !s.decodeWithPackage(w, r, &req, pkgPath) {
				return
			}
		} else if !s.decode(w, r, &req) {
			return
		}
		if err := validate(req.Request); err != nil {
			s.writeError(w, err)
			return
		}
		s.progressed(w, r, func(ctx context.Context, progress func(api.Event)) (deployLine, error) {
			res, err := fn(ctx, req.Request, pkgPath, progress)
			return deployLine{Result: res}, err
		})
	}
}

// watchEvents streams b.WatchEvents as JSON lines until the client goes away; an error that ends
// it is the last line.
func (s *Server) watchEvents(w http.ResponseWriter, r *http.Request) {
	var req api.EventsRequest
	if !s.decode(w, r, &req) {
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.WriteHeader(http.StatusOK)
	rc := http.NewResponseController(w)
	_ = rc.Flush()
	enc := json.NewEncoder(w)
	line := func(l wire.EventLine[api.Operation]) error {
		_ = rc.SetWriteDeadline(time.Now().Add(writeTimeout))
		if err := enc.Encode(l); err != nil {
			return err
		}
		return rc.Flush()
	}
	err := s.b.WatchEvents(r.Context(), req, func(op api.Operation) error { return line(wire.EventLine[api.Operation]{Operation: &op}) })
	if err != nil && r.Context().Err() == nil {
		code, reason, _ := s.codeOf(err)
		_ = line(wire.EventLine[api.Operation]{Error: s.message(err), Code: code, Reason: string(reason)})
	}
}

// decodeWithPackage reads a multipart deploy request: its "request" part into req, then its
// "package" part, the package archive, into the file pkg.
func (s *Server) decodeWithPackage(w http.ResponseWriter, r *http.Request, req any, pkg string) bool {
	mr, err := r.MultipartReader()
	if err == nil {
		var p *multipart.Part
		if p, err = mr.NextPart(); err == nil && p.FormName() != "request" {
			err = fmt.Errorf("the first part is %q, not request", p.FormName())
		}
		if err == nil {
			if !s.decodeFrom(w, p, req) {
				return false
			}
			if p, err = mr.NextPart(); err == nil && p.FormName() != "package" {
				err = fmt.Errorf("the second part is %q, not package", p.FormName())
			}
		}
		if err == nil {
			err = saveLimited(p, pkg, s.opts.MaxRequest)
		}
	}
	if err != nil {
		s.writeError(w, fmt.Errorf("%w: %w", api.ErrInvalid, err))
		return false
	}
	return true
}

// saveLimited writes r to the new file path, refusing more than max bytes.
func saveLimited(r io.Reader, path string, max int64) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(r, max+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > max {
		err = fmt.Errorf("package larger than %d bytes", max)
	}
	return err
}

// progressed streams an operation's progress events as JSON lines, then its outcome. The operation
// goes on if the client goes away; only its progress reports are lost.
func (s *Server) progressed(w http.ResponseWriter, r *http.Request, run func(ctx context.Context, progress func(api.Event)) (deployLine, error)) {
	w.Header().Set("Content-Type", "application/x-ndjson")
	// The client knows the operation was received once the headers arrive.
	w.WriteHeader(http.StatusOK)
	_ = http.NewResponseController(w).Flush()
	// Lines are written by one goroutine so a slow or stopped client never holds up the operation:
	// progress events are dropped when it falls behind, and a stalled write gives up after a while.
	lines := make(chan deployLine, 64)
	written := make(chan struct{})
	go func() {
		defer close(written)
		rc := http.NewResponseController(w)
		enc := json.NewEncoder(w)
		for l := range lines {
			_ = rc.SetWriteDeadline(time.Now().Add(writeTimeout))
			if enc.Encode(l) == nil {
				_ = rc.Flush()
			}
		}
	}()
	progress := func(e api.Event) {
		select {
		case lines <- deployLine{Event: &e}:
		default: // the client is behind; it still gets the result
		}
	}
	line, err := run(detach(r.Context()), progress)
	line.Done = true
	if err != nil {
		line.Error = s.message(err)
		var reason api.Reason
		line.Code, reason, _ = s.codeOf(err)
		line.Reason = string(reason)
	}
	lines <- line
	close(lines)
	<-written
}

// writeTimeout bounds one write to a client that stopped reading.
const writeTimeout = 10 * time.Second

// validator is a request the server checks before passing it on.
type validator interface{ Validate() error }

// validate checks req if it is a validator; the error is api.ErrInvalid.
func validate(req any) error {
	if v, ok := req.(validator); ok {
		if err := v.Validate(); err != nil {
			return fmt.Errorf("%w: %w", api.ErrInvalid, err)
		}
	}
	return nil
}
