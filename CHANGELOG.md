# Changelog

All notable changes are listed here, newest first ([Keep a Changelog](https://keepachangelog.com)).
Only this Go module is tagged; until the first release of karga nothing else carries a version
(D50 in karga-agent's decisions). The history before v0.0.1 is in git.

## [Unreleased]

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
- The Go module proxy still holds an earlier, withdrawn v0.1.0: require `@v0.0.1` by name
  ([COMPATIBILITY.md](COMPATIBILITY.md)).

[Unreleased]: https://github.com/hasankaradmir/karga-sdk/compare/v0.0.1...HEAD
[0.0.1]: https://github.com/hasankaradmir/karga-sdk/tree/v0.0.1
