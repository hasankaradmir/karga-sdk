package api

import (
	"time"

	"github.com/hasankaradmir/karga-sdk/resource"
)

// The views of releases, revisions, operations and plans that travel between the CLI and the
// server. The server keeps its own state model and maps it to these; they change only with the API.

// ReleaseStatus is where a release is in its lifecycle.
type ReleaseStatus string

// Release statuses.
const (
	ReleasePending      ReleaseStatus = "pending"
	ReleaseDeploying    ReleaseStatus = "deploying"
	ReleaseDeployed     ReleaseStatus = "deployed"
	ReleaseUpgrading    ReleaseStatus = "upgrading"
	ReleaseFailed       ReleaseStatus = "failed"
	ReleaseUninstalling ReleaseStatus = "uninstalling"
	ReleaseUninstalled  ReleaseStatus = "uninstalled"
	// ReleaseUnreadable is a release whose state file karga-server cannot read; its status says why.
	ReleaseUnreadable ReleaseStatus = "unreadable"
)

// Release is an installed instance of a package.
type Release struct {
	Name           string `json:"name"`
	PackageName    string `json:"package"`
	PackageVersion string `json:"version"`
	// CurrentRevision is the last successfully deployed revision; 0 if none.
	CurrentRevision int           `json:"revision"`
	Status          ReleaseStatus `json:"status"`
	CreatedAt       time.Time     `json:"createdAt"`
	UpdatedAt       time.Time     `json:"updatedAt"`
	// Paused releases are left alone by the reconciler.
	Paused bool `json:"paused,omitempty"`
}

// RevisionStatus is what became of a revision.
type RevisionStatus string

// Revision statuses.
const (
	RevisionPending  RevisionStatus = "pending"
	RevisionDeployed RevisionStatus = "deployed"
	RevisionFailed   RevisionStatus = "failed"
	// RevisionSuperseded is a deployed revision a later deployment replaced.
	RevisionSuperseded RevisionStatus = "superseded"
)

// Revision is one immutable desired configuration of a release.
type Revision struct {
	Release        string         `json:"release"`
	Number         int            `json:"revision"`
	PackageName    string         `json:"package"`
	PackageVersion string         `json:"version"`
	PackageDigest  string         `json:"packageDigest"`
	ValuesDigest   string         `json:"valuesDigest"`
	ManifestDigest string         `json:"manifestDigest"`
	Status         RevisionStatus `json:"status"`
	Description    string         `json:"description"`
	CreatedAt      time.Time      `json:"createdAt"`
}

// AppliedResource is one resource of a release as it is applied on the runtime.
type AppliedResource struct {
	Kind        resource.Kind `json:"kind"`
	Name        string        `json:"name"`
	Revision    int           `json:"revision"`
	RuntimeName string        `json:"runtimeName"`
}

// OperationStatus is where an operation is.
type OperationStatus string

// Operation statuses.
const (
	OperationRunning   OperationStatus = "running"
	OperationSucceeded OperationStatus = "succeeded"
	OperationFailed    OperationStatus = "failed"
	OperationAborted   OperationStatus = "aborted"
)

// OperationType is what an operation does: a user's command, or karga-server's own (reconcile,
// resume).
type OperationType string

// Operation types.
const (
	OpInstall       OperationType = "install"
	OpUpgrade       OperationType = "upgrade"
	OpRollback      OperationType = "rollback"
	OpUninstall     OperationType = "uninstall"
	OpReconcile     OperationType = "reconcile"
	OpResume        OperationType = "resume"
	OpVolumeBackup  OperationType = "volume-backup"
	OpVolumeRestore OperationType = "volume-restore" // also an undo-restore
)

// Operation is a mutating command on a release and what it did.
type Operation struct {
	ID       int64           `json:"id"`
	Release  string          `json:"release"`
	Type     OperationType   `json:"type"`
	Revision int             `json:"revision"`
	Status   OperationStatus `json:"status"`
	// Actor is who asked for it: a user of the karga CLI, or karga-server (repairs, resumes).
	Actor string `json:"actor,omitempty"`
	Steps []Step `json:"steps,omitempty"`
	Error string `json:"error,omitempty"`
	// Downtime is how long the operation kept workloads stopped (volume backups and restores).
	Downtime   Duration  `json:"downtime,omitempty"`
	StartedAt  time.Time `json:"startedAt"`
	FinishedAt time.Time `json:"finishedAt,omitzero"`
}

// Step is one runtime action of an operation. Action is what it did (create, start, restart,
// sync, ...).
type Step struct {
	Kind   resource.Kind `json:"kind"`
	Name   string        `json:"name"`
	Action string        `json:"action"`
	Status StepStatus    `json:"status"`
	Error  string        `json:"error,omitempty"`
}

// StepStatus is how a step ended.
type StepStatus string

// Step statuses. StepKept: the change failed before anything running was touched, the previous
// state still serves.
const (
	StepDone   StepStatus = "done"
	StepFailed StepStatus = "failed"
	StepKept   StepStatus = "kept-previous"
)

// Action is what a plan or a diff does to a resource.
type Action string

// Actions in a plan or a diff.
const (
	ActionCreate    Action = "create"
	ActionUpdate    Action = "update"
	ActionDelete    Action = "delete"
	ActionUnchanged Action = "unchanged"
)

// Plan is the ordered set of changes from the applied state to a manifest.
type Plan struct {
	Changes []Change `json:"changes"`
}

// Change is what a plan does to one resource.
type Change struct {
	Kind   resource.Kind `json:"kind"`
	Name   string        `json:"name"`
	Action Action        `json:"action"`
	Fields []FieldChange `json:"fields,omitempty"`
	// Strategy is how a workload update is applied (recreate or replace); StrategyReason says why
	// a requested replace fell back to recreate.
	Strategy       resource.Strategy `json:"strategy,omitempty"`
	StrategyReason string            `json:"strategyReason,omitempty"`
	// Notice says what deleting a volume does to its data ("" for other changes).
	Notice string `json:"notice,omitempty"`
}

// FieldChange is one changed field, as JSON values. Secret values show only that they changed.
type FieldChange struct {
	Path string `json:"path"`
	Old  string `json:"old,omitempty"`
	New  string `json:"new,omitempty"`
}

// ResourceDiff is how one resource differs between two revisions.
type ResourceDiff struct {
	Kind   resource.Kind `json:"kind"`
	Name   string        `json:"name"`
	Action Action        `json:"action"` // create, update or delete (from the first to the second)
	Fields []FieldChange `json:"fields,omitempty"`
}

// HasChanges reports whether applying the plan would touch the runtime.
func (p Plan) HasChanges() bool {
	for _, c := range p.Changes {
		if c.Action != ActionUnchanged {
			return true
		}
	}
	return false
}

// Label returns the strategy shown next to a change, e.g. "replace" or "recreate: mounts volume x read-write".
func (c Change) Label() string {
	if c.StrategyReason != "" {
		return string(c.Strategy) + ": " + c.StrategyReason
	}
	return string(c.Strategy)
}

// Phase is a step of an Event's progress.
type Phase string

// Progress phases of an Event.
const (
	PhasePull   Phase = "pull"
	PhaseCreate Phase = "create"
	PhaseStart  Phase = "start"
	PhaseWait   Phase = "wait"
	PhaseSwitch Phase = "switch"
	PhaseDrain  Phase = "drain"
	PhaseStop   Phase = "stop"
	PhaseRemove Phase = "remove"
	PhaseDone   Phase = "done"
	PhaseFailed Phase = "failed"
)

// Event reports what karga-server is doing during an operation, for a live progress display.
type Event struct {
	Kind   resource.Kind `json:"kind"`
	Name   string        `json:"name"`
	Phase  Phase         `json:"phase"`
	Detail string        `json:"detail,omitempty"`
}
