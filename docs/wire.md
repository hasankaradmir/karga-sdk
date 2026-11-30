# The wire protocol

karga-agent serves HTTP/1.1 on a unix socket (`/run/karga/karga.sock` by default). Every request is
a `POST` with a JSON body (an install's or upgrade's is `multipart/form-data`). The protocol has
no version: a client and a server work together when they are built with the same karga-sdk
([COMPATIBILITY.md](../COMPATIBILITY.md)). Package `api` is the Go client;
nothing else needs this page.

## Endpoints

| Path | Backend method | Request | Answer |
|---|---|---|---|
| `/release/install` | `Install` | multipart: `request` = `{"request": InstallRequest}`, `package` = the .tgz | lines |
| `/release/upgrade` | `Upgrade` | multipart, as install | lines |
| `/release/rollback` | `Rollback` | `{"request": RollbackRequest}` | lines |
| `/release/uninstall` | `Uninstall` | `UninstallRequest` | `Result` |
| `/release/list` | `List` | `{}` | `[]Release` |
| `/release/history` | `History` | `ReleaseRequest` | `[]Revision` |
| `/release/values` | `Values` | `ValuesRequest` | values (an object) |
| `/release/notes` | `Notes` | `RevisionRequest` | a string |
| `/release/manifest` | `Manifest` | `RevisionRequest` | resource documents |
| `/release/status` | `Status` | `ReleaseRequest` | `StatusReport` |
| `/release/diff` | `Diff` | `DiffRequest` | `RevisionDiff` |
| `/release/resources` | `Resources` | `ReleaseRequest` | `[]AppliedResource` |
| `/release/events` | `Events` | `EventsRequest` | `[]Operation`, newest first |
| `/release/events/watch` | `WatchEvents` | `EventsRequest` | event lines |
| `/release/reconcile` | `Reconcile` | `ReconcileRequest` | `ReconcileResult` |
| `/release/pause` | `Pause` | `ReleaseRequest` | `{}` |
| `/release/resume` | `Resume` | `ReleaseRequest` | `{}` |
| `/release/logs` | `Logs` | `LogsRequest` | the log lines; trailers |
| `/release/exec` | `Exec` | `{release, workload, cmd, tty, stdin, width, height}` (`stdin`: the client sends input); `Upgrade: karga-exec` | frames |
| `/volume/backup` | `BackupVolume` | `VolumeBackupRequest` | the backup (.tar.gz); trailers |
| `/volume/restore` | `RestoreVolume` | query: the request; body: the backup | lines |
| `/volume/undo-restore` | `UndoRestoreVolume` | `VolumeUndoRestoreRequest` | lines |
| `/gateway/routes` | `ListGatewayRoutes` | `{}` | `[]Exposed` |
| `/gateway/health` | `GetGatewayHealth` | `{}` | `GatewayState` |
| `/gateway/settings` | `GetGatewaySettings` | `{}` | `GatewaySettings` |
| `/gateway/diff` | `DiffGateway` | `GatewayDocument` | `GatewayPlan` |
| `/gateway/apply` | `ApplyGateway` | `GatewayApplyRequest` | `GatewayRevision` |
| `/gateway/get` | `GetGateway` | `GatewayGetRequest` | `GatewayDocument` |
| `/gateway/history` | `ListGatewayHistory` | `{}` | `[]GatewayRevision` |

A field the server does not know, or a path, is refused as `incompatible` ("build
karga and karga-agent with the same karga-sdk"); a client ignores answer fields it does not know.
A known path called with another method than `POST` is `405` with `Allow: POST` and the code
`invalid`.

## Answers

- **JSON:** the value, `200`; or, with a 4xx/5xx status, `{"error", "code", "reason"}`.
- **Lines** (`application/x-ndjson`): `{"event": Event}` while it runs, then one line with
  `"done": true` and `result` (or `volume`) or `error`, `code`, `reason`. The operation goes on if
  the client goes away.
- **Event lines:** `{"operation": Operation}` until the client goes away, or a last line with
  `error`, `code`, `reason`.
- **Trailers** of a streamed body: `X-Karga-Error`, `X-Karga-Error-Code`, `X-Karga-Error-Reason`
  when it failed after it started; `X-Karga-Result` (JSON) for a backup.
- **Frames** (exec, after `101 Switching Protocols`): a type byte, a 4-byte big-endian length, the
  payload. From the client: `0` stdin, `1` end of stdin, `2` resize (width and height, a big-endian
  uint32 each). From the server: `3` stdout, `4` stderr, `5` the exit code in decimal, `6` an error
  as `{"error", "code", "reason"}`; `5` and `6` are the last frame.

## Errors

| `code` | HTTP | Go (`errors.Is`) | `reason`s |
|---|---|---|---|
| `not_found` | 404 | `ErrNotFound` | |
| `conflict` | 409 | `ErrConflict` | `locked`, `interrupted`, `exists`, `port-in-use` |
| `invalid` | 400 | `ErrInvalid` | `needs-confirmation` |
| `incompatible` | 400 | `ErrIncompatible` | |
| `not_ready` | 503 | `ErrNotReady` | |
| `unavailable` | 503 | `ErrUnavailable` | |
| `permission` | 403 | `ErrPermission` | |
| `internal` | 500 | (none) | |

A code a client does not know is kept (`api.Error.Code`).
