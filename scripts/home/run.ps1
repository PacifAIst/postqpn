# SPDX-License-Identifier: MIT
#
# PostQPN: connect this PC to your VPS, as a VPN. Double-click run.bat (it
# runs this). The first time, it pairs this PC with the VPS through SSH
# (deploy.bat set that up), so no codes need copying; after that it
# reconnects without codes. Close the window or press Ctrl+C to
# disconnect.
#
#   run.bat          connect
#   run.bat -Pair    pair again (after the VPS was reinstalled or forgot this PC)

param([switch]$Pair)

# Not 'Stop': in Windows PowerShell 5.1 that turns anything ssh.exe writes to
# its error output into a crash (NativeCommandError), even with 2>$null.
# Every result is checked explicitly instead ($LASTEXITCODE, -ErrorAction Stop).
$ErrorActionPreference = 'Continue'
try { [Console]::OutputEncoding = [Text.Encoding]::UTF8 } catch { }
$here = Split-Path -Parent $MyInvocation.MyCommand.Path
$cfg = Join-Path (Join-Path $env:APPDATA 'PostQPN') 'vps.txt'

function Ok($m) { Write-Host "OK: $m" -ForegroundColor Green }
function Say($m) { Write-Host $m }
function Warn($m) { Write-Host "WARNING: $m" -ForegroundColor Yellow }
function Fail($m, $fix) {
    Write-Host "PROBLEM: $m" -ForegroundColor Red
    if ($fix) { Write-Host "What to do: $fix" -ForegroundColor Yellow }
    Read-Host 'Press Enter to close' | Out-Null
    exit 1
}

# 1. Administrator rights (the tunnel needs them): ask Windows, once.
$me = New-Object Security.Principal.WindowsPrincipal([Security.Principal.WindowsIdentity]::GetCurrent())
if (-not $me.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    $argList = @('-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', "`"$PSCommandPath`"")
    if ($Pair) { $argList += '-Pair' }
    try {
        Start-Process powershell.exe -Verb RunAs -ErrorAction Stop -ArgumentList $argList
    } catch {
        Fail 'PostQPN needs administrator rights to create the tunnel, and Windows did not give them.' 'Run run.bat again and click Yes when Windows asks.'
    }
    exit 0
}
$host.UI.RawUI.WindowTitle = 'PostQPN'

# 2. The program for this PC.
$folder = 'windows-amd64'
if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64' -or $env:PROCESSOR_ARCHITEW6432 -eq 'ARM64') { $folder = 'windows-arm64' }
$exe = Join-Path $here "$folder\postqpn.exe"
$dll = Join-Path $here "$folder\wintun.dll"
if (-not (Test-Path $exe) -or -not (Test-Path $dll)) {
    Fail "postqpn.exe or wintun.dll is missing in the $folder folder." 'Unzip the whole postqpn-desktop download again and run run.bat from it.'
}
Unblock-File -Path $exe, $dll -ErrorAction SilentlyContinue
$sums = Join-Path $here 'SHA256SUMS'
if (Test-Path $sums) {
    foreach ($f in @("$folder/postqpn.exe", "$folder/wintun.dll")) {
        $line = Select-String -Path $sums -SimpleMatch $f | Select-Object -First 1
        if ($line) {
            $want = ($line.Line -split '\s+')[0].ToLower()
            $got = (Get-FileHash (Join-Path $here $f) -Algorithm SHA256).Hash.ToLower()
            if ($want -ne $got) { Fail "$f does not match its checksum (the file is damaged or changed)." 'Download postqpn-desktop again.' }
        }
    }
}
$ver = (& $exe version 2>&1 | Out-String).Trim()
if ($LASTEXITCODE -ne 0 -or -not $ver) {
    Fail 'postqpn.exe does not start.' 'Your antivirus may block it: allow it in Windows Security > Virus & threat protection > Protection history, then run run.bat again.'
}
Ok $ver

# 3. Already running?
$running = @(Get-Process postqpn -ErrorAction SilentlyContinue)
if ($running.Count -gt 0) {
    $ans = Read-Host 'PostQPN is already running on this PC. Stop it and connect again? (yes/no)'
    if ($ans.Trim().ToLower() -ne 'yes') { exit 0 }
    & $exe down 2>&1 | Out-Null
    Start-Sleep -Seconds 2
    Get-Process postqpn -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
    Ok 'the old session was stopped'
}
# A DNS rule left by a crash (PostQPN also removes it itself).
try { Get-DnsClientNrptRule | Where-Object Comment -eq 'PostQPN' | Remove-DnsClientNrptRule -Force } catch { }

# 4. Another VPN fights over the routes.
try {
    $other = @(Get-NetAdapter -ErrorAction SilentlyContinue | Where-Object {
            $_.Status -eq 'Up' -and $_.Name -ne 'PostQPN' -and $_.InterfaceDescription -match 'TAP|TUN|WireGuard|Wintun|VPN|OpenVPN|Tailscale|ZeroTier|Nord|Proton|Astrill|Express'
        })
    if ($other.Count -gt 0) { Warn ("another VPN seems to be on: " + (($other | ForEach-Object { $_.Name }) -join ', ') + '. Two VPNs at once fight over the routes: turn the other one off.') }
} catch { }

# 5. The Internet.
$net = New-Object Net.Sockets.TcpClient
try {
    $w = $net.BeginConnect('1.1.1.1', 443, $null, $null)
    if (-not $w.AsyncWaitHandle.WaitOne(6000) -or -not $net.Connected) { throw 'timeout' }
} catch {
    Fail 'This PC has no Internet connection.' 'Connect to a network, then run run.bat again.'
} finally { $net.Close() }

# 6. Paired already? Then reconnect without codes.
$list = (& $exe devices 2>&1 | Out-String)
if ($Pair -or $list -notmatch 'Remembered servers') {
    # First time: pair over SSH (set up by deploy.bat).
    if (-not (Test-Path $cfg)) { Fail 'This PC does not know your VPS yet.' 'Run deploy.bat first.' }
    $saved = @(Get-Content $cfg)
    $vps = $saved[0].Trim()
    $user = 'root'
    if ($saved.Count -ge 2 -and $saved[1].Trim()) { $user = $saved[1].Trim() }
    $target = "$user@$vps"
    $sudo = ''
    if ($user -ne 'root') { $sudo = 'sudo ' }
    if (-not (Get-Command ssh.exe -ErrorAction SilentlyContinue)) { Fail 'The OpenSSH client is missing.' 'Run deploy.bat again (it installs it).' }
    & ssh.exe -o BatchMode=yes -o ConnectTimeout=10 -o StrictHostKeyChecking=accept-new $target 'true' 2>$null
    if ($LASTEXITCODE -ne 0) { Fail "The SSH login to $target does not work." 'Run deploy.bat again.' }
    $remote = (& ssh.exe -o BatchMode=yes $target 'date +%s' | Out-String).Trim()
    $local = [int64]([DateTimeOffset]::UtcNow.ToUnixTimeSeconds())
    if ($remote -match '^\d+$' -and [math]::Abs([int64]$remote - $local) -gt 60) {
        Warn "the clocks of this PC and the VPS differ by $([math]::Abs([int64]$remote - $local)) seconds. Turn on automatic time on both, or the connection may be refused."
    }
    Say 'Pairing this PC with your VPS (once; about 20 seconds)...'
    $psi = New-Object Diagnostics.ProcessStartInfo
    $psi.FileName = 'ssh.exe'
    $psi.Arguments = "-o BatchMode=yes -o ServerAliveInterval=15 $target `"${sudo}postqpn invite --text --foreground --offer-exit --remember 2>&1`""
    $psi.UseShellExecute = $false
    $psi.RedirectStandardInput = $true
    $psi.RedirectStandardOutput = $true
    $psi.StandardOutputEncoding = [Text.Encoding]::UTF8
    $inv = [Diagnostics.Process]::Start($psi)
    $code = $null
    $snVps = $null
    while ($null -eq $code) {
        $line = $inv.StandardOutput.ReadLine()
        if ($null -eq $line) { break }
        Say "  [VPS] $line"
        if ($line -match '(PQN1-[A-Za-z0-9_-]+\.[A-Z2-7]{52})') { $code = $Matches[1] }
    }
    if ($null -eq $code) { Fail 'The VPS did not make an invite (its lines are above).' 'Run deploy.bat again; if it keeps failing, report these lines.' }
    $psj = New-Object Diagnostics.ProcessStartInfo
    $psj.FileName = $exe
    $psj.Arguments = "join --foreground --remember --exit-after-pings 2 $code" # the exit comes with connect
    $psj.UseShellExecute = $false
    $psj.RedirectStandardOutput = $true
    $psj.StandardOutputEncoding = [Text.Encoding]::UTF8
    $join = [Diagnostics.Process]::Start($psj)
    $reply = $null
    $snPc = $null
    $remembered = $false
    while ($true) {
        $line = $join.StandardOutput.ReadLine()
        if ($null -eq $line) { break }
        Say "  [PC]  $line"
        if ($null -eq $reply -and $line -match '(PQR1-[A-Za-z0-9_-]{360})') {
            $reply = $Matches[1]
            $inv.StandardInput.WriteLine($reply) # the reply code goes back through SSH
            $inv.StandardInput.Flush()
        }
        if ($line -match 'Safety number: (\d{3} \d{3})') { $snPc = $Matches[1] }
        if ($line -match 'This server is remembered') { $remembered = $true }
    }
    $join.WaitForExit()
    while ($true) {
        $line = $inv.StandardOutput.ReadLine()
        if ($null -eq $line) { break }
        Say "  [VPS] $line"
        if ($line -match 'Safety number: (\d{3} \d{3})') { $snVps = $Matches[1] }
    }
    $inv.WaitForExit()
    if ($snPc -and $snVps -and $snPc -ne $snVps) { Fail "The safety numbers differ ($snPc here, $snVps on the VPS): someone may be in the middle." 'Do not use this connection. Check your network and run run.bat -Pair again.' }
    if (-not $remembered) { Fail 'The pairing did not finish (the lines are above).' 'Run run.bat again; if it keeps failing, run deploy.bat again.' }
    Ok "paired, safety numbers match ($snPc); from now on run.bat connects without codes"
}

Say ''
Say 'Connecting to your VPS. All internet traffic of this PC goes through it while this window is open.'
Say 'To disconnect: press Ctrl+C or close this window.'
Say ''
& $exe connect --exit-via-peer
$rc = $LASTEXITCODE
Say ''
switch ($rc) {
    0 { Ok 'disconnected' }
    130 { Ok 'disconnected' }
    5 { Write-Host 'The VPS did not answer.' -ForegroundColor Red; Say 'Check that the VPS is running. If it was reinstalled, run deploy.bat, then run.bat -Pair.' }
    7 { Say 'The VPS ended the connection. Run run.bat again to reconnect.' }
    8 { Say 'The connection was lost (network change?). Run run.bat again to reconnect.' }
    9 { Say 'Administrator rights are missing.' }
    default { Say "PostQPN ended with exit code $rc (the reason is above). See docs/guides/troubleshooting.md." }
}
Read-Host 'Press Enter to close' | Out-Null
