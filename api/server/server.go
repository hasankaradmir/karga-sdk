// Package server serves an api.Backend over HTTP, for api.Client: karga-agent uses it, and so can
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
	"strings"
	"time"

	"github.com/hasankaradmir/karga-sdk/api"
	"github.com/hasankaradmir/karga-sdk/internal/wire"
)

// Server serves a Backend over HTTP.
type Server struct {
	b    api.Backend
	opts Options
	mux  *http.ServeMux
}

// Options tune a Server; zero values use the defaults.
type Options struct {
	// MaxRequest bounds request bodies other than volume restores (default 64 MiB: a package archive
	// is the largest).
	MaxRequest int64
	// TempDir holds uploaded volume backups while they are used (default os.TempDir()). Packages are
	// read into memory (at most MaxRequest).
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

// New serves b.
func New(b api.Backend, opts Options) *Server {
	s := &Server{b: b, opts: withDefaults(opts), mux: http.NewServeMux()}
	s.releaseRoutes(b)
	s.gatewayRoutes(b)
	s.streamRoutes()
	return s
}

// withDefaults is opts with the limits and functions it leaves unset.
func withDefaults(opts Options) Options {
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
	return opts
}

// releaseRoutes serves b's release requests.
func (s *Server) releaseRoutes(b api.Backend) {
	s.mux.HandleFunc("POST /release/install", deploy(s, func(ctx context.Context, req api.InstallRequest, pkg []byte, progress func(api.Event)) (*api.Result, error) {
		req.Archive = pkg
		return b.Install(ctx, req, progress)
	}))
	s.mux.HandleFunc("POST /release/upgrade", deploy(s, func(ctx context.Context, req api.UpgradeRequest, pkg []byte, progress func(api.Event)) (*api.Result, error) {
		req.Archive = pkg
		return b.Upgrade(ctx, req, progress)
	}))
	s.mux.HandleFunc("POST /release/rollback", deploy(s, func(ctx context.Context, req api.RollbackRequest, _ []byte, progress func(api.Event)) (*api.Result, error) {
		return b.Rollback(ctx, req, progress)
	}))
	s.mux.HandleFunc("POST /release/uninstall", mutation(s, b.Uninstall))
	s.mux.HandleFunc("POST /release/list", handle(s, func(ctx context.Context, _ struct{}) ([]api.Release, error) { return b.List(ctx) }))
	s.mux.HandleFunc("POST /release/history", handle(s, b.History))
	s.mux.HandleFunc("POST /release/values", handle(s, b.Values))
	s.mux.HandleFunc("POST /release/notes", handle(s, b.Notes))
	s.mux.HandleFunc("POST /release/manifest", handle(s, b.Manifest))
	s.mux.HandleFunc("POST /release/status", handle(s, b.Status))
	s.mux.HandleFunc("POST /release/diff", handle(s, b.Diff))
	s.mux.HandleFunc("POST /release/resources", handle(s, b.Resources))
	s.mux.HandleFunc("POST /release/events", handle(s, b.Events))
	s.mux.HandleFunc("POST /release/events/watch", s.watchEvents)
	s.mux.HandleFunc("POST /release/reconcile", mutation(s, b.Reconcile))
	s.mux.HandleFunc("POST /release/pause", mutation(s, noResult(b.Pause)))
	s.mux.HandleFunc("POST /release/resume", mutation(s, noResult(b.Resume)))
}

// gatewayRoutes serves b's gateway requests.
func (s *Server) gatewayRoutes(b api.Backend) {
	s.mux.HandleFunc("POST /gateway/routes", handle(s, func(ctx context.Context, _ struct{}) ([]api.Exposed, error) { return b.ListGatewayRoutes(ctx) }))
	s.mux.HandleFunc("POST /gateway/health", handle(s, func(ctx context.Context, _ struct{}) (api.GatewayState, error) { return b.GetGatewayHealth(ctx) }))
	s.mux.HandleFunc("POST /gateway/settings", handle(s, func(ctx context.Context, _ struct{}) (api.GatewaySettings, error) { return b.GetGatewaySettings(ctx) }))
	s.mux.HandleFunc("POST /gateway/diff", handle(s, b.DiffGateway))
	s.mux.HandleFunc("POST /gateway/apply", mutation(s, b.ApplyGateway))
	s.mux.HandleFunc("POST /gateway/get", handle(s, b.GetGateway))
	s.mux.HandleFunc("POST /gateway/history", handle(s, func(ctx context.Context, _ struct{}) ([]api.GatewayRevision, error) { return b.ListGatewayHistory(ctx) }))
}

// streamRoutes serves the requests that stream: logs, exec and volume data.
func (s *Server) streamRoutes() {
	s.mux.HandleFunc("POST /release/logs", s.logs)
	s.mux.HandleFunc("POST /release/exec", s.exec)
	s.mux.HandleFunc("POST /volume/backup", s.volumeBackup)
	s.mux.HandleFunc("POST /volume/restore", s.volumeRestore)
	s.mux.HandleFunc("POST /volume/undo-restore", s.volumeUndoRestore)
}

// ServeHTTP implements http.Handler. A path it does not serve is an incompatibility: the client
// was built with another karga-sdk.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if _, pattern := s.mux.Handler(r); pattern == "" {
		if s.knows(r) {
			// Every endpoint takes POST: another method is the client's mistake, not another karga-sdk.
			w.Header().Set("Allow", http.MethodPost)
			code, _ := api.KindCode(api.ErrInvalid)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusMethodNotAllowed)
			_ = json.NewEncoder(w).Encode(wire.ErrorResponse{Error: fmt.Sprintf("%s: use POST for %s", api.ErrInvalid, r.URL.Path), Code: code})
			return
		}
		s.writeError(w, fmt.Errorf("%w: karga-agent does not know %s; build karga and karga-agent with the same karga-sdk", api.ErrIncompatible, r.URL.Path))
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
	// A field this server does not know comes from a client built with another karga-sdk: say so
	// rather than ignore it.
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
		s.writeError(w, fmt.Errorf("%w: karga-agent does not know request field %s; build karga and karga-agent with the same karga-sdk",
			api.ErrIncompatible, strings.TrimPrefix(err.Error(), "json: unknown field ")))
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
func deploy[Req any](s *Server, fn func(ctx context.Context, req Req, pkg []byte, progress func(api.Event)) (*api.Result, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req wire.DeployRequest[Req]
		var pkg []byte
		if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt == "multipart/form-data" {
			if pkg = s.decodeWithPackage(w, r, &req); pkg == nil {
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
			res, err := fn(ctx, req.Request, pkg, progress)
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
// "package" part, the package archive, which it returns. It returns nil when it answered an error.
func (s *Server) decodeWithPackage(w http.ResponseWriter, r *http.Request, req any) []byte {
	mr, err := r.MultipartReader()
	if err != nil {
		return s.invalid(w, err)
	}
	p, err := nextPart(mr, "first", "request")
	if err != nil {
		return s.invalid(w, err)
	}
	if !s.decodeFrom(w, p, req) {
		return nil
	}
	if p, err = nextPart(mr, "second", "package"); err != nil {
		return s.invalid(w, err)
	}
	pkg, err := readLimited(p, s.opts.MaxRequest)
	if err != nil {
		return s.invalid(w, err)
	}
	return pkg
}

// nextPart reads the next part of mr, which must be named want (the ordinal part).
func nextPart(mr *multipart.Reader, ordinal, want string) (*multipart.Part, error) {
	p, err := mr.NextPart()
	if err == nil && p.FormName() != want {
		err = fmt.Errorf("the %s part is %q, not %s", ordinal, p.FormName(), want)
	}
	return p, err
}

// invalid answers err as an invalid request; it returns nil for decodeWithPackage to return.
func (s *Server) invalid(w http.ResponseWriter, err error) []byte {
	s.writeError(w, fmt.Errorf("%w: %w", api.ErrInvalid, err))
	return nil
}

// readLimited reads r, refusing more than max bytes.
func readLimited(r io.Reader, max int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, max+1))
	if err == nil && int64(len(b)) > max {
		err = fmt.Errorf("package larger than %d bytes", max)
	}
	return b, err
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
