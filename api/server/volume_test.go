package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/hasankaradmir/karga-sdk/api"
)

// A volume operation that did its work but whose workloads did not get ready again reports
// ErrNotReady with its result: a backup's file is complete, a restore's files are in place.
func TestVolumeNotReadyKeepsTheResult(t *testing.T) {
	b := &recorder{err: fmt.Errorf("workload db keeps restarting: %w", api.ErrNotReady)}
	c := api.NewClient(serve(t, b))
	ctx := context.Background()

	var out bytes.Buffer
	res, err := c.BackupVolume(ctx, api.VolumeBackupRequest{Release: "shop", Volume: "data"}, &out)
	if !errors.Is(err, api.ErrNotReady) || !strings.Contains(err.Error(), "keeps restarting") || out.String() != "backup" || res == nil || len(res.Stopped) != 1 {
		t.Fatalf("backup: %v %q %+v", err, out.String(), res)
	}
	r, err := c.RestoreVolume(ctx, api.VolumeRestoreRequest{Release: "shop", Volume: "data", Confirmed: true}, strings.NewReader("backup"), nil)
	if !errors.Is(err, api.ErrNotReady) || r == nil || r.RestorePoint == "" {
		t.Fatalf("restore: %v %+v", err, r)
	}
}

// A backup the caller stops while it downloads is an error, not a complete file (the CLI then
// removes the file).
func TestBackupStoppedByTheCallerFails(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := api.NewClient(serve(t, cutShort{&recorder{}}))
	res, err := c.BackupVolume(ctx, api.VolumeBackupRequest{Release: "shop", Volume: "data"}, stopOnWrite(cancel))
	if !errors.Is(err, api.ErrDetached) || !errors.Is(err, context.Canceled) || res != nil {
		t.Fatalf("got %v %+v", err, res)
	}
}

// cutShort sends part of a backup, then waits for the client to go away.
type cutShort struct{ *recorder }

func (cutShort) BackupVolume(ctx context.Context, _ api.VolumeBackupRequest, w io.Writer) (*api.VolumeResult, error) {
	_, _ = w.Write([]byte("part"))
	if f, ok := w.(interface{ Flush() }); ok {
		f.Flush()
	}
	<-ctx.Done()
	return &api.VolumeResult{}, nil
}

// stopOnWrite stops the caller when the first bytes arrive.
type stopOnWrite context.CancelFunc

func (s stopOnWrite) Write(p []byte) (int, error) {
	s()
	return len(p), nil
}

func TestVolumeRisks(t *testing.T) {
	for _, tc := range []struct {
		r    interface{ Risk() string }
		want string
	}{
		{api.VolumeRestoreRequest{Release: "shop", Volume: "data", Name: "d.tgz"}, "replaces the files of volume data of shop with d.tgz; its current files are kept as a restore point"},
		{api.VolumeRestoreRequest{Release: "shop", Volume: "data", Merge: true}, "writes the backup over the files of volume data of shop"},
		{api.VolumeRestoreRequest{Release: "shop", Volume: "data", NoRestorePoint: true}, "without a restore point, its current files cannot be brought back"},
		{api.VolumeUndoRestoreRequest{Release: "shop", Volume: "data"}, "puts back the files it had before its last restore"},
	} {
		if risk := tc.r.Risk(); !strings.Contains(risk, tc.want) || !strings.Contains(risk, "stops the workloads") {
			t.Errorf("%+v: %q", tc.r, risk)
		}
	}
}

// A stream karga-server breaks off (it stopped) is ErrDisconnected, not a raw EOF; a request the
// caller stops (Ctrl-C) once sent is ErrDetached: it goes on in karga-server.
func TestTransportErrors(t *testing.T) {
	c := api.NewClient(serve(t, &aborting{&recorder{}}))
	err := c.Logs(context.Background(), api.LogsRequest{Release: "shop"}, io.Discard)
	if !errors.Is(err, api.ErrDisconnected) {
		t.Fatalf("logs: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	if err := c.Pause(ctx, api.ReleaseRequest{Name: "shop"}); !errors.Is(err, api.ErrDetached) {
		t.Fatalf("pause: %v", err)
	}
}

// aborting breaks off a log stream, and holds a pause for a second.
type aborting struct{ *recorder }

func (aborting) Logs(_ context.Context, _ api.LogsRequest, w io.Writer) error {
	_, _ = w.Write([]byte("line\n"))
	if f, ok := w.(interface{ Flush() }); ok {
		f.Flush()
	}
	panic(http.ErrAbortHandler)
}

func (aborting) Pause(context.Context, api.ReleaseRequest) error {
	time.Sleep(time.Second)
	return nil
}

// Values keep their numbers' kinds: a whole number is an int64 (YAML prints 1000000, not 1e+06).
func TestValuesKeepIntegers(t *testing.T) {
	c := api.NewClient(serve(t, numbersBackend{&recorder{}}))
	v, err := c.Values(context.Background(), api.ValuesRequest{Name: "shop"})
	if err != nil {
		t.Fatal(err)
	}
	if v["replicas"] != int64(1000000) || v["ratio"] != 0.5 || v["ids"].([]any)[0] != int64(9007199254740993) {
		t.Fatalf("values: %#v", v)
	}
}

type numbersBackend struct{ *recorder }

func (numbersBackend) Values(context.Context, api.ValuesRequest) (map[string]any, error) {
	return map[string]any{"replicas": 1000000, "ratio": 0.5, "ids": []any{int64(9007199254740993)}}, nil
}
