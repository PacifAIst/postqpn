# PostQPN for Android (test app)

A simple app so that anyone can join a PostQPN pairing from a phone
(owner, 2026-11-28). It is a thin screen around the same Go core as the
command line (package `mobile`): pairing, NAT traversal, the relay, the
post-quantum key exchange and the exit node are the same code.

**Status: a test build.** Experimental, unaudited, not in any app store.
The step-by-step guide for new users is
[guides/android.md](guides/android.md); this page is the technical record.

| Stage | What it does | State |
|---|---|---|
| 1 | Join an invite made on another device (a `PQN1-…` code or a link copied from the messenger), copy the reply code back, see the path (direct or your relay), the safety number and encrypted pings | Built in CI |
| 2 | The tunnel through Android's `VpnService` (Android asks once for the VPN permission): the phone at 10.77.0.2, MTU 1280 | **Works on the owner's phone (2026-11-28):** ping from the PC to the phone through the tunnel 4/4 (134–310 ms) |
| Exit node (row P4) | "Use as VPN", on by default: when the other device offers to be the exit (`--offer-exit`, Linux, such as your VPS), **all** the phone's IPv4 traffic and its DNS go through the tunnel; IPv6 is routed into the VPN and dropped, so it cannot leak around it; the app's own packets stay outside the tunnel | **Works with the owner's VPS (2026-11-28):** a leak test on the phone showed the VPS's address, no IPv6 address, no WebRTC address, and DNS answered by Cloudflare in the VPS's country |
| UI v2 | One screen: logo header, a status card (what to do next, connected directly or through the relay, the safety number), **Paste invite and connect**, **Copy reply code**, **Disconnect**, the "Use as VPN" switch, the log under "Details" | Built (53eb337); tidied (normal font sizes, the logo in the header, no title bar) |
| Background | The session runs as a **foreground service** with a notification ("PostQPN: Connected"), so Android keeps it running when you switch apps or turn the screen off; reopening the app shows the running session | Built, waiting for the owner's phone test (owner, 2026-11-28: "when switched tabs it lost the connection") |
| Remember and usage (P5, U2) | "Remember this server" switch (off by default), then **Connect to SERVER** with one tap and no codes, and **Forget**; speed bar (every second), data used today and this month (reset monthly), a graph of both, and a details box with the connection's status. The service samples the counters, so usage counts with the screen off | Built (2026-11-28), waiting for the owner's phone test |
| Staying connected (2026-12-30) | The service follows the phone's real networks (`registerNetworkCallback` for networks with internet that are not a VPN; the default-network callback would report the app's own VPN) and passes them to the core (`session.Link`): no network, wait; a network, continue or reconnect now; screen on or app opened, test the connection (12 s at most). The screen draws the `Board`, a bounded state, and never replays a session | Compared with 0.1.1 on an emulator in battery saver (PROGRESS.md) |
| Later | Inviting from the phone, scanning a QR code, the mailbox (no copy-paste), a store build, Keystore wrapping of the remembered key | — |

## Installing the test build

1. Download the artifact `postqpn-android-apk` from the latest run of the
   `android` workflow (GitHub Actions) and unzip it: `postqpn-android.apk`.
2. Copy it to the phone and open it; allow "install unknown apps" for the
   app you open it with. Or, with the phone on USB and USB debugging on:
   `adb install postqpn-android.apk`.
3. Each test build is signed with a new throwaway key: **uninstall the
   previous build first**, or Android refuses the update.

## Using it

On the other device (a PC, or your server): `postqpn invite --text` (add
`--offer-exit` on a Linux server to be the phone's VPN; add `--relay
HOST:PORT --relay-key-file FILE` to offer your relay). Send the `PQN1-…`
code to the phone through your messenger. On the phone: copy it, tap
**Paste invite and connect**. The reply code is copied at once: paste it
into the other device's window (through the messenger). Compare the safety
number on both screens.

Known limits of the test build:

- Android 11 and later do not let apps list the network interfaces, so the
  phone offers no LAN address (the public address from STUN, and your
  relay, still work). Android may also refuse to show the route table, so
  the phone cannot tell whether 10.77.0.0/24 is in use on its side (the
  other device still checks its own side).
- Without "Remember this server", each connection needs a new invite from
  the other device.

## Signing (test builds)

A fixed test key (RSA 3072, certificate `CN=PostQPN test builds`, SHA-256
`903d76bf…f418db`) lets each build install over the previous one and
keep Android's VPN permission. It is kept outside the repository, on the
maintainer's PC (`%USERPROFILE%\postqpn\android-test.keystore` and its
`.pass` file). `android/build.sh` uses it when `ANDROID_TEST_KEYSTORE_B64`
(the keystore in base64) and `ANDROID_TEST_KEYSTORE_PASS` are set, as
GitHub secrets in the `android` workflow; without them it signs with a
one-off key, as before. A CI build can also be re-signed locally:
`apksigner sign --ks android-test.keystore --ks-pass file:android-test.keystore.pass --out OUT.apk IN.apk`.
Checked on an emulator (2026-11-28): a re-signed build installed over an
older re-signed one without uninstalling, and the VPN permission stayed.

## Building it

`bash android/build.sh` with Go, a JDK, the Android SDK (build-tools and a
platform) and the NDK (`ANDROID_NDK_HOME`). No Gradle, and no Java lambdas
(the build compiles against `android.jar`, which lacks
`LambdaMetafactory`). The logo is `assets/logo.svg` (the website uses the
same file); the launcher icon, the header logo and the notification icon
repeat its shapes (`android/res/drawable/`).
