# SPDX-License-Identifier: MIT
#
# PostQPN: set up your VPS once. Double-click deploy.bat (it runs this).
# It asks for the VPS's address, sets up a password-free SSH login, copies
# PostQPN to the VPS and installs it there as a service (vps-setup.sh).
# After that, run.bat connects. Running it again updates the VPS.
#
#   deploy.bat              set up or update the VPS
#   deploy.bat -Uninstall   remove PostQPN from the VPS

param([switch]$Uninstall)

# Not 'Stop': in Windows PowerShell 5.1 that turns anything ssh.exe writes to
# its error output into a crash (NativeCommandError), even with 2>$null.
# Every result is checked explicitly instead ($LASTEXITCODE, -ErrorAction Stop).
$ErrorActionPreference = 'Continue'
try { [Console]::OutputEncoding = [Text.Encoding]::UTF8 } catch { }
$here = Split-Path -Parent $MyInvocation.MyCommand.Path
$cfgDir = Join-Path $env:APPDATA 'PostQPN'
$cfg = Join-Path $cfgDir 'vps.txt'

function Ok($m) { Write-Host "OK: $m" -ForegroundColor Green }
function Say($m) { Write-Host $m }
function Fail($m, $fix) {
    Write-Host "PROBLEM: $m" -ForegroundColor Red
    if ($fix) { Write-Host "What to do: $fix" -ForegroundColor Yellow }
    Read-Host 'Press Enter to close' | Out-Null
    exit 1
}

Say 'PostQPN: setting up your VPS'
Say ''

# 1. PowerShell and the SSH client.
if ($PSVersionTable.PSVersion.Major -lt 5) { Fail 'PowerShell 5 or newer is needed.' 'Update Windows (Windows 10 and 11 have it).' }
if (-not (Get-Command ssh.exe -ErrorAction SilentlyContinue) -or -not (Get-Command scp.exe -ErrorAction SilentlyContinue)) {
    Say 'The OpenSSH client is missing. Installing it (Windows asks for administrator rights)...'
    try {
        Start-Process powershell.exe -Verb RunAs -Wait -ErrorAction Stop -ArgumentList '-NoProfile', '-Command', 'Add-WindowsCapability -Online -Name OpenSSH.Client~~~~0.0.1.0'
    } catch { }
    $env:Path = [Environment]::GetEnvironmentVariable('Path', 'Machine') + ';' + [Environment]::GetEnvironmentVariable('Path', 'User')
    if (-not (Get-Command ssh.exe -ErrorAction SilentlyContinue)) {
        Fail 'The OpenSSH client could not be installed.' 'Settings > Apps > Optional features > Add a feature > "OpenSSH Client", then run deploy.bat again.'
    }
    Ok 'OpenSSH client installed'
}

# 2. The program for the VPS must be in this download.
foreach ($f in 'linux-amd64\postqpn', 'linux-arm64\postqpn', 'vps-setup.sh') {
    if (-not (Test-Path (Join-Path $here $f))) {
        Fail "This folder is incomplete: $f is missing." 'Unzip the whole postqpn-desktop download again and run deploy.bat from it.'
    }
}

# 3. The VPS address and login.
$vps = ''
$user = 'root'
if (Test-Path $cfg) {
    $saved = @(Get-Content $cfg)
    if ($saved.Count -ge 1) { $vps = $saved[0].Trim() }
    if ($saved.Count -ge 2 -and $saved[1].Trim()) { $user = $saved[1].Trim() }
}
$prompt = 'Your VPS address (its IP address or name)'
if ($vps) { $prompt += " [$vps]" }
$in = Read-Host $prompt
if ($in) { $vps = $in.Trim() }
if (-not $vps) { Fail 'No VPS address given.' 'Your VPS provider shows it in its panel, for example 203.0.113.10.' }
if ($vps -notmatch '^[A-Za-z0-9][A-Za-z0-9.:-]*$') { Fail "'$vps' is not an IP address or a server name." 'Type only the address, for example 203.0.113.10 (no user name, no @).' }
for ($try = 0; ; $try++) {
    $in = Read-Host "Login user on the VPS: press Enter for $user (not the password: SSH asks for it later)"
    if (-not $in) { break }
    $in = $in.Trim()
    if ($in -cmatch '^[a-z_][a-z0-9_.-]{0,31}$') { $user = $in; break } # case-sensitive: user names are lowercase
    Write-Host 'That does not look like a user name (if it was the password: do not type it here, SSH asks for it later).' -ForegroundColor Yellow
    if ($try -ge 2) { Fail 'No valid user name given.' 'Press Enter for root, or type the user name your VPS provider gave you.' }
}
$target = "$user@$vps"

# 4. Reachable on the SSH port.
Say "Checking that $vps answers on port 22 (SSH)..."
$tcp = New-Object Net.Sockets.TcpClient
try {
    $wait = $tcp.BeginConnect($vps, 22, $null, $null)
    if (-not $wait.AsyncWaitHandle.WaitOne(8000) -or -not $tcp.Connected) { throw 'timeout' }
} catch {
    Fail "$vps does not answer on port 22 (SSH)." 'Check the address, that the VPS is running, and that SSH is allowed in its firewall.'
} finally { $tcp.Close() }
Ok "$vps answers"

# 5. A password-free SSH login (a key, made once).
$sshDir = Join-Path $env:USERPROFILE '.ssh'
$key = Join-Path $sshDir 'id_ed25519'
if (-not (Test-Path $key)) {
    New-Item -ItemType Directory -Force $sshDir | Out-Null
    & ssh-keygen.exe -q -t ed25519 -N '""' -f $key
    if ($LASTEXITCODE -ne 0 -or -not (Test-Path "$key.pub")) { Fail 'Could not create an SSH key.' 'Run deploy.bat again; if it keeps failing, report it.' }
    Ok 'SSH key created for this PC'
}
$opts = @('-o', 'StrictHostKeyChecking=accept-new', '-o', 'ConnectTimeout=10')
& ssh.exe @opts -o BatchMode=yes $target 'true' 2>$null
if ($LASTEXITCODE -ne 0) {
    Say "Installing this PC's key on the VPS. Type the VPS password when asked (only this once; nothing appears while you type)."
    # PowerShell sends the key with CRLF: the remote side strips the CR. Single
    # quotes only: Windows PowerShell 5.1 mangles double quotes in arguments.
    Get-Content "$key.pub" | & ssh.exe @opts $target 'umask 077; mkdir -p ~/.ssh && tr -d ''\r'' >> ~/.ssh/authorized_keys'
    & ssh.exe @opts -o BatchMode=yes $target 'true' 2>$null
    if ($LASTEXITCODE -ne 0) { Fail "The login to $target still asks for a password." "Check the user and password. Some VPS allow only keys: add the key in $key.pub in your provider's panel." }
}
Ok "SSH login to $target works without a password"

# 6. Root, or passwordless sudo.
$sudo = ''
if ($user -ne 'root') {
    & ssh.exe @opts -o BatchMode=yes $target 'sudo -n true' 2>$null
    if ($LASTEXITCODE -ne 0) { Fail "$user cannot use sudo without a password." 'Log in as root (user root), or allow passwordless sudo for this user.' }
    $sudo = 'sudo '
}

if ($Uninstall) {
    & scp.exe @opts -q (Join-Path $here 'vps-setup.sh') "${target}:/tmp/postqpn-setup.sh"
    & ssh.exe @opts $target "${sudo}bash /tmp/postqpn-setup.sh --uninstall; rc=`$?; rm -f /tmp/postqpn-setup.sh; exit `$rc"
    if ($LASTEXITCODE -ne 0) { Fail 'Removing PostQPN from the VPS failed (see above).' '' }
    Remove-Item $cfg -ErrorAction SilentlyContinue
    Ok 'PostQPN removed from the VPS.'
    Read-Host 'Press Enter to close' | Out-Null
    exit 0
}

# 7. The VPS's processor.
$arch = (& ssh.exe @opts -o BatchMode=yes $target 'uname -sm' | Out-String).Trim()
switch -Regex ($arch) {
    '^Linux (x86_64|amd64)$' { $folder = 'linux-amd64' }
    '^Linux (aarch64|arm64)$' { $folder = 'linux-arm64' }
    default { Fail "The VPS runs '$arch'; PostQPN needs Linux on x86-64 or ARM64." '' }
}

# 8. Consent for the exit (the legal warning).
Write-Host ''
Write-Host 'Your devices will send their internet traffic out through this VPS, so websites see the VPS address.' -ForegroundColor Yellow
Write-Host 'That traffic looks like yours to the rest of the Internet: you are responsible for it. Use it only for your own devices or people you trust; your VPS provider''s terms apply.' -ForegroundColor Yellow
$ans = Read-Host 'Type yes to continue'
if ($ans.Trim().ToLower() -ne 'yes') { Fail 'Not confirmed, nothing was changed.' 'Run deploy.bat again when you are ready.' }

# 9. Copy and install.
Say 'Copying PostQPN to the VPS...'
& scp.exe @opts -q (Join-Path $here "$folder\postqpn") "${target}:/tmp/postqpn-upload"
if ($LASTEXITCODE -ne 0) { Fail 'Copying the program to the VPS failed.' 'Check that the VPS has free disk space, then run deploy.bat again.' }
& scp.exe @opts -q (Join-Path $here 'vps-setup.sh') "${target}:/tmp/postqpn-setup.sh"
if ($LASTEXITCODE -ne 0) { Fail 'Copying the setup script to the VPS failed.' '' }
& ssh.exe @opts $target "${sudo}bash /tmp/postqpn-setup.sh /tmp/postqpn-upload; rc=`$?; rm -f /tmp/postqpn-setup.sh; exit `$rc"
if ($LASTEXITCODE -ne 0) { Fail 'The VPS setup did not finish (the reason is above).' '' }

try {
    New-Item -ItemType Directory -Force $cfgDir -ErrorAction Stop | Out-Null
    Set-Content -Path $cfg -Value @($vps, $user) -ErrorAction Stop
} catch {
    Fail "The VPS is ready, but its address could not be saved in $cfg." 'Check that your user folder is writable, then run deploy.bat again (it is quick the second time).'
}
Write-Host ''
Ok 'Your VPS is ready. Next: double-click run.bat to connect.'
Read-Host 'Press Enter to close' | Out-Null
