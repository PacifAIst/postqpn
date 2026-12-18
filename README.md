<p align="center">
  <img src="assets/logo.svg" width="110" alt="PostQPN logo">
</p>
<p align="center">
  <img src="website/static/img/windows-panel.webp" height="420" alt="The PostQPN panel on Windows, connected: all traffic goes through your server, with the kill switch on">
  &nbsp;&nbsp;
  <img src="website/static/img/android-app.webp" height="420" alt="The PostQPN app on Android, ready to paste an invite">
</p>

# PostQPN (Post-Quantum Private Network)

[![CodeQL](https://img.shields.io/github/check-runs/PacifAIst/postqpn/main?nameFilter=CodeQL%20%28go%29&label=CodeQL)](https://github.com/PacifAIst/postqpn/actions/workflows/security.yml)
[![Semgrep](https://img.shields.io/github/check-runs/PacifAIst/postqpn/main?nameFilter=Semgrep&label=Semgrep)](https://github.com/PacifAIst/postqpn/actions/workflows/security.yml)
[![Snyk](https://snyk.io/test/github/PacifAIst/postqpn/badge.svg)](https://snyk.io/test/github/PacifAIst/postqpn)
[![Cejel trust certificate](https://img.shields.io/endpoint?url=https%3A%2F%2Fraw.githubusercontent.com%2FPacifAIst%2Fpostqpn%2Fbadges%2Fbadge.json)](https://github.com/PacifAIst/postqpn/blob/badges/certificate.html)
<!-- After registering (docs/guides/security-badges.md step 4):
[![OpenSSF Best Practices](https://www.bestpractices.dev/projects/NUMBER/badge)](https://www.bestpractices.dev/projects/NUMBER)
-->

> **Version 0.1.0, the first release:
> [download it here](https://github.com/PacifAIst/postqpn/releases/latest).**
> Your own VPN on any VPS in about five minutes. Two devices agree on a
> post-quantum key and run a **WireGuard tunnel** whose pre-shared key is
> replaced by a fresh post-quantum one about every two minutes. Apps: a
> panel next to the clock on Windows, an Android app, and the command line
> on Windows, macOS and Linux. Tested on real Windows PCs, a real VPS and a
> real Android phone, and in CI on six platforms (including a simulated-NAT
> lab and a packet capture): [docs/TESTING.md](docs/TESTING.md).
>
> **New here? Start at [postqpn.com](https://postqpn.com)**, or with the
> step-by-step guides in [docs/guides](docs/guides/README.md) (your own VPN
> on a VPS, connecting two devices, the Android app, the Windows app).

**PostQPN connects your own devices through a private, post-quantum-encrypted
tunnel: free, with no accounts, no subscriptions and no router settings.**
Any web space you already have, even a €2/month shared hosting plan, works as
the *meeting point* where two devices swap a tiny encrypted invite file. After
that the devices talk directly to each other. A VPS is optional: it can be an
always-on peer, a relay for difficult networks, or an internet exit.

- Code: <https://github.com/PacifAIst/postqpn>
- Website: <https://postqpn.com>
- Licence: [MIT](LICENSE)

## Quick start: your own VPN in about five minutes

You need a **Linux VPS** (Ubuntu or Debian, a public IPv4 address, `root`
login; 1 vCPU and 512 MB RAM are enough) and a computer. Copy each block
with the copy button. The same steps with pictures: **[postqpn.com](https://postqpn.com)**.

### 1. Put PostQPN on your VPS (once)

**Windows** (PowerShell), or download [postqpn-desktop.zip](https://github.com/PacifAIst/postqpn/releases/latest/download/postqpn-desktop.zip), unzip it and double-click `deploy.bat`:

```powershell
Invoke-WebRequest https://github.com/PacifAIst/postqpn/releases/latest/download/postqpn-desktop.zip -OutFile postqpn-desktop.zip
Expand-Archive postqpn-desktop.zip -DestinationPath postqpn-desktop
.\postqpn-desktop\deploy.bat
```

**macOS or Linux** (Terminal):

```sh
curl -LO https://github.com/PacifAIst/postqpn/releases/latest/download/postqpn-desktop.zip
unzip postqpn-desktop.zip -d postqpn-desktop && cd postqpn-desktop
bash deploy.sh
```

It asks once for the VPS address and password, installs PostQPN there as a
service and opens UDP port 51900. Run it again later to update the VPS.

### 2. Connect

**Windows**: in the same place, run the line below (or double-click
`run.bat`). The first time it pairs your PC with the VPS by itself, no codes
to copy; after that it just connects. Keep the window open while you use
the VPN; Ctrl+C or closing it disconnects.

```powershell
.\postqpn-desktop\run.bat
```

Prefer an app next to the clock, with a kill switch and start with Windows?
Download [postqpn-windows.zip](https://github.com/PacifAIst/postqpn/releases/latest/download/postqpn-windows.zip), unzip it,
double-click `postqpn-tray.exe`, and click **Connect to …** (it uses the
pairing `run.bat` made).

**macOS or Linux**, in the `postqpn-desktop` folder (Ctrl+C disconnects):

```sh
bash run.sh
```

**Android**: F-Droid is coming soon ([submitted](https://gitlab.com/fdroid/fdroiddata/-/merge_requests/62934), all checks passed). Meanwhile, install [postqpn-android-arm64.apk](https://github.com/PacifAIst/postqpn/releases/latest/download/postqpn-android-arm64.apk),
then make an invite on the VPS (log in with PuTTY or `ssh root@YOUR-VPS`):

```sh
sudo postqpn invite --text --foreground --offer-exit --remember
```

Copy the `PQN1-…` code to the phone (a message to yourself works), tap
**Paste invite and connect**, and paste the reply code the app copies back
into the VPS window. From then on: one tap on **Connect to …**.

### 3. Check

Open [postqpn.com](https://postqpn.com/#test) and press **Check my
connection**, or [ipleak.net](https://ipleak.net/): websites should see your
VPS's address, not yours. More: [docs/guides/vpn.md](docs/guides/vpn.md).

## Connect two computers directly (PC A and PC B, no VPS)

Two of your computers get a private, post-quantum-encrypted network between
them, wherever they are (remote desktop, file sharing, games, SSH; their
other traffic is untouched). Unzip `postqpn-desktop.zip` on both and open a
terminal **as administrator** in the folder for your system:
`windows-amd64`, `macos-apple` (`macos-intel` on Intel Macs) or
`linux-amd64`. On a Mac the first time, allow the program as
[install.md](docs/guides/install.md) shows.

1. **PC A** makes an invite. Send the whole `PQN1-…` code to PC B as one
   message.

   ```powershell
   .\postqpn.exe invite --text --foreground --remember        # Windows
   ```
   ```sh
   sudo ./postqpn invite --text --foreground --remember        # macOS, Linux
   ```

2. **PC B** joins, with the whole invite between the quotes, and sends the
   `PQR1-…` reply code it prints back to PC A.

   ```powershell
   .\postqpn.exe join --foreground --remember "PQN1-…"        # Windows
   ```
   ```sh
   sudo ./postqpn join --foreground --remember "PQN1-…"        # macOS, Linux
   ```

3. **PC A** pastes the reply code and presses Enter. Both windows show the
   same six-digit **safety number**: compare them. Test from B with
   `ping 10.77.0.1`. Ctrl+C in either window ends it and erases the keys.

**Next time, no codes** (thanks to `--remember`): PC A runs
`postqpn serve` (Windows: `.\postqpn.exe serve`) and PC B runs
`postqpn connect` (with `sudo ./` on macOS and Linux). PC B must reach PC A
on UDP port 51900: on the same network it just works; over the internet,
forward that port on A's router. More: [docs/guides/two-devices.md](docs/guides/two-devices.md).

## How it works

1. **Invite.** On device A, run `postqpn invite`. It writes a small encrypted
   file (558 bytes). Upload it to your web space and send the link to your
   other device or a friend through an end-to-end encrypted messenger.
2. **Join.** On device B, run `postqpn join "<link>"`. It prints a short reply
   code; send it back the same way and paste it on device A.
3. **Connected.** The devices find a direct path through your routers, agree
   on a post-quantum key, and both screens show the same 6-digit **safety
   number**. Compare it by phone to be sure nobody intercepted the link.

No web host, STUN server or anyone else ever sees your traffic or your keys.

### What each kind of machine does

| Machine | Role | Carries your traffic? |
|---|---|---|
| Shared hosting, GitHub Pages/Gist, S3, a USB stick, the clipboard | **Meeting point only**: holds the encrypted invite for a few minutes | **Never** |
| Home PC, laptop, Raspberry Pi | **Peer**: runs `postqpn` | Yes, its own |
| VPS (optional, later) | Always-on peer, relay (sees only ciphertext), or exit node | Yes |

## Security in one paragraph

ChaCha20-Poly1305 with 256-bit keys stays strong against quantum computers
(Grover's algorithm at most halves the effective key length, leaving about
128 bits). The quantum risk is in **key establishment**: X25519 alone would
fall to Shor's algorithm, so recorded traffic could be decrypted later.
PostQPN closes that gap by mixing an ML-KEM-768 secret and a 256-bit pairing
secret into every WireGuard session key, refreshing it about every two
minutes.

Details: [architecture](docs/ARCHITECTURE.md) · [protocol](docs/PROTOCOL.md) ·
[threat model](docs/THREAT_MODEL.md) · [dependencies](docs/DEPENDENCIES.md) ·
[every claim checked against the code](docs/CLAIMS.md).

## What PostQPN is not

- **Not an anonymity tool** (it is not Tor). Your peer, your ISP and the STUN
  servers see IP addresses.
- **Not a commercial "hide my IP" VPN.** Internet traffic only leaves through a
  device **you** control, and only if you turn that on.
- **Not independently audited yet.** Every change passes CodeQL and
  Semgrep security scans and the tests on six platforms, but no outside
  expert has reviewed the code. PostQPN is experimental and provided as is,
  without warranty (MIT License): do not rely on it where your life or
  safety depends on it.

## Who sees what

| Who | Can see | Cannot see |
|---|---|---|
| Your web host | When the invite file was uploaded and downloaded, and from which IPs | What is inside it, the secret |
| STUN servers (Google, Cloudflare; replaceable) | Your public IP and when you connected | Your peer, your traffic |
| The messenger you send the link with | **The whole link, including the secret.** Use an end-to-end encrypted one | — |
| Your ISP and networks in between | Both public IPs, how much and when | Content |
| Your peer | Your public IP and (unless `--no-lan`) your local IPs | Your other traffic |

## Requirements

- One `postqpn` binary per device: Windows, Linux, or **macOS 13 Ventura or
  later** (Go 1.27, which PostQPN is built with, no longer supports older
  macOS). On macOS, installation will be through a Homebrew tap.
- Creating the tunnel's network interface needs **administrator rights** on
  every operating system (`sudo` on Linux and macOS, "Run as administrator" on
  Windows). Linux packages will remove the need for `sudo`. A Microsoft Store
  version without admin rights will work as a local proxy only.
- Two devices on networks that allow UDP. Some combinations of strict networks
  (for example two mobile carriers) will need a relay on a VPS.

## Build from source

Needs Go (any recent version; the toolchain pinned in `go.mod`, go1.27.4, is
downloaded automatically).

```
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" ./cmd/postqpn
./postqpn version
```

Then try it:

```
./postqpn selftest                               # two peers inside one process
./postqpn stun                                   # your network type
sudo ./postqpn invite --foreground --url https://YOURDOMAIN/pq/    # computer A: writes the invite file, prints the link
sudo ./postqpn join --foreground "https://YOURDOMAIN/pq/invite-….pqn#k=…"   # computer B
ping 10.77.0.2                                   # on A, once both say "Tunnel up"
sudo ./postqpn status                            # in another terminal, on either computer
sudo ./postqpn down                              # stop: tunnel closed, keys erased
```

Without web space: `postqpn invite --text` on A and `postqpn join "PQN1-…"`
on B. Without administrator rights: add `--no-tunnel` (encrypted pings only).
`--foreground` runs the session in this window; without it, the commands
talk to a running `postqpn daemon` (docs/PHASE4.md item B). Your VPS as
the exit: `--offer-exit` on the VPS, `--exit-via-peer` on the other device
([docs/guides/vpn.md](docs/guides/vpn.md)).
On Windows, `wintun.dll` must sit next to `postqpn.exe`. The tunnel uses
10.77.0.0/24 unless that range is already in use on either device; then both
pick the same free alternative and say so (`--overlay` chooses one
yourself). The full walkthrough, including what each message means, is in
[docs/TESTING.md](docs/TESTING.md).

## Roadmap

| Phase | What |
|---|---|
| 0 | Design documents ✔ |
| 1 | Core modules and an in-process self-test ✔ |
| 2 | Invite and join across the Internet (encrypted ping, no tunnel yet) ✔ |
| 3 | The real tunnel on Linux, Windows and macOS ✔ |
| 4 | Router port mapping ✔, background service ✔, your own relay ✔, exit node (your VPS as your VPN) ✔, remembered devices (reconnect without codes) ✔, scripts for home users ✔, several devices on one VPS ✔, automatic invite exchange (mailbox), IPv6 inside the tunnel (in progress) |
| 5 | Website ✔ ([postqpn.com](https://postqpn.com)), first release ✔ (0.1.0), Linux packages, Microsoft Store |
| 6 | Simple GUI ✔ (the Windows panel and the Android app), reproducible builds |

## Licence and trademarks

PostQPN is licensed under the [MIT License](LICENSE). Every source file
carries `SPDX-License-Identifier: MIT`. (Until 2026-11-24 it was
AGPL-3.0-only; its owner, then the only copyright holder, relicensed it.)

The full Windows tunnel needs `wintun.dll`, a driver library from WireGuard
LLC. It ships unmodified next to `postqpn.exe`, under its own licence
(`wintun-LICENSE.txt`), which allows this because PostQPN uses it only
through its published API. The Linux, macOS and Microsoft Store builds do
not use Wintun.

Contributions are accepted under the same MIT License, with no separate
agreement to sign; see [CONTRIBUTING.md](CONTRIBUTING.md).

PostQPN is built on WireGuard®. "WireGuard" is a registered trademark of Jason
A. Donenfeld. Wintun™ is a trademark of Jason A. Donenfeld. PostQPN is not
affiliated with or endorsed by the WireGuard project.

Security issues: see [SECURITY.md](SECURITY.md).

---

<p align="center">Made with ❤️ for the Local AI Community by PacifAIst </br> <a href="https://whydonate.com/en/fundraising/support-100-free-open-source-github-repositories/">
  <img src="assets/button.png" alt="Donate" height="84">
</a> </p>
