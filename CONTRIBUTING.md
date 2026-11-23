# Contributing

> **PostQPN uses a CLA. The CLA text is pending legal review and is not yet
> in effect. Please do not submit pull requests or patches until this notice
> is replaced. Issues and security reports are welcome.**

## Why a CLA

PostQPN accepts contributions only under a Contributor License Agreement
(CLA). The CLA lets the project keep its licence notices consistent, for
example the narrow Wintun linking exception at the end of [LICENSE](LICENSE),
and distribute PostQPN through app stores under their terms.

## What you can do now

- **Report bugs and ideas** as GitHub issues.
- **Review the protocol**: [docs/PROTOCOL.md](docs/PROTOCOL.md), section 16
  lists the open questions.
- **Report security problems privately**: see [SECURITY.md](SECURITY.md). Do
  not open a public issue for them.

## Rules for code (once the CLA is in effect)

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
