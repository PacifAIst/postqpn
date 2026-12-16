# PostQPN on Windows with a window: the tray app

`postqpn-tray.exe` is PostQPN as a small panel next to the clock, for
people who prefer clicking to typing. It does what the Android app does
and runs the same code as the command line. `run.bat` and `postqpn.exe`
keep working as before, and all three share the remembered servers: a
server you paired with `run.bat` shows up in the tray app too.

## Start it

1. Download **postqpn-windows.zip** from the newest release
   (<https://github.com/PacifAIst/postqpn/releases/latest>; 9 MB, 64-bit
   Intel or AMD PCs) and unzip it. It is also in `postqpn-desktop.zip`
   ([install.md](install.md)), in the `windows-amd64` folder (or
   `windows-arm64` for Windows on ARM).
2. Double-click **postqpn-tray.exe**. Keep it next to `wintun.dll`.
3. Windows asks for administrator rights (the tunnel changes network
   settings): click **Yes**. The first time, SmartScreen may say "Windows
   protected your PC", because the test build is not signed: click **More
   info**, then **Run anyway**.
4. A small "Loading…" window shows for two seconds, then the PostQPN panel
   slides up next to the clock, and the PostQPN icon sits in the taskbar's
   notification area (open the **^** arrow if Windows hides it there). The
   icon has a dot at the bottom right: green when connected, red when not
   (and the logo is grey then).

The panel works like the system's own flyouts: **click the icon** to slide
it in, click anywhere else (or press Escape) to slide it away; PostQPN
keeps running. Right-click the icon for **Connect / Disconnect**,
**Donate** and **Quit**. **Quit** disconnects first. With animations
turned off in Windows (Settings > Accessibility > Visual effects), the
panel appears without sliding.

## Use it

- **Connect to …** (when a server is remembered): one click, no codes.
- **Paste invite and connect**: copy the invite (`PQN1-…` code or link)
  from your messenger, then click the button. The reply code is copied for
  you: send it back the same way. Compare the **safety number** with the
  other screen.
- **Use as VPN** and **Remember this server** are on by default, as in the
  Android app. Use as VPN sends all your internet traffic through the other
  device when it offers it (your VPS with `deploy.bat`); Remember lets you
  reconnect without codes next time.
- When a connection to a remembered server drops (the server restarted,
  the network was gone), the app **reconnects by itself**, with pauses from
  2 seconds up to a minute, until you click **Disconnect**.
- **Kill switch** (on by default; with Use as VPN): while all traffic goes
  through your server, and between a drop and the reconnect, Windows lets
  no other program reach the internet outside the tunnel, so your own
  address never leaks. It uses Windows Filtering Platform rules that
  Windows removes by itself when PostQPN ends or crashes; **Disconnect**,
  **Quit** or the switch open the internet again. While it holds,
  devices on your home network (printers, a NAS) are blocked too, and a
  hotel or airport login page cannot open: turn the switch off for that.
- **Start with Windows**: PostQPN starts when you sign in (a scheduled
  task with administrator rights, so no prompt each time) and connects to
  the remembered server without opening the panel. It also starts on a
  laptop running on battery. It needs Windows' *Task Scheduler* service (it
  always runs on a normal Windows); if that service is stopped, the switch
  goes back and a notification says so: restart the PC and try again. Together with the kill
  switch, the PC is never online without the VPN after sign-in.
- Below: the speed and the data used today and this month. **Show
  details** opens the same lines the command line prints.
- The green **♥ Donate** button is at the top right. At the bottom: the
  security scans the code passed (CodeQL and Semgrep run on every change),
  the version, and **Forget …** for the remembered server.
- The panel can be used with the keyboard: Tab moves between the buttons
  and switches, Space or Enter presses them.

## Good to know

- Only one PostQPN connection at a time on a PC: do not run `run.bat` and
  the tray app together.
- The switches are kept in `tray-settings.json` and the data counters in
  `tray-usage.json`, next to the remembered servers (`%AppData%\PostQPN`).
- To undo Start with Windows by hand: Task Scheduler, task **PostQPN**,
  Delete (or turn the switch off).
