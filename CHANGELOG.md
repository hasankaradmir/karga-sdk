# Changelog

All notable changes are listed here, newest first ([Keep a Changelog](https://keepachangelog.com)).
Only this Go module is tagged; until the first release of karga nothing else carries a version
(D50 in karga-agent's decisions), and changes to it are tagged as patch versions of v0.2. The
history before v0.2.0 is in git.

## [Unreleased]

## [0.2.2] - 2026-12-02

### Changed

- Internal only: the most complex functions are split into smaller ones, with new tests that pin
  their behavior first; `golangci-lint` keeps functions within cognitive complexity 15, nesting 6
  and 60 lines or 40 statements. The exported API and every message are unchanged.

## [0.2.1] - 2026-12-01

### Added

- `.Host.ReleaseSubnets` in templates (`packages.Options.Host`): the range karga-agent gives
  release networks their subnets from, so a package can trust its release proxy's address.
  Rendered without karga-agent it is `packages.DefaultReleaseSubnets` (`10.214.0.0/16`).

### Removed

- v0.0.1 is retracted too (its tag is deleted): `go list -m -versions` lists v0.2.0 and later.

## [0.2.0] - 2026-12-01

The first tagged version: what the karga CLI and karga-agent share. v0.0.1 and v0.1.0 were
published before it and withdrawn; v0.1.0 is retracted.

- **The package format and engine** (`packages`): `Package.yaml` (`apiVersion karga.io/v1alpha1`,
  name, semantic version, runtime), values with a JSON Schema (`writeOnly` values are secrets),
  Go templates with karga's bounded Sprig functions, `Load`, `LoadArchive`, `Lint`, `Render`,
  the content digest (`Package.Digest`), `.kargaignore`, and the masking of secret values in what
  renders. The Redis and Postgres examples.
- **The resources a package renders** (`resource`): Workload, Service, Volume, Network, Config and
  Secret, their decoding and validation, update strategies and the default capabilities.
- **The API** (`api`, `api/server`, `api/apitest`): request, result and view types, the
  `Backend` interface, the unix socket `Client` and the HTTP handler that serves a `Backend`,
  with error kinds that cross the socket (`ErrNotFound`, `ErrConflict`, `ErrInvalid`,
  `ErrIncompatible`, ...) and their reasons. Operations go on when the client goes away. The API
  has no version: a client and a server are built with the same karga-sdk, and a request the
  server does not know is refused as `incompatible`. The protocol is [docs/wire.md](docs/wire.md).

[Unreleased]: https://github.com/hasankaradmir/karga-sdk/compare/v0.2.2...HEAD
[0.2.2]: https://github.com/hasankaradmir/karga-sdk/compare/v0.2.1...v0.2.2
[0.2.1]: https://github.com/hasankaradmir/karga-sdk/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/hasankaradmir/karga-sdk/tree/v0.2.0
