package server

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/hasankaradmir/karga-sdk/api"
	"github.com/hasankaradmir/karga-sdk/internal/testsock"
)

// Every kind crosses the socket; a reason the backend did not set comes from Classify.
func TestErrorKindsAndReasons(t *testing.T) {
	b := &recorder{}
	sock := testsock.Serve(t, New(b, "dev", Options{Classify: func(err error) error {
		if errors.Is(err, errBusy) {
			return api.WithReason(api.ErrConflict, api.ReasonInterrupted)
		}
		return nil
	}}))
	c := api.NewClient(sock)
	for _, kind := range []error{api.ErrNotFound, api.ErrConflict, api.ErrInvalid, api.ErrNotReady, api.ErrUnavailable, api.ErrPermission} {
		b.err = fmt.Errorf("shop: %w", kind)
		if _, err := c.List(context.Background()); !errors.Is(err, kind) || api.ReasonOf(err) != "" {
			t.Fatalf("%v: got %v (reason %q)", kind, err, api.ReasonOf(err))
		}
	}
	b.err = fmt.Errorf("shop: %w", errBusy)
	if _, err := c.List(context.Background()); !errors.Is(err, api.ErrConflict) || api.ReasonOf(err) != api.ReasonInterrupted {
		t.Fatalf("classified: %v (reason %q)", err, api.ReasonOf(err))
	}
	b.err = errors.New("boom")
	var e *api.Error
	if _, err := c.List(context.Background()); !errors.As(err, &e) || e.Code != "internal" || e.Kind != nil {
		t.Fatalf("internal: %#v", err)
	}
}

var errBusy = errors.New("busy")

// A request with a risk its user did not agree to says so in its reason.
func TestNeedsConfirmationReason(t *testing.T) {
	c := api.NewClient(serve(t, &recorder{}))
	_, err := c.Uninstall(context.Background(), api.UninstallRequest{Name: "shop", DeleteVolumes: true})
	if !errors.Is(err, api.ErrInvalid) || api.ReasonOf(err) != api.ReasonNeedsConfirmation {
		t.Fatalf("got %v (reason %q)", err, api.ReasonOf(err))
	}
}
