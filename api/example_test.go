package api_test

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"

	"github.com/hasankaradmir/karga-sdk/api"
	"github.com/hasankaradmir/karga-sdk/api/server"
)

// shop is a Backend with one release; a test of a client would use api/apitest.Serve.
type shop struct{ api.Backend }

func (shop) List(context.Context) ([]api.Release, error) {
	return []api.Release{{Name: "shop", Status: api.ReleaseDeployed, CurrentRevision: 3}}, nil
}

func (shop) Status(_ context.Context, req api.ReleaseRequest) (*api.StatusReport, error) {
	return nil, fmt.Errorf("release %s: %w", req.Name, api.ErrNotFound)
}

func (shop) Uninstall(context.Context, api.UninstallRequest) (*api.Result, error) {
	return nil, api.WithReason(fmt.Errorf("%w: a command works on shop", api.ErrConflict), api.ReasonLocked)
}

// serve serves b on a socket in a new directory.
func serve(b api.Backend) (string, func()) {
	dir, err := os.MkdirTemp("", "karga-example-")
	if err != nil {
		log.Fatal(err)
	}
	sock := filepath.Join(dir, "karga.sock")
	l, err := net.Listen("unix", sock)
	if err != nil {
		log.Fatal(err)
	}
	go func() { _ = http.Serve(l, server.New(b, "dev", server.Options{})) }()
	return sock, func() { _ = l.Close(); _ = os.RemoveAll(dir) }
}

// A client of karga-server: errors keep their kind across the socket.
func ExampleClient() {
	sock, stop := serve(shop{})
	defer stop()
	c := api.NewClient(sock, api.WithUserAgent("example/1"))
	defer func() { _ = c.Close() }()

	rels, err := c.List(context.Background())
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(rels[0].Name, rels[0].Status, rels[0].CurrentRevision)

	_, err = c.Status(context.Background(), api.ReleaseRequest{Name: "cart"})
	fmt.Println(errors.Is(err, api.ErrNotFound))
	// Output:
	// shop deployed 3
	// true
}

// ReasonOf tells what a conflict is about, for the user's next step.
func ExampleReasonOf() {
	sock, stop := serve(shop{})
	defer stop()
	_, err := api.NewClient(sock).Uninstall(context.Background(), api.UninstallRequest{Name: "shop", Confirmed: true})
	var e *api.Error
	fmt.Println(errors.As(err, &e), e.Code, api.ReasonOf(err))
	// Output: true conflict locked
}
