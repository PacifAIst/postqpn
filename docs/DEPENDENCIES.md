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
| Side effect | Go 1.27 requires **macOS 13 Ventura or later** (affects Phase 3 macOS support; documented in the README) |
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
| `crypto/ecdh` | `X25519()` | Per-session WireGuard static keys. RFC 7748 clamping is applied internally. **VERIFY in Phase 3**: the public key from `ecdh` equals the one wireguard-go derives from the same 32 private bytes |
| `crypto/sha256`, `crypto/hmac` | `sha256.Sum256`, `hmac.New`, `hmac.Equal` | Transcript hashes and key confirmation |
| `crypto/rand` | `rand.Read` | CSPRNG for every secret, nonce and identifier |
| `crypto/subtle` | `ConstantTimeCompare` | Comparing secrets, MACs, session IDs |
| `testing/cryptotest` | `SetGlobalRandom(t *testing.T, seed uint64)` | Makes `crypto/rand` deterministic inside a test; used to generate the PROTOCOL.md test vectors |
| `runtime/secret` | `Do(f func())`, `Enabled() bool` | **Experimental.** Exists only with `GOEXPERIMENT=runtimesecret`, outside the Go 1 compatibility promise. `Do` erases registers and stack only on **linux/amd64 and linux/arm64**; on every other platform it just calls `f` (read in `src/runtime/secret/secret.go`, go1.27.4). Go 1.27 adds: goroutines started inside `Do` also run in secret mode. **Not used by default**; Phase 3 may offer it behind a build flag |
| `net`, `net/netip`, `net/http`, `flag`, `encoding/base32`, `encoding/base64`, `encoding/binary`, `time` | standard | No CLI framework, no logging library |

## 3. `golang.org/x/crypto` (planned, Phase 1)

| | |
|---|---|
| Packages | `chacha20poly1305` (`New` for the control channel, `NewX` for bundles); later `argon2` (Phase 6 passphrase exports) |
| Candidate versions | v0.59.0 (published 2026-11-11), v0.58.0 (2026-10-09) |
| Decision | Pinned at the start of Phase 1: the newest release that is at least two weeks old by then and clean under `govulncheck` |
| Licence | BSD-3-Clause |

Not added to `go.mod` in Phase 0, because no code imports it yet
(`go mod tidy` would remove it).

## 4. wireguard-go (planned, Phase 3)

| | |
|---|---|
| Module | `golang.zx2c4.com/wireguard` |
| Pinned commit | **`v0.0.0-20261024220952-b3bc704ef0ee`** (2026-10-24, latest on 2026-11-23) |
| `go.sum` hashes | `h1:hByBPN/P/BVzJ591rJfvNhdoL94vmBtRbnVw77QJL20=` (module), `h1:rpwXGsirqLqN2L0JDJQlwOboGHmptD5ZD6T2VmcqhTw=` (go.mod) |
| Its `go` directive | 1.23.1 |
| Licence | MIT (SPDX header in every file, `LICENSE` checked) |
| Packages we will use | `device`, `conn`, `tun` |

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

All are AGPL-compatible. They will appear in `go.sum` from Phase 3, and some in
`go.mod` as `// indirect`. **Owner approval needed before Phase 3** (brief
rule 4: the brief only names x/sys).

## 5. `wintun.dll` (planned, Phase 3, Windows full build only)

| | |
|---|---|
| Version | Wintun **0.14.1** (current on wintun.net, 2026-11-23) |
| Download | `https://www.wintun.net/builds/wintun-0.14.1.zip` |
| Zip SHA-256 | `07c256185d6ee3652e09fa55c0b673e2624b565e02c4b9091c79ca7d2f24ef51` (matches the value published on wintun.net; verified locally) |
| Contents | `bin/{amd64,arm,arm64,x86}/wintun.dll`, `include/wintun.h`, `LICENSE.txt`, `README.md` |
| Source licence | GPL-2.0 (per wintun.net) |
| Prebuilt DLL licence | **"Prebuilt Binaries License"** (`LICENSE.txt` in the zip), summarised below |

What the prebuilt-binaries licence allows (VERIFIED by reading `LICENSE.txt`,
not legal advice):

- Redistribution is **allowed without asking** only "insofar as the Software is
  distributed alongside other software that uses the Software only via the
  Permitted API" (the functions in `wintun.h`). wireguard-go uses it exactly
  that way, through `golang.zx2c4.com/wintun`.
- The DLL must not be modified, reverse engineered or have its notices removed.
- The names WireGuard LLC, WireGuard and Wintun must not be used to endorse or
  promote PostQPN without written consent. "Built on WireGuard®" as a factual
  statement in docs is the brief's position; keep Wintun out of marketing.

### ⚠ AGPL interaction (owner decision)

`wintun.dll` is not an AGPL "System Library" (it is not part of Windows), and
its licence is not AGPL-compatible. The FSF's guidance for a GPL-family program
that uses a non-free library outside the system-library exception is that
**the copyright holders add an explicit additional permission** (GPLv3/AGPLv3
section 7) allowing that combination. For PostQPN this means one of:

1. Add a short "wintun.dll linking exception" to the licence notice before
   Phase 3 (and before outside contributions arrive, which ties in with brief
   decision #4, DCO vs CLA), or
2. Do not ship `wintun.dll` and the full Windows tunnel at all (Store "Lite" build
   only), or
3. Get legal advice.

This does not affect Phases 1 and 2, the Linux and macOS builds, or the Store
Lite build (which uses gVisor, Apache-2.0, and no driver).

## 6. Development tools (not module dependencies)

Installed with `GOTOOLCHAIN=go1.27.4 go install …` so they understand the
module's Go version.

| Tool | Version | Notes |
|---|---|---|
| staticcheck | **v0.8.2** (2026.2.2, published 2026-10-12) | `staticcheck ./...` |
| govulncheck | **v1.9.0** (published 2026-10-11) | v1.10.0 (2026-11-17) skipped under the two-week rule; vulnerability **data** is fetched live from vuln.go.dev either way |
| gofmt, go vet | toolchain | |

## 7. Explicitly not used

pion/stun, pion/ice, cobra, viper, any logging framework, UPX. The gVisor stack
is allowed only in the Store Lite build, behind the `lite` build tag (Phase 5).

## 8. Re-verification checklist

| When | Re-check |
|---|---|
| Phase 1 start | Pin x/crypto; `govulncheck`; whether Go 1.27.x has a newer patch |
| Phase 3 start | wireguard-go commit still current and unchanged `conn.Bind`; owner OK on transitive deps; wintun licence decision; `ecdh` vs wireguard-go public key equality |
| Every release | `govulncheck`, toolchain patch level, `go mod verify` |
