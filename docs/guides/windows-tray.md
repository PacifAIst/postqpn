# PostQPN on Windows with a window: the tray app

`postqpn-tray.exe` is PostQPN with a small window and an icon next to the
clock, for people who prefer clicking to typing. It does what the Android
app does and runs the same code as the command line. `run.bat` and
`postqpn.exe` keep working as before, and all three share the remembered
servers: a server you paired with `run.bat` shows up in the tray app too.

## Start it

1. Download and unzip `postqpn-desktop` as in [install.md](install.md).
2. Open your Windows folder (`windows-amd64` on most PCs) and double-click
   **postqpn-tray.exe**. Keep it next to `wintun.dll`.
3. Windows asks for administrator rights (the tunnel changes network
   settings): click **Yes**. The first time, SmartScreen may say "Windows
   protected your PC", because the test build is not signed: click **More
   info**, then **Run anyway**.
4. A small "Loading…" window shows for two seconds, then the PostQPN
   window opens, and the PostQPN icon sits next to the clock (open the
   **^** arrow if Windows hides it there). The icon is grey when not
   connected and navy and teal when connected.

Closing the window keeps PostQPN running next to the clock. Click the icon
to open the window again; right-click it for **Connect / Disconnect**,
**Donate** and **Quit**. **Quit** disconnects first.

## Use it

- **Paste invite and connect**: copy the invite (`PQN1-…` code or link)
  from your messenger, then click the button. The reply code is copied for
  you: send it back the same way. Compare the **safety number** with the
  other screen.
- **Connect to …** (when a server is remembered): one click, no codes.
- **Use as VPN** and **Remember this server** are on by default, as in the
  Android app. Use as VPN sends all your internet traffic through the other
  device when it offers it (your VPS with `deploy.bat`); Remember lets you
  reconnect without codes next time.
- When a connection to a remembered server drops (the server restarted,
  the network was gone), the app **reconnects by itself**, with pauses from
  2 seconds up to a minute, until you click **Disconnect**.
- Below: the speed, the data used today and this month, the details (the
  same lines the command line prints), and the green **♥ Donate** button.

## Good to know

- Only one PostQPN connection at a time on a PC: do not run `run.bat` and
  the tray app together.
- Between a dropped connection and the reconnect, traffic is not blocked:
  unlike the Android app, the tray app has no kill switch yet. With Use as
  VPN on, websites may briefly see your own address while it reconnects.
- The data counters are kept in `tray-usage.json` next to the remembered
  servers (`%AppData%\PostQPN`).
