package server

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/hasankaradmir/karga-sdk/api"
	"github.com/hasankaradmir/karga-sdk/internal/testsock"
	"github.com/hasankaradmir/karga-sdk/internal/wire"
)

// slow is a Backend whose installs wait to be released; it records whether the server canceled them.
type slow struct {
	api.Backend
	started  chan struct{}
	finish   chan struct{}
	canceled chan bool
	// clientGone says whether ClientContext ended while the operation ran on.
	clientGone chan bool
}

func (s *slow) Install(ctx context.Context, req api.InstallRequest, progress func(api.Event)) (*api.Result, error) {
	progress(api.Event{Kind: "Workload", Name: "web", Phase: api.PhaseCreate})
	close(s.started)
	<-s.finish
	s.canceled <- ctx.Err() != nil
	select {
	case <-ClientContext(ctx).Done():
		s.clientGone <- true
	case <-time.After(5 * time.Second):
		s.clientGone <- false
	}
	return &api.Result{Release: req.Name}, nil
}

func (s *slow) List(context.Context) ([]api.Release, error) { return nil, nil }

func serve(t *testing.T, b api.Backend) string {
	t.Helper()
	return testsock.Serve(t, New(b, Options{}))
}

func TestOperationOutlivesTheClient(t *testing.T) {
	b := &slow{started: make(chan struct{}), finish: make(chan struct{}), canceled: make(chan bool, 1), clientGone: make(chan bool, 1)}
	c := api.NewClient(serve(t, b))
	ctx, cancel := context.WithCancel(context.Background())
	errc := make(chan error, 1)
	shown := make(chan struct{})
	go func() {
		_, err := c.Install(ctx, api.InstallRequest{Name: "shop", Package: "../../packages/testdata/demo"}, func(api.Event) { close(shown) })
		errc <- err
	}()
	<-b.started
	<-shown
	cancel() // Ctrl-C in the CLI, once progress shows
	err := <-errc
	if !errors.Is(err, api.ErrDetached) || !errors.Is(err, context.Canceled) {
		t.Fatalf("client error: %v", err)
	}
	close(b.finish)
	if <-b.canceled {
		t.Fatal("the server canceled the operation when the client went away")
	}
	if !<-b.clientGone {
		t.Fatal("ClientContext did not end when the client went away")
	}
}

// What the server lacks is reported as an incompatibility, never ignored.
func TestNewerClientFeatures(t *testing.T) {
	sock := serve(t, &slow{})
	post := func(path, body string) wire.ErrorResponse {
		t.Helper()
		hc := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", sock)
		}}}
		req, _ := http.NewRequest(http.MethodPost, "http://karga"+path, strings.NewReader(body))
		resp, err := hc.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		var e wire.ErrorResponse
		_ = json.NewDecoder(resp.Body).Decode(&e)
		return e
	}
	if e := post("/release/list", `{"since":"yesterday"}`); e.Code != "incompatible" || !strings.Contains(e.Error, `"since"`) {
		t.Fatalf("unknown field: %+v", e)
	}
	if e := post("/something-new", `{}`); e.Code != "incompatible" {
		t.Fatalf("unknown endpoint: %+v", e)
	}
}

type ctxKey struct{}

// execCtx records what the context an exec runs with carries.
type execCtx struct {
	recorder
	got chan any
}

func (e *execCtx) Exec(ctx context.Context, _ api.ExecRequest) (int, error) {
	e.got <- ctx.Value(ctxKey{})
	return 0, nil
}

// An exec runs with the request's context: what the server put there (who asked) reaches the
// backend, as for every other endpoint.
func TestExecKeepsTheRequestsContext(t *testing.T) {
	b := &execCtx{got: make(chan any, 1)}
	h := New(b, Options{})
	sock := testsock.Serve(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, "alice")))
	}))
	if _, err := api.NewClient(sock).Exec(context.Background(), api.ExecRequest{Release: "shop", Workload: "web", ExecOptions: api.ExecOptions{Cmd: []string{"true"}}}); err != nil {
		t.Fatal(err)
	}
	if got := <-b.got; got != "alice" {
		t.Fatalf("the exec's context carries %v", got)
	}
}
