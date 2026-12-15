# Use your own server as a VPN

Your computer or phone sends **all** its internet traffic through an
encrypted tunnel to your own server (a VPS). Websites, your Wi-Fi and
your internet provider then see the server's address, not yours. That is
what a commercial VPN does, but here you own the server and nobody else
holds the keys.

**Tested** (owner, 2026-11-28): an Android phone and a Windows 10 PC,
each through a VPS. Leak tests showed the server's address, no IPv6
address, and DNS answered only by the tunnel's DNS servers (no DNS leak).
Linux and macOS computers work the same way (`--exit-via-peer`). They pass
the automated tests on all six systems; tests on real Linux and Mac
computers are next.

> **Legal warning.** The other device's traffic leaves through your
> server's address and looks like yours. **You are responsible for that
> traffic.** Use the exit only for your own devices or people you trust.
> Your VPS provider's terms apply.

## What you need

- A **VPS with Linux** (Ubuntu or Debian), a public address, and `root`
  login with SSH (PuTTY on Windows, Terminal on a Mac). Any cheap VPS
  works. The small shared web hosting that comes with a domain does not:
  it only runs websites.
- The PostQPN download for your computer: [install.md](install.md), step 1.
  For a phone, the app: [android.md](android.md).

## The easy way: two scripts (Windows, Linux, macOS)

The download contains scripts that do everything, including the checks
(administrator rights, missing programs, an old session still running,
another VPN, the VPS's firewall, and more).

**Windows:**

1. In the unzipped `postqpn-desktop` folder, double-click **deploy.bat**.
   It asks for your VPS's address and user (`root`), and once for the VPS
   password. It sets up a password-free login, copies PostQPN to the VPS,
   and installs it there as a service. It asks you to confirm the legal
   warning. Run it once. Run it again to update the VPS.
2. Double-click **run.bat**. Windows asks for administrator rights: click
   **Yes**. The first time, it pairs your PC with the VPS by itself (about
   20 seconds, no codes to copy). After that it just connects.
3. While the window is open, all your internet traffic goes through the
   VPS. **To disconnect,** close the window or press Ctrl+C.

**Linux or macOS:** in a terminal in the `postqpn-desktop` folder, run
`bash deploy.sh` once, then `bash run.sh` to connect (it asks for your
password for administrator rights).

**Android:** pair once as described in [android.md](android.md) with
**Remember this server** on; after that the app's **Connect** button needs
no codes.

The scripts use what the rest of this page explains by hand: the VPS runs
`postqpn serve --offer-exit`, and your device pairs once with
`--remember` and then reconnects with `postqpn connect`.

## By hand

## 1. On the server: start the exit

Log in to the server and run:

```sh
postqpn invite --text --foreground --offer-exit
```

It prints the legal warning, then a long code that starts with `PQN1-`.
That code is the invite. Copy all of it. In PuTTY, selecting text with
the mouse copies it. With `--qr` it also draws the invite as a **QR code**
under it, for the Android app's **Scan QR** button; the code is about 105
characters wide, so maximise the window first (in a narrower window it
looks broken).

The server now waits for the reply code. Leave this window open: if you
close it, the VPN stops. (To keep it running after you close the window,
see "Keep the server's side running" below.)

## 2. On your device: connect

**Windows** (PowerShell as administrator, in the PostQPN folder; see
[install.md](install.md)):

```powershell
.\postqpn.exe join --foreground --exit-via-peer "PQN1-…paste the whole invite here…"
```

**Mac or Linux** (Terminal, in the PostQPN folder):

```sh
sudo ./postqpn join --foreground --exit-via-peer "PQN1-…paste the whole invite here…"
```

**Android:** open the PostQPN app, keep **Use as VPN** on, and tap **Scan
QR** to photograph the QR code in the server window. Or send the invite to
your phone (for example to yourself in your messenger), copy it there, and
tap **Paste invite and connect**. Details: [android.md](android.md).

Your device prints a **reply code** that starts with `PQR1-`. The Android
app copies it for you.

## 3. Back on the server: paste the reply code

Paste the reply code into the server's window and press Enter. In PuTTY,
a right-click pastes.

## 4. Check and use it

- Both screens show a **safety number**. It must be the same on both.
- Your device says `Tunnel up` and then:
  - `All internet traffic of this device goes through the other device
    (exit node)`;
  - `DNS lookups go to 1.1.1.1 and 9.9.9.9, through the tunnel` (Windows
    and Linux);
  - `IPv6 is kept off while connected`.
- Open <https://ipleak.net> in a browser. It must show your **server's**
  address, and no IPv6 address. For DNS, <https://dnsleaktest.com>
  ("Extended test") must not list your internet provider's servers.

Keep the window open while you use the VPN. **To stop:** press Ctrl+C in
either window (or **Disconnect** on the phone). Your device's traffic
then goes out normally again. **To connect again**, start over at step 1:
each connection needs a new invite.

## Remember the server: no codes, no login next time

By default PostQPN stores nothing: every connection starts with a new
invite, and the VPN stops when you close PuTTY. That is the most private
choice. If you want a VPN that is one command (or one tap) away, let your
device **remember** the server. Both sides must agree:

1. On the server, pair once with `--remember` too:

   ```sh
   postqpn invite --text --foreground --offer-exit --remember
   ```

   And on your device: `postqpn join --foreground --exit-via-peer --remember "PQN1-…"`
   (on Android: the **Remember this server** switch). Both screens say the
   other device is remembered.
2. On the server, keep `postqpn serve --offer-exit` running: as a service,
   it survives reboots and needs no login. `deploy.bat` / `deploy.sh`
   install it for you; by hand, see `scripts/home/vps-setup.sh`. It uses
   **UDP port 51900**: open it in your VPS provider's firewall panel if it
   has one.
3. From then on, on your device: `postqpn connect` (as administrator; on
   Android: **Connect to …**). No codes, and PuTTY is not needed.

Each reconnect gets fresh post-quantum keys and replaces the stored key,
so a copy of an old record stops working once your device has reconnected.
`postqpn devices` lists what is remembered; `postqpn forget NAME` removes
it (on the server: the device's id; on your device: the server's
address).

**Without remembering**, to keep the server's side running after you close
PuTTY, run it inside `tmux` (`tmux new -s vpn`, start the invite, paste the
reply, then Ctrl+B and D; `tmux attach -t vpn` to come back).

## What each system does while connected

| | Windows | Linux | Mac | Android |
|---|---|---|---|---|
| All IPv4 traffic through the server | yes | yes | yes | yes |
| IPv6 kept off (cannot leak around the tunnel) | yes | yes | yes | yes |
| DNS through the tunnel (1.1.1.1, 9.9.9.9) | yes: a Windows DNS rule sends every lookup to them only (no leak in the Windows 10 test) | yes, with systemd-resolved (Ubuntu, Debian, Fedora); otherwise the servers in `/etc/resolv.conf` | no: set DNS to 1.1.1.1 in System Settings > Network while connected | yes |
| Survives switching apps, screen off | — | — | — | yes (notification) |

**If PostQPN stops unexpectedly** (crash, power cut), your device does
not lose its internet connection. The tunnel's routes belong to the
tunnel's network interface and go with it. On Windows, the DNS rule
stays until the next PostQPN VPN session removes it. It points at public
DNS servers that work without the tunnel too, so browsing works. Only
names on your local network (your router's, a work network's) may stop
resolving until then: see [troubleshooting.md](troubleshooting.md).

## If something goes wrong

- `--exit-via-peer` on a device but nothing about the exit: check that
  the server was started with `--offer-exit`. The device then says `The
  other device does not offer to be an exit node`.
- `No direct path to the other device was found`: the server's firewall
  may block UDP. Start the server with a fixed port and open it:
  `postqpn invite --text --foreground --offer-exit --port 51900`, then
  `ufw allow 51900/udp` (or allow UDP 51900 in your VPS provider's
  firewall panel).
- `This device could not become the exit node`: run it as `root`, and
  check that `iptables` is installed (`apt install iptables`).
- More: [troubleshooting.md](troubleshooting.md).

## What the server sees

The server forwards your traffic, so it sees which sites you visit (and
the content of anything not encrypted, like plain `http://` pages). Your
Wi-Fi and your internet provider see only encrypted packets to your
server. This protects you on public Wi-Fi and hides your address from
websites. It does not make you anonymous: your VPS provider knows who
rents the server.
