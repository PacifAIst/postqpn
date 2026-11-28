# Connect two of your devices

Two devices, for example your home PC and your laptop, get a private,
encrypted network between them, wherever they are. Each one gets an
address in it (`10.77.0.1` and `10.77.0.2`), and anything that works on
a home network works over it: remote desktop, file sharing, a game
server, SSH. Their other internet traffic is not touched. To send all
traffic through one of them, see [vpn.md](vpn.md).

You need PostQPN on both devices ([install.md](install.md)), each in a
terminal opened as administrator. The examples use Windows; on a Mac or
Linux, write `sudo ./postqpn` where they say `.\postqpn.exe`.

## 1. Device A: make an invite

```powershell
.\postqpn.exe invite --text --foreground
```

It prints a long code that starts with `PQN1-`, then waits. Send the whole
code to device B. If B is somewhere else, use an end-to-end encrypted
messenger (Signal, WhatsApp). Send it as one message, without changing
it.

## 2. Device B: join

```powershell
.\postqpn.exe join --foreground "PQN1-…paste the whole invite here…"
```

B prints a **reply code** that starts with `PQR1-`. Send it back to A
the same way.

## 3. Device A: paste the reply code

Paste it into A's window and press Enter.

## 4. Check

- Both windows show the same **safety number** (six digits). Compare them
  by phone or side by side. If they differ, press Ctrl+C on both and
  start again.
- Both windows show `Tunnel up on …: this device is 10.77.0.1, your peer
  is 10.77.0.2` (the addresses can differ if your network already uses
  `10.77.0.x`; the line tells you which ones).
- Test it from B: `ping 10.77.0.1`.

Leave both windows open while you use the connection. To stop it, press
Ctrl+C in either window, or run `postqpn down` in another administrator
window. The keys are erased when it stops. Each new connection needs a new
invite.

## Tips

- The invite expires after 10 minutes and works once.
- With both devices in front of you, you can paste the codes directly,
  without a messenger.
- Instead of a code, A can write the invite as a small file to any web
  space you have (`postqpn invite --url https://your-site/pq/`). B then
  joins with the link. See the main [README](../../README.md).
- If the devices cannot find a path to each other (some mobile networks
  and company networks block it), a relay on your VPS fixes it:
  [RELAY.md](../RELAY.md).

Problems: [troubleshooting.md](troubleshooting.md).
