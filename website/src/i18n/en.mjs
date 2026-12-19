// SPDX-License-Identifier: MIT
//
// English. Strings are trusted HTML (written here, never user input).

export default {
  dir: "", // the language's folder: "" for English, "es/" for Spanish…
  hreflang: "en",
  htmlLang: "en",
  ogLocale: "en_US",
  short: "EN",
  name: "English",
  numberLocale: "en",

  meta: {
    title: "PostQPN: your own post-quantum VPN, on a server you pick",
    description:
      "Free, open-source VPN on your own server: WireGuard with X-Wing post-quantum keys renewed every two minutes. No account, and no more websites lost to LaLiga's IP blocking.",
    keywords:
      "self-hosted VPN, post-quantum VPN, quantum-safe VPN, WireGuard VPS, X-Wing, ML-KEM, harvest now decrypt later, LaLiga IP blocking, LaLiga Cloudflare block, websites blocked in Spain, free VPN no account",
    ogImage: "img/og-en.png",
    ogAlt: "PostQPN: post-quantum protection on a server you pick",
  },

  skip: "Skip to content",
  nav: { setup: "Set up", test: "Check for leaks", faq: "FAQ", code: "Code" },
  langLabel: "Language",
  donate: "Donate",
  help: { label: "Request support", subject: "PostQPN: help deploying my server" },
  homeLabel: "PostQPN home",

  hero: {
    h1: '<span class="nb">Post-quantum</span> <span class="nb">X-Wing</span> protection on a VPS or dedicated server you pick.',
    lead:
      "PostQPN is a free VPN you host yourself. It runs WireGuard and feeds it a key from an X-Wing exchange (ML-KEM-768 + X25519) that it replaces about every two minutes. No account, no company in the middle, and no more legitimate websites knocked out by LaLiga’s IP blocking.",
    cta: "Set it up in 5 minutes",
    cta2: "Read the code",
    edge: "No crowded shared servers, no sign-up, no email, no password: the whole server is yours. Your speed and how many devices you connect have one limit only, the VPS you pick ({offer}).",
    edgeTrigger: "we tested PostQPN on VenoCloud",
    proof: ["Passed CodeQL and Semgrep security scans", "MIT licence", "Windows, macOS, Linux, Android"],
  },

  pump: {
    label: "Live demonstration",
    title: "A key that lives two minutes",
    current: "Current key",
    next: "Replaced in",
    erased: "Erased",
    note:
      "PostQPN makes a new post-quantum key about every two minutes and erases the old one. This page does the same with a random key, so you can watch the rhythm. The real keys never leave your devices.",
  },

  paper: {
    kicker: "Whitepaper on arXiv",
    title: "Removing the Last Trusted Server: Self-Hosted VPNs with Live Post-Quantum Rekeying Through NATs",
    meta: "arXiv:2612.18453, cs.CR, December 2026",
    read: "Read the paper",
  },

  why: {
    h2: "Recorded today, decrypted tomorrow",
    p: [
      "Anyone who can watch your connection, on a café Wi-Fi or inside a national network, can store your encrypted traffic and wait. Once a large quantum computer exists, it can break X25519, the key exchange that plain WireGuard and most of today’s internet rely on, and read what was stored. This is called <em>harvest now, decrypt later</em>.",
      "PostQPN closes that gap. Every two minutes it runs an X-Wing exchange, which combines ML-KEM-768 (the post-quantum standard NIST published as FIPS 203) with X25519, mixes the result into WireGuard’s key and erases the old one. The encryption itself, ChaCha20-Poly1305 with 256-bit keys, already holds up against quantum computers.",
    ],
    points: [
      ["Your server, your keys", "The tunnel ends on a server you rent or own. No VPN company can keep logs about you, because there is no VPN company."],
      ["WireGuard inside", "Your traffic travels in WireGuard, a small, well-studied VPN protocol. PostQPN adds the post-quantum key; it does not replace WireGuard’s encryption."],
      ["Free and open", "MIT licence. No sign-up, no subscription, no telemetry. The code, the protocol and the paper are public."],
    ],
  },

  film: { "title": "Quick tutorial reel", "note": "The video is embedded from YouTube in privacy-enhanced mode: no cookies are set before it plays; once it plays, YouTube may store data in your browser. Details in the <a href=\"/privacy/\">privacy policy</a>.","label": "PostQPN in action", "soundOn": "Sound on", "soundOff": "Mute", "full": "Full screen"},
  apps: {
    h2: "One tap, on your PC and your phone",
    p: "The Windows panel slides out from the clock, like the system’s own. The Android app is a single screen. Both connect to your remembered server with one tap and reconnect by themselves when the network drops.",
    points: [
      ["Kill switch", "On by default: while the VPN is down or reconnecting, nothing leaves your device outside the tunnel."],
      ["Always on", "Start with Windows, or Android’s Always-on VPN: protected from the moment you sign in."],
      ["Safety number", "When you pair, both screens show the same six digits, so you know nobody sat in the middle."],
    ],
    altWin: "The PostQPN panel on Windows, connected: all traffic goes through your server, with the kill switch on.",
    altAndroid: "The PostQPN app on Android, ready to paste an invite, with Use as VPN, Remember this server and Kill switch on.",
  },

  video: {
    h2: "See it in 30 seconds",
    play: "Play the video",
    note: "The video comes from YouTube (privacy-enhanced mode) and loads only when you scroll to it.",
    open: "Watch it on YouTube",
    title: "PostQPN in 30 seconds",
  },

  setup: {
    h2: "Set it up in three steps",
    intro:
      "You need a Linux server with a public IPv4 address and root login. A small VPS is enough (1 vCPU, 512 MB RAM, Ubuntu or Debian): from <b>$2.99 a month</b> with our special offer on the {offer}, the server we test PostQPN on. And a computer for the first step.",
    copy: "Copy",
    copied: "Copied",
    copyLabel: "Copy this line",
    tabsLabel: "Your system",
    s1: {
      h3: "Put PostQPN on your server",
      p: "On your computer, download PostQPN and run the deploy script. It asks once for your server’s address and password, installs PostQPN there as a service, and opens UDP port 51900.",
      altUnix: "Run it again later to update the server. <code>bash deploy.sh --uninstall</code> removes PostQPN from it.",
      zipBtn: "Download PostQPN (zip, 30 MB)",
      zipSteps: "Unzip it (right-click, <b>Extract All</b>) and double-click <code>deploy.bat</code> in the folder.",
      orPowerShell: "Or, in PowerShell:",
    },
    s2: {
      h3: "Connect your devices",
      winApp: "Download the Windows app",
      winAppNote: "9 MB, for Windows 10 and 11 on 64-bit Intel or AMD PCs (Windows on ARM: <code>windows-arm64</code> in the zip from step 1).",
      win1: "Unzip it and double-click <code>postqpn-tray.exe</code>; allow the administrator prompt. The PostQPN panel opens next to the clock.",
      win2: "Pair it once with your server: in the folder from step 1, double-click <code>run.bat</code>. It pairs by itself, with no codes; close it once it says <b>Tunnel up</b>.",
      winCli: "No app needed? <code>run.bat</code> alone also connects. It is a command-line window, not an app, so Windows shows no SmartScreen warning. Keep it open while you use the VPN (closing it disconnects); it has no kill switch and does not start with Windows.",
      win3: "From then on, click the PostQPN icon next to the clock, then <b>Connect to …</b>. <b>Remember this server</b>, the <b>Kill switch</b> and <b>Start with Windows</b> are in the panel.",
      smartscreenQ: "Windows says “Windows protected your PC”?",
      smartscreen:
        "The test builds are not code-signed yet, so SmartScreen does not know them. Click <b>More info</b>, then <b>Run anyway</b>. To be sure the file is ours, compare it with the <code>SHA256SUMS</code> file in the download (<code>run.bat</code> checks it for you).",
      android:
        "Install the app (Android 8 or newer), then make an invite on your server: log in with PuTTY or <code>ssh</code> and run the second line.",
      fdroid: "Get it on F-Droid",
      fdroidSoon: "F-Droid: coming soon",
      apk: "Download the app (APK)",
      apkNote: "For older 32-bit phones and emulators: <a href=\"{apkAll}\">the universal APK</a>.",
      android2:
        "Copy the <code>PQN1-…</code> code to your phone (a message to yourself works), open PostQPN and tap <b>Paste invite and connect</b>. The app copies a reply code: paste it into the server window. From then on, it is one tap.",
      unix: "In the <code>postqpn-desktop</code> folder. The first time it pairs with your server; after that it just connects. Press Ctrl+C to disconnect.",
    },
    s3: {
      h3: "Check that it works",
      p: "With PostQPN connected, websites should see your server, not you. This check asks our server what your browser looks like from outside, and asks your browser which addresses WebRTC reveals.",
    },
  },

  offer: {
    trigger: "tested VenoCloud VPS",
    title: "Tested with PostQPN, in Frankfurt (outside Spain, so LaLiga's blocks don't reach it)",
    liteSpec: "1 vCPU, 1 GB RAM, 20 GB disk, 4.9 TB traffic, 10 Gbps, IPv4 + IPv6",
    litePrice: "$2.99 a month, or $27 a year",
    plusSpec: "2 vCPU, 2 GB RAM, 40 GB disk, 4.9 TB traffic, 10 Gbps, IPv4 + IPv6",
    plusPrice: "$4.99 a month, or $45 a year",
    note: "Code POSTQPN is applied automatically: 23% off monthly, 42% off yearly.",
    disclosure: "Affiliate links: they support PostQPN at no extra cost to you.",
  },

  pcs: {
    h2: "Connect two computers directly",
    intro:
      "No server needed: two of your computers, for example your home PC and your laptop, get a private network between them with the same post-quantum keys, wherever they are. Remote desktop, file sharing, a game server or SSH work over it; their other internet traffic is not touched. Unzip the download from step 1 on both, and open a terminal as administrator.",
    hintWin: "PowerShell, as administrator",
    hintUnix: "Terminal",
    intelMac: "On a Mac with an Intel chip: <code>macos-intel</code>.",
    a1h: "On PC A: make an invite",
    a1p: "It prints a long code that starts with <code>PQN1-</code> and waits. Send the whole code to PC B as one message (through an end-to-end encrypted messenger if B is far away).",
    bh: "On PC B: join with that invite",
    bp: "Paste the whole invite between the quotes. PC B prints a reply code that starts with <code>PQR1-</code>: send it back to PC A the same way.",
    a2h: "On PC A: paste the reply code",
    a2p: "Paste it into A’s window and press Enter. Both windows show the same six-digit <b>safety number</b>: compare them. Each PC now has an address in the tunnel (10.77.0.1 and 10.77.0.2). Test it from B:",
    a2note:
      "Ctrl+C in either window ends the connection and erases the keys. An invite works once, for ten minutes. The first time on a Mac, allow the program as the <a href=\"https://github.com/PacifAIst/postqpn/blob/main/docs/guides/install.md\">install guide</a> shows. More in the <a href=\"https://github.com/PacifAIst/postqpn/blob/main/docs/guides/two-devices.md\">two-devices guide</a>.",
    nh: "Next time: no codes",
    np: "With <code>--remember</code> on both, the two PCs remember each other. Next time, PC A waits with <code>serve</code> and PC B connects, without invites or reply codes:",
    nnote: "PC B must reach PC A on UDP port 51900: on the same network it works at once; over the internet, forward UDP 51900 on A’s router to PC A. Otherwise make a new invite, as above.",
  },

  test: {
    run: "Check my connection",
    again: "Check again",
    running: "Checking…",
    ip: "Address websites see",
    network: "Network",
    place: "Place",
    webrtc: "WebRTC",
    dns: "DNS",
    pending: "Not checked yet",
    webrtcOk: "Shows only the address above",
    webrtcNone: "Reveals no public address",
    webrtcLeak: "Also reveals {ips}: your browser shows websites an address outside the tunnel",
    webrtcOff: "Not available in this browser",
    dnsText: "Not checked here: a DNS test needs its own DNS server. PostQPN sends your DNS through the tunnel; confirm it with the external check.",
    verdict:
      "If the network is your server’s provider and the place is where your server is, the tunnel works. Without PostQPN you would see your own internet provider here.",
    error: "The check could not reach the server. Try again in a moment.",
    external: "External check on ipleak.net",
    externalNote: "Opens ipleak.net in a new tab: IP, DNS and WebRTC leak tests by a third party.",
  },

  faq: {
    h2: "FAQ",
    items: [
      [
        "What do I need?",
        "A Linux server (VPS or dedicated) running Ubuntu or Debian with systemd, with a public IPv4 address, root login over SSH and UDP allowed. 1 vCPU, 512 MB RAM and a 1 Gbps port are enough; 1 TB of monthly traffic or less is plenty for personal use. For the deploy step: a Windows, macOS or Linux computer. Phones: Android 8 or newer.",
      ],
      [
        "Which VPS do you recommend?",
        "The one we test PostQPN on: VenoCloud in Frankfurt, with code POSTQPN applied automatically (23% off monthly, 42% off yearly). <a href=\"https://venocloud.com/hub/o/nvwngp4rfm/postqpnlite/POSTQPN\" rel=\"sponsored noopener\" target=\"_blank\"><b>PostQPN Lite</b></a>: 1 vCPU, 1 GB RAM, 20 GB disk, 4.9 TB traffic, 10 Gbps, for $2.99 a month or $27 a year. <a href=\"https://venocloud.com/hub/o/94andvh9uz/postqpnplus/POSTQPN\" rel=\"sponsored noopener\" target=\"_blank\"><b>PostQPN Plus</b></a>: 2 vCPU, 2 GB RAM, 40 GB disk, for $4.99 a month or $45 a year. Lite is plenty for a personal VPN. These are affiliate links: they support PostQPN at no extra cost to you. Any other provider with a public IPv4 address and Ubuntu or Debian works too; pick a location near you for speed.",
      ],
      [
        "What does “post-quantum” protect against?",
        "Against <em>harvest now, decrypt later</em>: traffic recorded today and decrypted years later with a quantum computer. Quantum computers threaten the key exchange, not the encryption: PostQPN keeps WireGuard’s ChaCha20-Poly1305 (256-bit keys) and replaces the key exchange’s weak point with X-Wing (ML-KEM-768 + X25519), renewed about every two minutes.",
      ],
      [
        "What is the kill switch, and what does it cost?",
        "While all your traffic goes through your server, the kill switch blocks every connection outside the tunnel, also during a reconnect, so your real address never leaks. It is on by default in the Windows panel and in the Android app. The price: while the VPN is down, nothing reaches the internet; devices on your home network (printers, a NAS) are blocked too; and a hotel or airport Wi-Fi login page cannot open. To turn it off, use the <b>Kill switch</b> switch in the app. On Windows, <b>Disconnect</b> or <b>Quit</b> also opens the internet again; if PostQPN crashes, Windows removes the block by itself.",
      ],
      [
        "What do Always-on VPN and Start with Windows do?",
        "They start PostQPN without you. On Android, <b>Always-on VPN</b> is a system setting (the app’s <b>Always-on VPN…</b> button takes you there): Android starts PostQPN after every restart, and with <b>Block connections without VPN</b> no app reaches the internet without it. On Windows, <b>Start with Windows</b> connects at sign-in. The trade-offs are those of the kill switch, all the time: no internet while your server is unreachable, captive Wi-Fi portals fail, and another VPN app cannot run. To turn them off: on Android, Settings, then Network and internet, then VPN, the gear next to PostQPN; on Windows, the <b>Start with Windows</b> switch.",
      ],
      [
        "Who can see what I do?",
        "Websites see your server’s address. Your internet provider sees encrypted traffic to your server, but not its content or destination. Your server’s provider can see where your server connects, as with any VPN, so pick one you trust. Nobody else holds your keys. PostQPN is not an anonymity tool like Tor.",
      ],
      [
        "Has PostQPN been audited?",
        "No, and we say so plainly. It is experimental, open-source software. Every change is scanned by CodeQL and Semgrep, it is tested on six platforms, and the protocol is described in full in the whitepaper and the repository. It comes without warranty, under the MIT licence.",
      ],
      [
        "Websites go down during LaLiga’s IP blocking. Will PostQPN help?",
        "Yes, for legitimate websites. In Spain, the court-ordered blocking of shared IP addresses during LaLiga matches also cuts off unrelated, legitimate websites that happen to share those addresses (for example behind Cloudflare). With PostQPN, your traffic leaves from your own server in another network, so the blocks your Spanish provider applies no longer reach those sites. Rent the server outside Spain for this. You remain responsible for using it lawfully: it is for reaching legitimate sites, not for watching content you have no right to.",
      ],
      [
        "Is it really free? How is it funded?",
        "Yes: free and open source, with no paid tier. You only pay your server provider. Donations keep the project going.",
      ],
      [
        "How do I remove it?",
        "From your computer, run <code>deploy.bat -Uninstall</code> (or <code>bash deploy.sh --uninstall</code>) to remove PostQPN from the server. On Windows, turn off <b>Start with Windows</b> first, then delete the folder. On Android, uninstall the app.",
      ],
    ],
  },

  footer: {
    about: "PostQPN is free software by PacifAIst, under the MIT licence.",
    wg: "Built on WireGuard®. “WireGuard” is a registered trademark of Jason A. Donenfeld. PostQPN is not affiliated with the WireGuard project.",
    code: "Source code",
    paper: "Whitepaper",
    security: "Report a security issue",
    privacy: "Privacy",
    legal: "Legal notice",
    contact: "Contact",
    badges: "Security checks on every change",
    made: "Made with care for everyone who would rather own their privacy.",
  },

  privacy: {
    title: "Privacy",
    metaTitle: "Privacy policy: PostQPN",
    metaDescription: "What the PostQPN website and apps collect: nothing about you. Details on the IP check, the video and the hosting.",
    updated: "Last updated: 15 December 2026",
    sections: [
      ["In short", "The PostQPN apps and this website do not collect personal data, set no cookies, and use no analytics or advertising."],
      [
        "The apps",
        "The Windows, macOS, Linux and Android apps connect only to the server you set up and, while pairing, to public STUN servers (Google and Cloudflare) that tell a device its public address. Remembered servers, settings and data-usage counters stay on your device. Nothing is sent to us. The Android app asks for the VPN permission only to create the tunnel to your server.",
      ],
      [
        "This website",
        "The site is hosted by Cloudflare Pages. Like any web host, Cloudflare processes your IP address to deliver the pages and may keep technical logs; see Cloudflare’s privacy policy. We do not add cookies, trackers or analytics.",
      ],
      [
        "The connection check",
        "When you press <b>Check my connection</b>, our server reads the address your browser connects from and the approximate place and network Cloudflare derives from it, and sends them back to you. They are not stored. The WebRTC part asks Cloudflare’s public STUN server (stun.cloudflare.com) for your browser’s public address, inside your browser. The place shown in the header comes from the same check, made when the page opens; it is not stored either.",
      ],
      [
        "The video",
        "The video is embedded from YouTube in privacy-enhanced mode (youtube-nocookie.com) and loads only when you scroll to it. From then on, Google’s privacy policy applies to the video.",
        "video",
      ],
      ["Contact", "Questions about privacy: <a href=\"mailto:{email}\">{email}</a>."],
    ],
  },

  legal: {
    title: "Legal notice",
    metaTitle: "Legal notice: PostQPN",
    metaDescription: "Who runs postqpn.com, the licence, the trademarks and your responsibility as the operator of your own server.",
    sections: [
      ["Who runs this site", "postqpn.com is the website of PostQPN, an open-source project by PacifAIst. Contact: <a href=\"mailto:{email}\">{email}</a>."],
      ["Licence and warranty", "PostQPN is free software under the MIT licence. It is experimental and has not been audited. It is provided “as is”, without warranty of any kind, as the licence states in full."],
      [
        "Your responsibility",
        "When your server acts as the exit for your devices, websites see its address, and the traffic is yours. You are responsible for how you and anyone you share it with use it, and for following the law and your server provider’s terms.",
      ],
      ["Trademarks", "“WireGuard” is a registered trademark of Jason A. Donenfeld; Wintun is a trademark of Jason A. Donenfeld. PostQPN is not affiliated with or endorsed by the WireGuard project. Other names belong to their owners."],
      ["Fonts", "Anybody and Atkinson Hyperlegible Next, under the SIL Open Font License 1.1 (the licences are published next to the font files)."],
    ],
  },

  notFound: {
    title: "This page does not exist",
    p: "The address may be mistyped, or the page has moved.",
    back: "Go to the home page",
  },
};
