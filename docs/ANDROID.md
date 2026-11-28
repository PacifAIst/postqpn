# PostQPN for Android (test app)

A simple app so that anyone can join a PostQPN pairing from a phone
(owner, 2026-11-28). It is a thin screen around the same Go core as the
command line (package `mobile`): pairing, NAT traversal, the relay and the
post-quantum key exchange are the same code.

**Status: stages 1 and 2, a test build.** Experimental, unaudited, not in
any app store.

| Stage | What it does | State |
|---|---|---|
| 1 | Join an invite made on a PC (paste a `PQN1-…` code or a link), send the reply code back with one tap, see the path (direct or your relay), the post-quantum key, the safety number and encrypted pings (untick "Tunnel": like `postqpn join --no-tunnel`) | Built in CI |
| 2 | "Tunnel (VPN)", on by default: Android asks once for the VPN permission; once the post-quantum key exists, the app's `VpnService` creates the interface (the phone at 10.77.0.2, a route for the tunnel's /24 only, MTU 1280) and the core runs WireGuard on it. The phone's other traffic is untouched | **Works on the owner's phone (2026-11-28):** the phone on mobile data joined an invite from the PC (offering the VPS relay), the tunnel came up, and the PC pinged the phone at 10.77.0.2 through it, 4 of 4 (134–310 ms) |
| UI v2 | Owner: "the interface is terrible". Proposed: invites arrive from the messenger (share menu or link, no paste), a status card (connecting / connected direct or via the relay, the safety number in large type, Disconnect), the log under "Details", the logo's colours, a notification while connected | Proposed |
| Later | Inviting from the phone, scanning a QR code, the mailbox (no copy-paste), running in the background with a notification, a store build | — |

**What "what is my IP" shows.** The phone's normal public address: the VPN
carries only the tunnel's range (10.77.0.0/24), so the phone's other
traffic goes out as before. Sending all of it out through one of your own
devices (so that sites see that device's address) is the exit node, Phase
4 item P4.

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

Known limits of the test build:

- Android 11 and later do not let apps list the network interfaces, so the
  phone offers no LAN address (the public address from STUN, and your
  relay, still work). Android may also refuse to show the route table, so
  the phone cannot tell whether 10.77.0.0/24 is in use on its side (the
  PC still checks its own side).
- Keep the app open while the session runs: it does not yet run as a
  background service with a notification, so Android may stop it when
  the screen is off for long.

## Building it

`bash android/build.sh` with Go, a JDK, the Android SDK (build-tools and a
platform) and the NDK (`ANDROID_NDK_HOME`). No Gradle. The logo is
`assets/logo.svg` (the website uses the same file); the launcher icon
repeats its shapes (`android/res/drawable/ic_launcher_fg.xml`).
