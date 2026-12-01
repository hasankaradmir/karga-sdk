# Compatibility

- **The API:** it has no version until the first release. A karga CLI and a karga-agent work
  together when they are built with the same karga-sdk; a path or a request field karga-agent does
  not know is refused as `incompatible`, never ignored. Any change may break a CLI or a karga-agent
  built with another karga-sdk.
- **Go:** the SDK supports the last two Go releases (`go` in go.mod is the older one); CI tests
  both. karga-agent and the CLI may need a newer one.
- **The Go module:** while it is v0.x, any version may break the Go API; such a break is listed in
  the CHANGELOG. The current line is v0.2: changes are tagged as patch versions (v0.2.1, v0.2.2,
  ...), breaking ones included, until the first release of karga. v0.0.1 and v0.1.0 were withdrawn and
  are retracted; the Go module proxy still serves them to whoever names them. The wire protocol is
  [docs/wire.md](docs/wire.md).
