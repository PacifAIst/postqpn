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
- PostQPN on the server and on your computer: [install.md](install.md).
  For a phone, the app: [android.md](android.md).

## 1. On the server: start the exit

Log in to the server and run:

```sh
postqpn invite --text --foreground --offer-exit
```

It prints the legal warning, then a long code that starts with `PQN1-`.
That code is the invite. Copy all of it. In PuTTY, selecting text with
the mouse copies it.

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

**Android:** send the invite to your phone (for example to yourself in
your messenger), copy it there, open the PostQPN app, keep **Use as VPN**
on, and tap **Paste invite and connect**. Details: [android.md](android.md).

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

## Keep the server's side running

If you close PuTTY, the server's PostQPN stops, and so does your VPN. To
avoid that, run it inside `tmux`, a program that keeps it running in the
background (Ubuntu and Debian have it; otherwise `apt install tmux`):

```sh
tmux new -s vpn
postqpn invite --text --foreground --offer-exit
```

After pasting the reply code, press **Ctrl+B**, then **D**: you leave
tmux, and PostQPN keeps running. You can close PuTTY now. To come back
later: `tmux attach -t vpn`.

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
