package api

import (
	"errors"
	"net/http"
)

// Errors the server reports by kind. Wrap them so errors.Is finds them on both sides of the socket:
// the server sends the kind with the message and the client returns an error that wraps it.
var (
	ErrNotFound     = errors.New("not found")
	ErrConflict     = errors.New("conflict")
	ErrInvalid      = errors.New("invalid request")
	ErrIncompatible = errors.New("incompatible API version")
	// ErrNotReady is returned when an operation did its work but the workloads it started again did
	// not get ready: a volume backup's file is complete, a restore's files are in place.
	ErrNotReady = errors.New("not ready")
	// ErrUnavailable is returned when karga-server cannot reach its container runtime (Docker).
	ErrUnavailable = errors.New("runtime unavailable")
	// ErrPermission is returned when the runtime refused karga-server (the Docker socket's
	// permissions, a rootless daemon).
	ErrPermission = errors.New("permission denied")
)

// Reason says more of an error of kind ErrConflict or ErrInvalid: what a client may do about it.
type Reason string

// Reasons.
const (
	// ReasonLocked: another operation works on the release; wait for it (karga events).
	ReasonLocked Reason = "locked"
	// ReasonInterrupted: an operation an earlier karga-server left waits to be resumed; --force
	// takes it over.
	ReasonInterrupted Reason = "interrupted"
	// ReasonExists: the release exists already (install); upgrade it or pick another name.
	ReasonExists Reason = "exists"
	// ReasonPortInUse: a host port the release needs is taken.
	ReasonPortInUse Reason = "port-in-use"
	// ReasonNeedsConfirmation: the request has a risk its user did not agree to (Confirmed).
	ReasonNeedsConfirmation Reason = "needs-confirmation"
)

// Error is an error karga-server reported. errors.Is finds its Kind (ErrNotFound, ErrConflict, ...;
// nil for a code this client does not know, kept in Code); errors.As gives the Reason.
type Error struct {
	Kind    error
	Code    string
	Reason  Reason
	Message string
}

func (e *Error) Error() string { return e.Message }

// Unwrap returns the error's kind.
func (e *Error) Unwrap() error { return e.Kind }

// ReasonOf returns the reason of err (WithReason, or an Error the server reported), "" if none.
func ReasonOf(err error) Reason {
	var e *Error
	if errors.As(err, &e) {
		return e.Reason
	}
	var r reasoned
	if errors.As(err, &r) {
		return r.reason
	}
	return ""
}

// WithReason marks err, on the server's side, with the reason the client is told.
func WithReason(err error, r Reason) error { return reasoned{err, r} }

type reasoned struct {
	error
	reason Reason
}

func (r reasoned) Unwrap() error { return r.error }

// Errors of the client itself.
var (
	// ErrNotRunning is returned when nothing listens on the socket.
	ErrNotRunning = errors.New("karga-server is not running")
	// ErrDetached is returned when the caller stopped waiting for an operation the server had
	// already received: it goes on in karga-server, and its events show how it ends.
	ErrDetached = errors.New("stopped waiting; the operation goes on in karga-server")
	// ErrDisconnected is returned when the server went away during an operation; karga-server
	// finishes it when it runs again.
	ErrDisconnected = errors.New("karga-server closed the connection before the operation ended")
)

var kinds = []struct {
	err    error
	code   string
	status int
}{
	{ErrNotFound, "not_found", http.StatusNotFound},
	{ErrConflict, "conflict", http.StatusConflict},
	{ErrInvalid, "invalid", http.StatusBadRequest},
	{ErrIncompatible, "incompatible", http.StatusBadRequest},
	{ErrNotReady, "not_ready", http.StatusServiceUnavailable},
	{ErrUnavailable, "unavailable", http.StatusServiceUnavailable},
	{ErrPermission, "permission", http.StatusForbidden},
}

// KindCode returns the wire code and HTTP status of err's kind ("internal", 500 when it has no
// known kind): what a server sends for err.
func KindCode(err error) (string, int) {
	for _, k := range kinds {
		if errors.Is(err, k.err) {
			return k.code, k.status
		}
	}
	return "internal", http.StatusInternalServerError
}

// remote is the error the server reported as msg, code and reason.
func remote(msg, code string, reason Reason) error {
	e := &Error{Code: code, Reason: reason, Message: msg}
	for _, k := range kinds {
		if k.code == code {
			e.Kind = k.err
		}
	}
	return e
}
