// Package wire holds what the API's client and server both put on the socket and nothing else
// needs: the envelopes of requests and answers, the headers and the exec frames.
package wire

// Header carries the API version Major.Minor of every request.
const Header = "Karga-Api"

// Trailers carry an error that happened after a streamed response started (its message, kind and
// reason), and the JSON result of a streamed operation (a volume backup's).
const (
	TrailerError  = "X-Karga-Error"
	TrailerCode   = "X-Karga-Error-Code"
	TrailerReason = "X-Karga-Error-Reason"
	TrailerResult = "X-Karga-Result"
)

// DeployRequest is the body of a rollback, and the "request" part of an install or upgrade, a
// multipart/form-data request whose "package" part is the package as a .tgz.
type DeployRequest[Req any] struct {
	Request Req `json:"request"`
}

// DeployLine is one line of a deploy response: progress events (E), then the outcome (a result R
// or a volume result V).
type DeployLine[E, R, V any] struct {
	Event  *E     `json:"event,omitempty"`
	Result *R     `json:"result,omitempty"`
	Volume *V     `json:"volume,omitempty"`
	Error  string `json:"error,omitempty"`
	Code   string `json:"code,omitempty"`
	Reason string `json:"reason,omitempty"`
	Done   bool   `json:"done,omitempty"`
}

// EventLine is one line of a WatchEvents response: an operation (O), or the error that ended it.
type EventLine[O any] struct {
	Operation *O     `json:"operation,omitempty"`
	Error     string `json:"error,omitempty"`
	Code      string `json:"code,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

// ExecRequest opens an exec session.
type ExecRequest struct {
	Release  string   `json:"release"`
	Workload string   `json:"workload"`
	Cmd      []string `json:"cmd"`
	TTY      bool     `json:"tty,omitempty"`
	Stdin    bool     `json:"stdin,omitempty"`
	Width    uint     `json:"width,omitempty"`
	Height   uint     `json:"height,omitempty"`
}

// ErrorResponse is the body of a failed request.
type ErrorResponse struct {
	Error  string `json:"error"`
	Code   string `json:"code,omitempty"`
	Reason string `json:"reason,omitempty"`
}
