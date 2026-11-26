# Owner tasks for the Phase 3 gate

**When all tasks are done (or you want to stop early), reply "Phase 3 gate
results ready" and Claude will read docs/owner-results/ and either declare
Phase 3 STOP passed or list what's blocking.**

Every task ends with a checkpoint file in [owner-results/](owner-results/):
fill in that file (it already has the checklist), and copy the report files
the task produces into the same folder. Report files are written by
`--report`; they are **redacted** (no invite or reply codes, no `#k=`
secret, no domain, no public IP addresses), so they are safe to send
through any channel and safe to commit. You do not need to commit anything:
Claude reads the folder on this PC,
`C:\DOWNLOAD\AI projects\PostQPN\docs\owner-results\`.

The same list, with the same numbers, is in
[PROGRESS.md](PROGRESS.md#waiting-on-owner).

| Task | What | Why it matters | Time | Gate item? |
|---|---|---|---|---|
| [T1](#t1--namecheap-test-pairing-across-two-networks-phase2-build) | Namecheap test: pairing across two networks (phase2 build) | The only test of the invite file on real web hosting and of NAT traversal on real home networks | 45 min | **Yes** |
| [T2](#t2--nat-lab-in-wsl-with-iptables--not-needed) | NAT lab in WSL with iptables: **not needed** | CI now runs the full matrix | 0 min | Done by CI |
| [T3](#t3--real-windows-pc-tunnel-with-wintun-phase3-build) | Real Windows PC: tunnel with Wintun (phase3 build) | CI's Windows runners are virtual machines; a physical PC with your antivirus, firewall and Spanish Windows is the real target | 25 min | **Yes** |
| [T4](#t4--real-mac-tunnel-with-utun-phase3-build) | Real Mac: tunnel with utun (phase3 build) | Same reason, for macOS | 15 min (done together with T3) | **Yes** |
| [T5](#t5--send-the-protocol-review-request) | Send the protocol review request: **on hold until the re-test of the role-order fix passes** | Brief decision #9: an external review before Phase 3's STOP. The request is updated (refrozen at 649bc5b, row 15 noted); Claude will say when | 15 min | **Yes** (sending it; the review itself takes weeks) |
| [T6](#t6--legal-review-request--not-needed) | Legal review request: **not needed** | PostQPN is MIT-licensed since 2026-11-24: no Wintun exception, no CLA | 0 min | No |

**Order:** T1 first (no administrator rights, no tunnel). T3 and T4 are
written to run **together in one session** (the Mac invites, the Windows PC
joins). T5 is an e-mail and can be sent any time.

**Binaries.** They are already built on this PC in
`C:\DOWNLOAD\AI projects\PostQPN\dist\` (never committed, never published):
`dist\phase2\` for T1 and `dist\phase3\` for T3 and T4. Each folder has a
`README.txt` and a `SHA256SUMS` file. They were built from commit `649bc5b`;
`version` prints `postqpn 0.1.0-phase2+649bc5b (test build without the
tunnel: pairing, NAT traversal and post-quantum keys only)` or
`postqpn 0.1.0-phase3+649bc5b`. If the folder is ever lost, rebuild it in
Git Bash with:

```bash
cd "/c/DOWNLOAD/AI projects/PostQPN" && bash scripts/dist.sh
```

**About the symbols.** PostQPN prints `✔`, `…` and `✖`. If your console
shows boxes or `?` instead, that is only the font; the report files contain
the real characters.

---

## T1 — Namecheap test: pairing across two networks (phase2 build)

**Why it matters.** It is the Phase 2 acceptance test the brief asks for and
the first Phase 3 gate item: an invite file uploaded to ordinary cPanel
hosting, downloaded by the other device, two real home networks, a direct
path through both NATs, the post-quantum key, and matching safety numbers.
It uses the **phase2** build, which never creates a network interface and
never needs administrator rights.

**Time:** about 45 minutes (5 of them for the one-time hosting setup).

**Status: PASSED** (owner, 2026-11-25), with the role-order limitation documented in TESTING.md section 5: on the owner's networks it connects when the hotspot invites, not when this PC does. **First attempt, 2026-11-25:** exit 5 (`No direct path`) although both
networks showed "easy NAT", and no report files were saved. A review of
the code found no bug in the four suspected places (see PROGRESS.md). The
current build now explains a failed search on both screens. Run T1 again
from T1.1 (B needs the new binary), with the reports, and do T1.5 if step
7 ends with exit 5 again.

**You need:**

- **Computer A** = this Windows PC (it has the binaries and the repository).
- **Computer B** = any second computer (Windows, Mac or Linux) **on a
  different network**. Good: A on your home internet, B on your phone's
  hotspot or on another building's Wi-Fi. Not good: both on the same Wi-Fi
  (that tests nothing about NATs).
- Your Namecheap cPanel login and your domain.
- A USB stick, and an end-to-end encrypted messenger (Signal or WhatsApp)
  on your phone or on both computers.

### T1.1 Copy the binaries to B (5 min)

1. Copy the folder `C:\DOWNLOAD\AI projects\PostQPN\dist\phase2` to the USB
   stick, then onto **B's Desktop**, so that B has a folder named `phase2`
   on its Desktop.
2. On B, open a terminal in that folder and check the files:

   **B is Windows** (PowerShell; normal, not administrator):
   ```powershell
   cd ([Environment]::GetFolderPath('Desktop') + '\phase2')
   $exe = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { '.\postqpn-phase2-windows-arm64.exe' } else { '.\postqpn-phase2-windows-amd64.exe' }
   Get-ChildItem postqpn-* | ForEach-Object { $h = (Get-FileHash $_.FullName).Hash.ToLower(); if (Select-String -Path SHA256SUMS -SimpleMatch $h -Quiet) { "OK        $($_.Name)" } else { "MISMATCH  $($_.Name)" } }
   & $exe version
   ```

   **B is a Mac** (Terminal):
   ```sh
   cd ~/Desktop/phase2
   P=./postqpn-phase2-darwin-$(uname -m | sed 's/x86_64/amd64/')
   chmod +x postqpn-phase2-*; xattr -d com.apple.quarantine postqpn-phase2-* 2>/dev/null
   shasum -a 256 -c SHA256SUMS
   $P version
   ```

   **B is Linux** (copy the folder to your home folder instead of the
   Desktop):
   ```sh
   cd ~/phase2
   P=./postqpn-phase2-linux-$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/')
   chmod +x postqpn-phase2-*
   sha256sum -c SHA256SUMS
   $P version
   ```

   **Expected:** six lines with `OK` (Windows: `OK        postqpn-…`; Mac and
   Linux: `postqpn-phase2-…: OK`), no `MISMATCH` or `FAILED`, then exactly:
   ```
   postqpn 0.1.0-phase2+649bc5b (test build without the tunnel: pairing, NAT traversal and post-quantum keys only)
   ```

### T1.2 Prepare the web folder (once, 5 min)

1. Log in to cPanel → **File Manager**. Click **Settings** (top right) →
   tick **Show Hidden Files (dotfiles)** → **Save**.
2. Open `public_html` → **+ Folder** → name `pq` → **Create New Folder**.
3. Open `pq` → **+ File** → name `.htaccess` → **Create New File**.
   Right-click `.htaccess` → **Edit** → **Edit** again, paste exactly this,
   then **Save Changes**:
   ```apache
   Options -Indexes
   <FilesMatch "\.pqn$">
     ForceType application/octet-stream
     Header set Cache-Control "no-store, max-age=0"
     Header set X-Robots-Tag "noindex, nofollow"
   </FilesMatch>
   ```
4. If your domain is behind Cloudflare (orange cloud in Cloudflare's DNS
   page), add a Cache Rule "bypass cache" for `/pq/*`. If you have not set
   up Cloudflare yourself, skip this step.

### T1.3 Network check on both computers (2 min)

On **A** (PowerShell, normal):
```powershell
cd "C:\DOWNLOAD\AI projects\PostQPN\dist\phase2"
.\postqpn-phase2-windows-amd64.exe stun --report "C:\DOWNLOAD\AI projects\PostQPN\docs\owner-results\T1-A-stun.txt"
```

On **B**, in the same terminal as T1.1:

- Windows: `& $exe stun --report T1-B-stun.txt`
- Mac or Linux: `$P stun --report T1-B-stun.txt`

**Expected** (the port number differs; on a network without IPv6 the first
line says `(IPv4)` only):
```
✔ UDP port 50161 open (IPv4 and IPv6).
… Asking 2 STUN servers what your public address is…
  stun.l.google.com:19302 (IPv4) says your public address is …
  stun.cloudflare.com:3478 (IPv4) says your public address is …
```
then **one** verdict line:

| Verdict line | Meaning |
|---|---|
| `✔ Your device has a public address (no NAT). Direct connections work.` | no NAT |
| `✔ Your network allows direct connections (easy NAT).` | easy NAT |
| `✔ Your network changes your public port for every destination (hard or symmetric NAT). A direct connection usually works only if the other device has a public address (no NAT); otherwise use IPv6, or wait for the relay (planned).` | hard NAT |
| `✔ Only one STUN server answered, so your NAT type is unknown. Direct connections may still work.` | unknown: run it again; if it repeats, try T1.4 anyway |
| `✖ No STUN server answered. This network may block UDP, or this device is offline.` (exit code 10) | UDP blocked: this network cannot be used, pick another |

**What to expect from the pair** (this is what the NAT lab measured, see
[TESTING.md section 4](TESTING.md#4-nat-lab-scriptsnatlabsh)):

| A | B | Expected result of T1.4 |
|---|---|---|
| easy or no NAT | easy or no NAT | connects |
| no NAT | hard | connects |
| easy | hard (phone hotspots often are) | no direct path, exit code 5, **unless** both STUN outputs also show an `(IPv6)` line, in which case it usually connects over IPv6 |
| hard | hard | no direct path, exit code 5 |

If your pair is one of the last two rows, either run T1.4 anyway (the exit-5
result is useful data: write it in T1.md) **and then** move B to another
network and repeat T1.3–T1.4, or move B first. T1 passes with one
successful run.

### T1.4 The test (15 min)

1. **A, window 1** (PowerShell, normal). The first command asks for your
   domain once: type it as you would in a browser, without `https://`, for
   example `example.com`, and press Enter.
   ```powershell
   cd "C:\DOWNLOAD\AI projects\PostQPN\dist\phase2"
   $d = Read-Host "Your domain, without https://"
   .\postqpn-phase2-windows-amd64.exe invite --url "https://$d/pq/" --expires 30m --report "C:\DOWNLOAD\AI projects\PostQPN\docs\owner-results\T1-A-invite.txt"
   ```
   **Expected**, exactly these lines (`xxxxxxxxxx` = 10 random letters and
   digits; your domain where it says `<your domain>`; the verdict line is
   yours from T1.3):
   ```
   … Checking your network…
   ✔ Your network allows direct connections (easy NAT).
     Public address seen by the STUN servers: <your public address>:<port>
   ✔ Invite file written: invite-xxxxxxxxxx.pqn (558 bytes, encrypted; safe to upload).
     1. Upload invite-xxxxxxxxxx.pqn to your web folder https://<your domain>/pq/
     2. Send this link to your friend through an end-to-end encrypted messenger:

        https://<your domain>/pq/invite-xxxxxxxxxx.pqn#k=<52 capital letters and digits>

     It works once and expires in 30 minutes. Delete the file from your web space afterwards.
   … Waiting for your friend's reply code… Paste it here and press Enter:
   ```
   **Leave this window open.** The link has this shape:
   `https://` + your domain + `/pq/invite-` + 10 characters + `.pqn#k=` + 52
   characters.
2. **Upload:** cPanel File Manager → `public_html/pq` → **Upload** → select
   the file `invite-xxxxxxxxxx.pqn` from
   `C:\DOWNLOAD\AI projects\PostQPN\dist\phase2\`.
3. **Check the upload, A, window 2** (open a second PowerShell window; it asks
   for the domain again):
   ```powershell
   cd "C:\DOWNLOAD\AI projects\PostQPN\dist\phase2"
   $d = Read-Host "Your domain, without https://"
   $f = (Get-ChildItem invite-*.pqn | Sort-Object LastWriteTime | Select-Object -Last 1).Name
   [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
   $r = Invoke-WebRequest "https://$d/pq/$f" -UseBasicParsing
   "$($r.StatusCode) $($r.RawContentLength) bytes, Cache-Control: $($r.Headers['Cache-Control'])"
   ```
   **Expected**, exactly:
   ```
   200 558 bytes, Cache-Control: no-store, max-age=0
   ```
   This fetches the link **without** the `#k=` part, which is exactly what
   B's PostQPN will do: the secret after `#` never leaves the computers. A
   red error with `(404)` means the file is not in `public_html/pq`. A
   different `Cache-Control` means `.htaccess` is not active: check T1.2
   step 3. If PowerShell itself cannot connect (`Se ha terminado la conexión`
   / `The underlying connection was closed`; the Windows PowerShell 5.1
   web client is old), open the link without the `#k=…` part in a browser
   instead: a 558-byte file must download. Write in T1.md which check you
   used.
4. **Send the link:** copy the whole link from window 1 (from `https://` to
   the end of the `#k=…` part) and send it to B through Signal or WhatsApp.
   Never paste it anywhere public.
5. **B joins.** In B's terminal from T1.3, paste the link when asked:

   - Windows:
     ```powershell
     $link = Read-Host "Paste the link"
     & $exe join --report T1-B-join.txt "$link"
     ```
   - Mac or Linux:
     ```sh
     printf 'Paste the link and press Enter: '; read LINK
     $P join --report T1-B-join.txt "$LINK"
     ```
   **Expected on B**, in this order (`HH:MM` is the expiry time):
   ```
   ✔ Invite downloaded (558 bytes).
   … Checking your network…
   ✔ Your network allows direct connections (easy NAT).
     Public address seen by the STUN servers: <B's public address>:<port>
   ✔ Invite decrypted. It expires at HH:MM.
     Send this reply code back to your friend (same messenger). They paste it into their PostQPN window:

     PQR1-…

   … Looking for a direct path…
   ```
   The **reply code** is the `PQR1-…` line, 365 characters long, printed by
   **B**. Copy it whole.
6. **Reply:** send the reply code from B to A through the messenger. On A,
   click into **window 1**, paste it, press Enter. If the messenger wrapped
   it over several lines, paste it wrapped; PostQPN joins the pieces.
7. **Expected on A**, within about 15 seconds:
   ```
   ✔ Reply code accepted. The invite can no longer be used.
   … Looking for a direct path…
   ✔ Direct path found (UDP, IPv4).
   … Path found. Waiting for post-quantum key exchange…
   ✔ Post-quantum key established (ML-KEM-768 + X25519).
   ✔ Safety number: 123 456. Compare it with your peer by phone: it must be the same on both screens.
     Encrypted ping 1: 23.4ms round trip (post-quantum epoch 1)
   ```
   and on B the same lines from `✔ Direct path found` on. The path line may
   say `(UDP, IPv6)` instead; the numbers differ.

   **If A instead ends with `✖ No direct path to the other device was
   found.` (exit code 5), after about a minute:** do not close B's window
   yet. A has printed `What the search for a direct path did` lines just
   above the `✖` line. Now click into **B's** window and press **Ctrl+C**:
   B prints the same lines for its side, into its report. Then skip to
   step 13 (collect B's reports), delete the invite file (step 12), and
   do **T1.5**. The two reports together show which direction was blocked
   ([TESTING.md section 5](TESTING.md#a-failed-path-search-exit-5-which-side-dropped-the-packets)).
8. **Compare the safety numbers** on the two screens. They must be
   identical.
9. **Let it run for 5 minutes.** The `post-quantum epoch` number in the ping
   lines must reach **3** (a new post-quantum key about every 2 minutes).
10. **Status, A, window 2:**
    ```powershell
    .\postqpn-phase2-windows-amd64.exe status --report "C:\DOWNLOAD\AI projects\PostQPN\docs\owner-results\T1-A-status.txt"
    ```
    **Expected** lines include:
    ```
    State:          Connected. Post-quantum key established (ML-KEM-768 + X25519). (connected)
    Post-quantum:   epoch 3, key age 41s
    ```
    (the epoch is 3 or more; the key age is under 2 minutes 10 seconds).
11. **Stop with key erasure, A, window 2:**
    ```powershell
    .\postqpn-phase2-windows-amd64.exe down
    ```
    **Expected** in window 2 (`1234` = a process number):
    ```
    Stopped the session in process 1234: tunnel closed, keys erased.
    ```
    in window 1:
    ```
    ✔ Stopped by postqpn down. The tunnel is closed and the keys were erased from memory.
    ```
    and on B:
    ```
    ✖ Your peer ended the session.
      (exit code 7)
    ```
12. **Clean up:** in cPanel, delete `invite-xxxxxxxxxx.pqn` from
    `public_html/pq`. Then in A's window 2 run the check from step 3 again
    (`$r = Invoke-WebRequest …` and the line after it). **Expected:** a red
    error containing `(404)`.
13. **Collect B's reports:** copy `T1-B-stun.txt` and `T1-B-join.txt` from
    B's `phase2` folder to A's
    `C:\DOWNLOAD\AI projects\PostQPN\docs\owner-results\` (USB stick, or
    send them to yourself; they are redacted).

### T1.5 Only after an exit 5 in step 7: swap the roles (10 min)

This tells whether the order matters. In T1.4, B starts probing A as soon
as it has joined, minutes before A sends anything (A waits for the pasted
reply). Some routers mishandle packets that arrive before their own side
has sent anything. If the swapped run connects, A's network is the one that
mishandles them. No web hosting is needed: the invite goes through the
messenger as text.

1. **B invites.** In B's terminal from T1.3:
   - Windows: `& $exe invite --text --expires 30m --report T1-B-invite-swap.txt`
   - Mac or Linux: `$P invite --text --expires 30m --report T1-B-invite-swap.txt`

   B prints a long `PQN1-…` code. Send it whole to A through the messenger.
2. **A joins**, in window 1:
   ```powershell
   cd "C:\DOWNLOAD\AI projects\PostQPN\dist\phase2"
   $code = Read-Host "Paste the PQN1 code"
   .\postqpn-phase2-windows-amd64.exe join --report "C:\DOWNLOAD\AI projects\PostQPN\docs\owner-results\T1-A-join-swap.txt" "$code"
   ```
   A prints a `PQR1-…` reply code. Send it to B and paste it into B's
   window.
3. **Connected** (`✔ Direct path found` and `✔ Post-quantum key
   established` on both): compare the safety numbers, then press Ctrl+C
   on A.
   **Exit 5 again**: wait until the side that failed has printed its
   lines, then press Ctrl+C in the other window.
4. Copy `T1-B-invite-swap.txt` from B to `docs\owner-results\`.

Write in T1.md whether the swapped run connected.

### T1 pass/fail

**Pass** when all of these hold:

- [ ] T1.1: six `OK` lines and the exact version line on B
- [ ] T1.4 step 3: `200 558 bytes, Cache-Control: no-store, max-age=0`
- [ ] B printed `✔ Invite downloaded (558 bytes).` and `✔ Invite decrypted.`
- [ ] A printed `✔ Reply code accepted.`
- [ ] Both printed `✔ Direct path found (…)` and `✔ Post-quantum key established (ML-KEM-768 + X25519).`
- [ ] The safety numbers were identical
- [ ] The ping lines reached `post-quantum epoch 3`
- [ ] `down` stopped A with the erasure line, and B ended with exit code 7
- [ ] After deleting the file, step 3 gave `(404)`

**Fail** on any `✖` line other than B's final `Your peer ended the
session.`. The most likely ones (all in [TESTING.md section 5](TESTING.md#5-reading-failures)):

| Line starting with | Exit | Meaning |
|---|---|---|
| `✖ The invite could not be downloaded from` | 10 | Wrong folder, file not uploaded, or already deleted |
| `✖ The invite could not be decrypted` | 3 | The `#k=` part was cut off: copy the whole link |
| `✖ This invite has expired` / `… already been used` | 4 | Older than 30 minutes, or already joined: start T1.4 again |
| `✖ No direct path to the other device was found.` | 5 | Expected only for the NAT combinations in the T1.3 table. With two easy NATs it is a finding: press Ctrl+C on B, keep both reports, and do T1.5 (step 7 explains) |
| `✖ Both networks block direct connections (hard NAT on both sides).` | 5 | Same |
| `✖ Your device can reach the other one, but the other side never started the post-quantum key exchange` | 5 | One-way path: record it |
| `✖ Your devices found each other, but the post-quantum key exchange did not complete.` | 6 | **A real finding**: large UDP packets dropped. Record which networks |
| `✖ The post-quantum key exchange failed its integrity check` | 6 | **A real finding**: report it |

### T1 checkpoint

Fill in [owner-results/T1.md](owner-results/T1.md). Files that must be in
`docs\owner-results\` at the end: `T1-A-stun.txt`, `T1-A-invite.txt`,
`T1-A-status.txt`, `T1-B-stun.txt`, `T1-B-join.txt`. After a T1.5 run, also
`T1-B-invite-swap.txt` and `T1-A-join-swap.txt`.

---

## T2 — NAT lab in WSL with iptables — NOT NEEDED

**Nothing to do.** This task existed only in case CI could not run the NAT
lab. It can: every push runs `scripts/natlab.sh` on a GitHub Ubuntu runner
(job `natlab` in `.github/workflows/ci.yml`) across the full matrix (no NAT,
easy NAT, symmetric NAT on each side). All six cells match the theory (run
45199874617 on commit ff108de, and every run since). No cell needs WSL. The
matrix is in the job summary and in the `natlab-results` artifact of each
run; [TESTING.md section 4](TESTING.md#4-nat-lab-scriptsnatlabsh) has the
table.

[owner-results/T2.md](owner-results/T2.md) is already filled in.

---

## T3 — Real Windows PC: tunnel with Wintun (phase3 build)

**Why it matters.** The tunnel interface is the part of PostQPN that
differs most between operating systems. CI tests it on virtual machines;
this test runs it on a real PC with its own antivirus, firewall and Spanish
Windows, with your eyes on the adapter. It also checks that `wintun.dll`
loads from next to the `.exe`.

**Time:** about 25 minutes for T3 and T4 together.

**You need:** this Windows PC (it is the **joiner**, address `10.77.0.2`)
and the Mac from T4 (the **inviter**, `10.77.0.1`). Both may be on the same
Wi-Fi: this test is about the tunnel, not about NATs. Start with T4.1 on the
Mac, then come back here.

### T3.1 Open an administrator PowerShell and check the folder

Start menu → type `PowerShell` → right-click **Windows PowerShell** → **Run
as administrator** (Spanish Windows: **Ejecutar como administrador**) →
**Yes** (**Sí**). Then:
```powershell
cd "C:\DOWNLOAD\AI projects\PostQPN\dist\phase3\windows-amd64"
Get-ChildItem postqpn-*, wintun.dll | ForEach-Object { $h = (Get-FileHash $_.FullName).Hash.ToLower(); if (Select-String -Path ..\SHA256SUMS -SimpleMatch $h -Quiet) { "OK        $($_.Name)" } else { "MISMATCH  $($_.Name)" } }
.\postqpn-phase3-windows-amd64.exe version
```
**Expected**, exactly:
```
OK        postqpn-phase3-windows-amd64.exe
OK        wintun.dll
postqpn 0.1.0-phase3+649bc5b
```
`wintun.dll` must stay in this folder, next to the `.exe`.

### T3.2 Join the Mac's invite

When the Mac (T4.2) shows its `PQN1-…` code, send it to this PC (for
example through Signal or WhatsApp on both computers, or the messenger's web
version) and copy it. Then, in the administrator window:
```powershell
$code = Read-Host "Paste the PQN1 code from the Mac"
.\postqpn-phase3-windows-amd64.exe join --report "C:\DOWNLOAD\AI projects\PostQPN\docs\owner-results\T3-windows-join.txt" "$code"
```
It prints a `PQR1-…` reply code: send it back to the Mac (T4.3). **Expected
on this PC**, after the Mac accepts the reply:
```
✔ Direct path found (LAN).
… Path found. Waiting for post-quantum key exchange…
✔ Post-quantum key established (ML-KEM-768 + X25519).
✔ Safety number: 123 456. Compare it with your peer by phone: it must be the same on both screens.
✔ Using overlay 10.77.0.2/24.
✔ Tunnel up on PostQPN: this device is 10.77.0.2, your peer is 10.77.0.1.
```
The path may also be `(UDP, IPv4)`. If the overlay line has a note in
brackets, for example `(10.77.0.0/24 was in use on this machine)`, the tunnel
uses another range: **use the two addresses from the `Tunnel up` line instead
of 10.77.0.2 and 10.77.0.1 in every command below.**

### T3.3 Check the adapter (second administrator PowerShell)

Open a **second** PowerShell **as administrator** (as in T3.1):
```powershell
Get-NetIPAddress -InterfaceAlias PostQPN -AddressFamily IPv4 | Format-List InterfaceAlias, IPAddress, PrefixLength
New-NetFirewallRule -DisplayName "PostQPN test ping" -Direction Inbound -Protocol ICMPv4 -IcmpType 8 -InterfaceAlias PostQPN -Action Allow | Out-Null
ping -n 4 10.77.0.1
```
**Expected:**
```
InterfaceAlias : PostQPN
IPAddress      : 10.77.0.2
PrefixLength   : 24
```
then four replies, in English or Spanish:
```
Reply from 10.77.0.1: bytes=32 time=3ms TTL=64
Respuesta desde 10.77.0.1: bytes=32 tiempo=3ms TTL=64
```
and the summary `Received = 4` / `recibidos = 4`, `(0% loss)` /
`(0% perdidos)`. The firewall rule lets the Mac ping this PC in T4.4
(Windows blocks incoming ping on new networks by default); it is removed in
T3.5.

### T3.4 The three status fields (after T4.4)

In the second window:
```powershell
cd "C:\DOWNLOAD\AI projects\PostQPN\dist\phase3\windows-amd64"
.\postqpn-phase3-windows-amd64.exe status --report "C:\DOWNLOAD\AI projects\PostQPN\docs\owner-results\T3-windows-status.txt"
```
**Expected**, these three lines (numbers differ):
```
Tunnel:         up on PostQPN: this device 10.77.0.2, peer 10.77.0.1
Post-quantum:   epoch 2, key age 37s
WireGuard:      last handshake 52s ago; 10520 bytes in, 9940 bytes out
```
The report file holds them as text, so no screenshot is needed. Wait until
the epoch is at least 2 (2 minutes after the tunnel came up) before running
it.

### T3.5 Stop, erase, clean up

In the second window:
```powershell
.\postqpn-phase3-windows-amd64.exe down
Remove-NetFirewallRule -DisplayName "PostQPN test ping"
Get-NetAdapter -Name PostQPN
```
**Expected:** `Stopped the session in process 1234: tunnel closed, keys
erased.`; the first window shows `✔ Stopped by postqpn down. The tunnel is
closed and the keys were erased from memory.`; and the last command prints a
red error (`No MSFT_NetAdapter objects found with property 'Name' equal to
'PostQPN'`, or the Spanish equivalent): the adapter is gone.

### T3 failure messages (exact text)

| You see | Exit | Meaning |
|---|---|---|
| `✖ Creating the tunnel needs administrator rights.` | 9 | The window is not "Run as administrator": redo T3.1 |
| `✖ The tunnel driver is missing: on Windows, wintun.dll must sit next to postqpn.exe; on Linux, /dev/net/tun must exist.` | 11 | `wintun.dll` is not in the same folder as the `.exe`, or is the wrong architecture |
| `✖ The WireGuard tunnel could not be started, although the post-quantum key exchange worked.` | 11 | **A real finding.** Also run `Get-NetAdapter \| Format-Table Name, InterfaceDescription, Status` and paste its output into T3.md |
| `✖ No free private address range for the tunnel: 10.77.0.0/24 and all 7 alternatives are already used on one of the two devices` | 11 | Another VPN uses all candidates; write down which VPN |
| `✖ The other device runs without a tunnel (--no-tunnel, or a phase 2 build), so there is no tunnel to connect to.` | 11 | One side used a phase2 binary |
| `✖ Your peer stopped the session because its tunnel could not start.` | 7 | Read the Mac's window: the error is there |

If Windows Security or your antivirus shows a warning about `wintun.dll` or
the new adapter, write down its exact text in T3.md.

### T3 pass/fail

- [ ] T3.1: two `OK` lines and the exact version line
- [ ] `✔ Tunnel up on PostQPN: this device is 10.77.0.2, your peer is 10.77.0.1.` (or another range, with the note)
- [ ] `Get-NetIPAddress` shows the address with `PrefixLength : 24`
- [ ] `ping -n 4 10.77.0.1`: 4 of 4 received
- [ ] The Mac's ping to this PC (T4.4): 4 of 4 received
- [ ] Status report has the `Tunnel:`, `Post-quantum:` (epoch ≥ 2) and `WireGuard:` lines
- [ ] `down` printed the erasure line and the adapter is gone afterwards
- [ ] No antivirus or Windows Security warning (or: its text is recorded)

### T3 checkpoint

Fill in [owner-results/T3.md](owner-results/T3.md). Files:
`T3-windows-join.txt`, `T3-windows-status.txt`.

---

## T4 — Real Mac: tunnel with utun (phase3 build)

**Why it matters.** Same as T3, for macOS: a real `utun` interface, its
point-to-point address, and `sudo`.

**Time:** included in T3's 25 minutes.

**You need:** a Mac with **macOS 13 (Ventura) or later** (the Go 1.27
toolchain does not support older versions), your Mac password for `sudo`,
and the Windows PC from T3.

### T4.1 Copy and check the binaries

Copy the folder `C:\DOWNLOAD\AI projects\PostQPN\dist\phase3` to the USB
stick and onto the **Mac's Desktop** (folder `phase3`). In Terminal:
```sh
sw_vers -productVersion
cd ~/Desktop/phase3
P=./postqpn-phase3-darwin-$(uname -m | sed 's/x86_64/amd64/')
chmod +x postqpn-phase3-darwin-*; xattr -d com.apple.quarantine postqpn-phase3-darwin-* 2>/dev/null
shasum -a 256 -c SHA256SUMS
$P version
```
**Expected:** a version of `13` or higher (for example `14.6.1`), eight
lines ending in `: OK`, and exactly `postqpn 0.1.0-phase3+649bc5b`.

### T4.2 Invite (the Mac is the inviter)

```sh
sudo $P invite --text --expires 30m --report T4-mac-invite.txt
```
Type your Mac password when `sudo` asks (nothing is shown while you type).
If macOS asks whether Terminal may find devices on your local network, click
**Allow**. **Expected:**
```
✔ Invite created. Send this whole text to your friend through an end-to-end encrypted messenger (Signal, WhatsApp):

  PQN1-…

  It works once and expires in 30 minutes. Anyone who sees it can use it, so do not post it publicly.
… Waiting for your friend's reply code… Paste it here and press Enter:
```
Send the whole `PQN1-…` code to the Windows PC and do T3.2 there.

### T4.3 Paste the reply

Paste the `PQR1-…` code from the Windows PC into this window and press
Enter. **Expected:**
```
✔ Reply code accepted. The invite can no longer be used.
… Looking for a direct path…
✔ Direct path found (LAN).
… Path found. Waiting for post-quantum key exchange…
✔ Post-quantum key established (ML-KEM-768 + X25519).
✔ Safety number: 123 456. Compare it with your peer by phone: it must be the same on both screens.
✔ Using overlay 10.77.0.1/24.
✔ Tunnel up on utun4: this device is 10.77.0.1, your peer is 10.77.0.2.
```
`utun4` may be another number (`utun3`, `utun6`, …): macOS numbers them in
order of creation. **The safety number must be the same as on the Windows
PC.** If the overlay line has a note, use the addresses from the `Tunnel up`
line below, as in T3.2.

### T4.4 Check the interface and ping (second Terminal window)

Open a second Terminal window (⌘N):
```sh
cd ~/Desktop/phase3
P=./postqpn-phase3-darwin-$(uname -m | sed 's/x86_64/amd64/')
ifconfig | grep "10.77.0.1 -->"
ping -c 4 10.77.0.2
```
**Expected:**
```
	inet 10.77.0.1 --> 10.77.0.2 netmask 0xffffffff
```
then four lines `64 bytes from 10.77.0.2: icmp_seq=0 ttl=128 time=3.1 ms`
(`ttl=128` because Windows answers) and
`4 packets transmitted, 4 packets received, 0.0% packet loss`. If no reply
comes back, check that the Windows firewall rule of T3.3 was created; then
check the Mac's stealth mode with
`/usr/libexec/ApplicationFirewall/socketfilterfw --getstealthmode` (stealth
mode only affects pings **to** the Mac).

### T4.5 Status fields (after 2 minutes)

```sh
sudo $P status --report T4-mac-status.txt
```
**Expected**, these three lines (numbers differ):
```
Tunnel:         up on utun4: this device 10.77.0.1, peer 10.77.0.2
Post-quantum:   epoch 2, key age 15s
WireGuard:      last handshake 1m23s ago; 9876 bytes in, 10520 bytes out
```
`status` needs `sudo` here because the session runs as root.

### T4.6 Stop

Do T3.5 on the Windows PC first (it stops both sides: the Mac shows
`✖ Your peer ended the session.` and `(exit code 7)`). Then check that the
interface is gone:
```sh
ifconfig | grep "10.77.0.1 -->" || echo "interface gone"
```
**Expected:** `interface gone`. Finally copy `T4-mac-invite.txt` and
`T4-mac-status.txt` from the Mac's `phase3` folder to this PC's
`C:\DOWNLOAD\AI projects\PostQPN\docs\owner-results\`.

### T4 failure messages (exact text)

| You see | Exit | Meaning |
|---|---|---|
| `✖ Creating the tunnel needs administrator rights.` | 9 | `sudo` was left out |
| `✖ The WireGuard tunnel could not be started, although the post-quantum key exchange worked.` | 11 | **A real finding**: also run `ifconfig -l` and paste its output into T4.md |
| `zsh: bad CPU type in executable` | — | Wrong file: re-run the `P=…` line in the same window |
| A dialog: `"postqpn-phase3-darwin-arm64" cannot be opened because the developer cannot be verified` | — | The `xattr` line of T4.1 was skipped: click **Cancel** and run that line again |

### T4 pass/fail

- [ ] macOS 13 or later; eight `OK` lines; the exact version line
- [ ] `✔ Tunnel up on utunN: this device is 10.77.0.1, your peer is 10.77.0.2.`
- [ ] Same safety number as the Windows PC
- [ ] `ifconfig` shows `inet 10.77.0.1 --> 10.77.0.2 netmask 0xffffffff`
- [ ] `ping -c 4 10.77.0.2`: 4 packets received
- [ ] Status report has the `Tunnel:`, `Post-quantum:` (epoch ≥ 2) and `WireGuard:` lines
- [ ] The session ended with exit code 7 after T3.5, and the interface is gone

### T4 checkpoint

Fill in [owner-results/T4.md](owner-results/T4.md). Files:
`T4-mac-invite.txt`, `T4-mac-status.txt`.

---

## T5 — Send the protocol review request

**On hold: do not send yet.** The role-order fix (protocol row 15, TTL 7) is implemented, and PROTOCOL.md and REVIEW_REQUEST.md are updated (refrozen at commit 649bc5b). Send after the guided re-test of the fix has passed; Claude will say "send T5".

**Why it matters.** Brief decision #9: an external review of the protocol
before Phase 3's STOP. The protocol is **frozen** for this review: any later
change needs your approval and a note to the reviewer.

**Time:** 15 minutes to send. The review itself: the e-mail proposes two
weeks.

**Steps:**

1. Open [REVIEW_REQUEST.md](REVIEW_REQUEST.md). Section 1 lists the
   candidates and their public contact routes (checked on 2026-11-24).
   **Recommended first:** the Rosenpass team, `info@rosenpass.eu`.
2. Create a new e-mail from your own address. Copy the **Subject** line and
   the **body** from section 2 of REVIEW_REQUEST.md. Sign it with your name.
3. Attach these two files (they are plain text; any mail program can attach
   them):
   - `C:\DOWNLOAD\AI projects\PostQPN\docs\PROTOCOL.md`
   - `C:\DOWNLOAD\AI projects\PostQPN\docs\THREAT_MODEL.md`
4. Send it. If you write to more than one candidate, send separate e-mails,
   not one e-mail with everyone in copy.
5. If you have not heard back in 10 days, send the same e-mail to the next
   candidate.

**Pass:** at least one request sent. **Done** (for the Phase 3 STOP): a
reviewer's answer or report arrived, or you decide to continue without one.

### T5 checkpoint

Fill in [owner-results/T5.md](owner-results/T5.md): whom you wrote to, the
date, and any answer (paste it in, or summarise it).

---

## T6 — Legal review request — NOT NEEDED

**Nothing to do.** This task asked a lawyer about a draft AGPL exception for
`wintun.dll` and about a contributor licence agreement (CLA). On 2026-11-24
you relicensed PostQPN under the **MIT License**, which needs neither: MIT
has no source-code rule for libraries shipped alongside, Wintun's own
licence allows shipping the unmodified DLL with PostQPN
([DEPENDENCIES.md section 5](DEPENDENCIES.md#5-wintundll-phase-3-windows-full-build-only)),
and contributions are accepted under the MIT License itself
([CONTRIBUTING.md](../CONTRIBUTING.md)).

[owner-results/T6.md](owner-results/T6.md) is already filled in.
