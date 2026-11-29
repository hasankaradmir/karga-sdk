package api

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/hasankaradmir/karga-sdk/internal/testsock"
)

// Every kind crosses the socket; a reason the backend did not set comes from Classify.
func TestErrorKindsAndReasons(t *testing.T) {
	b := &recorder{}
	sock := testsock.Serve(t, NewServer(b, "dev", Options{Classify: func(err error) error {
		if errors.Is(err, errBusy) {
			return WithReason(ErrConflict, ReasonInterrupted)
		}
		return nil
	}}))
	c := NewClient(sock)
	for _, kind := range []error{ErrNotFound, ErrConflict, ErrInvalid, ErrNotReady, ErrUnavailable, ErrPermission} {
		b.err = fmt.Errorf("shop: %w", kind)
		if _, err := c.List(context.Background()); !errors.Is(err, kind) || ReasonOf(err) != "" {
			t.Fatalf("%v: got %v (reason %q)", kind, err, ReasonOf(err))
		}
	}
	b.err = fmt.Errorf("shop: %w", errBusy)
	if _, err := c.List(context.Background()); !errors.Is(err, ErrConflict) || ReasonOf(err) != ReasonInterrupted {
		t.Fatalf("classified: %v (reason %q)", err, ReasonOf(err))
	}
	b.err = errors.New("boom")
	var e *Error
	if _, err := c.List(context.Background()); !errors.As(err, &e) || e.Code != "internal" || e.Kind != nil {
		t.Fatalf("internal: %#v", err)
	}
}

var errBusy = errors.New("busy")

// A code this client does not know (a newer server's) is kept, with no kind.
func TestUnknownErrorCode(t *testing.T) {
	err := remote("teapot", "teapot", "short-and-stout")
	var e *Error
	if !errors.As(err, &e) || e.Kind != nil || e.Code != "teapot" || ReasonOf(err) != "short-and-stout" || err.Error() != "teapot" {
		t.Fatalf("%#v", err)
	}
	for _, k := range []error{ErrNotFound, ErrConflict, ErrInvalid} {
		if errors.Is(err, k) {
			t.Fatalf("an unknown code is %v", k)
		}
	}
}

// A request with a risk its user did not agree to says so in its reason.
func TestNeedsConfirmationReason(t *testing.T) {
	c := NewClient(serve(t, &recorder{}))
	_, err := c.Uninstall(context.Background(), UninstallRequest{Name: "shop", DeleteVolumes: true})
	if !errors.Is(err, ErrInvalid) || ReasonOf(err) != ReasonNeedsConfirmation {
		t.Fatalf("got %v (reason %q)", err, ReasonOf(err))
	}
}
