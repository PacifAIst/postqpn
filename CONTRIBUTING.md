# Contributing

PostQPN is licensed under the [MIT License](LICENSE). By submitting a pull
request or patch, you agree that your contribution is licensed under the
same MIT License. There is no separate agreement to sign.

## What you can do

- **Report bugs and ideas** as GitHub issues.
- **Review the protocol**: [docs/PROTOCOL.md](docs/PROTOCOL.md), section 16
  lists the open questions.
- **Report security problems privately**: see [SECURITY.md](SECURITY.md). Do
  not open a public issue for them.
- **Send code**: for anything larger than a small fix, open an issue first.
  The project is developed in phases ([docs/PROGRESS.md](docs/PROGRESS.md)),
  and the protocol is frozen: changes need the owner's approval.

## Rules for code

- Read [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) and, for anything that
  touches the wire format or keys, [docs/PROTOCOL.md](docs/PROTOCOL.md).
  Protocol changes are specified and reviewed before they are coded.
- Never add a dependency without discussing it first
  ([docs/DEPENDENCIES.md](docs/DEPENDENCIES.md)). Dependencies compiled into
  the binary must have a permissive licence (MIT, BSD, ISC, Apache-2.0).
  Never hand-roll a cryptographic primitive.
- Every Go file starts with `// SPDX-License-Identifier: MIT`.
- `gofmt`, `go vet ./...`, `staticcheck ./...`, `govulncheck ./...` and
  `go test ./...` must pass.
- **New behaviour comes with automated tests**, and a bug fix with a test
  that fails without the fix. CI (`.github/workflows/ci.yml`) runs the
  tests on six platforms, plus fuzzing, the race detector and a NAT lab.
- The security scanners (`.github/workflows/security.yml`: CodeQL, Semgrep,
  Snyk) run on every pull request; new findings in the Security tab are
  fixed or explained before a merge.
- Secrets never appear in logs, errors or status output.

## Reporting bugs

Open a GitHub issue with what you did, what you expected, what happened,
the program's version (`postqpn version`, or the version under the app's
Donate button) and your system. Paste the output with addresses removed
(`--report FILE` writes a copy with them redacted). Issues are answered as
soon as possible, normally within two weeks.
