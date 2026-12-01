# Changelog

All notable changes are listed here, newest first ([Keep a Changelog](https://keepachangelog.com)).
Only this Go module is tagged; until the first release of karga nothing else carries a version
(D50 in karga-agent's decisions), and changes to it are tagged as patch versions of v0.2. The
history before v0.0.1 is in git.

## [Unreleased]

## [0.2.0] - 2026-12-01

### Changed

- `api.ErrIncompatible`'s message is `incompatible` (was `incompatible API version`): the API has
  no version.
- The documentation names what exists: the README's render example compiles, docs/wire.md lists
  the exec request's fields, the frame types and the answer to another method than POST.

### Removed

- v0.1.0, published before the first release, is retracted (`retract` in go.mod), so
  `go get github.com/hasankaradmir/karga-sdk@latest` resolves to this version or a later one.

## [0.0.1] - 2026-11-30

The first tagged version: what the karga CLI and karga-agent share.

- **The package format and engine** (`packages`): `Package.yaml` (`apiVersion karga.io/v1alpha1`,
  name, semantic version, runtime), values with a JSON Schema (`writeOnly` values are secrets),
  Go templates with karga's bounded Sprig functions, `Load`, `LoadArchive`, `Lint`, `Render`,
  the content digest (`Package.Digest`), `.kargaignore`, and the masking of secret values in what renders. The Redis and
  Postgres examples.
- **The resources a package renders** (`resource`): Workload, Service, Volume, Network, Config and
  Secret, their decoding and validation, update strategies and the default capabilities.
- **The API** (`api`, `api/server`, `api/apitest`): request, result and view types, the
  `Backend` interface, the unix socket `Client` and the HTTP handler that serves a `Backend`,
  with error kinds that cross the socket (`ErrNotFound`, `ErrConflict`, `ErrInvalid`,
  `ErrIncompatible`, ...) and their reasons. Operations go on when the client goes away. The API
  has no version: a client and a server are built with the same karga-sdk, and a request the
  server does not know is refused as incompatible. The protocol is [docs/wire.md](docs/wire.md).

[Unreleased]: https://github.com/hasankaradmir/karga-sdk/compare/v0.2.0...HEAD
[0.2.0]: https://github.com/hasankaradmir/karga-sdk/compare/v0.0.1...v0.2.0
[0.0.1]: https://github.com/hasankaradmir/karga-sdk/tree/v0.0.1
