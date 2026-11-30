# karga-sdk

The Go module shared by the [karga CLI](https://github.com/hasankaradmir/karga-cli) and
[karga-server](https://github.com/hasankaradmir/karga-server). It holds only what both sides must
agree on:

- **the wire contract**: the API types, error kinds and version, and both ends of the protocol;
- **the package format**: what a package is and how it renders, so `karga template` and
  `karga lint` give the same result as an install, without a server.

Behaviour and policy (state, runtime, plans, defaults) live in karga-server; presentation
(printing, prompts, the scaffold of `karga create`) lives in the CLI.

```console
go get github.com/hasankaradmir/karga-sdk
```

| Package | What it holds |
|---|---|
| `api` | Request, result and view types (`Release`, `Revision`, `Operation`, `Plan`, `Event`, …), error kinds, the API version, the `Backend` interface (the sum of `Deployer`, `Reader`, `Streamer`, `Reconciler` and `GatewayAdmin`), and the unix socket `Client` |
| `api/server` | The HTTP handler that serves a `Backend` (`server.New`), for karga-server; a client does not import it |
| `api/apitest` | Serves a `Backend` on a socket for tests of clients |
| `packages` | The package engine: `Load`, `Lint`, `Render`, `Digest`; package metadata (`Package.yaml`); masking of secret values (`Manifest.Redact`, `RedactedDocuments`) |
| `resource` | The resource kinds a package renders (Workload, Service, Volume, Network, Config, Secret), their decoding and validation, `DefaultCaps` |
| `examples` | Reference packages (Redis, Postgres), used by the tests |

Values, templates and archives are internal to `packages`.

## Rendering a package

```go
p, err := packages.Load("examples/redis")
if err != nil { ... }
m, err := packages.Render(p, packages.Options{ReleaseName: "cache", Sets: []string{"image.tag=7.4"}})
if err != nil { ... }
docs, err := m.RedactedDocuments() // secret values replaced by <redacted>
```

`packages.Lint(path, opts)` returns what is wrong with a package, without a server.

Rendering is bounded so an untrusted package cannot exhaust the server that renders it: `include`
and `tpl` nest at most 100 deep, a render takes at most 10 seconds and writes at most 16 MiB, its
`range` loops run at most 1,000,000 iterations together (the time is checked as they run, so a loop
that writes nothing stops too), and `until`, `untilStep`, `seq`, `repeat`, `indent` and `nindent`
refuse huge results, arguments near the limits of an integer included. No function may return more
than 16 MiB of text or 1,000,000 elements (a value doubled at every step stops there), and `printf`
refuses a width or precision past 16 MiB or taken from an argument (`*`). Render errors show
writeOnly values as `<redacted>`. A package
directory is read without `.git` and without the paths its `.kargaignore` lists; it may hold at
most 10000 files and 32 MiB.

## Talking to karga-server

```go
c := api.NewClient("", api.FromEnv(), api.WithTimeout(30*time.Second)) // $KARGA_SOCKET or /run/karga/karga.sock
defer c.Close()
rels, err := c.List(ctx)
res, err := c.Upgrade(ctx, api.UpgradeRequest{Name: "cache", Package: "./redis",
	Values: api.ValuesInput{Sets: []api.Set{{Expr: "image.tag=7.4"}}}}, func(e api.Event) { ... })
if errors.Is(err, api.ErrNotFound) { ... }
```

`Client` implements `api.Remote` (`api.Backend` and `Version`); karga-server implements
`api.Backend`. Code that needs only part of it takes the smaller interface it uses. Every endpoint
has its own request type (`api.ReleaseRequest`, `api.DiffRequest`, …) with a `Validate` method; the
server checks each request before it reaches the backend (release names are DNS labels that do not
start with `karga`) and answers `api.ErrInvalid` otherwise. Errors keep their kind across the
socket, streamed responses (logs, backups, exec) included: `errors.Is` finds `api.ErrNotFound`,
`api.ErrConflict`, `api.ErrInvalid`, `api.ErrIncompatible`, `api.ErrUnavailable` and
`api.ErrPermission` on the client side, and `api.ReasonOf` says what a conflict is about
(`locked`, `interrupted`, `exists`, `port-in-use`) or that a request needs confirmation. The
package's examples (pkg.go.dev, `go test -run Example ./...`) show a client against a test
server; `api/apitest` serves a `Backend` for a client's tests. [docs/wire.md](docs/wire.md) is the
protocol itself, for a client in another language.

Every request carries the API version `Major.Minor` (`api.Version`, header `Karga-Api`). A client
and a server work together when their Major is the same, whatever their release versions. A minor
version only adds endpoints and request fields whose zero value keeps the old behaviour (optional
request fields are `omitempty`, which a test enforces); a newer client still works with an older
server and gets a message to upgrade it for what it lacks. [COMPATIBILITY.md](COMPATIBILITY.md)
says what each version may change.

## Development

```console
make test lint
```

Changes to the API or the package format are made here first; karga-server and the CLI then
require the new version. Changing `api.Major` breaks every client of an older server.

## License

Apache 2.0, see [LICENSE](LICENSE). Security issues: see [SECURITY.md](SECURITY.md).
