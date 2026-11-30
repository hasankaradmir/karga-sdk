// Package api carries karga's release operations between the karga CLI and karga-server over HTTP
// on a local unix socket. The server owns the state and the runtime; the CLI holds none of it.
package api

import (
	"context"
	"io"
	"strconv"
	"strings"

	"github.com/hasankaradmir/karga-sdk/internal/wire"
	"github.com/hasankaradmir/karga-sdk/resource"
)

// Backend is what the CLI asks of karga-server: the server implements it, Client calls it over the
// socket. It is the sum of the smaller interfaces below; code that needs only some of it takes the
// one it uses. progress, if not nil, receives what a deployment is doing as it happens.
type Backend interface {
	Deployer
	Reader
	Streamer
	Reconciler
	GatewayAdmin
}

// Deployer changes what a release runs.
type Deployer interface {
	Install(ctx context.Context, req InstallRequest, progress func(Event)) (*Result, error)
	Upgrade(ctx context.Context, req UpgradeRequest, progress func(Event)) (*Result, error)
	Rollback(ctx context.Context, req RollbackRequest, progress func(Event)) (*Result, error)
	Uninstall(ctx context.Context, req UninstallRequest) (*Result, error)
}

// Reader answers questions about releases and changes nothing.
type Reader interface {
	List(ctx context.Context) ([]Release, error)
	History(ctx context.Context, req ReleaseRequest) ([]Revision, error)
	Values(ctx context.Context, req ValuesRequest) (map[string]any, error)
	Notes(ctx context.Context, req RevisionRequest) (string, error)
	Manifest(ctx context.Context, req RevisionRequest) ([]resource.Resource, error)
	Status(ctx context.Context, req ReleaseRequest) (*StatusReport, error)
	Diff(ctx context.Context, req DiffRequest) (*RevisionDiff, error)
	Resources(ctx context.Context, req ReleaseRequest) ([]AppliedResource, error)
	Events(ctx context.Context, req EventsRequest) ([]Operation, error)
	// WatchEvents sends the newest req.Limit operations, oldest first, then each one that begins
	// and, once more, each one sent running when it ends, until ctx ends (nil) or send fails.
	// PollEvents implements it on Events.
	WatchEvents(ctx context.Context, req EventsRequest, send func(Operation) error) error
}

// Streamer moves data in and out of a release's containers.
type Streamer interface {
	Logs(ctx context.Context, req LogsRequest, w io.Writer) error
	Exec(ctx context.Context, req ExecRequest) (int, error)
	BackupVolume(ctx context.Context, req VolumeBackupRequest, w io.Writer) (*VolumeResult, error)
	RestoreVolume(ctx context.Context, req VolumeRestoreRequest, r io.Reader, progress func(Event)) (*VolumeResult, error)
	UndoRestoreVolume(ctx context.Context, req VolumeUndoRestoreRequest, progress func(Event)) (*VolumeResult, error)
}

// Reconciler controls the repairs of a release.
type Reconciler interface {
	Reconcile(ctx context.Context, req ReconcileRequest) (*ReconcileResult, error)
	Pause(ctx context.Context, req ReleaseRequest) error
	Resume(ctx context.Context, req ReleaseRequest) error
}

// GatewayAdmin reads the host gateway and changes its settings, as documents only.
type GatewayAdmin interface {
	ListGatewayRoutes(ctx context.Context) ([]Exposed, error)
	GetGatewayHealth(ctx context.Context) (GatewayState, error)
	GetGatewaySettings(ctx context.Context) (GatewaySettings, error)
	// DiffGateway compares a gateway document (kind Gateway) with the settings the gateway runs
	// on; it changes nothing. ApplyGateway applies one as a new revision, or keeps the current
	// revision when anything fails. GetGateway returns a revision as a document (0: the
	// current one); ListGatewayHistory lists the revisions kept, oldest first.
	DiffGateway(ctx context.Context, doc GatewayDocument) (GatewayPlan, error)
	ApplyGateway(ctx context.Context, req GatewayApplyRequest) (GatewayRevision, error)
	GetGateway(ctx context.Context, req GatewayGetRequest) (GatewayDocument, error)
	ListGatewayHistory(ctx context.Context) ([]GatewayRevision, error)
}

// Remote is a Backend reached over the socket: it also knows the server's version.
type Remote interface {
	Backend
	Version(ctx context.Context) (ServerVersion, error)
}

// DefaultSocket is where karga-server listens unless --socket or KARGA_SOCKET say otherwise.
const DefaultSocket = "/run/karga/karga.sock"

// deployLine is the client's view of a deploy response's lines.
type deployLine = wire.DeployLine[Event, Result, VolumeResult]

// The API version is Major.Minor. A karga CLI and a karga-server work together when their Major is
// the same, whatever their release versions. A minor version only adds: new endpoints, and new
// request fields whose zero value keeps the old behaviour. A newer client still works with an older
// server of the same Major; what the server lacks fails with a message to upgrade it.
const (
	Major = 6
	Minor = 0
)

// Version is the API version this package speaks: Major.Minor.
const Version = "6.0"

// ServerVersion is what karga-server reports about itself.
type ServerVersion struct {
	Version string `json:"version"`
	// API is the server's API version, Major.Minor.
	API string `json:"api"`
}

// Compatible reports whether a client speaking API version client works with this server.
func Compatible(client string) bool {
	major, _, _ := strings.Cut(client, ".")
	return major == strconv.Itoa(Major)
}
