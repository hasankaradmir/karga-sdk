# Compatibility

- **API version (`api.Major`.`api.Minor`):** a karga CLI and a karga-server work together when their
  Major is the same. A Minor only adds endpoints, request fields whose zero value keeps the old
  behaviour, and answer fields. Renaming or removing a field or an endpoint, or changing what one
  means, raises the Major.
- **Deprecation:** what a Major removes is marked `// Deprecated:` and in the CHANGELOG for at least
  one Minor before. API 6 is the first Major under this rule; the move from API 5 to 6 was not.
- **Go:** the SDK supports the last two Go releases (`go` in go.mod is the older one); CI tests
  both. karga-server and the CLI may need a newer one.
- **The Go module:** while it is v0.x, a minor version may break the Go API; from v1 only a major
  version does; such a break is listed in the CHANGELOG without a deprecation period. The wire
  protocol is [docs/wire.md](docs/wire.md).
