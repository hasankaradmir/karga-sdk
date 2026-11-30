# Compatibility

- **The API:** it has no version until the first release. A karga CLI and a karga-agent work
  together when they are built with the same karga-sdk; a path or a request field karga-agent does
  not know is refused as `incompatible`, never ignored. Any change may break a CLI or a karga-agent
  built with another karga-sdk.
- **Go:** the SDK supports the last two Go releases (`go` in go.mod is the older one); CI tests
  both. karga-agent and the CLI may need a newer one.
- **The Go module:** while it is v0.x, any version may break the Go API; such a break is listed in
  the CHANGELOG. The module starts at v0.0.1. The Go module proxy still holds an earlier, withdrawn
  v0.1.0, so `go get github.com/hasankaradmir/karga-sdk@latest` resolves to it: name the version
  (`@v0.0.1`). The wire protocol is [docs/wire.md](docs/wire.md).
