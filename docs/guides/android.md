# PostQPN on Android

The Android app connects your phone to one of your devices, usually your
own server (VPS), so that the phone can use it as a VPN. The app has one
screen and three buttons.

> **Test version.** It is not in the Play Store yet, and it can only
> *join*. The invite is made on the other device (your server or a PC).

## Install

1. On a computer, open
   <https://github.com/PacifAIst/postqpn/actions/workflows/android.yml>
   (you need a free GitHub account), click the newest run with a green
   tick, and under **Artifacts** download **postqpn-android-apk**. Unzip
   it: you get `postqpn-android-arm64.apk` (smaller, for almost every
   phone made since 2017) and `postqpn-android.apk` (for every phone,
   including old 32-bit ones, and for emulators). Take the arm64 one; if
   Android says the app is not compatible, take the other.
2. Copy the file to the phone (USB cable, or send it to yourself), and
   open it on the phone. Android asks to allow installing apps from that
   source: allow it, then tap **Install**.
3. **Updating:** a build signed with the project's fixed test key installs
   over the previous one and keeps the VPN permission. A build signed with
   a one-off key (Android then says "App not installed" or "conflicts with
   an existing package") needs the old app uninstalled first; Android then
   asks for the VPN permission again.

Needs Android 8 or newer.

## Connect

1. On your server, start the exit (step 1 of [vpn.md](vpn.md)):

   ```sh
   postqpn invite --text --foreground --offer-exit
   ```

2. Get the `PQN1-…` invite to the phone, in one of two ways:
   - **Scan it**: under the code, the server's window also shows it as a
     **QR code**. In PostQPN, tap **Scan QR**: the phone's camera opens;
     photograph the QR code straight on, filling the picture, in focus.
     The QR code is about 100 characters wide: if it looks broken, make
     the server window wider (PuTTY: maximise it). It appears only in a
     terminal window, not when a script reads the output; `--no-qr`
     turns it off.
   - **Paste it**: copy it from the server window and send it to yourself
     in your messenger. On the phone, long-press the message and **Copy**
     it, then tap **Paste invite and connect**.
3. Keep **Use as VPN** on. The first time, Android asks whether PostQPN
   may create a VPN: tap **OK**. Or, without copying: long-press the
   invite message in your messenger, tap **Share**, and choose
   **PostQPN**. The card under the logo always says what the app is
   doing; if something goes wrong, it says what, and **Details** has the
   full log.
4. The app copies the **reply code** for you. Send it back (paste it to
   yourself in the messenger), copy it on the computer, and paste it into
   the server's window, then press Enter.
5. The app shows the **safety number**. It must match the one in the
   server's window. Then it says **Connected**. A key icon appears at the
   top of the screen, and a PostQPN notification shows the connection.

Check it: open <https://ipleak.net> on the phone. It must show your
server's address.

## Next time with one tap: remember the server

If the server was started with `--remember` and runs `postqpn serve`
(the PC scripts' `deploy` sets that up; see [vpn.md](vpn.md)), keep
**Remember this server** on (it is on by default, like **Use as VPN**)
when you tap **Paste invite and connect**. The app says when the server is
remembered. From then on the screen shows **Connect to …**: one tap, no
codes, and the tunnel is up within a few seconds. **Forget …** removes the
server from the phone. With the switch off, the app stores nothing.

The green **♥ Donate** button at the top right opens the project's
donation page in your browser. At the bottom: the security scans the code
passed (CodeQL and Semgrep run on every change) and the app's version.

Once the server is remembered, the app **stays connected by itself**: if
the connection ends without you pressing Disconnect (you closed the PuTTY
window in which you made the invite, the network was gone for a minute,
the phone slept for more than half an hour), it reconnects to the server's
`postqpn serve`, first after 2 seconds, then with longer pauses (at most a
minute), for as long as it takes: only **Disconnect** stops it. So you can
close PuTTY after the pairing: the app moves to `postqpn serve` on its own.

**Kill switch** (on by default, with **Use as VPN**): while it reconnects,
the phone's traffic is blocked instead of going out around the VPN, so
your own address never leaks. Turn it off if you prefer the internet to
keep working without the VPN during a drop.

**Always-on VPN** (an Android setting; the app cannot switch it on
itself): tap **Always-on VPN…**, then the gear next to PostQPN, and turn on
**Always-on VPN**. Android then starts PostQPN by itself, also after a
restart, and it connects to the remembered server with your switches. Turn
on **Block connections without VPN** there too for the strongest
protection: no app reaches the internet without the VPN, not even before
PostQPN has started. The line under the button shows what Android reports.
Trade-off: while the VPN is down (no network, the server is off), nothing
works, and a hotel or airport Wi-Fi login page cannot open: switch Block
connections without VPN off for that moment, in the same place.

## While connected

- PostQPN keeps running when you switch apps or turn off the screen, also
  for a long time: a phone that sleeps for minutes keeps its connection.
  The notification shows that it is on (or reconnecting). Tap the
  notification to open the app.
- Under the buttons: the **speed** (download and upload, every second),
  the **data used** today and this month (it starts again at zero each
  month), and a **graph** of the last two minutes' speed and of each day's
  data this month. Only what goes through PostQPN is counted.
- **Details** opens the connection's details (path, server address,
  post-quantum key epoch, last WireGuard handshake) and the log.
- **Disconnect** ends the connection (and stops reconnecting), and the keys
  are erased. To connect again: **Connect to …** if the server is
  remembered, otherwise a new invite from the server.
- With **Use as VPN** off, only the private tunnel to the other device is
  used. The phone's other traffic goes out as usual.
- The phone's hotspot does not share the VPN: Android sends hotspot
  traffic around every VPN app. Run PostQPN on the laptop itself instead.

## If something goes wrong

- **"Android closed the VPN permission at once"**: another VPN app (for
  example Proton VPN) is set as **Always-on VPN**, and Android then allows
  no other VPN. Tap **Open VPN settings**, tap the gear next to that app,
  turn off **Always-on VPN**, and try again. (Only one VPN can run at a
  time on Android anyway.)
- **"Copy the invite code … first"**: the clipboard does not hold an
  invite. Copy the whole `PQN1-…` message again.
- **It stays on "Connecting…"**: the invite may have expired (10 minutes)
  or been used already. Make a new one on the server.
- **"The other device does not offer to carry all traffic"**: start the
  server's side with `--offer-exit`.
- **The connection ends when you switch from Wi-Fi to mobile data**:
  connect again with a new invite. The test version does not move the
  connection to the new network yet.
- **Details** at the bottom of the app shows the technical log; it helps
  when you report a problem.

Technical notes (what the app does, how it is built): [ANDROID.md](../ANDROID.md).
