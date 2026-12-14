# PostQPN guides: start here

PostQPN builds a private, encrypted tunnel between two of your own
devices. The encryption is post-quantum: its keys are designed to resist
future quantum computers. You need no account and no subscription, and no
company sits in the middle.

> **Experimental, unaudited.** PostQPN is a test version. Do not rely on it
> where your safety depends on it.

## The easy way

The download has scripts that do everything, with every check on the way:
**`deploy.bat`** once and then **`run.bat`** on Windows, **`bash deploy.sh`**
and **`bash run.sh`** on Linux and macOS. The VPS is set up over SSH; your
device pairs with it once, then connects with a double-click. On Android:
pair once with **Remember this server**, then tap **Connect**. Details:
[vpn.md](vpn.md); the files: [install.md](install.md#whats-in-the-download).

## What do you want to do?

| I want to… | Guide |
|---|---|
| **Use my own server (VPS) as a VPN**, so that websites see my server's address instead of mine (from a Windows, Mac or Linux computer, or an Android phone) | [vpn.md](vpn.md) |
| **Connect two of my devices privately**, as if they were on the same network (remote desktop, file sharing, games) | [two-devices.md](two-devices.md) |
| **Use PostQPN on my Android phone** | [android.md](android.md) |
| **Use PostQPN on Windows with a window** and an icon next to the clock, no terminal | [windows-tray.md](windows-tray.md) |
| Get the program for my computer or server | [install.md](install.md) |
| Fix an error message | [troubleshooting.md](troubleshooting.md) |

## How a connection works (one minute)

1. **Invite.** One device runs `postqpn invite`. It prints a long code
   that starts with `PQN1-`: the invite.
2. **Join.** You copy the invite to the other device (with a messenger
   such as Signal or WhatsApp, or by copy and paste if both are in front
   of you). The other device runs `postqpn join` with it, or taps **Paste
   invite and connect** in the Android app. It answers with a **reply
   code** that starts with `PQR1-`.
3. **Reply.** You paste the reply code into the first device's window.
4. **Check.** Both screens show the same **safety number** (six digits,
   such as `899 786`). If the numbers differ, stop: someone may be in
   the middle.
5. **Connected.** `Tunnel up` appears on both screens. The tunnel lasts
   until you stop it (Ctrl+C, or **Disconnect** on the phone). Each new
   connection needs a new invite.

## Words you will see

| Word | Meaning |
|---|---|
| Invite (`PQN1-…`) | The code that starts a connection. It works once, for 10 minutes |
| Reply code (`PQR1-…`) | The answer from the device that joins |
| Safety number | Six digits that must match on both screens |
| Tunnel | The private, encrypted link between the two devices |
| Exit node | A device (usually your VPS) that sends the other device's internet traffic out under its own address. That is what makes PostQPN work like a VPN |
| Relay | Your VPS passing encrypted packets between two devices that cannot reach each other directly ([RELAY.md](../RELAY.md)) |
| Administrator | The tunnel changes network settings, so the computer asks for administrator rights (Windows: "Run as administrator"; Mac and Linux: `sudo`) |
