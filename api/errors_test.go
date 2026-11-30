package api

import (
	"errors"
	"testing"
)

// A code this client does not know (a server built with another karga-sdk) is kept, with no kind.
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
