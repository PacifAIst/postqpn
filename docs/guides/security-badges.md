# Security scanners and badges

What runs, what the owner sets up once, and how to get each badge.

| Scanner | Where | Needs |
|---|---|---|
| **CodeQL** (Go, Java, Python, the workflows; `security-extended` queries) | `.github/workflows/security.yml`, job "CodeQL (…)" | Nothing: free for public repositories |
| **Semgrep** (public rule packs `p/golang`, `p/java`, `p/secrets`, `p/github-actions`, no account, metrics off) | same workflow, job "Semgrep" | Nothing |
| **Snyk** (the Go dependencies) | same workflow, job "Snyk" | A free Snyk account and the `SNYK_TOKEN` secret (step 3) |
| **OpenSSF Best Practices** (self-certification) | bestpractices.dev | A one-time form (step 4) |
| **Cejel** trust certificate (optional, all three SARIF files in one badge) | jobs "Cejel trust certificate" and "Publish the trust badge" | Nothing; published to the `badges` branch |

All results appear under the repository's **Security > Code scanning**.
They do not block a push: they are triaged there (fixed, or dismissed with
a reason).

## Owner steps (once)

### 1. Turn on private vulnerability reporting (required)

`SECURITY.md` sends reporters to GitHub's private reporting, but it is
**off** on this repository (checked 2026-12-14). Turn it on: repository
**Settings > Security > Advisories > Private vulnerability reporting >
Enable** (on older layouts: Settings > Code security). Without it, the
link in SECURITY.md fails and OpenSSF's "private vulnerability report"
criterion is not met.

Optional, same page: **Dependabot alerts** (free; the Go modules are
already checked by govulncheck in CI and by Snyk).

### 2. Nothing to do for CodeQL and Semgrep

They start with the first push of `security.yml`. CodeQL's "default setup"
must stay **off** (it is: "not-configured"), because this workflow is the
advanced setup and GitHub refuses results from both at once.

### 3. Snyk

1. Go to <https://app.snyk.io/login>, sign up **with GitHub** (free plan).
2. **Add project > GitHub**, allow access to `PacifAIst/postqpn` only, and
   import it. Snyk reads `go.mod` and shows the dependency findings.
3. Make a token: your account (bottom left) **> Account settings >
   Auth Token > click to show**, copy it. (A *service account* token from
   the organisation's settings is better if you have that option: it is not
   tied to your login.)
4. On GitHub: **Settings > Secrets and variables > Actions > New repository
   secret**, name `SNYK_TOKEN`, paste the token, **Add secret**.
5. Re-run the newest "security" run (Actions > security > Re-run all
   jobs). The Snyk job now tests the dependencies, uploads its SARIF and
   runs `snyk monitor`, which keeps the dashboard (and badge) current.

Badge: in the Snyk project, **Settings** (or the "…" menu) **> Badge**
gives the Markdown; for a public GitHub repository it is the one in the
snippets below.

### 4. OpenSSF Best Practices badge (Passing)

1. Open <https://www.bestpractices.dev/>, **Get Your Badge Now!**, log in
   with **GitHub**.
2. **Add project**: choose `PacifAIst/postqpn` (homepage: the repository
   URL until postqpn.com is live). Submit. You get a project number: the
   badge URL is `https://www.bestpractices.dev/projects/NUMBER/badge`.
3. Fill in the "Passing" form. For each criterion choose **Met** (or
   **N/A**) and paste the evidence URL from this table (all under
   `https://github.com/PacifAIst/postqpn/blob/main/` unless shown):

| Criterion (short name) | Answer | Evidence |
|---|---|---|
| description_good, interact | Met | `README.md` (what it is, guides); issues |
| contribution, contribution_requirements | Met | `CONTRIBUTING.md` (rules for code, tests, reviews) |
| floss_license, license_location | Met | MIT, `LICENSE` at the top level |
| documentation_basics, documentation_interface | Met | `docs/guides/README.md`, `docs/PROTOCOL.md`, `postqpn help` |
| sites_https | Met | GitHub (HTTPS only) |
| discussion | Met | GitHub issues (public, searchable, with URLs) |
| english | Met | All documentation is in English |
| maintained | Met | Commit history; `docs/PROGRESS.md` |
| repo_public, repo_track, repo_interim, repo_distributed | Met | Public Git repository on GitHub |
| version_unique, version_semver | Met for commits now; **N/A until the first release** (README: "no release yet"); `postqpn version` prints `0.1.0+<commit>` | `CHANGELOG.md` |
| release_notes, release_notes_vulns | N/A until the first release; `CHANGELOG.md` is kept from the start | `CHANGELOG.md` |
| report_process, report_tracker, report_responses, enhancement_responses, report_archive | Met | `CONTRIBUTING.md` "Reporting bugs"; GitHub issues |
| vulnerability_report_process, vulnerability_report_private | Met **after step 1** | `SECURITY.md` |
| vulnerability_report_response | Met (answer within 14 days; consider writing that number into `SECURITY.md`) | `SECURITY.md` |
| build, build_common_tools, build_floss_tools | Met | `go build ./...`; Go toolchain; `android/build.sh` (SDK tools, no Gradle) |
| test, test_invocation, test_most | Met | `go test ./...`; `docs/TESTING.md`; CI on six platforms |
| test_continuous_integration | Met | `.github/workflows/ci.yml` |
| test_policy, tests_are_added, tests_documented_added | Met | `CONTRIBUTING.md` ("New behaviour comes with automated tests"); recent commits add a test with each fix (`docs/PROGRESS.md`) |
| warnings, warnings_fixed, warnings_strict | Met | `go vet` for six targets, `staticcheck`, `gofmt` in CI |
| know_secure_design, know_common_errors | Met | `docs/THREAT_MODEL.md`, `docs/PROTOCOL.md` (security analysis, fail-closed design) |
| crypto_published, crypto_call, crypto_floss, crypto_keylength, crypto_working, crypto_weaknesses, crypto_pfs, crypto_password_storage, crypto_random | Met (crypto_password_storage: N/A, no passwords) | Only standard primitives from Go's standard library and `x/crypto` (X-Wing ML-KEM-768+X25519, ChaCha20-Poly1305, HKDF-SHA256, WireGuard); no hand-rolled primitives (`CONTRIBUTING.md`); keys from `crypto/rand`; forward secrecy from the 2-minute rekeying (`docs/PROTOCOL.md`) |
| delivery_mitm, delivery_unsigned | Met | Downloads over HTTPS from GitHub; `SHA256SUMS` in the desktop download, checked by `run.bat`/`run.sh` |
| vulnerabilities_fixed_60_days, vulnerabilities_critical_fixed | Met | `govulncheck` in CI; 2026-12-14 security update within a week (`docs/DEPENDENCIES.md` 5c) |
| no_leaked_credentials | Met | No keys in the repository; GitHub secret scanning and push protection are on |
| static_analysis, static_analysis_common_vulnerabilities, static_analysis_fixed, static_analysis_often | Met | CodeQL and Semgrep on every push (`security.yml`), staticcheck and govulncheck in CI |
| dynamic_analysis, dynamic_analysis_unsafe, dynamic_analysis_enable_assertions, dynamic_analysis_fixed | Met (unsafe: N/A: the project is written in Go, a memory-safe language; `unsafe` appears only in two Windows API wrappers, `internal/control/control_windows.go` and `internal/tunnel/allroutes_windows.go`, exercised by the Windows CI tests; `wintun.dll` is a third-party binary) | Fuzzing of every parser in CI (`ci.yml` "short fuzz runs"), the race detector |

4. Save. When every MUST is Met or N/A, the badge turns "passing".

### 5. Cejel (optional)

Nothing to set up. After the first "security" run on `main`, the job
**Publish the trust badge** pushes the certificate and badge files to the
`badges` branch. `certificate.html` there is the full report; the badge is
served through shields.io from that branch's JSON file (snippet below).
A Cejel certificate is a summary of the scanners' evidence, not a security
certification.

## README snippets

At the very top of `README.md`, under the title (already there for the
badges that work without an account):

```markdown
[![CodeQL](https://img.shields.io/github/check-runs/PacifAIst/postqpn/main?nameFilter=CodeQL%20%28go%29&label=CodeQL)](https://github.com/PacifAIst/postqpn/actions/workflows/security.yml)
[![Semgrep](https://img.shields.io/github/check-runs/PacifAIst/postqpn/main?nameFilter=Semgrep&label=Semgrep)](https://github.com/PacifAIst/postqpn/actions/workflows/security.yml)
[![Snyk](https://snyk.io/test/github/PacifAIst/postqpn/badge.svg)](https://snyk.io/test/github/PacifAIst/postqpn)
[![OpenSSF Best Practices](https://www.bestpractices.dev/projects/NUMBER/badge)](https://www.bestpractices.dev/projects/NUMBER)
[![Cejel trust certificate](https://img.shields.io/endpoint?url=https%3A%2F%2Fraw.githubusercontent.com%2FPacifAIst%2Fpostqpn%2Fbadges%2Fbadge.json)](https://github.com/PacifAIst/postqpn/blob/badges/certificate.html)
```

The CodeQL and Semgrep badges use GitHub's check runs on `main` (green
when the scan ran successfully; the findings themselves are in the
Security tab). The workflow as a whole has GitHub's own badge too:
`https://github.com/PacifAIst/postqpn/actions/workflows/security.yml/badge.svg`.
Replace `NUMBER` after step 4; the Cejel line works after step 5.

## Badges on a website (postqpn.com)

The badge images are plain HTTPS images, so a website shows them the same
way:

```html
<a href="https://github.com/PacifAIst/postqpn/actions/workflows/security.yml">
  <img src="https://img.shields.io/github/check-runs/PacifAIst/postqpn/main?nameFilter=CodeQL%20%28go%29&label=CodeQL" alt="CodeQL" height="20">
</a>
```

shields.io can restyle any of them: add `&style=flat-square` or
`&style=for-the-badge`, and `&labelColor=0B3D5C&color=5FD3C6` for the logo
colours. If the site's Content Security Policy is strict, allow
`img-src https://img.shields.io https://snyk.io https://www.bestpractices.dev`.
