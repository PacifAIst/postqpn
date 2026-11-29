# When something goes wrong

PostQPN says in plain words what happened and what to do. This page
explains the most common messages. The number in brackets is the exit
code, which scripts can read.

## Before connecting

| Message | What to do |
|---|---|
| `Creating the tunnel needs administrator rights` (9) | Windows: open PowerShell with **Run as administrator**. Mac and Linux: put `sudo` in front |
| `PostQPN daemon isn't running … or use --foreground` (12) | Add `--foreground` to the command, as in the guides |
| `The tunnel driver is missing` (11) | Windows: `wintun.dll` must be in the same folder as `postqpn.exe` (it is in the download). Linux: the system lacks `/dev/net/tun` (some containers) |
| `'postqpn' is not recognized` / `command not found` | You are not in the PostQPN folder. Windows: `cd` to it and use `.\postqpn.exe`. Mac and Linux: `./postqpn` |
| Windows: "cannot be loaded because running scripts is disabled" | That is about scripts, not PostQPN. Run `.\postqpn.exe` itself, not a `.ps1` file |
| Mac: "cannot be opened because the developer cannot be verified" | Run `xattr -d com.apple.quarantine postqpn` in its folder ([install.md](install.md)) |

## With the scripts (deploy, run)

| Message | What to do |
|---|---|
| `That does not look like a user name` | At "Login user", press Enter for `root`. Do not type the password there: SSH asks for it afterwards (`root@…'s password:`), and nothing appears while you type it |
| `… does not answer on port 22 (SSH)` | Check the VPS address and that the VPS is running; SSH must be allowed in its firewall |
| `The login to … still asks for a password` | The password was wrong, or the VPS allows only SSH keys: add the key shown in the message in your provider's panel |
| `… cannot use sudo without a password` | Log in as `root`, or allow passwordless sudo for that user |
| `/dev/net/tun is missing` or `iptables cannot use the NAT table` | This VPS type (OpenVZ, LXC containers) cannot run tunnels: ask the provider to enable TUN, or use a KVM VPS |
| `PostQPN is already running on this PC` | Answer `yes` to stop the old session and connect again |
| `another VPN seems to be on` | Turn the other VPN off: two VPNs at once fight over the routes |
| `The VPS did not answer` (after run worked before) | The VPS was restarted without the service, or reinstalled: run `deploy` again, then `run.bat -Pair` (`bash run.sh --pair`) |
| Windows: "Windows protected your PC" | Click **More info**, then **Run anyway** (the test build is not signed) |

## While pairing

| Message | What to do |
|---|---|
| `This invite has expired` (4) | Invites last 10 minutes. Make a new one |
| `This invite has already been used` (4) | Each invite works once. Make a new one |
| `This invite or reply code could not be read` (3) | Part of the code is missing. Copy the whole message again. Messengers sometimes break long text into pieces or add symbols; send it as one message. A code wrapped in three backticks is fine |
| `This reply code belongs to a different invite` (3) | The other device joined an older invite. Run `join` again with the newest invite |
| `This invite seems to come from the future` (4) | One device's clock is wrong. Turn on automatic date and time |
| `No STUN server answered` (10) | This network blocks the UDP traffic PostQPN needs, or the device is offline. Try another network |
| `No direct path to the other device was found` (5) | Some networks (mobile data, hotel or company Wi-Fi) block direct connections. Try swapping roles: the device that joined makes the invite. Or use a relay on your VPS ([RELAY.md](../RELAY.md)). A VPS whose firewall blocks UDP needs a fixed port: see [vpn.md](vpn.md) |
| The safety numbers differ | Stop both sides (Ctrl+C) and start again with a new invite. If it happens again, someone may be interfering: use another way to send the codes |

## While connected

| Message | What to do |
|---|---|
| `Your peer ended the session` (7) | The other device stopped. Make a new invite to reconnect |
| `The connection to your peer was lost (nothing heard from it for 30 minutes)` (8) | Seen on the server: the other device was off or offline for half an hour. A phone that only slept for a while does not end the session: you see "Nothing heard from the other device…", then "The other device is back." |
| `The connection to the other device was lost: nothing heard from it for a minute while this device was running` (8) | Seen on the phone or PC that joined: the server's session ended, for example its PuTTY window was closed. The app reconnects by itself to a remembered server, until it is back or you press Disconnect (`postqpn serve` must run there; the `deploy` scripts set that up); on a PC run `postqpn connect` or `run.bat` again |
| `Session ended because the post-quantum key couldn't be refreshed for 30 minutes` (6) | A safety feature: PostQPN never keeps running on old keys. Reconnect |
| `The other device does not offer to be an exit node` | The server was not started with `--offer-exit` ([vpn.md](vpn.md)) |
| `IPv6 could not be kept off` | Your system refused the IPv6 routes. If you have IPv6, websites may see your IPv6 address. Please report it with your system's name and version |
| `DNS: …` warnings | Your device's DNS lookups may not go through the tunnel. The message says what to change. Then check with <https://dnsleaktest.com> |
| `The remembered server (…) did not answer` (5) | `postqpn serve` is not running on the VPS, or UDP port 51900 is closed in its firewall (or in the provider's panel). On Windows: run deploy.bat again. If the VPS was reinstalled or forgot this device: pair again (`run.bat -Pair`, `bash run.sh --pair`, or a new invite with `--remember`) |
| `No server is remembered on this device yet` (2) | Pair once with `--remember` on both devices (the scripts do it the first time) |
| `… sent a reconnect that its current keys do not open: an old copy of its record` (on the server) | A copy of a device's record was used after the device itself had reconnected, or the record is damaged. If you did not expect it: `postqpn forget ID` on the server, then pair that device again |
| `Stopped. Keys were erased from memory.` (130) | You pressed Ctrl+C. Everything was cleaned up |
| Android: `Android closed the VPN permission at once` | Another VPN app (for example Proton VPN) is set as **Always-on VPN**, so Android allows no other VPN. In PostQPN tap **Open VPN settings**, tap the gear next to that app, turn off Always-on VPN, and try again |
| Windows, after PostQPN crashed: local names (your router's, a work network's) do not resolve | PostQPN's DNS rule was left behind. The next VPN session removes it, or remove it now in PowerShell as administrator: `Get-DnsClientNrptRule \| Where-Object Comment -eq 'PostQPN' \| Remove-DnsClientNrptRule -Force` |

## Reporting a problem

Add `--report report.txt` to the command. PostQPN writes a copy of its
output to that file, with your addresses and codes removed, so it is safe
to share. Open an issue at <https://github.com/PacifAIst/postqpn/issues>
and attach the file, with your system (for example "Windows 11, Intel")
and what you did. To report a security problem privately, see
[SECURITY.md](../../SECURITY.md).
