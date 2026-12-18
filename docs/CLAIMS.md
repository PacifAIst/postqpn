# Claims checked against the code

What the README and postqpn.com promise, where the code does it, and what
checks it. Kept up to date with each change to a claim; last checked
2026-12-18 at commit 735742a.

| Claim (README, website) | Where in the code | Checked by |
|---|---|---|
| WireGuard itself is not modified; PostQPN only fills its pre-shared key | `internal/session` (installs the key through wireguard-go's IPC), `golang.zx2c4.com/wireguard` unmodified (`go.mod`) | `TestWireGuardOverMuxAndPSKInstall`, `TestRealInterface` |
| A new post-quantum key about every two minutes, from an X-Wing exchange (ML-KEM-768 + X25519) | `internal/pqkex` (Go's `crypto/hpke` X-Wing), PROTOCOL.md section 9 | `TestPumpThreeRounds`, `TestVectors`, `TestVectorPumpResponderMatchesSpec`, `TestInstallTimingVectors` (test vectors in `testdata/vectors/`) |
| The old key is erased | `internal/pqkex` pump install, session close and `postqpn down` | `TestPumpCloseErases`, `TestCloseErasesKeys`, `TestDownErasesKeys` |
| A lost or repeated rekey packet never tears the tunnel down | `internal/pqkex` (only the initiator retransmits; cached replies) | `TestPumpLosesEachMessage`, `TestPumpRandomLoss`, `TestPumpDuplicatesAndReordering`, `TestPumpNeverEncapsulatesTwice`, `TestPumpFailsClosed` |
| Rekeying costs about 0.5 ms of CPU and 2.6 kB | `internal/pqkex` | `BenchmarkPumpRound`, `BenchmarkXWing*` (results in TESTING.md, Intel Core i7-10870H) |
| Both screens show the same safety number when pairing | `internal/pqkex` (from the round-0 transcript) | `TestSafetyNumberFormat`, `TestVectors` |
| Pairing with a one-time invite (text code or file), reply code | `internal/bundle`, `internal/session/flow.go` | `TestInviteJoinText`, `TestInviteJoinMessengerCodes`, `TestInviteJoinFileOverHTTP`, `TestReplyChecksInviteWindow`, `FuzzBundleParser` |
| Finds a direct path through home routers; a relay when it cannot | `internal/session` prober, `internal/relay`, PROTOCOL.md section 8 | `TestProberSchedule`, `TestProbeOrder*`, `TestRelayPathConnects`, `FuzzProber`; the NAT lab in CI (`natlab-order` workflow: easy, hard and carrier NATs) |
| Your VPS as the exit: all traffic through it, IPv6 kept off | `internal/tunnel` (routes, exit on Linux) | `TestExitNode`, `TestRealExitClient`, `TestExitClientDesktop`, `TestExitRefusesUnannouncedPath`, `TestExitRoamingSourceRewriteAttack` |
| DNS through the tunnel on Windows, Android and Linux (systemd-resolved); macOS keeps its DNS servers and says so | `internal/tunnel/allroutes_*.go` | Owner's leak tests on Windows and Android (2026-11-28, ipleak.net); macOS: a printed note, not automated |
| Reconnect without codes, with a key that changes on every reconnect | `internal/remember`, `internal/session/remember.go` | `TestRememberReconnect`, `TestRememberNeedsBoth`, `TestRememberLostWindowNoLockout`, `TestResumeHidesDeviceID`, `FuzzResume`, `TestConnectSendsNoSTUN` |
| Kill switch on Windows (traffic outside the tunnel is blocked, also while reconnecting) | `internal/wfp`, `cmd/postqpn-tray/killswitch_windows.go` | `TestKillSwitch` (administrator CI runners) |
| Start with Windows (also on battery, no stored password) | `cmd/postqpn-tray/autostart_windows.go` | `TestTaskXML`, `TestAutostartTask` (a real task, administrator CI runners) |
| Unauthenticated packets get no answer | `internal/mux` demultiplexing, PROTOCOL.md section 6 | `TestLoopbackDemux`, `FuzzSTUNParser`, `TestReplayWindowExhaustive`, `TestReplayVectors` |
| No account, no telemetry: the apps contact only your server and, while pairing, public STUN servers | whole repository: no analytics or reporting code; STUN servers in `internal/stun` | Code review; CodeQL and Semgrep on every change (`security` workflow) |
| Tested on six platforms | `ci` workflow: Linux, Windows and macOS on x86-64 and ARM64 | `ci` workflow on every push |
| CodeQL and Semgrep security scans on every change | `.github/workflows/security.yml` | The `security` workflow; open alerts in the repository's Security tab (0 on 2026-12-18) |
| Not independently audited | — | Stated in README, SECURITY.md and on the website |

When a claim changes (a feature, a figure, a platform), update the row in
the same commit, with the code and the test that back it.
