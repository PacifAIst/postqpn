# PostQPN for Android (test app)

A simple app so that anyone can join a PostQPN pairing from a phone
(owner, 2026-11-28). It is a thin screen around the same Go core as the
command line (package `mobile`): pairing, NAT traversal, the relay and the
post-quantum key exchange are the same code.

**Status: stage 1, a test build.** Experimental, unaudited, not in any app
store.

| Stage | What it does | State |
|---|---|---|
| 1 | Join an invite made on a PC (paste a `PQN1-…` code or a link), send the reply code back with one tap, see the path (direct or your relay), the post-quantum key, the safety number and encrypted pings. No tunnel yet (like `postqpn join --no-tunnel`) | Built in CI |
| 2 | The tunnel: Android's `VpnService` with the core's WireGuard, the phone at 10.77.0.2 | Next |
| Later | Inviting from the phone, scanning a QR code, the mailbox (no copy-paste), a store build | — |

## Installing the test build

1. Download the artifact `postqpn-android-apk` from the latest run of the
   `android` workflow (GitHub Actions) and unzip it: `postqpn-android.apk`.
2. Copy it to the phone and open it; allow "install unknown apps" for the
   app you open it with. Or, with the phone on USB and USB debugging on:
   `adb install postqpn-android.apk`.
3. Each test build is signed with a new throwaway key: **uninstall the
   previous build first**, or Android refuses the update.

## Using it

On a PC: `postqpn invite --text` (add `--relay HOST:PORT --relay-key-file
FILE` to offer your relay). Send the `PQN1-…` code to the phone through
your messenger. On the phone: **Paste**, **Join**. The reply code is copied
at once; **Send reply code** opens the share sheet to send it back. Compare
the safety number with the PC's.

Known limits of stage 1: Android 11 and later do not let apps list the
network interfaces, so the phone offers no LAN address (the public address
from STUN, and your relay, still work).

## Building it

`bash android/build.sh` with Go, a JDK, the Android SDK (build-tools and a
platform) and the NDK (`ANDROID_NDK_HOME`). No Gradle. The logo is
`assets/logo.svg` (the website uses the same file); the launcher icon
repeats its shapes (`android/res/drawable/ic_launcher_fg.xml`).
