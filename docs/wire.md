# The wire protocol (API 6.0)

karga-server serves HTTP/1.1 on a unix socket (`/run/karga/karga.sock` by default). Every request is
a `POST`, carries `Karga-Api: <Major>.<Minor>` and a JSON body (an install's or upgrade's is
`multipart/form-data`). A client and a server work together when their Major is the same;
[COMPATIBILITY.md](../COMPATIBILITY.md) says what a Minor may add. Package `api` is the Go client;
nothing else needs this page.

## Endpoints

| Path | Backend method | Request | Answer |
|---|---|---|---|
| `/v1/server/version` | `Version` | `{}` | `ServerVersion` (answers every API version) |
| `/v1/release/install` | `Install` | multipart: `request` = `{"request": InstallRequest}`, `package` = the .tgz | lines |
| `/v1/release/upgrade` | `Upgrade` | multipart, as install | lines |
| `/v1/release/rollback` | `Rollback` | `{"request": RollbackRequest}` | lines |
| `/v1/release/uninstall` | `Uninstall` | `UninstallRequest` | `Result` |
| `/v1/release/list` | `List` | `{}` | `[]Release` |
| `/v1/release/history` | `History` | `ReleaseRequest` | `[]Revision` |
| `/v1/release/values` | `Values` | `ValuesRequest` | values (an object) |
| `/v1/release/notes` | `Notes` | `RevisionRequest` | a string |
| `/v1/release/manifest` | `Manifest` | `RevisionRequest` | resource documents |
| `/v1/release/status` | `Status` | `ReleaseRequest` | `StatusReport` |
| `/v1/release/diff` | `Diff` | `DiffRequest` | `RevisionDiff` |
| `/v1/release/resources` | `Resources` | `ReleaseRequest` | `[]AppliedResource` |
| `/v1/release/events` | `Events` | `EventsRequest` | `[]Operation`, newest first |
| `/v1/release/events/watch` | `WatchEvents` | `EventsRequest` | event lines |
| `/v1/release/reconcile` | `Reconcile` | `ReconcileRequest` | `ReconcileResult` |
| `/v1/release/pause` | `Pause` | `ReleaseRequest` | `{}` |
| `/v1/release/resume` | `Resume` | `ReleaseRequest` | `{}` |
| `/v1/release/logs` | `Logs` | `LogsRequest` | the log lines; trailers |
| `/v1/release/exec` | `Exec` | `ExecRequest` fields; `Upgrade: karga-exec` | frames |
| `/v1/volume/backup` | `BackupVolume` | `VolumeBackupRequest` | the backup (.tar.gz); trailers |
| `/v1/volume/restore` | `RestoreVolume` | query: the request; body: the backup | lines |
| `/v1/volume/undo-restore` | `UndoRestoreVolume` | `VolumeUndoRestoreRequest` | lines |
| `/v1/gateway/routes` | `ListGatewayRoutes` | `{}` | `[]Exposed` |
| `/v1/gateway/health` | `GetGatewayHealth` | `{}` | `State` |
| `/v1/gateway/settings` | `GetGatewaySettings` | `{}` | `GatewaySettings` |
| `/v1/gateway/diff` | `DiffGateway` | `GatewayDocument` | `GatewayPlan` |
| `/v1/gateway/apply` | `ApplyGateway` | `GatewayApplyRequest` | `GatewayRevision` |
| `/v1/gateway/get` | `GetGateway` | `GatewayGetRequest` | `GatewayDocument` |
| `/v1/gateway/history` | `ListGatewayHistory` | `{}` | `[]GatewayRevision` |

A field the server does not know, or a path, is refused as `incompatible` ("upgrade
karga-server"); a client ignores answer fields it does not know.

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
  payload: stdin, end of stdin, resize (width, height) from the client; stdout, stderr, the exit
  code or an error from the server.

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
