# Dependencies

Every dependency PostQPN uses or plans to use, the exact version, why it is
needed, its licence, and what was **verified** against the real toolchain or
source (brief rule 5). Anything not listed here needs the owner's approval
before it is added (brief rule 4).

Last verified: **2026-11-23** (Phase 0).

## Policy

- Cryptographic primitives come only from the Go standard library and
  `golang.org/x/crypto`. PostQPN writes protocol glue (key schedule, message
  formats), never primitives.
- Every module is pinned to an exact version (`go.mod` + `go.sum`); wireguard-go
  is pinned to an exact commit.
- When choosing a new pin, prefer a release that is at least two weeks old,
  unless a newer one fixes a vulnerability that affects us.
- `govulncheck ./...` must be clean at the end of every phase.
- Licences must be compatible with AGPL-3.0-only.

## 1. Go toolchain

| | |
|---|---|
| `go.mod` | `go 1.27.0`, `toolchain go1.27.4` |
| Latest stable on 2026-11-23 | **go1.27.4** (also supported: go1.26.11), from `https://go.dev/dl/?mode=json` |
| Installed system Go on the dev machine | go1.26.5. With `GOTOOLCHAIN=auto` (the default), the `toolchain` line makes `go` download go1.27.4 as a checksum-verified module; the system install is not modified |
| Why not 1.26 | The brief asks for the latest stable release ≥ 1.26. The Go 1.27 release notes list **no changes** to `crypto/hpke`, `crypto/mlkem`, `crypto/ecdh`, `crypto/hkdf` or `net/netip` |
| Side effect | Go 1.27 requires **macOS 13 Ventura or later**. PostQPN therefore supports macOS 13+ only (approved by the owner 2026-11-23; stated in the README) |
| Licence | BSD-3-Clause |

## 2. Standard library APIs (VERIFIED)

Checked with `go doc` and by compiling and running a throwaway program against
the real toolchain (not committed).

### `crypto/hpke`: X-Wing

| API | Verified behaviour |
|---|---|
| `hpke.MLKEM768X25519() KEM` | Doc: "MLKEM768-X25519 (a.k.a. X-Wing) from draft-ietf-hpke-pq". `ID()` = **`0x647a`** |
| `KEM.GenerateKey() (PrivateKey, error)` | Fresh ephemeral key pair. `PrivateKey.Bytes()` = **32 bytes** (seed form) |
| `KEM.NewPublicKey([]byte) (PublicKey, error)` | Parses a received encapsulation key. `PublicKey.Bytes()` = **1216 bytes** |
| `KEM.DeriveKeyPair(ikm []byte) (PrivateKey, error)` | Deterministic key pair (used for test vectors only) |
| `hpke.NewSender(pk, kdf, aead, info) (enc []byte, *Sender, error)` | `enc` = **1120 bytes** (the X-Wing ciphertext) |
| `hpke.NewRecipient(enc, sk, kdf, aead, info) (*Recipient, error)` | |
| `Sender.Export(exporterContext string, length int) ([]byte, error)` and `Recipient.Export(...)` | Both sides got the **same 32-byte secret** in the test run |
| `hpke.HKDFSHA256()` | KDF id `0x0001` |
| `hpke.ExportOnly()` | AEAD id `0xffff`: an HPKE context used only for its exporter |

**Conclusion for brief section 4.1.** `crypto/hpke` exposes an exporter secret
from a single encapsulation (`NewSender` + `ExportOnly` + `Export`). The raw KEM
shared secret is not exposed (the `KEM` interface has unexported methods), and
it does not need to be. **No fallback** to `crypto/mlkem` + `crypto/ecdh` with a
hand-written X-Wing combiner is needed. This removes the riskiest piece of
glue code from the plan.

### Other packages

| Package | API used | Notes |
|---|---|---|
| `crypto/mlkem` | none (reference only) | Verified constants: `EncapsulationKeySize768` = 1184, `CiphertextSize768` = 1088, `SharedKeySize` = 32 |
| `crypto/hkdf` | `Extract(h, secret, salt)`, `Expand(h, prk, info string, keyLength)` | Note the argument order: **secret before salt** |
| `crypto/ecdh` | `X25519()` | Per-session WireGuard static keys. RFC 7748 clamping is applied internally. **VERIFIED (Phase 3, 2026-11-23)**: two wireguard-go devices configured with `ecdh` private keys and each other's `ecdh` public keys complete handshakes and carry traffic (`internal/tunnel` `TestWireGuardOverMuxAndPSKInstall`), so both derive the same public keys |
| `crypto/sha256`, `crypto/hmac` | `sha256.Sum256`, `hmac.New`, `hmac.Equal` | Transcript hashes and key confirmation |
| `crypto/rand` | `rand.Read` | CSPRNG for every secret, nonce and identifier |
| `crypto/subtle` | `ConstantTimeCompare` | Comparing secrets, MACs, session IDs |
| `testing/cryptotest` | `SetGlobalRandom(t *testing.T, seed uint64)` | Makes `crypto/rand` deterministic inside a test; used to generate the PROTOCOL.md test vectors |
| `runtime/secret` | `Do(f func())`, `Enabled() bool` | **Experimental.** Exists only with `GOEXPERIMENT=runtimesecret`, outside the Go 1 compatibility promise. `Do` erases registers and stack only on **linux/amd64 and linux/arm64**; on every other platform it just calls `f` (read in `src/runtime/secret/secret.go`, go1.27.4). Go 1.27 adds: goroutines started inside `Do` also run in secret mode. **Not used by default**; Phase 3 may offer it behind a build flag |
| `net`, `net/netip`, `net/http`, `flag`, `encoding/base32`, `encoding/base64`, `encoding/binary`, `time` | standard | No CLI framework, no logging library |

## 3. `golang.org/x/crypto` (pinned in Phase 1)

| | |
|---|---|
| Pinned | **v0.58.0** (published 2026-10-09); `go.sum` `h1:COkYLr4k7nDI4r6QtMML2AfzeIswWHAJthLS6K/M/54=` |
| Brings in | `golang.org/x/sys` **v0.49.0** (indirect, needed by `chacha20poly1305`'s CPU feature detection); `go.sum` `h1:XbzkgYJHdqh/8m2Uu0W/dQv8nktxx4BFHp1M0gROTXA=` |
| Packages used | `chacha20poly1305`: `New` (control channel), `NewX` (bundles). Later `argon2` (Phase 6 passphrase exports) |
| Why not v0.59.0 | Published 2026-11-11, under two weeks old when Phase 1 started |
| Licence | BSD-3-Clause |

**govulncheck (2026-11-23): our code is affected by 0 vulnerabilities**
(symbol and package level clean). It reports one *module-level* advisory,
GO-2026-5932: "the `golang.org/x/crypto/openpgp` package is unmaintained,
unsafe by design". PostQPN never imports `openpgp` (`go list -deps` confirms),
so the advisory cannot affect it. The module version without the advisory is
v0.59.0.

**Decision (owner, 2026-11-23). Settled: do not re-discuss.** Move
x/crypto to **v0.59.0 during Phase 3, on or after 2026-11-25**. Why that
date: the project's pinning rule (Policy, above) prefers releases at least two
weeks old, so that a bad or compromised release has time to be noticed before
we depend on it. v0.59.0 was published on 2026-11-11, so it reaches two weeks
on 2026-11-25. The rule's exception (a newer release that fixes a
vulnerability *affecting us*) does not apply: GO-2026-5932 concerns a package
PostQPN never imports. Until then, v0.58.0 stays, and govulncheck's one
module-level note is expected.

## 4. wireguard-go (planned, Phase 3)

| | |
|---|---|
| Module | `golang.zx2c4.com/wireguard` |
| Pinned commit | **`v0.0.0-20261024220952-b3bc704ef0ee`** (2026-10-24, latest on 2026-11-23) |
| `go.sum` hashes | `h1:hByBPN/P/BVzJ591rJfvNhdoL94vmBtRbnVw77QJL20=` (module), `h1:rpwXGsirqLqN2L0JDJQlwOboGHmptD5ZD6T2VmcqhTw=` (go.mod) |
| Its `go` directive | 1.23.1 |
| Licence | MIT (SPDX header in every file, `LICENSE` checked) |
| Packages we will use | `device`, `conn`, `tun` |

### Exact Phase 3 pins (confirmed 2026-11-23)

Resolved by Go's minimal version selection in a throwaway module with
exactly PostQPN's Phase 3 imports (`x/crypto/chacha20poly1305`,
`wireguard/conn`, `wireguard/device`, `wireguard/tun`), built with go1.27.4.

| Module | Pin | Published | Why this version |
|---|---|---|---|
| `golang.zx2c4.com/wireguard` | **`v0.0.0-20261024220952-b3bc704ef0ee`** | 2026-10-24 | Newest commit, re-checked 2026-11-23 |
| `golang.org/x/crypto` | **v0.59.0** (from 2026-11-25; v0.58.0 until then) | 2026-11-11 | Section 3 |
| `golang.org/x/sys` | **v0.50.0** with x/crypto v0.59.0 (v0.49.0 with v0.58.0) | 2026-11-06 | Required by x/crypto; wireguard-go itself asks only for v0.32.0 |
| `golang.org/x/net` | **v0.62.0** with x/crypto v0.59.0 (v0.60.0 with v0.58.0) | 2026-10-27 | Required by x/crypto; wireguard-go itself asks only for v0.39.0 |
| `golang.zx2c4.com/wintun` | `v0.0.0-20230126152724-0fa3db229ce2` | 2023-01-26 | Required by wireguard-go (Windows only) |

`govulncheck` on that module graph: **no vulnerabilities** with x/crypto
v0.59.0 (the GO-2026-5932 module note disappears). gVisor, google/btree and
x/time appear only as `go.sum` checksum lines (section 4, "gVisor stays
out").

### `conn.Bind` at the pinned commit (VERIFIED, `conn/conn.go`)

```go
type ReceiveFunc func(packets [][]byte, sizes []int, eps []Endpoint) (n int, err error)

type Bind interface {
    Open(port uint16) (fns []ReceiveFunc, actualPort uint16, err error)
    Close() error                       // all fns must then return net.ErrClosed
    SetMark(mark uint32) error          // SO_MARK; no-op outside Linux
    Send(bufs [][]byte, ep Endpoint) error
    ParseEndpoint(s string) (Endpoint, error)
    BatchSize() int                     // conn.IdealBatchSize = 128
}

type Endpoint interface {
    ClearSrc()
    SrcToString() string
    DstToString() string
    DstToBytes() []byte                 // used for mac2 cookies
    DstIP() netip.Addr
    SrcIP() netip.Addr
}
```

Optional interfaces: `BindSocketToInterface` (wireguard-windows) and
`PeekLookAtSocketFd` (Android). The mux (docs/ARCHITECTURE.md) is designed so
its receive path can return one `ReceiveFunc` per address family and deliver
only WireGuard-classified datagrams to it.

### UAPI pre-shared key (VERIFIED, `device/uapi.go`)

`Device.IpcSet(uapiConf string) error` accepts `preshared_key=<64 hex>` inside a
peer section (handled at line 329; read back at line 104 in `IpcGet`). The PSK
lives in `peer.handshake.presharedKey` and is used at the **next** handshake.
Changing it does not touch the current session keys. PROTOCOL.md section 9.7
relies on this.

### ⚠ Transitive dependencies not listed in the brief

wireguard-go's own `go.mod` requires more than `golang.org/x/sys`:

| Module | Version in wireguard-go's go.mod | Licence | Why it is there | Compiled into the default build? |
|---|---|---|---|---|
| `golang.org/x/crypto` | v0.37.0 (MVS raises it to our pin) | BSD-3-Clause | Noise, ChaCha20-Poly1305, BLAKE2s | Yes |
| `golang.org/x/net` | v0.39.0 | BSD-3-Clause | `conn/bind_std.go` batch I/O (`ipv4`/`ipv6` packages) | Yes |
| `golang.org/x/sys` | v0.32.0 | BSD-3-Clause | syscalls | Yes |
| `golang.zx2c4.com/wintun` | v0.0.0-20230126152724-0fa3db229ce2 | MIT | Go loader for `wintun.dll` (`tun/tun_windows.go`) | Windows only |
| `gvisor.dev/gvisor` | v0.0.0-20250503011706-39ed1f5ac29c | Apache-2.0 | Userspace TCP/IP stack for `tun/netstack` | **No**, only if `tun/netstack` is imported (the Store "Lite" build) |
| `github.com/google/btree` | v1.1.2 (indirect, via gVisor) | Apache-2.0 | | Lite build only |
| `golang.org/x/time` | v0.7.0 (indirect, via gVisor) | BSD-3-Clause | | Lite build only |

All are AGPL-compatible. **Owner decision (2026-11-23): x/net, x/time,
google/btree and the Wintun Go loader are approved. gVisor must never be in the
default build**; it is allowed only in the Store "Lite" build behind a build
tag (brief section 9).

**Direct use of x/net (Phase 3, 2026-11-23):** `internal/tunnel` imports
`golang.org/x/net/route` on macOS only (`routes_darwin.go`) to read the IPv4
route table for overlay collisions (PROTOCOL.md 9.8). It is the same,
already approved module at the same pin; no new module entered `go.mod`.
Linux reads `/proc/net/route` and Windows runs `route print -4`, with the
standard library only.

### gVisor stays out of the default build (VERIFIED 2026-11-23)

Checked with a throwaway module that imports exactly what the Phase 3 default
build will import (`wireguard/conn`, `wireguard/device`, `wireguard/tun`) at
the pinned commit, built with go1.27.4:

- **(a) Does `wireguard-go/tun` pull gVisor in unconditionally? No.** In the
  whole module only two files import `gvisor.dev/...`: `tun/netstack/tun.go`
  (the separate `tun/netstack` package) and `tun/offload_linux_test.go` (a
  test file, never compiled into a binary). The `tun` package itself does not
  import gVisor on any OS.
- **(b) How the default build excludes it.** Simply by never importing
  `golang.zx2c4.com/wireguard/tun/netstack`. Go compiles only packages that
  are imported. The Lite build (Phase 5) will import `tun/netstack` only
  from files guarded by `//go:build lite`, so the default build cannot reach
  it.
- **(c) `go list -deps` result.** For linux, windows and darwin, each on amd64
  and arm64: **0** packages matching `gvisor` or `netstack`. After
  `go mod tidy`, gVisor is not even an `// indirect` requirement in `go.mod`
  (only wireguard, x/crypto, x/net, x/sys and wintun are).
- **One honest caveat:** `go.sum` *does* list checksum lines for gVisor,
  google/btree and x/time. `go mod tidy` records the checksums of modules that
  the **tests** of imported packages need (here, the Linux offload test in
  `tun`). Checksum lines do not compile anything into the binary.
- **Enforced:** from Phase 3, CI runs
  `go list -deps ./cmd/postqpn | grep -i -E 'gvisor|netstack'` for each target
  OS and fails if it prints anything. Today the check trivially passes (no
  wireguard-go import yet) and is already in CI.

## 5. `wintun.dll` (Phase 3, Windows full build only)

| | |
|---|---|
| Version | Wintun **0.14.1** (current on wintun.net, 2026-11-23) |
| Download | `https://www.wintun.net/builds/wintun-0.14.1.zip` |
| Zip SHA-256 | `07c256185d6ee3652e09fa55c0b673e2624b565e02c4b9091c79ca7d2f24ef51` (matches the value published on wintun.net; verified locally) |
| Contents | `bin/{amd64,arm,arm64,x86}/wintun.dll`, `include/wintun.h`, `LICENSE.txt`, `README.md` |
| Source code licence | **GPL-2.0** (repository `COPYING`; wintun.net: "The source code is provided under the GPL 2.0"). Open source: anyone can inspect and build it, but only WireGuard LLC's signed DLLs load on normal Windows (driver signing) |
| `wintun.h` header | **GPL-2.0 OR MIT** (its SPDX line) |
| Prebuilt DLL licence | **"Prebuilt Binaries License"** (`LICENSE.txt` in the zip). wintun.net: "released under a more permissive license than GPL 2.0"; the signed DLLs "may be distributed with your software" and are "the only supported way of distributing Wintun". Not copyleft: it places no obligations on the software it ships with |
| Trademark | "Wintun™ is a trademark of Jason A. Donenfeld" (wintun.net) |

**The Prebuilt Binaries License, clause by clause** (re-read from the
checksum-verified zip on 2026-11-24; not legal advice):

| Clause | Text (abridged only where marked …) | PostQPN |
|---|---|---|
| 1 Definitions | "Software" means "the precise contents of the 'wintun.dll' files that are included in the .zip file … as downloaded from wintun.net/builds" | `dist/phase3` ships the DLLs byte for byte (checksums in SHA256SUMS) |
| 2 Grant | "a non-exclusive and non-transferable right to use Software for lawful purposes under certain obligations and limited rights" | — |
| 3a | must not "reverse engineer, decompile, disassemble, extract from, or otherwise modify the Software" | Unmodified |
| 3b | must not "modify or create derivative work based upon Software in whole or in parts, except insofar as only the API interfaces of the 'wintun.h' file distributed alongside the Software (the 'Permitted API') are used" | PostQPN reaches the DLL only through wireguard-go's loader `golang.zx2c4.com/wintun`, which imports exactly the 14 functions `wintun.h` declares (WintunCreateAdapter, WintunOpenAdapter, WintunCloseAdapter, WintunDeleteDriver, WintunGetAdapterLUID, WintunGetRunningDriverVersion, WintunSetLogger, WintunStartSession, WintunEndSession, WintunGetReadWaitEvent, WintunReceivePacket, WintunReleaseReceivePacket, WintunAllocateSendPacket, WintunSendPacket). VERIFIED 2026-11-24 |
| 3c | must not "remove any proprietary notices, labels, or copyrights" | The DLL is unmodified and its `LICENSE.txt` ships next to it as `wintun-LICENSE.txt` |
| 3d | must not "resell, redistribute, … or otherwise transfer rights of the Software without the prior written consent of WireGuard LLC, **except insofar as the Software is distributed alongside other software that uses the Software only via the Permitted API**" | The carve-out applies (see 3b): no consent needed |
| 3e | must not use the names WireGuard LLC, WireGuard, Wintun or its contributors "to endorse or promote products derived from the Software without specific prior written consent" | Factual attribution only ("Wintun 0.14.1 by WireGuard LLC, unmodified"); keep Wintun out of marketing |
| 4, 5 | No warranty; limitation of liability | — |
| 6 Termination | ends automatically if the terms are broken; then all copies must be deleted and distribution must stop | Keep 3a–3e |
| 7, 8 | Severability; WireGuard LLC may change "licensing terms" | Applies to future releases; we pin 0.14.1 by checksum |

**Residual risks on Wintun's side** (for the lawyer, low): the grant is
"non-transferable" and addressed to whoever downloaded the zip, while 3d
lets the DLL travel with other software; the licence does not say in so many
words that PostQPN's users receive their own grant (shipping `LICENSE.txt`
next to the DLL is the usual practice). "Only via the Permitted API" stays
true only while the loader calls nothing beyond `wintun.h`; a future
wireguard-go update should be re-checked with the grep above.

### AGPL interaction (decided 2026-11-23, re-checked 2026-11-24)

There are two separate questions, and they have different answers.

1. **Does Wintun's licence allow shipping `wintun.dll` with an
   AGPL-3.0-only program?** **Yes** (clause 3d's carve-out, verified above).
   Wintun's licence asks nothing of PostQPN's own licence.
2. **Does the AGPL allow PostQPN's object code to be conveyed combined with
   `wintun.dll`, without an extra permission?** **Not clearly**, and this is
   what the exception is for. The AGPL's "Corresponding Source" of an
   executable includes "the source code for shared libraries and dynamically
   linked subprograms that the work is specifically designed to require".
   Only "System Libraries" are excluded, meaning parts of the normal packaging
   of an operating system's major component; `wintun.dll` is not shipped with
   Windows, so it is not one. Its source exists but only under GPL-2.0, which
   cannot be relicensed under AGPL-3.0, and the binary's own licence forbids
   modification and reverse engineering, which are "further restrictions"
   (AGPL section 10). The FSF's guidance for a GPL-family program that needs
   a library outside the system-library exception is for **the copyright
   holders to add an explicit additional permission** (section 7) allowing
   that combination. Whether dynamic loading creates a combined work at all
   is a contested legal question; the permission makes it moot.

Who needs the permission: not the owner while the owner holds all the
copyright (a licensor is not bound by their own licence). It matters for
**everyone else who redistributes the Windows package** (mirrors, package
managers such as winget or Scoop in Phase 5, anyone passing the zip on), and
for the owner's own distribution once outside contributions licensed only
under AGPL-3.0 exist (the CLA can also cover that case). Withdrawing the
permission would leave those redistributors exposed; keeping it costs
nothing. **Recommendation: keep it** and let the lawyer (OWNER_TASKS.md T6)
confirm whether it is needed and whether the wording is sufficient.

**Owner decision:** contributions go under a CLA (brief decision #4), and a
narrow **Wintun linking exception** is appended to [LICENSE](../LICENSE) and
summarised in the README. It names only the unmodified `wintun.dll`, used
through `wintun.h`; further libraries need an explicit, named addition; all
PostQPN code stays AGPL-3.0-only. The wording follows the FSF's template for
GPL-incompatible libraries. It is marked **DRAFT, pending legal review**
(OWNER_TASKS.md T6), and must be reviewed before anyone other than the owner
receives a Windows build with `wintun.dll` and before the first external
contribution.

This does not affect Phases 1 and 2, the Linux and macOS builds, or the Store
Lite build (which uses gVisor, Apache-2.0, and no driver).

**CI use.** The `tunnel-os` CI job downloads `wintun-0.14.1.zip` from
wintun.net, refuses it unless its SHA-256 equals the value above, and copies
`bin/amd64/wintun.dll` into the Windows runner's System32 to test the real
interface. That is use, not redistribution: nothing from the zip is
committed or published.

## 6. Development tools (not module dependencies)

Installed with `GOTOOLCHAIN=go1.27.4 go install …` so they understand the
module's Go version.

| Tool | Version | Notes |
|---|---|---|
| staticcheck | **v0.8.2** (2026.2.2, published 2026-10-12) | `staticcheck ./...` |
| govulncheck | **v1.9.0** (published 2026-10-11) | v1.10.0 (2026-11-17) skipped under the two-week rule; vulnerability **data** is fetched live from vuln.go.dev either way |
| gofmt, go vet | toolchain | |

CI (`.github/workflows/ci.yml`) pins its actions by commit SHA:
`actions/checkout` v7.0.1 = `3d3c42e5aac5ba805825da76410c181273ba90b1`
(2026-07-20) and `actions/setup-go` v7.0.0 =
`b7ad1dad31e06c5925ef5d2fc7ad053ef454303e` (2026-07-16; v7.1.0 of 2026-11-17
skipped under the two-week rule). CI runs staticcheck and govulncheck with
`go run` at the versions above.

## 7. Explicitly not used

pion/stun, pion/ice, cobra, viper, any logging framework, UPX. The gVisor stack
is allowed only in the Store Lite build, behind the `lite` build tag (Phase 5).

## 8. Re-verification checklist

| When | Re-check |
|---|---|
| Phase 1 start | ✔ Done 2026-11-23: x/crypto v0.58.0, x/sys v0.49.0; go1.27.4 still the latest patch |
| Phase 3 start | Re-pin x/crypto to ≥ v0.59.0 (clears GO-2026-5932) |
| Phase 3 start | wireguard-go commit still current and unchanged `conn.Bind`; owner OK on transitive deps; wintun licence decision; `ecdh` vs wireguard-go public key equality |
| Every release | `govulncheck`, toolchain patch level, `go mod verify` |
