package api

import (
	"cmp"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"
	"unicode"

	"github.com/hasankaradmir/karga-sdk/resource"
)

// Every endpoint takes its own request type: a request carries only what its endpoint reads, so
// the server's check of unknown fields covers every endpoint. Validate checks what does not need
// the server's state; the server calls it before anything else and answers ErrInvalid.

// ReleaseRequest names one release.
type ReleaseRequest struct {
	Name string `json:"name"`
}

// Validate checks the release name.
func (r ReleaseRequest) Validate() error { return resource.ValidateReleaseName(r.Name) }

// RevisionRequest names a revision of a release (0: the current one).
type RevisionRequest struct {
	Name     string `json:"name"`
	Revision int    `json:"revision,omitempty"`
}

// Validate checks the release name and the revision.
func (r RevisionRequest) Validate() error {
	return errors.Join(resource.ValidateReleaseName(r.Name), nonNegative("revision", r.Revision))
}

// ValuesRequest asks for the values of a revision: the ones given (All false) or all of them with
// the package's defaults.
type ValuesRequest struct {
	Name     string `json:"name"`
	Revision int    `json:"revision,omitempty"`
	All      bool   `json:"all,omitempty"`
}

// Validate checks the release name and the revision.
func (r ValuesRequest) Validate() error {
	return RevisionRequest{Name: r.Name, Revision: r.Revision}.Validate()
}

// DiffRequest compares two revisions of a release (To 0: the current one).
type DiffRequest struct {
	Name string `json:"name"`
	From int    `json:"from"`
	To   int    `json:"to,omitempty"`
}

// Validate checks the release name and the revisions.
func (r DiffRequest) Validate() error {
	err := errors.Join(resource.ValidateReleaseName(r.Name), nonNegative("to", r.To))
	if r.From < 1 {
		err = errors.Join(err, fmt.Errorf("from: revision %d must be at least 1", r.From))
	}
	return err
}

// ReconcileRequest asks for a repair of a release now. Force also repairs what karga gave up on.
// EmptyVolumes creates the release's Volumes that are missing in the runtime, empty: a repair does
// not on its own, as their files are gone (API 4.1).
type ReconcileRequest struct {
	Name         string `json:"name"`
	Force        bool   `json:"force,omitempty"`
	EmptyVolumes bool   `json:"emptyVolumes,omitempty"`
}

// Validate checks the release name.
func (r ReconcileRequest) Validate() error { return resource.ValidateReleaseName(r.Name) }

// EventsRequest asks for the operations of a release (every release when Name is empty), newest
// first: those after the operation AfterID, at most Limit of them (0: the server's default).
type EventsRequest struct {
	Name    string `json:"name,omitempty"`
	AfterID int64  `json:"afterId,omitempty"`
	Limit   int    `json:"limit,omitempty"`
}

// Validate checks the release name, if any, and the bounds.
func (r EventsRequest) Validate() error {
	var err error
	if r.Name != "" {
		err = resource.ValidateReleaseName(r.Name)
	}
	if r.AfterID < 0 {
		err = errors.Join(err, fmt.Errorf("afterId: %d must not be negative", r.AfterID))
	}
	if r.Limit > MaxEvents {
		err = errors.Join(err, fmt.Errorf("limit: %d, more than %d", r.Limit, MaxEvents))
	}
	return errors.Join(err, nonNegative("limit", r.Limit))
}

// ExecRequest runs a command in a workload of a release.
type ExecRequest struct {
	Release, Workload string
	ExecOptions
}

// Validate checks the names and the command.
func (r ExecRequest) Validate() error {
	err := errors.Join(resource.ValidateReleaseName(r.Release), dnsLabel("workload", r.Workload))
	if len(r.Cmd) == 0 {
		err = errors.Join(err, errors.New("a command is required"))
	}
	for _, a := range r.Cmd {
		if strings.ContainsRune(a, 0) {
			err = errors.Join(err, errors.New("command: an argument holds a NUL byte"))
			break
		}
	}
	return err
}

// GatewayAccessLogRequest turns the host gateway's access log on or off.
type GatewayAccessLogRequest struct {
	Enabled bool `json:"enabled,omitempty"`
}

// GatewayListenRequest sets the addresses the host gateway listens on (none: the default).
type GatewayListenRequest struct {
	Addresses []string `json:"addresses,omitempty"`
	Confirmed bool     `json:"confirmed,omitempty"` // see Risk
}

// Validate checks the addresses, and the confirmation.
func (r GatewayListenRequest) Validate() error {
	var err error
	for _, a := range r.Addresses {
		if net.ParseIP(a) == nil {
			err = errors.Join(err, fmt.Errorf("addresses: %q is not an IP address", a))
		}
	}
	return errors.Join(err, confirmed(r.Risk(), r.Confirmed))
}

// Risk says what setting the addresses exposes: another machine can reach an address that is not
// a loopback one.
func (r GatewayListenRequest) Risk() string {
	if !slices.ContainsFunc(r.Addresses, func(a string) bool { ip := net.ParseIP(a); return ip != nil && !ip.IsLoopback() }) {
		return ""
	}
	return fmt.Sprintf("every exposed service becomes reachable on %s, from other machines too", strings.Join(r.Addresses, ", "))
}

// GatewayListenerRequest names a listener of the host gateway, to remove.
type GatewayListenerRequest struct {
	Name      string `json:"name"`
	Confirmed bool   `json:"confirmed,omitempty"` // see Risk
}

// MaxGatewayDocument bounds a gateway document.
const MaxGatewayDocument = 1 << 20

// GatewayDocument is a gateway settings document (apiVersion karga.io/v1alpha1, kind Gateway), as
// the user wrote it.
type GatewayDocument struct {
	Content []byte `json:"content"`
}

// Validate checks the document's size.
func (d GatewayDocument) Validate() error {
	if len(d.Content) > MaxGatewayDocument {
		return fmt.Errorf("content: %d bytes, more than %d", len(d.Content), MaxGatewayDocument)
	}
	return nil
}

// GatewayApplyRequest applies a gateway document. Source says what it comes from for the history
// ("apply" if empty, "rollback 3"). The server refuses a plan whose Risk is not Confirmed, and,
// when ExpectRevision is set (API 4.2), settings no longer at that revision (ErrConflict): the
// plan the user agreed to was made against it.
type GatewayApplyRequest struct {
	GatewayDocument
	Source         string `json:"source,omitempty"`
	Confirmed      bool   `json:"confirmed,omitempty"`
	ExpectRevision int    `json:"expectRevision,omitempty"`
}

// Validate checks the document's size and the source, which the history shows.
func (r GatewayApplyRequest) Validate() error {
	return errors.Join(r.GatewayDocument.Validate(), oneLine("source", r.Source, MaxSource), nonNegative("expectRevision", r.ExpectRevision))
}

// GatewayExportRequest names a revision of the gateway settings (0: the current one).
type GatewayExportRequest struct {
	Revision int `json:"revision,omitempty"`
}

// Validate checks the revision.
func (r GatewayExportRequest) Validate() error { return nonNegative("revision", r.Revision) }

// GatewayListenerSetRequest replaces the options of a listener of the host gateway.
type GatewayListenerSetRequest struct {
	Name string `json:"name"`
	ListenerOptions
}

// Validate checks the listener name.
func (r GatewayListenerSetRequest) Validate() error { return dnsLabel("listener", r.Name) }

// Validate checks the listener name, and the confirmation.
func (r GatewayListenerRequest) Validate() error {
	return errors.Join(dnsLabel("listener", r.Name), confirmed(r.Risk(), r.Confirmed))
}

// Risk says what removing the listener does.
func (r GatewayListenerRequest) Risk() string {
	return fmt.Sprintf("this removes listener %s from the gateway", r.Name)
}

// Validate checks the release name.
func (r InstallRequest) Validate() error {
	return errors.Join(resource.ValidateReleaseName(r.Name), r.Values.Validate())
}

// Validate checks the release name and the strategy, and the confirmation.
func (r UpgradeRequest) Validate() error {
	return errors.Join(resource.ValidateReleaseName(r.Name), ValidateStrategy(r.Strategy), r.Values.Validate(), confirmed(r.Risk(), r.Confirmed))
}

// Risk says what data the upgrade may delete.
func (r UpgradeRequest) Risk() string { return r.risk(r.Name) }

// Validate checks the release name, the revision and the strategy, and the confirmation.
func (r RollbackRequest) Validate() error {
	return errors.Join(resource.ValidateReleaseName(r.Name), nonNegative("revision", r.Revision), ValidateStrategy(r.Strategy),
		confirmed(r.Risk(), r.Confirmed))
}

// Risk says what data the rollback may delete.
func (r RollbackRequest) Risk() string { return r.risk(r.Name) }

func (o CommonOptions) risk(release string) string {
	if !o.DeleteVolumes || o.DryRun {
		return ""
	}
	return fmt.Sprintf("%s deletes the volumes the new revision no longer has, and their data (a dry run shows which)", release)
}

// confirmed refuses a request with a risk its user did not agree to. Requests that change what
// cannot be changed back (data, what the host exposes) have a Risk: a client asks its user, then
// sets Confirmed.
func confirmed(risk string, ok bool) error {
	if risk == "" || ok {
		return nil
	}
	return fmt.Errorf("confirmation needed: %s", risk)
}

// ValidateStrategy checks a strategy that overrides every workload's updateStrategy: recreate,
// replace, or empty (each workload's own).
func ValidateStrategy(s string) error {
	if s != "" && s != resource.StrategyRecreate && s != resource.StrategyReplace {
		return fmt.Errorf("strategy: %q must be %s or %s", s, resource.StrategyRecreate, resource.StrategyReplace)
	}
	return nil
}

// Validate checks the release name, and the confirmation.
func (r UninstallRequest) Validate() error {
	return errors.Join(resource.ValidateReleaseName(r.Name), confirmed(r.Risk(), r.Confirmed))
}

// Risk says what the uninstall removes.
func (r UninstallRequest) Risk() string {
	switch {
	case r.DryRun:
		return ""
	case r.DeleteVolumes:
		return fmt.Sprintf("this removes release %s, its containers and ALL ITS VOLUMES AND THEIR DATA", r.Name)
	}
	return fmt.Sprintf("this removes release %s and its containers", r.Name)
}

// Validate checks what the logs come from: a release (and its workloads), or the host gateway.
func (r LogsRequest) Validate() error {
	if r.Gateway {
		if r.Release != "" || len(r.Workloads) > 0 || r.Proxy {
			return errors.New("the gateway's logs are asked for without a release")
		}
		return nil
	}
	err := resource.ValidateReleaseName(r.Release)
	for _, w := range r.Workloads {
		err = errors.Join(err, dnsLabel("workload", w))
	}
	if r.Tail > MaxTail {
		err = errors.Join(err, fmt.Errorf("tail: %d lines, more than %d", r.Tail, MaxTail))
	}
	return err
}

// Validate checks the names.
func (r VolumeBackupRequest) Validate() error {
	return errors.Join(resource.ValidateReleaseName(r.Release), dnsLabel("volume", r.Volume))
}

// Validate checks the names.
func (r VolumeRestoreRequest) Validate() error {
	err := errors.Join(resource.ValidateReleaseName(r.Release), dnsLabel("volume", r.Volume))
	if oneLine("name", r.Name, 255) != nil {
		err = errors.Join(err, errors.New("name: the backup's name must be one line of at most 255 bytes, without control characters"))
	}
	return errors.Join(err, confirmed(r.Risk(), r.Confirmed))
}

// Risk says what the restore replaces and stops.
func (r VolumeRestoreRequest) Risk() string {
	what := fmt.Sprintf("replaces the files of volume %s of %s with %s", r.Volume, r.Release, cmp.Or(r.Name, "the backup"))
	if r.Merge {
		what = fmt.Sprintf("writes %s over the files of volume %s of %s", cmp.Or(r.Name, "the backup"), r.Volume, r.Release)
	}
	keep := "; its current files are kept as a restore point (karga volume undo-restore)"
	if r.NoRestorePoint {
		keep = "; without a restore point, its current files cannot be brought back"
	}
	return "this stops the workloads using the volume and those that depend on them, " + what + keep
}

// Validate checks the names.
func (r VolumeUndoRestoreRequest) Validate() error {
	return errors.Join(resource.ValidateReleaseName(r.Release), dnsLabel("volume", r.Volume), confirmed(r.Risk(), r.Confirmed))
}

// Risk says what the undo replaces and stops.
func (r VolumeUndoRestoreRequest) Risk() string {
	return fmt.Sprintf("this stops the workloads using volume %s of %s and those that depend on them, and puts back the files it had before its last restore", r.Volume, r.Release)
}

// Validate checks the listener.
func (l Listener) Validate() error {
	err := dnsLabel("listener", l.Name)
	if l.Port < 1 || l.Port > 65535 {
		err = errors.Join(err, fmt.Errorf("port: %d must be between 1 and 65535", l.Port))
	}
	if l.Protocol != "tcp" && l.Protocol != "http" && l.Protocol != "https" {
		err = errors.Join(err, fmt.Errorf("protocol: %q must be tcp, http or https", l.Protocol))
	}
	return err
}

// Bounds of what a request may ask for: a client cannot make the server hold or send more.
const (
	MaxEvents     = 10000   // operations per events request
	MaxTail       = 100000  // log lines per container
	MaxSets       = 1000    // --set expressions
	MaxSetBytes   = 1 << 20 // bytes of all --set expressions
	MaxValueFiles = 100     // -f files
	MaxSource     = 200     // a gateway revision's source
	MaxValueFile  = 4 << 20 // bytes of one -f file
)

// Validate bounds the values: how many sets and files, and each file's size.
func (v ValuesInput) Validate() error {
	var err error
	if len(v.Sets) > MaxSets {
		err = fmt.Errorf("values: %d --set, more than %d", len(v.Sets), MaxSets)
	}
	n := 0
	for _, s := range v.Sets {
		n += len(s.Expr)
	}
	if n > MaxSetBytes {
		err = errors.Join(err, fmt.Errorf("values: the --set expressions are %d bytes, more than %d", n, MaxSetBytes))
	}
	if len(v.Files) > MaxValueFiles {
		err = errors.Join(err, fmt.Errorf("values: %d files, more than %d", len(v.Files), MaxValueFiles))
	}
	for i, f := range v.Files {
		if len(f) > MaxValueFile {
			err = errors.Join(err, fmt.Errorf("values: file %d is %d bytes, more than %d", i+1, len(f), MaxValueFile))
		}
	}
	return err
}

// oneLine refuses s if it is longer than max bytes or holds a control character (a line break,
// an escape sequence that would rewrite a terminal).
func oneLine(field, s string, max int) error {
	if len(s) > max {
		return fmt.Errorf("%s: %d bytes, more than %d", field, len(s), max)
	}
	if strings.IndexFunc(s, unicode.IsControl) >= 0 {
		return fmt.Errorf("%s: %q holds a control character", field, s)
	}
	return nil
}

func nonNegative(field string, n int) error {
	if n < 0 {
		return fmt.Errorf("%s: %d must not be negative", field, n)
	}
	return nil
}

func dnsLabel(field, s string) error {
	if !resource.IsDNSLabel(s) {
		return fmt.Errorf("%s: %q must be a DNS label (lowercase letters, digits and '-')", field, s)
	}
	return nil
}

// validator is a request the server checks before passing it on.
type validator interface{ Validate() error }

// validate checks req if it is a validator; the error is ErrInvalid.
func validate(req any) error {
	if v, ok := req.(validator); ok {
		if err := v.Validate(); err != nil {
			return fmt.Errorf("%w: %w", ErrInvalid, err)
		}
	}
	return nil
}
