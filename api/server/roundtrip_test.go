package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hasankaradmir/karga-sdk/api"
	"github.com/hasankaradmir/karga-sdk/internal/testsock"
	"github.com/hasankaradmir/karga-sdk/internal/wire"
	"github.com/hasankaradmir/karga-sdk/resource"
)

// recorder is a Backend that records each call with its request and answers with canned values or
// with err.
type recorder struct {
	mu    sync.Mutex
	calls []string
	got   any
	err   error
}

func (r *recorder) rec(name string, req any) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, name)
	r.got = req
	return r.err
}

func (r *recorder) Install(_ context.Context, req api.InstallRequest, p func(api.Event)) (*api.Result, error) {
	if !gzipped(req.Archive) {
		return nil, errors.New("no package archive")
	}
	req.Package, req.Archive = "", nil // the client's path; the content, in memory
	p(api.Event{Kind: "Workload", Name: "web"})
	return &api.Result{Release: req.Name, Revision: 1}, r.rec("Install", req)
}
func (r *recorder) Upgrade(_ context.Context, req api.UpgradeRequest, _ func(api.Event)) (*api.Result, error) {
	if !gzipped(req.Archive) {
		return nil, errors.New("no package archive")
	}
	req.Package, req.Archive = "", nil
	return &api.Result{Release: req.Name, Revision: 2}, r.rec("Upgrade", req)
}
func (r *recorder) Rollback(_ context.Context, req api.RollbackRequest, _ func(api.Event)) (*api.Result, error) {
	return &api.Result{Release: req.Name, Revision: 3}, r.rec("Rollback", req)
}
func (r *recorder) Uninstall(_ context.Context, req api.UninstallRequest) (*api.Result, error) {
	return &api.Result{Release: req.Name}, r.rec("Uninstall", req)
}
func (r *recorder) List(context.Context) ([]api.Release, error) {
	return []api.Release{{Name: "shop"}}, r.rec("List", nil)
}
func (r *recorder) History(_ context.Context, req api.ReleaseRequest) ([]api.Revision, error) {
	return []api.Revision{{Number: 1}}, r.rec("History", req)
}
func (r *recorder) Values(_ context.Context, req api.ValuesRequest) (map[string]any, error) {
	return map[string]any{"a": "b"}, r.rec("Values", req)
}
func (r *recorder) Notes(_ context.Context, req api.RevisionRequest) (string, error) {
	return "notes", r.rec("Notes", req)
}
func (r *recorder) Manifest(_ context.Context, req api.RevisionRequest) ([]resource.Resource, error) {
	res, err := resource.Decode([]byte("apiVersion: karga.io/v1alpha1\nkind: Network\nmetadata: {name: net}\n"))
	return []resource.Resource{res}, errors.Join(err, r.rec("Manifest", req))
}
func (r *recorder) Status(_ context.Context, req api.ReleaseRequest) (*api.StatusReport, error) {
	return &api.StatusReport{Release: api.Release{Name: req.Name}}, r.rec("Status", req)
}
func (r *recorder) Diff(_ context.Context, req api.DiffRequest) (*api.RevisionDiff, error) {
	return &api.RevisionDiff{Release: req.Name, From: req.From}, r.rec("Diff", req)
}
func (r *recorder) Resources(_ context.Context, req api.ReleaseRequest) ([]api.AppliedResource, error) {
	return []api.AppliedResource{{Kind: "Network", Name: "net"}}, r.rec("Resources", req)
}
func (r *recorder) Events(_ context.Context, req api.EventsRequest) ([]api.Operation, error) {
	return []api.Operation{{ID: 7}}, r.rec("Events", req)
}
func (r *recorder) WatchEvents(_ context.Context, req api.EventsRequest, send func(api.Operation) error) error {
	if err := send(api.Operation{ID: 7}); err != nil {
		return err
	}
	return r.rec("WatchEvents", req)
}
func (r *recorder) Logs(_ context.Context, req api.LogsRequest, w io.Writer) error {
	_, _ = io.WriteString(w, "log line\n")
	return r.rec("Logs", req)
}
func (r *recorder) Exec(_ context.Context, req api.ExecRequest) (int, error) {
	_, _ = io.WriteString(req.Stdout, "out")
	return 3, r.rec("Exec", api.ExecRequest{Release: req.Release, Workload: req.Workload, ExecOptions: api.ExecOptions{Cmd: req.Cmd}})
}
func (r *recorder) BackupVolume(_ context.Context, req api.VolumeBackupRequest, w io.Writer) (*api.VolumeResult, error) {
	_, _ = io.WriteString(w, "backup")
	return &api.VolumeResult{Release: req.Release, Volume: req.Volume, Stopped: []string{"db"}, Downtime: api.Duration(2 * time.Second)}, r.rec("BackupVolume", req)
}
func (r *recorder) RestoreVolume(_ context.Context, req api.VolumeRestoreRequest, in io.Reader, progress func(api.Event)) (*api.VolumeResult, error) {
	data, _ := io.ReadAll(in)
	if string(data) != "backup" {
		return nil, fmt.Errorf("restored %q", data)
	}
	progress(api.Event{Kind: "Volume", Name: req.Volume, Phase: "stop", Detail: "stopping db"})
	return &api.VolumeResult{Release: req.Release, Volume: req.Volume, RestorePoint: "/var/lib/karga/restore-points/shop/data.tar.gz"}, r.rec("RestoreVolume", req)
}
func (r *recorder) UndoRestoreVolume(_ context.Context, req api.VolumeUndoRestoreRequest, progress func(api.Event)) (*api.VolumeResult, error) {
	progress(api.Event{Kind: "Volume", Name: req.Volume, Phase: "stop", Detail: "stopping db"})
	return &api.VolumeResult{Release: req.Release, Volume: req.Volume, Stopped: []string{"db"}}, r.rec("UndoRestoreVolume", req)
}
func (r *recorder) Reconcile(_ context.Context, req api.ReconcileRequest) (*api.ReconcileResult, error) {
	return &api.ReconcileResult{Release: req.Name}, r.rec("Reconcile", req)
}
func (r *recorder) Pause(_ context.Context, req api.ReleaseRequest) error { return r.rec("Pause", req) }
func (r *recorder) Resume(_ context.Context, req api.ReleaseRequest) error {
	return r.rec("Resume", req)
}
func (r *recorder) ListGatewayRoutes(context.Context) ([]api.Exposed, error) {
	return []api.Exposed{{Release: "shop"}}, r.rec("ListGatewayRoutes", nil)
}
func (r *recorder) GetGatewayHealth(context.Context) (api.GatewayState, error) {
	return api.GatewayState{Container: "running"}, r.rec("GetGatewayHealth", nil)
}
func (r *recorder) GetGatewaySettings(context.Context) (api.GatewaySettings, error) {
	return api.GatewaySettings{Config: api.GatewayConfig{AccessLog: true}, Users: map[string][]string{"web": {"shop"}}}, r.rec("GetGatewaySettings", nil)
}
func (r *recorder) DiffGateway(_ context.Context, doc api.GatewayDocument) (api.GatewayPlan, error) {
	return api.GatewayPlan{Changes: []api.GatewayChange{{Kind: "listener", Name: "web", Action: "change", Fields: []string{"timeout: - -> 30s"}}}},
		r.rec("DiffGateway", doc)
}

func (r *recorder) ApplyGateway(_ context.Context, req api.GatewayApplyRequest) (api.GatewayRevision, error) {
	return api.GatewayRevision{Revision: 2, Source: req.Source}, r.rec("ApplyGateway", req)
}

func (r *recorder) GetGateway(_ context.Context, req api.GatewayGetRequest) (api.GatewayDocument, error) {
	return api.GatewayDocument{Content: []byte("kind: Gateway\n")}, r.rec("GetGateway", req)
}

func (r *recorder) ListGatewayHistory(context.Context) ([]api.GatewayRevision, error) {
	return []api.GatewayRevision{{Revision: 1, Source: "apply"}}, r.rec("ListGatewayHistory", nil)
}

var _ api.Backend = (*recorder)(nil)

// gzipped reports whether b starts as a gzip stream does: the package the client packed.
func gzipped(b []byte) bool { return len(b) > 2 && b[0] == 0x1f && b[1] == 0x8b }

const demoPkg = "../../packages/testdata/demo"

// Every operation reaches the backend with its request, and its answer reaches the caller.
func TestEveryEndpointRoundTrips(t *testing.T) {
	b := &recorder{}
	c := api.NewClient(serve(t, b))
	ctx := context.Background()
	var out bytes.Buffer
	cases := []struct {
		name string
		call func() (any, error)
		want any // the request the backend got
	}{
		{"Install", func() (any, error) {
			var events []api.Event
			res, err := c.Install(ctx, api.InstallRequest{Name: "shop", Package: demoPkg, Values: api.ValuesInput{Sets: []api.Set{{Expr: "a=b"}}}}, func(e api.Event) { events = append(events, e) })
			if len(events) != 1 {
				return nil, fmt.Errorf("events %v", events)
			}
			return res.Revision, err
		}, api.InstallRequest{Name: "shop", Values: api.ValuesInput{Sets: []api.Set{{Expr: "a=b"}}}}},
		{"Upgrade", func() (any, error) {
			res, err := c.Upgrade(ctx, api.UpgradeRequest{Name: "shop", Package: demoPkg, Strategy: "replace"}, nil)
			return res.Revision, err
		}, api.UpgradeRequest{Name: "shop", Strategy: "replace"}},
		{"Rollback", func() (any, error) {
			res, err := c.Rollback(ctx, api.RollbackRequest{Name: "shop", Revision: 1}, nil)
			return res.Revision, err
		}, api.RollbackRequest{Name: "shop", Revision: 1}},
		{"Uninstall", func() (any, error) {
			return c.Uninstall(ctx, api.UninstallRequest{Name: "shop", KeepHistory: true, Confirmed: true})
		},
			api.UninstallRequest{Name: "shop", KeepHistory: true, Confirmed: true}},
		{"List", func() (any, error) { return c.List(ctx) }, nil},
		{"History", func() (any, error) { return c.History(ctx, api.ReleaseRequest{Name: "shop"}) }, api.ReleaseRequest{Name: "shop"}},
		{"Values", func() (any, error) { return c.Values(ctx, api.ValuesRequest{Name: "shop", Revision: 2, All: true}) },
			api.ValuesRequest{Name: "shop", Revision: 2, All: true}},
		{"Notes", func() (any, error) { return c.Notes(ctx, api.RevisionRequest{Name: "shop", Revision: 2}) }, api.RevisionRequest{Name: "shop", Revision: 2}},
		{"Manifest", func() (any, error) {
			rs, err := c.Manifest(ctx, api.RevisionRequest{Name: "shop"})
			if err == nil && (len(rs) != 1 || rs[0].Kind != "Network") {
				return nil, fmt.Errorf("manifest %+v", rs)
			}
			return len(rs), err
		}, api.RevisionRequest{Name: "shop"}},
		{"Status", func() (any, error) { return c.Status(ctx, api.ReleaseRequest{Name: "shop"}) }, api.ReleaseRequest{Name: "shop"}},
		{"Diff", func() (any, error) { return c.Diff(ctx, api.DiffRequest{Name: "shop", From: 1, To: 2}) }, api.DiffRequest{Name: "shop", From: 1, To: 2}},
		{"Resources", func() (any, error) { return c.Resources(ctx, api.ReleaseRequest{Name: "shop"}) }, api.ReleaseRequest{Name: "shop"}},
		{"Events", func() (any, error) { return c.Events(ctx, api.EventsRequest{AfterID: 3, Limit: 5}) }, api.EventsRequest{AfterID: 3, Limit: 5}},
		{"WatchEvents", func() (any, error) {
			var got []int64
			err := c.WatchEvents(ctx, api.EventsRequest{Name: "shop", Limit: 5}, func(op api.Operation) error { got = append(got, op.ID); return nil })
			if errors.Is(err, api.ErrDisconnected) { // the recorder ends the stream after one
				err = nil
			}
			if err == nil && (len(got) != 1 || got[0] != 7) {
				return nil, fmt.Errorf("watched %v", got)
			}
			return got, err
		}, api.EventsRequest{Name: "shop", Limit: 5}},
		{"Logs", func() (any, error) {
			out.Reset()
			err := c.Logs(ctx, api.LogsRequest{Release: "shop", Workloads: []string{"web"}, Tail: 10}, &out)
			return out.String(), err
		}, api.LogsRequest{Release: "shop", Workloads: []string{"web"}, Tail: 10}},
		{"Exec", func() (any, error) {
			out.Reset()
			code, err := c.Exec(ctx, api.ExecRequest{Release: "shop", Workload: "web", ExecOptions: api.ExecOptions{Cmd: []string{"ls"}, Stdout: &out}})
			if err == nil && out.String() != "out" {
				return nil, fmt.Errorf("stdout %q", out.String())
			}
			return code, err
		}, api.ExecRequest{Release: "shop", Workload: "web", ExecOptions: api.ExecOptions{Cmd: []string{"ls"}}}},
		{"BackupVolume", func() (any, error) {
			out.Reset()
			res, err := c.BackupVolume(ctx, api.VolumeBackupRequest{Release: "shop", Volume: "data", Live: true}, &out)
			if err == nil && (res == nil || res.Downtime != api.Duration(2*time.Second) || len(res.Stopped) != 1) {
				return nil, fmt.Errorf("result %+v", res)
			}
			return out.String(), err
		}, api.VolumeBackupRequest{Release: "shop", Volume: "data", Live: true}},
		{"RestoreVolume", func() (any, error) {
			var events []api.Event
			req := api.VolumeRestoreRequest{Release: "shop", Volume: "data", Force: true, Merge: true, NoRestorePoint: true, Name: "data.tar.gz", Confirmed: true}
			res, err := c.RestoreVolume(ctx, req, strings.NewReader("backup"), func(e api.Event) { events = append(events, e) })
			if err == nil && (len(events) != 1 || res == nil || res.RestorePoint == "") {
				return nil, fmt.Errorf("events %v result %+v", events, res)
			}
			return nil, err
		}, api.VolumeRestoreRequest{Release: "shop", Volume: "data", Force: true, Merge: true, NoRestorePoint: true, Name: "data.tar.gz", Confirmed: true}},
		{"UndoRestoreVolume", func() (any, error) {
			var events []api.Event
			res, err := c.UndoRestoreVolume(ctx, api.VolumeUndoRestoreRequest{Release: "shop", Volume: "data", Confirmed: true}, func(e api.Event) { events = append(events, e) })
			if err == nil && (len(events) != 1 || res == nil || len(res.Stopped) != 1) {
				return nil, fmt.Errorf("events %v result %+v", events, res)
			}
			return nil, err
		}, api.VolumeUndoRestoreRequest{Release: "shop", Volume: "data", Confirmed: true}},
		{"Reconcile", func() (any, error) { return c.Reconcile(ctx, api.ReconcileRequest{Name: "shop", Force: true}) }, api.ReconcileRequest{Name: "shop", Force: true}},
		{"Pause", func() (any, error) { return nil, c.Pause(ctx, api.ReleaseRequest{Name: "shop"}) }, api.ReleaseRequest{Name: "shop"}},
		{"Resume", func() (any, error) { return nil, c.Resume(ctx, api.ReleaseRequest{Name: "shop"}) }, api.ReleaseRequest{Name: "shop"}},
		{"ListGatewayRoutes", func() (any, error) { return c.ListGatewayRoutes(ctx) }, nil},
		{"GetGatewayHealth", func() (any, error) { return c.GetGatewayHealth(ctx) }, nil},
		{"DiffGateway", func() (any, error) {
			p, err := c.DiffGateway(ctx, api.GatewayDocument{Content: []byte("x")})
			if err == nil && (len(p.Changes) != 1 || p.Changes[0].Fields[0] != "timeout: - -> 30s") {
				return nil, fmt.Errorf("plan %+v", p)
			}
			return p, err
		}, api.GatewayDocument{Content: []byte("x")}},
		{"ApplyGateway", func() (any, error) {
			rev, err := c.ApplyGateway(ctx, api.GatewayApplyRequest{GatewayDocument: api.GatewayDocument{Content: []byte("x")}, Source: "rollback 1", Confirmed: true})
			if err == nil && (rev.Revision != 2 || rev.Source != "rollback 1") {
				return nil, fmt.Errorf("revision %+v", rev)
			}
			return rev, err
		}, api.GatewayApplyRequest{GatewayDocument: api.GatewayDocument{Content: []byte("x")}, Source: "rollback 1", Confirmed: true}},
		{"GetGateway", func() (any, error) {
			d, err := c.GetGateway(ctx, api.GatewayGetRequest{Revision: 1})
			if err == nil && string(d.Content) != "kind: Gateway\n" {
				return nil, fmt.Errorf("document %q", d.Content)
			}
			return d, err
		}, api.GatewayGetRequest{Revision: 1}},
		{"ListGatewayHistory", func() (any, error) { return c.ListGatewayHistory(ctx) }, nil},
		{"GetGatewaySettings", func() (any, error) {
			gs, err := c.GetGatewaySettings(ctx)
			s, users := gs.Config, gs.Users
			if err == nil && (!s.AccessLog || len(users["web"]) != 1) {
				return nil, fmt.Errorf("settings %+v %v", s, users)
			}
			return s, err
		}, nil},
	}
	if n := reflect.TypeFor[api.Backend]().NumMethod(); n != len(cases) {
		t.Fatalf("%d cases for %d api.Backend methods", len(cases), n)
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b.calls, b.got, b.err = nil, nil, nil
			if _, err := tc.call(); err != nil {
				t.Fatal(err)
			}
			if len(b.calls) != 1 || b.calls[0] != tc.name {
				t.Fatalf("calls %v", b.calls)
			}
			if !reflect.DeepEqual(b.got, tc.want) {
				t.Fatalf("backend got %#v, want %#v", b.got, tc.want)
			}
			// The backend's error reaches the caller with its kind and reason, unary, streamed
			// (NDJSON, trailers) or framed (exec) alike.
			b.err = api.WithReason(fmt.Errorf("shop: %w", api.ErrConflict), api.ReasonLocked)
			_, err := tc.call()
			var e *api.Error
			if !errors.Is(err, api.ErrConflict) || api.ReasonOf(err) != api.ReasonLocked || !errors.As(err, &e) || e.Code != "conflict" {
				t.Fatalf("error kind or reason lost: %#v", err)
			}
		})
	}
}

// A request that names nothing valid is refused before it reaches the backend.
func TestInvalidRequestsNeverReachTheBackend(t *testing.T) {
	b := &recorder{}
	c := api.NewClient(serve(t, b))
	ctx := context.Background()
	for name, call := range map[string]func() error{
		"path in a name": func() error { _, err := c.Status(ctx, api.ReleaseRequest{Name: "../x"}); return err },
		"empty name":     func() error { _, err := c.History(ctx, api.ReleaseRequest{}); return err },
		"karga's names":  func() error { _, err := c.Uninstall(ctx, api.UninstallRequest{Name: "karga-gateway"}); return err },
		"uppercase": func() error {
			_, err := c.Install(ctx, api.InstallRequest{Name: "Shop", Package: demoPkg}, nil)
			return err
		},
		"negative revision": func() error {
			_, err := c.Rollback(ctx, api.RollbackRequest{Name: "shop", Revision: -1}, nil)
			return err
		},
		"diff from 0":     func() error { _, err := c.Diff(ctx, api.DiffRequest{Name: "shop"}); return err },
		"logs of nothing": func() error { return c.Logs(ctx, api.LogsRequest{}, io.Discard) },
		"bad workload": func() error {
			return c.Logs(ctx, api.LogsRequest{Release: "shop", Workloads: []string{"a/b"}}, io.Discard)
		},
		"bad volume": func() error {
			_, err := c.BackupVolume(ctx, api.VolumeBackupRequest{Release: "shop", Volume: "../etc"}, io.Discard)
			return err
		},
		"restore bad name": func() error {
			_, err := c.RestoreVolume(ctx, api.VolumeRestoreRequest{Release: "x/y", Volume: "data"}, strings.NewReader("backup"), nil)
			return err
		},
		"undo bad volume": func() error {
			_, err := c.UndoRestoreVolume(ctx, api.VolumeUndoRestoreRequest{Release: "shop", Volume: "../etc", Confirmed: true}, nil)
			return err
		},
		"exec nothing": func() error {
			_, err := c.Exec(ctx, api.ExecRequest{Release: "shop", Workload: "web"})
			return err
		},
		"export revision": func() error { _, err := c.GetGateway(ctx, api.GatewayGetRequest{Revision: -1}); return err },
		"strategy": func() error {
			_, err := c.Upgrade(ctx, api.UpgradeRequest{Name: "shop", Package: demoPkg, Strategy: "blue-green"}, nil)
			return err
		},
		// What cannot be changed back needs the user's agreement, whichever client sends it.
		"unconfirmed uninstall": func() error { _, err := c.Uninstall(ctx, api.UninstallRequest{Name: "shop"}); return err },
		"unconfirmed volume deletion": func() error {
			_, err := c.Upgrade(ctx, api.UpgradeRequest{CommonOptions: api.CommonOptions{DeleteVolumes: true}, Name: "shop", Package: demoPkg}, nil)
			return err
		},
		"unconfirmed restore": func() error {
			_, err := c.RestoreVolume(ctx, api.VolumeRestoreRequest{Release: "shop", Volume: "data"}, strings.NewReader("backup"), nil)
			return err
		},
		"unconfirmed undo": func() error {
			_, err := c.UndoRestoreVolume(ctx, api.VolumeUndoRestoreRequest{Release: "shop", Volume: "data"}, nil)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			if err := call(); !errors.Is(err, api.ErrInvalid) {
				t.Fatalf("want api.ErrInvalid, got %v", err)
			}
		})
	}
	if len(b.calls) != 0 {
		t.Fatalf("the backend got %v", b.calls)
	}
}

// required are the request fields every request carries; every other field is omitempty, so a
// newer client that leaves a new field at its zero value still talks to an older server of the
// same Major.
var required = map[string]bool{"name": true, "release": true, "workload": true, "volume": true, "from": true, "cmd": true,
	"values": true, "port": true, "protocol": true, "expr": true}

func TestOptionalRequestFieldsAreOmitted(t *testing.T) {
	for _, v := range []any{api.InstallRequest{}, api.UpgradeRequest{}, api.RollbackRequest{}, api.UninstallRequest{}, api.ReleaseRequest{}, api.RevisionRequest{},
		api.ValuesRequest{}, api.DiffRequest{}, api.ReconcileRequest{}, api.EventsRequest{}, api.LogsRequest{}, api.VolumeBackupRequest{}, api.VolumeRestoreRequest{}, api.VolumeUndoRestoreRequest{},
		api.CommonOptions{}, api.ValuesInput{}, api.Set{}, wire.ExecRequest{}} {
		typ := reflect.TypeOf(v)
		for f := range typ.Fields() {
			tag, ok := f.Tag.Lookup("json")
			if !ok || tag == "-" || f.Anonymous {
				continue
			}
			name, opts, _ := strings.Cut(tag, ",")
			if !required[name] && !strings.Contains(opts, "omitempty") && !strings.Contains(opts, "omitzero") {
				t.Errorf("%s.%s: optional request fields must be omitempty", typ.Name(), f.Name)
			}
		}
	}
}

// Error messages never carry a secret the server's redactor knows, streamed or not.
func TestErrorsAreRedacted(t *testing.T) {
	b := &recorder{err: errors.New("db password hunter2 refused")}
	c := api.NewClient(testsock.Serve(t, New(b, "dev", Options{Redact: func(s string) string { return strings.ReplaceAll(s, "hunter2", "<redacted>") }})))
	ctx := context.Background()
	for name, call := range map[string]func() error{
		"json":   func() error { _, err := c.Status(ctx, api.ReleaseRequest{Name: "shop"}); return err },
		"deploy": func() error { _, err := c.Rollback(ctx, api.RollbackRequest{Name: "shop"}, nil); return err },
		"stream": func() error { return c.Logs(ctx, api.LogsRequest{Release: "shop"}, io.Discard) },
		"exec": func() error {
			_, err := c.Exec(ctx, api.ExecRequest{Release: "shop", Workload: "web", ExecOptions: api.ExecOptions{Cmd: []string{"ls"}}})
			return err
		},
	} {
		if err := call(); err == nil || strings.Contains(err.Error(), "hunter2") || !strings.Contains(err.Error(), "<redacted>") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Only what cannot be changed back has a risk: a dry run and an upgrade that keeps volumes need
// no agreement.
func TestRiskFreeRequests(t *testing.T) {
	for name, r := range map[string]interface{ Risk() string }{
		"dry-run uninstall": api.UninstallRequest{Name: "shop", DryRun: true},
		"upgrade":           api.UpgradeRequest{Name: "shop"},
		"dry-run deletion":  api.RollbackRequest{CommonOptions: api.CommonOptions{DryRun: true, DeleteVolumes: true}, Name: "shop"},
	} {
		if risk := r.Risk(); risk != "" {
			t.Errorf("%s: %q", name, risk)
		}
	}
}
