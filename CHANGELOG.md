# Changelog

All notable changes are listed here, newest first ([Keep a Changelog](https://keepachangelog.com),
[Semantic Versioning](https://semver.org)).

## [Unreleased]

### Removed (wire and Go API, breaking)
- **The API has no version.** `api.Version`, `api.Major`, `api.Minor`, `api.Compatible`,
  `api.ServerVersion`, `api.Remote`, `Client.Version`, the `Karga-Api` request header and the
  `/v1/server/version` endpoint are gone, and the paths lose their `/v1` prefix (`/release/install`).
  A client and a server work together when they are built with the same karga-sdk; what the server
  does not know is still refused as `incompatible`. `server.New` takes no version; the default
  User-Agent is `karga-sdk`.

### Changed (names)
- **karga-server is now karga-agent** (repository, binary, systemd unit): the client's messages name
  it (`karga-agent is not running ... systemctl start karga-agent`, `upgrade karga-agent`), and the
  docs link github.com/hasankaradmir/karga-agent. The wire and API 6.0 do not change.

### Changed (Go API, breaking; the wire and API 6.0 are unchanged)
- Release status constants are named like their siblings (`RevisionX`, `OperationX`): `StatusPending`
  … `StatusUnreadable` are now `ReleasePending` … `ReleaseUnreadable`.
- `api.State` is `GatewayState`, `api.Settings` is `GatewayConfig`, and `GatewaySettings.Settings`
  is `GatewaySettings.Config` (JSON `settings` as before).
- `api/server` reads a deploy's package archive into memory (at most `MaxRequest`) and hands it to
  the backend as `InstallRequest.Archive` / `UpgradeRequest.Archive`; it no longer writes it to
  `TempDir` (still used for volume restores), so a full disk does not stop a deploy.

### Added
- `packages.LoadArchive(io.Reader)`: a package from a .tgz in memory, with the same digest as from
  its directory.
- `resource.Kind` and `resource.Strategy` name the kind and update strategy wherever the SDK uses
  them (`Resource.Kind`, `Spec.Kind()`, the `Kind` of plans, steps, events and statuses, request
  `Strategy` fields). Both are defined types: a kind no longer passes for a name, and switches
  over them are checked for missing cases.
- `api.Phase` is the type of `Event.Phase` and the `PhaseX` constants.
- `api.ValidateStrategy` is `resource.ValidateStrategy`, next to the strategies.
- `resource.RestartPolicies` and `resource.Protocols` are functions returning a new slice: a caller
  can no longer change the sets the validation uses.

### Added
- `packages.AnyKey`: the secret path element that matches every key or index (it was documented as
  the internal `values.Any`).

### Removed
- **API 5.0 (breaking):** the gateway settings change through documents only (`DiffGateway`,
  `ApplyGateway`). `SetGatewayAccessLog`, `SetGatewayListen`, `AddGatewayListener`,
  `SetGatewayListener` and `RemoveGatewayListener` are gone from `GatewayAdmin` and `Client`, with
  their endpoints (`/v1/gateway/access-log`, `/listen`, `/listeners/add|set|remove`) and requests
  (`GatewayAccessLogRequest`, `GatewayListenRequest`, `GatewayListenerSetRequest`,
  `GatewayListenerRequest`, `Listener.Validate`). A client of API 4 gets `incompatible`.

### Added
- `docs/wire.md`: the protocol (endpoints, answers, errors) for a client in another language; a test
  keeps its endpoint list the server's. Examples for `packages.Render`, `resource.Decode`,
  `api.Client` and `api.ReasonOf`. The `revive` linter keeps every exported name documented.
- `Reader.WatchEvents` (`/v1/release/events/watch`, JSON lines): the newest operations, then each one
  that begins and, once more, each one that ends. `api.PollEvents` implements it on `Events`.
- Client options: `api.NewClient(socket, opts...)` with `WithHTTPClient`, `WithTimeout` (bounds the
  calls that only read), `WithUserAgent` (default `karga-sdk/<API version>`) and `FromEnv`
  (`KARGA_SOCKET` when no socket is given; `""` is `DefaultSocket`). `Client.Socket` and
  `Client.Close`.
- `resource.RestartPolicies`, `resource.Protocols` and `resource.ValidPort`: the sets a Workload is
  checked against, which karga-server checks its runtime requests against too.
- The template functions are a snapshot (`internal/renderer/testdata/funcs.txt`): a sprig upgrade
  that adds one fails the tests until it is allowed or denied.
- API 4.2: `GatewayPlan.Revision`, the revision of the settings in force a gateway diff compares
  with, and `GatewayApplyRequest.ExpectRevision`: the server refuses the apply (`ErrConflict`) when
  the settings are no longer at that revision, so a change agreed to on one diff cannot land on
  settings someone else changed since (0: no check, as before).
- `StatusUnreadable` (`unreadable`): a release karga-server lists though it cannot read its state
  file.
- API 4.1: `ReconcileRequest.EmptyVolumes` creates the release's Volumes that are missing in the
  runtime, empty. karga-server no longer does that on its own repairs.
- `VolumeUndoRestoreRequest` and `Streamer.UndoRestoreVolume` (`POST /v1/volume/undo-restore`): put back
  the files a volume had before its last restore.
- `VolumeResult` (stopped workloads, downtime, restore point) from `BackupVolume`, `RestoreVolume` and
  `UndoRestoreVolume`; a backup carries it in the `X-Karga-Result` trailer. `Operation.Downtime`.
- `ErrNotReady` (`not_ready`): the operation did its work, but the workloads it started again did not
  get ready.
- An exposure's `pathType`: `prefix` (the default) takes the path and below it by segment (`/api`
  is not `/apix`; was a plain string prefix), `exact` only the path. `to` (with a prefix) replaces
  the prefix in what the service receives (`to: /` serves `/api/orders` of `/api` as `/orders`).
  `Exposure.MatchPath` and `RouteKey` read an exposure's route.
- `ListenerOptions.RedirectHTTPS`: an http listener's redirect to HTTPS is a setting of its own.
- Gateway documents (`GatewayDocument`, kind `Gateway`): `DiffGateway` compares one with the running
  settings (`GatewayPlan`, `GatewayChange`), `ApplyGateway` applies it as a new revision
  (`GatewayRevision`; the server computes the risk and refuses it unconfirmed), `ExportGateway`
  returns a revision and `GatewayHistory` lists them. `State.Revision` is the one in force.

- `Listener.ListenerOptions` (`timeout`, `idleTimeout`, `maxBody`, `rateLimit`, `proxyProtocol`):
  the administrator's limits of a gateway listener, shared by every route on it.
  `SetGatewayListener` (`GatewayListenerSetRequest`) replaces them on an existing listener.

- Requests that change what cannot be changed back have `Risk()` and `Confirmed`: uninstall,
  volume restore, removing a gateway listener, listening on an address other than loopback, and an
  upgrade or rollback with `DeleteVolumes`. The server refuses one with a risk that is not
  `Confirmed` (`ErrInvalid`); a client asks its user with the `Risk()` text first.
- `GatewayListenRequest` refuses an address that is not an IP.

- `api.Options.Redact` masks secret values in every error message the server sends.
- `api.ClientContext` returns the client's own context inside a mutation: the mutation goes on when
  the client goes away, but what only waits before changing anything (a release's lock) can stop.
- `packages.MaskValues` masks the values at secret paths, `*` (every key or element) included,
  for code that stores or shows values.
- `resource.Warnings`, `Manifest.Warnings`: what a package does that is allowed but worth knowing.
  A variable taken from a Secret (`environmentFrom`) is visible to anyone who can inspect the
  container. `packages.Lint` returns these warnings besides the problems.

- `environmentFrom` on a Workload sets variables from Secret values (`{name, secret, key}`);
  `ValidateSet` checks the Secret and the key exist.
- `api/apitest`: `Serve` runs an `api.Backend` behind the real HTTP handler on a unix socket, for
  tests of API clients.

### Changed
- `Result.NoOp` is set by an upgrade too, when nothing changed and no revision was made.
- The SDK needs Go 1.26 (was 1.27.4): it supports the last two Go releases, and CI tests both
  (COMPATIBILITY.md).
- `resource.DecodeStored` converts a stored resource of an older apiVersion through a registered
  conversion and refuses one this SDK does not know (a newer karga's), instead of ignoring the
  apiVersion. `packages.APIVersion` is Package.yaml's own constant (the same value), no longer the
  resources'.
- **API 6.0 (breaking):** an install or upgrade is a `multipart/form-data` request: its `request` part,
  then the package archive as is (`package`), which the server writes to its temporary file as it
  reads it; the archive no longer travels base64-encoded inside JSON (`wire.DeployRequest` has no
  `Package`).
- **API 6.0 (breaking, Go only):** the HTTP handler moved to `api/server`: `api.NewServer`,
  `api.Options` and `api.ClientContext` are `server.New`, `server.Options` and
  `server.ClientContext`. A client importing `api` no longer builds the server. `api.KindCode` gives
  a server the wire code and status of an error's kind.
- **API 6.0 (breaking):** paths are `/v1/<noun>/<verb>`, named as the CLI's commands, and
  `Backend`'s methods follow them:

  | API 5 | API 6 |
  |---|---|
  | `/v1/version` | `/v1/server/version` |
  | `/v1/install` ... `/v1/resume`, `/v1/logs`, `/v1/exec` | `/v1/release/install` ... `/v1/release/exec` |
  | `/v1/gateway/export`, `ExportGateway`, `GatewayExportRequest` | `/v1/gateway/get`, `GetGateway`, `GatewayGetRequest` |
  | `GatewayRoutes`, `GatewayHealth`, `GatewayHistory` | `ListGatewayRoutes`, `GetGatewayHealth`, `ListGatewayHistory` |
  | `GatewaySettings() (Settings, map[string][]string, error)` | `GetGatewaySettings() (GatewaySettings, error)` |

- **API 6.0 (breaking, Go only):** the views' statuses have types: `ReleaseStatus`, `RevisionStatus`,
  `OperationStatus`, `OperationType` (new constants `OpInstall` ... `OpVolumeRestore`), `StepStatus`
  (`StepDone`, `StepFailed`, `StepKept`), `Action`, `DesiredState`, `ActualState`, `Health` and
  `Protocol`; the constants are of those types. The JSON is the same.
- **API 6.0 (breaking):** errors carry a reason. `api.Error` (exported) has the error's `Kind`
  (`errors.Is` still finds `ErrNotFound`, `ErrConflict`, ...), its wire `Code` (kept when this client
  does not know it) and `Reason`: `locked`, `interrupted`, `exists`, `port-in-use`,
  `needs-confirmation` (`api.ReasonOf`; servers mark errors with `api.WithReason`). New kinds
  `ErrUnavailable` (the server cannot reach its runtime, 503) and `ErrPermission` (403).
  `Options.Classify` may return its kind with a reason (`WithReason`). A CLI of API 5 is refused.
- `packages.Set` is the values engine's own type (an alias), so render no longer copies the sets.
  `packages.LintReleaseName` is no longer exported.
- API 4.0. Volume backups stop the workloads writing to the volume by default (`VolumeBackupRequest.Live`
  replaces `Stop`); a restore replaces the volume's files (`Merge` writes over them, as before) and keeps
  a restore point unless `NoRestorePoint`. `RestoreVolume` and `UndoRestoreVolume` stream progress
  events like a deploy. A 3.x client and a 4.x server refuse each other.

- `ResourceStatus.Healthy` (and so `StatusReport.Healthy`) is false for a Service routed to no
  backend (`not routed`): its traffic goes nowhere.

- API 3.0 (a new major version: clients and servers of API 2 do not work together).
  - Every endpoint takes its own request type with a `Validate` method, and the server checks it
    before the backend sees it: `ReleaseRequest`, `RevisionRequest`, `ValuesRequest`,
    `DiffRequest`, `ReconcileRequest`, `EventsRequest`, `ExecRequest` and the gateway requests.
    A request no longer accepts the fields of other endpoints.
  - `Backend` is the sum of `Deployer`, `Reader`, `Streamer`, `Reconciler` and `GatewayAdmin`;
    `Remote` adds `Version` and is what `Client` implements.
  - Renamed: `GetValues`, `GetNotes`, `GetManifest` and `Gateway` are `Values`, `Notes`,
    `Manifest` and `GatewayRoutes`. `Pause(name, paused)` is `Pause` and `Resume`.
  - Routes: `/v1/deploy` is `/v1/install`, `/v1/upgrade` and `/v1/rollback`; `/v1/gateway/change`
    is `/v1/gateway/access-log`, `/v1/gateway/listen`, `/v1/gateway/listeners/add` and
    `/v1/gateway/listeners/remove`.
  - `ErrNotRunning`, `ErrDetached` and `ErrDisconnected` are declared with the other errors.
- Values: `packages.Options` holds the user's values in `Values` (`ValueSources`: `Base`, `Files`,
  `Data`, `Sets`), and `--set`/`--set-string` are one ordered list (`[]Set`, `String` for
  `--set-string`), as `api.ValuesInput.Sets` is: they apply in the order given, the last one wins.
  An index into a list edits the list it overrides (`hosts[1]=x` keeps `hosts[0]` from the
  defaults or the files); a list given whole still replaces the default one. `Overrides` takes the
  package defaults; `values.ApplySet` is `values.Set.Apply`.
- `resource.Resource.Spec` has the exported type `resource.Spec` (with `Kind()`), which only the
  package implements. `WorkloadSpec.PortNamed` is `TargetPort`: it also matches a port number,
  unlike `ServiceSpec.PortNamed`.
  - The words of a status report are constants (`DesiredApplied`, `ActualMissing`,
    `HealthStarting`, …, and `RevisionSuperseded`), and `StatusReport.Healthy` is the rule `karga
    status` exits 6 by. `ValidateStrategy` checks a `--strategy`; upgrade and rollback requests
    check theirs.
- Built and checked with Go 1.27.4 and govulncheck 1.10.0.

### Fixed
- `--set` expressions are bounded as a whole: 1 MiB between them (`MaxSetBytes`), and 100000 list
  elements they add between them. Each index was bounded (10000), but many sets indexing different
  lists could still make karga-server allocate without end.
- Security: the writeOnly check and `Manifest.Secrets` see the values as given: templates render with
  a copy, so sprig's `set`/`unset` can no longer remove a writeOnly value before the check. They
  also find a value base64 encoded without padding or with the URL alphabet, and escaped as `quote`
  and `toJson` write it (other transformations, a hash or `upper`, are not looked for).
- A request to a known endpoint with another method than POST gets 405 (`Allow: POST`) and "use
  POST for <path>"; it was told to upgrade karga-server, as for an endpoint the server does not
  have.

- A template could exhaust the memory of whatever rendered it without writing a byte: a value it
  doubled at every step (`{{ $s = print $s $s }}`, `concat $l $l`) passed every render limit and
  karga-server died of it, with every running operation. A function's result is bounded (16 MiB of
  text, 1,000,000 elements), and `printf` refuses a huge width or one taken from an argument (`*`).
- A render error could quote a writeOnly value (a schema's `pattern` message, a `--set` that does not
  parse, a template's `fail`): it went to the terminal, CI logs and the journal. Render errors show
  them as `<redacted>`.
- Requests are bounded and checked: at most `MaxSets` sets, `MaxValueFiles` files of `MaxValueFile`
  bytes, `MaxEvents` events, `MaxTail` log lines; a listener's protocol is tcp, http or https; an
  exec argument holds no NUL; a gateway revision's source and a restore's name hold no control
  character (`GatewayApplyRequest.Validate`, `ValuesInput.Validate`).
- `Client.Values` decoded every number as a float64; whole numbers are int64 now.
- A connection karga-server broke off during a stream (logs, a backup's download, exec, an upload)
  returned the transport's error (`unexpected EOF`); it is `ErrDisconnected` now. A request the
  caller canceled after it went out returns `ErrDetached`.
- `BackupVolume` returned no error when the caller stopped it mid-download (Ctrl-C, a timeout): the
  CLI kept the part it had as a complete backup and exited 0. It returns `ErrDetached` now.
- Hidden files in `templates/` (macOS `._*` and `.DS_Store`, editor files) were rendered as
  templates and failed the package (`yaml: control characters are not allowed`); they are ignored.

- A client the socket's permissions refused got `karga-server is not running`; it gets
  `permission denied on <socket>` now (not `ErrNotRunning`).

- An exec ran with a fresh context instead of the request's, so what the server puts in a request's
  context (who asked) did not reach the backend for exec.

- A Network could use any driver Docker has (`macvlan`, `ipvlan`), putting containers on the host's
  network past the gateway; a Volume any plugin. Networks are `bridge` and Volumes `local` now.
  Variable names may not hold control characters and file names of Configs and Secrets have at most
  255 bytes.
- writeOnly values were missed under `contains`, `unevaluatedProperties`, `unevaluatedItems`,
  `additionalItems`, draft-7 `dependencies` and anchor references (`"$ref": "#name"`); a value
  passed through `b64enc` got into Configs and Workloads, and was not masked. Both walks of a schema
  (secret paths and `--strict`) now know the same keywords.
- A package's digest was the SHA-256 of its gzip archive, which depends on the Go version that
  compressed it and on the format (directory or `.tgz`), and was read apart from the files rendered.
  It is `Package.Digest` now, computed by `Load` from the paths and contents it read; `Digest(path)`
  is gone. Releases installed before get a new revision on their next install or upgrade.
- A package file growing while it was read could get past the 32 MiB limit; the limit counts what
  is read.
- `ParseMemory` and `ParseCPU` accepted 2^63, which does not fit an int64.
- Release names are checked by every request, not only when a package is rendered: a name like
  `../x` could reach a path on the server. `resource.ValidateReleaseName` also refuses `karga` and
  `karga-…`, whose runtime objects would take the names of karga's own.
- Errors of logs, volume backups and exec kept only their message: `errors.Is(err,
  api.ErrNotFound)` failed for an unknown release. They keep their kind now.
- `Status`, `Diff`, `Reconcile` and `Uninstall` of `Client` return a nil result with an error.
- Exec no longer leaves a goroutine behind when its context is never canceled.
- A package archive larger than 32 MiB is refused before it is read.
- The API's `Tail`, `TTY` and `Stdin` request fields are omitted when zero, so a newer client of the
  same major version talks to an older server.

- A package could keep the server rendering forever: a nested `range` (over `until`, an integer
  or a value) that writes nothing never reached the time or output limit. Every loop iteration now
  counts (at most 1,000,000 per render) and the time limit is checked as loops run.
- `until`, `untilStep`, `seq`, `repeat`, `indent` and `nindent` got past their size limits with
  arguments near the limits of an integer (`seq -9223372036854775808`) and could exhaust the
  server's memory. They are karga's own now, checking sizes without overflow; their results are
  sprig's for every argument they accept.

## [0.1.0] - 2026-11-18

First release: the code shared by the karga CLI and karga-server moves here from the karga
repository, with its history.

- Package format and engine: resources, package metadata, values with JSON Schema, Go templates
  with Sprig, lint, render, archives; Redis and Postgres examples.
- The API: types, error kinds, `Backend`, the unix socket client and the HTTP handler; mutating
  requests go on when the client goes away.

### Changed

- The SDK holds only the wire contract and the package format. Public packages: `api`,
  `packages` and `resource`; `values`, `renderer` and `archive` are internal.
  - `pkg` is merged into `packages` (`packages.Metadata`); `IsDNSLabel` is in `resource`.
  - `release` and the computing part of `plan` move to karga-server; `plan.Print`/`Summary`,
    `renderer.ToYAML`, `packages.Create` and its scaffold, and `Manifest.Print` move to the CLI.
  - `logger` moves to karga-server.
  - The CLI and the server exchange views: `api.Release`, `api.Revision`, `api.Operation`,
    `api.Step`, `api.AppliedResource`, `api.Plan`, `api.Change`, `api.Event`, …
  - Gateway defaults and settings validation (`DefaultListen`, `DefaultListeners`,
    `Settings.Validate`) and `DefaultTimeout`/`DefaultHistoryMax` move to karga-server.
- API version `2.0`, sent as `Major.Minor`: servers accept clients of any minor version of their
  Major.
- Every request and response field has a JSON name. Values travel as `api.ValuesInput` (file
  contents, `--set`, `--set-string`, strict); `Timeout` travels as text (`"5m0s"`); `HistoryMax` is
  a pointer (nil: the server's default).
- Progress and streams are `Backend` method arguments instead of request fields: `Install`,
  `Upgrade` and `Rollback` take a `progress func(Event)`, `BackupVolume` an `io.Writer`,
  `RestoreVolume` an `io.Reader`. `Uninstall` returns a `*Result` and has `DryRun`.
- `NewServer(b, version, Options)`: `MaxRequest`, `TempDir` and `Classify` replace the global
  `SetStatus`. Errors travel with their kind; status codes are 404, 409, 400 or 500.
- `ErrDetached` and `ErrDisconnected` replace error messages that named CLI commands.
- `archive.Pack` and directory loading skip `.git` and what `.kargaignore` lists.
- A writeOnly value used in a resource other than a Secret (a Workload's environment, a Config
  file) is refused when the package renders: karga stores and shows those specs, and protects
  only Secret values. Put it in a Secret and mount it.

- The package format holds only what karga runs: `runtime.supported` accepts `docker` only, and
  `dependencies` is gone from `Package.yaml` (a package with it is refused as an unknown field).
- A request field or endpoint the server does not know is refused as `ErrIncompatible` ("upgrade
  karga-server") instead of being ignored or reported as not found. `api.Version` is a constant.
- `Backend.BackupState` and `/v1/state/backup` are gone: karga-server keeps its state in files.
- Volume restore uploads are bounded (`Options.MaxRestore`, default 16 GiB).
- Resources are checked more closely when decoded: image references, overlapping `mountPath`s,
  `metadata.name`, `mountOptions` (not supported yet), memory below Docker's 6Mi minimum, and
  quantities that are not plain decimals (`0x10p20`). `resource.DefaultCaps()` is a function.

### CI
- `govulncheck`, and an API compatibility report against the latest release; GitHub Actions are
  pinned by commit.

### Fixed

- A template that calls `tpl` on itself crashed the server (stack overflow); `include` and `tpl`
  now share a depth limit, and a render is bounded in time and output size.
- `until`, `untilStep`, `seq`, `repeat`, `indent` and `nindent` could allocate gigabytes.
- Archive directory entries and AppleDouble (`._*`) entries escaped the size and file limits.
- writeOnly values were masked only in Secret resources and NOTES; they are now masked wherever
  they occur in `karga template` output, including under `additionalProperties`,
  `patternProperties`, `items` and `if`/`then`/`else`.
- A volume restore cut short by the client left the volume half overwritten: the backup is now
  received whole first, then restored even if the client goes away.
- A client that stopped reading could stall a deployment on the server.
