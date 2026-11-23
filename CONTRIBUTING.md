# Contributing

Thank you for your interest in PostQPN.

## Contributor License Agreement (required)

PostQPN accepts contributions only under a **Contributor License Agreement
(CLA)**. The CLA lets the project keep its licence notices consistent, for
example the narrow Wintun linking exception at the end of [LICENSE](LICENSE),
and distribute PostQPN through app stores under their terms.

**The CLA text is still being prepared.** Until it is published here, external
pull requests cannot be merged. Issues, protocol reviews and security reports
are welcome now.

## Before you open a pull request (once the CLA is live)

- Read [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) and, for anything that
  touches the wire format or keys, [docs/PROTOCOL.md](docs/PROTOCOL.md).
  Protocol changes are specified and reviewed before they are coded.
- Never add a dependency without discussing it first
  ([docs/DEPENDENCIES.md](docs/DEPENDENCIES.md)). Never hand-roll a
  cryptographic primitive.
- Every Go file starts with `// SPDX-License-Identifier: AGPL-3.0-only`.
- `gofmt`, `go vet ./...`, `staticcheck ./...`, `govulncheck ./...` and
  `go test ./...` must pass.
- Secrets never appear in logs, errors or status output.

## Security issues

Do not open a public issue; see [SECURITY.md](SECURITY.md).
