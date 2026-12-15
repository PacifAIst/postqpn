# Getting PostQPN

PostQPN is one program, `postqpn`, used from a terminal window. There is
no installer yet. You download a folder and run the program from it.

Android has an app instead: see [android.md](android.md). On Windows there
is also a small window with an icon next to the clock, `postqpn-tray.exe`:
see [windows-tray.md](windows-tray.md).

## 1. Download

1. Open the newest release: <https://github.com/PacifAIst/postqpn/releases/latest> (no account needed).
2. Under **Assets**, click **postqpn-desktop.zip**.
3. Unzip it (right-click, *Extract All…* on Windows). Inside there is one
   folder per system:

| Folder | For |
|---|---|
| `windows-amd64` | Windows on an Intel or AMD processor (most PCs) |
| `windows-arm64` | Windows on ARM (Snapdragon laptops) |
| `macos-apple` | Mac with an Apple chip (M1 and later) |
| `macos-intel` | Mac with an Intel chip |
| `linux-amd64` | Linux on x86-64: most PCs and most servers (VPS) |
| `linux-arm64` | Linux on ARM64: Raspberry Pi (64-bit), ARM servers |

Not sure which Windows you have? Settings > System > About > "System
type". Not sure about the Mac? Apple menu > About This Mac > "Chip".

### What's in the download

| File | What it does |
|---|---|
| `deploy.bat` (Windows) | Double-click once: sets up your VPS (runs `deploy.ps1`) |
| `run.bat` (Windows) | Double-click to connect: all traffic through the VPS (runs `run.ps1`); close the window or press Ctrl+C to disconnect |
| `deploy.ps1`, `run.ps1` | The PowerShell scripts behind the `.bat` files (Windows blocks double-clicked `.ps1` files, so use the `.bat` files) |
| `deploy.sh`, `run.sh` | The same for Linux and macOS: `bash deploy.sh` once, then `bash run.sh` |
| `vps-setup.sh` | Runs on the VPS (`deploy` copies it there): installs PostQPN as a service, opens UDP port 51900, checks the VPS can do tunnels |
| `windows-amd64/`, `windows-arm64/`, `macos-*/`, `linux-*/` | The program itself, one folder per system |
| `windows-*/postqpn-tray.exe` | Windows only: the same, as a window with an icon next to the clock ([windows-tray.md](windows-tray.md)) |
| `SHA256SUMS` | Checksums; `run` checks them before starting |
| `README.txt` | A short version of this table |

The Android app is a separate file in the same release:
`postqpn-android-arm64.apk` (see [android.md](android.md)). The newest test
builds between releases are on the repository's Actions page (artifacts
`postqpn-desktop` and `postqpn-android-apk`; a free GitHub account is
needed there).

Everything below is the manual way, if you do not use the scripts.

## 2. Open a terminal as administrator

The tunnel changes network settings, so PostQPN needs administrator
rights.

**Windows**

1. Open the Start menu, type `PowerShell`, right-click **Windows
   PowerShell** and choose **Run as administrator** (in Spanish:
   *Ejecutar como administrador*). Click **Yes**.
2. Go to the folder. For example, if you unzipped it in Downloads:

   ```powershell
   cd $env:USERPROFILE\Downloads\postqpn-desktop\windows-amd64
   ```

3. Check that it works:

   ```powershell
   .\postqpn.exe version
   ```

   `postqpn.exe` and `wintun.dll` must stay in the same folder. If Windows
   says the file is blocked: right-click `postqpn.exe` > Properties > tick
   **Unblock** > OK.

**Mac**

1. Open **Terminal** (Applications > Utilities).
2. Go to the folder and allow the program to run (macOS blocks programs
   downloaded from the Internet that are not from the App Store):

   ```sh
   cd ~/Downloads/postqpn-desktop/macos-apple
   chmod +x postqpn
   xattr -d com.apple.quarantine postqpn
   sudo ./postqpn version
   ```

   `sudo` asks for your Mac password. Nothing appears while you type it;
   that is normal.

**Linux**

```sh
cd ~/Downloads/postqpn-desktop/linux-amd64
chmod +x postqpn
sudo ./postqpn version
```

## 3. Put PostQPN on your server (VPS)

Your VPS runs Linux. Copy the program from your computer to the server,
then log in to the server.

1. **From your computer** (Windows PowerShell, *not* inside PuTTY; on a
   Mac or Linux, Terminal), in the folder where you unzipped the
   download. Replace `203.0.113.10` with your server's address:

   ```powershell
   cd $env:USERPROFILE\Downloads
   scp postqpn-desktop/linux-amd64/postqpn root@203.0.113.10:/usr/local/bin/postqpn
   ```

   (On a Mac or Linux: `cd ~/Downloads`, then the same `scp` line.) It
   asks for the server's password, or uses your SSH key.

2. **On the server** (log in with PuTTY or `ssh root@203.0.113.10`):

   ```sh
   chmod +x /usr/local/bin/postqpn
   postqpn version
   ```

To update PostQPN on a server where it is in use, copy the new file to
`/usr/local/bin/postqpn.new`, then run `mv /usr/local/bin/postqpn.new
/usr/local/bin/postqpn`. Linux refuses to overwrite a program that is
running, but it can replace it this way.

## Build it yourself (optional)

With Go installed (the version in `go.mod`) and the source code:

```sh
git clone https://github.com/PacifAIst/postqpn
cd postqpn
go build ./cmd/postqpn
```

On Windows you also need `wintun.dll` next to `postqpn.exe`. Get it from
<https://www.wintun.net> (version 0.14.1, folder `bin/amd64` or
`bin/arm64`).

Next: [use your VPS as a VPN](vpn.md) (the easy way: `deploy.bat` and
`run.bat` in the download, or `bash deploy.sh` and `bash run.sh`), or
[connect two of your devices](two-devices.md).
