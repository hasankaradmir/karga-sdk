package server

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hasankaradmir/karga-sdk/api"
	"github.com/hasankaradmir/karga-sdk/internal/testsock"
)

// lagging answers every call after a pause.
type lagging struct {
	recorder
	ua chan string
}

func (l *lagging) List(context.Context) ([]api.Release, error) {
	time.Sleep(200 * time.Millisecond)
	return nil, nil
}

func (l *lagging) Uninstall(_ context.Context, req api.UninstallRequest) (*api.Result, error) {
	time.Sleep(200 * time.Millisecond)
	return &api.Result{Release: req.Name}, nil
}

// WithTimeout bounds a read, not a change; the User-Agent reaches the server.
func TestClientOptionsAgainstAServer(t *testing.T) {
	b := &lagging{ua: make(chan string, 4)}
	h := New(b, "dev", Options{})
	sock := testsock.Serve(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b.ua <- r.UserAgent()
		h.ServeHTTP(w, r)
	}))
	c := api.NewClient(sock, api.WithTimeout(50*time.Millisecond), api.WithUserAgent("karga/test"))
	if _, err := c.List(context.Background()); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("a slow list: %v", err)
	}
	if ua := <-b.ua; ua != "karga/test" {
		t.Fatalf("user agent %q", ua)
	}
	if _, err := c.Uninstall(context.Background(), api.UninstallRequest{Name: "shop", Confirmed: true}); err != nil {
		t.Fatalf("a slow uninstall: %v", err)
	}
}

// A package archive travels as the multipart request's second part; one past MaxRequest is refused
// before it reaches the backend.
func TestPackagePartIsBounded(t *testing.T) {
	b := &recorder{}
	sock := testsock.Serve(t, New(b, "dev", Options{MaxRequest: 64}))
	_, err := api.NewClient(sock).Install(context.Background(), api.InstallRequest{Name: "shop", Package: demoPkg}, nil)
	if !errors.Is(err, api.ErrInvalid) || !strings.Contains(err.Error(), "package larger than 64 bytes") || len(b.calls) != 0 {
		t.Fatalf("got %v, calls %v", err, b.calls)
	}
}

// A package is read in memory: a deploy needs no temporary directory (a full disk does not stop it).
func TestPackageNeedsNoTempDir(t *testing.T) {
	b := &recorder{}
	sock := testsock.Serve(t, New(b, "dev", Options{TempDir: filepath.Join(t.TempDir(), "missing")}))
	if _, err := api.NewClient(sock).Install(context.Background(), api.InstallRequest{Name: "shop", Package: demoPkg}, nil); err != nil {
		t.Fatal(err)
	}
}
