// SPDX-License-Identifier: MIT
//
// The pages, as functions of a language's strings (src/i18n/*.mjs).

import { ARXIV, DL, DONATE, EMAIL, FDROID_URL, SHOW_FDROID, IPLEAK, REPO, SHOW_VIDEO, SITE, VENO, YOUTUBE_ID } from "./site.mjs";

// fill replaces {name} placeholders in a translated string.
const vars = { email: EMAIL, desktop: DL.desktop, apkAll: DL.apkAll };
const fill = (s) => s.replace(/\{(\w+)\}/g, (m, k) => vars[k] ?? m);

// Plain text for meta tags and JSON-LD.
const text = (s) =>
  fill(s)
    .replace(/<[^>]+>/g, "")
    .replace(/&/g, "&amp;")
    .replace(/"/g, "&quot;");
const plain = (s) => fill(s).replace(/<[^>]+>/g, "");

// ---- icons (inline SVG, decorative unless labelled)

const icon = {
  pin:
    '<svg class="i" viewBox="0 0 24 24" aria-hidden="true"><path d="M12 21.5s-7-6.6-7-12a7 7 0 0 1 14 0c0 5.4-7 12-7 12z" fill="currentColor"/><circle cx="12" cy="9.5" r="2.6" fill="#051c2a"/></svg>',
  drop:
    '<svg class="i" viewBox="0 0 24 24" aria-hidden="true"><path d="M12 2.8s-6.5 7.4-6.5 12a6.5 6.5 0 0 0 13 0c0-4.6-6.5-12-6.5-12z" fill="currentColor"/></svg>',
  sound:
    '<svg class="i" viewBox="0 0 24 24" aria-hidden="true"><path d="M4 9.5h3.5L12 5.5v13l-4.5-4H4z" fill="currentColor"/><path d="M15.5 9a4.5 4.5 0 0 1 0 6M18 6.5a8 8 0 0 1 0 11" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"/></svg>',
  full:
    '<svg class="i" viewBox="0 0 24 24" aria-hidden="true"><path d="M4 9V4h5M20 9V4h-5M4 15v5h5M20 15v5h-5" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/></svg>',
  mail:
    '<svg class="i" viewBox="0 0 24 24" aria-hidden="true"><rect x="3" y="5.5" width="18" height="13" rx="2.5" fill="none" stroke="currentColor" stroke-width="2"/><path d="m4 7.5 8 6 8-6" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/></svg>',
  heart:
    '<svg class="i" viewBox="0 0 24 24" aria-hidden="true"><path d="M12 20.5s-7.5-4.6-9.3-9.2C1.4 7.9 3.6 4.5 7 4.5c2 0 3.6 1.1 5 2.9 1.4-1.8 3-2.9 5-2.9 3.4 0 5.6 3.4 4.3 6.8-1.8 4.6-9.3 9.2-9.3 9.2z" fill="currentColor"/></svg>',
  copy:
    '<svg class="i" viewBox="0 0 24 24" aria-hidden="true"><rect x="8.5" y="8.5" width="11" height="11" rx="2.5" fill="none" stroke="currentColor" stroke-width="2"/><path d="M15.5 5.5v-.5a2 2 0 0 0-2-2H6a2.5 2.5 0 0 0-2.5 2.5v7.5a2 2 0 0 0 2 2h.5" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"/></svg>',
  external:
    '<svg class="i" viewBox="0 0 24 24" aria-hidden="true"><path d="M14 4.5h5.5V10M19.5 4.5 11 13M17 14v4.5a1.5 1.5 0 0 1-1.5 1.5h-10A1.5 1.5 0 0 1 4 18.5v-10A1.5 1.5 0 0 1 5.5 7H10" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/></svg>',
  github:
    '<svg class="i" viewBox="0 0 24 24" aria-hidden="true"><path fill="currentColor" d="M12 2.2a10 10 0 0 0-3.2 19.5c.5.1.7-.2.7-.5v-1.8c-2.8.6-3.4-1.2-3.4-1.2-.5-1.2-1.1-1.5-1.1-1.5-.9-.6.1-.6.1-.6 1 .1 1.5 1 1.5 1 .9 1.5 2.4 1.1 2.9.8.1-.7.4-1.1.6-1.3-2.2-.3-4.6-1.1-4.6-5 0-1.1.4-2 1-2.7-.1-.3-.4-1.3.1-2.7 0 0 .8-.3 2.8 1a9.6 9.6 0 0 1 5 0c1.9-1.3 2.8-1 2.8-1 .5 1.4.2 2.4.1 2.7.6.7 1 1.6 1 2.7 0 3.9-2.4 4.7-4.6 5 .4.3.7.9.7 1.9v2.8c0 .3.2.6.7.5A10 10 0 0 0 12 2.2z"/></svg>',
  check:
    '<svg class="i" viewBox="0 0 24 24" aria-hidden="true"><path d="m5 12.5 4.5 4.5L19 7.5" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"/></svg>',
  download:
    '<svg class="i" viewBox="0 0 24 24" aria-hidden="true"><path d="M12 4v11m0 0-4.5-4.5M12 15l4.5-4.5M5 19.5h14" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/></svg>',
};

// The logo's shapes, as on the apps' icons.
const logo = (cls = "logo") =>
  `<svg class="${cls}" viewBox="0 0 108 108" aria-hidden="true"><rect width="108" height="108" rx="24" fill="#0B3D5C"/><circle cx="50" cy="50" r="16" fill="none" stroke="#fff" stroke-width="7"/><circle cx="50" cy="50" r="5" fill="#5FD3C6"/><line x1="61.5" y1="61.5" x2="66" y2="66" stroke="#fff" stroke-width="7" stroke-linecap="round"/><circle cx="69" cy="69" r="6" fill="#5FD3C6"/></svg>`;

// ---- shared shell

function head(t, ctx, { title, description, path, index = true, jsonld = [] }) {
  const url = `${SITE}/${t.dir}${path}`;
  const alternates = ctx.langs
    .map((a) => `<link rel="alternate" hreflang="${a.hreflang}" href="${SITE}/${a.dir}${path}">`)
    .join("\n  ");
  const ogAlternates = ctx.langs
    .filter((a) => a !== t)
    .map((a) => `<meta property="og:locale:alternate" content="${a.ogLocale}">`)
    .join("\n  ");
  const ld = jsonld.map((o) => `<script type="application/ld+json">${JSON.stringify(o)}</script>`).join("\n  ");
  return `<!doctype html>
<html lang="${t.htmlLang}">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>${text(title)}</title>
  <meta name="description" content="${text(description)}">
  ${t.meta.keywords ? `<meta name="keywords" content="${text(t.meta.keywords)}">` : ""}
  ${index ? "" : '<meta name="robots" content="noindex">'}
  <link rel="canonical" href="${url}">
  ${alternates}
  <link rel="alternate" hreflang="x-default" href="${SITE}/${path}">
  <meta name="theme-color" content="#051C2A">
  <meta name="color-scheme" content="dark">
  <link rel="icon" href="/favicon.svg" type="image/svg+xml">
  <link rel="icon" href="/favicon-32.png" sizes="32x32" type="image/png">
  <link rel="apple-touch-icon" href="/apple-touch-icon.png">
  <link rel="preload" href="/fonts/anybody-latin.woff2" as="font" type="font/woff2" crossorigin>
  <link rel="preload" href="/fonts/atkinson-next-latin.woff2" as="font" type="font/woff2" crossorigin>
  <link rel="stylesheet" href="/css/site.css?v=${ctx.v}">
  <meta property="og:type" content="website">
  <meta property="og:site_name" content="PostQPN">
  <meta property="og:title" content="${text(title)}">
  <meta property="og:description" content="${text(description)}">
  <meta property="og:url" content="${url}">
  <meta property="og:image" content="${SITE}/${t.meta.ogImage}">
  <meta property="og:image:width" content="1200">
  <meta property="og:image:height" content="630">
  <meta property="og:image:alt" content="${text(t.meta.ogAlt)}">
  <meta property="og:locale" content="${t.ogLocale}">
  ${ogAlternates}
  <meta name="twitter:card" content="summary_large_image">
  ${ld}
  <script src="/js/site.js?v=${ctx.v}" defer></script>
</head>`;
}

function header(t, ctx, { onHome }) {
  const base = `/${t.dir}`;
  const anchor = (id) => (onHome ? `#${id}` : `${base}#${id}`);
  const langs = ctx.langs
    .map(
      (a) =>
        `<a href="/${a.dir}${ctx.path}" hreflang="${a.hreflang}" lang="${a.htmlLang}"${a === t ? ' aria-current="true"' : ""}>${a.short}</a>`,
    )
    .join("");
  return `<a class="skip" href="#main">${t.skip}</a>
<header class="top">
  <div class="wrap top-row">
    <a class="brand" href="${base}" aria-label="${t.homeLabel}">${logo()}<span>PostQPN</span></a>
    <nav class="sections" aria-label="PostQPN">
      <a href="${anchor("setup")}">${t.nav.setup}</a>
      <span class="where" data-where hidden>${icon.pin}<span data-where-text></span></span>
      <a href="${anchor("test")}">${icon.drop}${t.nav.test}</a>
      <a href="${anchor("faq")}">${t.nav.faq}</a>
      <a href="${REPO}" title="GitHub">${icon.github}${t.nav.code}</a>
    </nav>
    <nav class="langs" aria-label="${t.langLabel}">${langs}</nav>
    <a class="help" href="mailto:${EMAIL}?subject=${encodeURIComponent(t.help.subject)}" aria-label="${text(t.help.label)}">${icon.mail}<span>${t.help.label}</span></a>
    <a class="donate" href="${DONATE}" rel="noopener">${icon.heart}<span>${t.donate}</span></a>
  </div>
</header>`;
}

function footer(t) {
  const f = t.footer;
  const base = `/${t.dir}`;
  const badges = [
    ["codeql", "CodeQL", `${REPO}/actions/workflows/security.yml`],
    ["semgrep", "Semgrep", `${REPO}/actions/workflows/security.yml`],
    ["snyk", "Snyk", "https://snyk.io/test/github/PacifAIst/postqpn"],
    ["cejel", "Cejel", `${REPO}/blob/badges/certificate.html`],
  ]
    .map(([id, name, href]) => `<a href="${href}" rel="noopener"><img src="/badge/${id}" alt="${name}" width="110" height="20" loading="lazy"></a>`)
    .join("");
  return `<footer class="foot">
  <div class="wrap foot-grid">
    <div class="foot-about">
      <a class="brand" href="${base}" aria-label="${t.homeLabel}">${logo()}<span>PostQPN</span></a>
      <p>${f.about}</p>
      <p class="small">${f.wg}</p>
    </div>
    <ul class="foot-links">
      <li><a href="${REPO}">${icon.github}${f.code}</a></li>
      <li><a href="${ARXIV}">${f.paper}</a></li>
      <li><a href="${REPO}/blob/main/SECURITY.md">${f.security}</a></li>
      <li><a href="${base}privacy/">${f.privacy}</a></li>
      <li><a href="${base}legal/">${f.legal}</a></li>
      <li><a href="mailto:${EMAIL}">${f.contact}: ${EMAIL}</a></li>
    </ul>
    <div class="foot-badges">
      <p class="small">${f.badges}</p>
      <div class="badges">${badges}</div>
      <p class="small made">${f.made}</p>
    </div>
  </div>
</footer>`;
}

function page(t, ctx, opts, body) {
  return `${head(t, ctx, opts)}
<body>
${header(t, ctx, opts)}
<main id="main">
${body}
</main>
${footer(t)}
</body>
</html>
`;
}

// ---- the home page

// A command line with its own copy button.
function cmd(t, line, prompt = "") {
  return `<div class="cmd"><code>${prompt ? `<span class="prompt" aria-hidden="true">${prompt}</span>` : ""}<span class="line">${line}</span></code><button type="button" class="copy" data-copy data-done="${t.setup.copied}" aria-label="${t.setup.copyLabel}">${icon.copy}<span>${t.setup.copy}</span></button></div>`;
}

// Tabs: [id, label, html]; the script picks the visitor's system.
function tabs(t, name, list, fixed = false) {
  const buttons = list
    .map(
      ([id, label], i) =>
        `<button type="button" role="tab" id="tab-${name}-${id}" aria-controls="panel-${name}-${id}" aria-selected="${i === 0}" tabindex="${i === 0 ? 0 : -1}" data-os="${id}">${label}</button>`,
    )
    .join("");
  const panels = list
    .map(
      ([id, , html], i) =>
        `<div role="tabpanel" id="panel-${name}-${id}" aria-labelledby="tab-${name}-${id}" tabindex="0"${i === 0 ? "" : " hidden"}>${html}</div>`,
    )
    .join("");
  return `<div class="tabs" data-tabs${fixed ? " data-fixed" : ""}><div role="tablist" aria-label="${t.setup.tabsLabel}">${buttons}</div>${panels}</div>`;
}

export function home(t, ctx) {
  const s = t.setup;
  const T = t.test;
  const winDeploy = [
    "Invoke-WebRequest " + DL.desktop + " -OutFile postqpn-desktop.zip",
    "Expand-Archive postqpn-desktop.zip -DestinationPath postqpn-desktop",
    ".\\postqpn-desktop\\deploy.bat",
  ];
  const unixDeploy = [
    "curl -LO " + DL.desktop,
    "unzip postqpn-desktop.zip -d postqpn-desktop &amp;&amp; cd postqpn-desktop",
    "bash deploy.sh",
  ];
  // Linux first in step 1 for everyone (owner, 2026-12-16).
  // The tested VPS: a small white card on hover, focus or tap, with the
  // two plans; the affiliate links sit behind the plan names.
  const O = t.offer;
  const plan = (href, name, spec, price) =>
    `<a class="plan" href="${href}" rel="sponsored noopener" target="_blank"><b>${name}</b><span>${spec}</span><span class="plan-price">${price}</span></a>`;
  const offer = `<span class="offer"><button type="button" class="offer-btn">${O.trigger}</button><span class="offer-pop"><span class="offer-card"><span class="offer-title">${O.title}</span>${plan(VENO.lite, "PostQPN Lite", O.liteSpec, O.litePrice)}${plan(VENO.plus, "PostQPN Plus", O.plusSpec, O.plusPrice)}<span class="offer-note">${O.note}</span><span class="offer-disc">${O.disclosure}</span></span></span></span>`;

  const step1 = tabs(
    t,
    "deploy",
    [
    ["linux", "Linux", `<p class="hint">Terminal</p>${unixDeploy.map((l) => cmd(t, l, "$")).join("")}<p class="small">${s.s1.altUnix}</p>`],
    [
      "windows",
      "Windows",
      `<p><a class="btn btn-primary" href="${DL.desktop}">${icon.download}<span>${s.s1.zipBtn}</span></a></p><p>${s.s1.zipSteps}</p><p class="hint">${s.s1.orPowerShell}</p>${winDeploy.map((l) => cmd(t, l, "&gt;")).join("")}`,
    ],
    ["macos", "macOS", `<p class="hint">Terminal</p>${unixDeploy.map((l) => cmd(t, l, "$")).join("")}<p class="small">${s.s1.altUnix}</p>`],
    ],
    true,
  );
  const smart = `<span class="pop"><button type="button" class="q" popovertarget="smartscreen" aria-label="${text(s.s2.smartscreenQ)}">?</button><span class="pop-label">${s.s2.smartscreenQ}</span></span>
<div id="smartscreen" popover class="popover"><p><b>${s.s2.smartscreenQ}</b></p><p>${s.s2.smartscreen}</p></div>`;
  const step2 = tabs(t, "connect", [
    [
      "windows",
      "Windows",
      `<p><a class="btn btn-primary" href="${DL.windows}">${icon.download}<span>${s.s2.winApp}</span></a></p><p class="small">${s.s2.winAppNote}</p>${smart}
<ol class="mini">
  <li>${s.s2.win1}</li>
  <li>${s.s2.win2}</li>
  <li>${s.s2.win3}</li>
</ol>
<p class="cli-note">${s.s2.winCli}</p>`,
    ],
    [
      "android",
      "Android",
      `<p>${s.s2.android}</p><p class="store-row"><a class="btn btn-primary" href="${DL.apk}">${icon.download}<span>${s.s2.apk}</span></a>${!FDROID_URL && !SHOW_FDROID ? "" : FDROID_URL ? `<a class="fdroid" href="${FDROID_URL}" rel="noopener"><img src="/img/fdroid-${t.dir ? t.dir.slice(0, 2) : "en"}.png" width="161" height="62" alt="${text(s.s2.fdroid)}"></a>` : `<span class="fdroid fdroid-soon" aria-disabled="true"><img src="/img/fdroid-${t.dir ? t.dir.slice(0, 2) : "en"}.png" width="161" height="62" alt="${text(s.s2.fdroid)}"><span>${s.s2.fdroidSoon}</span></span>`}</p><p class="small">${fill(s.s2.apkNote)}</p>${cmd(t, "ssh root@YOUR-SERVER", "$")}${cmd(t, "sudo postqpn invite --text --foreground --offer-exit --remember", "#")}<p>${s.s2.android2}</p>`,
    ],
    ["macos", "macOS", `<p>${s.s2.unix}</p>${cmd(t, "bash run.sh", "$")}`],
    ["linux", "Linux", `<p>${s.s2.unix}</p>${cmd(t, "bash run.sh", "$")}`],
  ]);

  const row = (id, label) =>
    `<div class="t-row" data-row="${id}"><dt>${label}</dt><dd><span class="dot" aria-hidden="true"></span><span class="val">${T.pending}</span></dd></div>`;
  const testPanel = `<div class="tester" data-tester data-strings='${JSON.stringify({
    running: T.running,
    again: T.again,
    webrtcOk: T.webrtcOk,
    webrtcNone: T.webrtcNone,
    webrtcLeak: T.webrtcLeak,
    webrtcOff: T.webrtcOff,
    error: T.error,
    locale: t.numberLocale,
  }).replace(/'/g, "&#39;")}'>
  <dl>
    ${row("ip", T.ip)}
    ${row("network", T.network)}
    ${row("place", T.place)}
    ${row("webrtc", T.webrtc)}
    <div class="t-row" data-row="dns"><dt>${T.dns}</dt><dd><span class="dot dot-info" aria-hidden="true"></span><span class="val">${T.dnsText}</span></dd></div>
  </dl>
  <p class="verdict" aria-live="polite">${T.verdict}</p>
  <div class="tester-actions">
    <button type="button" class="btn btn-primary" data-run>${T.run}</button>
    <a class="btn btn-ghost" href="${IPLEAK}" target="_blank" rel="noopener">${T.external}${icon.external}</a>
  </div>
  <p class="small">${T.externalNote}</p>
</div>`;

  // PC A to PC B (docs/guides/two-devices.md).
  const P = t.pcs;
  const dirs = { windows: "postqpn-desktop\\windows-amd64", macos: "postqpn-desktop/macos-apple", linux: "postqpn-desktop/linux-amd64" };
  const pcTabs = (name, sub) =>
    tabs(t, name, [
      ["windows", "Windows", `<p class="hint">${P.hintWin}</p>${cmd(t, `cd ${dirs.windows}`, "&gt;")}${cmd(t, `.\\postqpn.exe ${sub}`, "&gt;")}`],
      ["macos", "macOS", `<p class="hint">${P.hintUnix}</p>${cmd(t, `cd ${dirs.macos}`, "$")}${cmd(t, `sudo ./postqpn ${sub}`, "$")}<p class="small">${P.intelMac}</p>`],
      ["linux", "Linux", `<p class="hint">${P.hintUnix}</p>${cmd(t, `cd ${dirs.linux}`, "$")}${cmd(t, `sudo ./postqpn ${sub}`, "$")}`],
    ]);
  const pcA = pcTabs("pca", "invite --text --foreground --remember");
  const pcB = pcTabs("pcb", 'join --foreground --remember "PQN1-…"');
  // Next time, without codes: A waits with serve, B connects.
  const pcNext = tabs(t, "pcn", [
    ["windows", "Windows", `<p class="hint">${P.hintWin}: PC A</p>${cmd(t, ".\\postqpn.exe serve", "A&gt;")}<p class="hint">${P.hintWin}: PC B</p>${cmd(t, ".\\postqpn.exe connect", "B&gt;")}`],
    ["macos", "macOS", `<p class="hint">${P.hintUnix}: PC A</p>${cmd(t, "sudo ./postqpn serve", "A$")}<p class="hint">${P.hintUnix}: PC B</p>${cmd(t, "sudo ./postqpn connect", "B$")}`],
    ["linux", "Linux", `<p class="hint">${P.hintUnix}: PC A</p>${cmd(t, "sudo ./postqpn serve", "A$")}<p class="hint">${P.hintUnix}: PC B</p>${cmd(t, "sudo ./postqpn connect", "B$")}`],
  ]);

  const faqItems = t.faq.items
    .map(([q, a]) => `<details><summary><h3>${q}</h3></summary><div class="answer"><p>${fill(a)}</p></div></details>`)
    .join("\n");

  // The video stays out of the page until it exists (SHOW_VIDEO in site.mjs).
  const videoSection = SHOW_VIDEO
    ? `<section class="video" aria-labelledby="video-title">
  <div class="wrap">
    <h2 id="video-title">${t.video.h2}</h2>
  </div>
  <div class="video-frame" data-video="${YOUTUBE_ID}" data-title="${text(t.video.title)}">
    <button type="button" class="video-play" data-play>${logo("video-logo")}<span>${t.video.play}</span></button>
    <noscript><a href="https://www.youtube.com/watch?v=${YOUTUBE_ID}">${t.video.open}</a></noscript>
  </div>
  <div class="wrap"><p class="small">${t.video.note} <a href="https://www.youtube.com/watch?v=${YOUTUBE_ID}" rel="noopener">${t.video.open}</a></p></div>
</section>
`
    : "";

  const body = `
<section class="hero" aria-labelledby="hero-title">
  <div class="wrap hero-grid">
    <div class="hero-copy">
      <h1 id="hero-title">${t.hero.h1}</h1>
      <p class="lead">${t.hero.lead}</p>
      <div class="cta-row">
        <a class="btn btn-primary btn-big" href="#setup">${t.hero.cta}</a>
        <a class="btn btn-ghost btn-big" href="${REPO}">${icon.github}<span>${t.hero.cta2}</span></a>
      </div>
      <p class="edge">${t.hero.edge.replace("{offer}", offer.replace(`>${O.trigger}<`, `>${t.hero.edgeTrigger}<`))}</p>
      <ul class="proof">${t.hero.proof.map((p, i) => `<li>${i === 0 ? icon.check : ""}${p}</li>`).join("")}</ul>
    </div>
    <div class="hero-side">
      <a class="paper" href="${ARXIV}">
        <span class="paper-kicker">${t.paper.kicker}</span>
        <span class="paper-title">${t.paper.title}</span>
        <span class="paper-meta">${t.paper.meta}</span>
        <span class="paper-read">${t.paper.read}${icon.external}</span>
      </a>
      <figure class="pump" data-pump aria-labelledby="pump-title">
        <p class="pump-label">${t.pump.label}</p>
        <p class="pump-title" id="pump-title">${t.pump.title}</p>
        <div class="pump-ring">
          <svg viewBox="0 0 200 200" aria-hidden="true">
            <circle class="ring-track" cx="100" cy="100" r="84"/>
            <circle class="ring-left" cx="100" cy="100" r="84" pathLength="1000" data-arc/>
            <line class="ring-link" x1="160" y1="160" x2="170" y2="170"/>
            <circle class="ring-peer" cx="176" cy="176" r="12"/>
          </svg>
          <div class="pump-time"><span>${t.pump.next}</span><strong data-left>2:00</strong></div>
        </div>
        <div class="keys">
          <p class="key-now"><span>${t.pump.current}</span><code data-key>…</code></p>
          <p class="key-old" data-old hidden><span>${t.pump.erased}</span><code data-oldkey></code></p>
        </div>
        <figcaption>${t.pump.note}</figcaption>
      </figure>
    </div>
  </div>
</section>

<section class="film" id="film" aria-labelledby="film-title">
  <div class="wrap"><h2 id="film-title">${t.film.title}</h2></div>
  <div class="video-frame film-card" data-video="${YOUTUBE_ID}" data-title="${text(t.film.label)}">
    <button type="button" class="video-play film-thumb" data-play><img src="/img/video-thumb.webp" width="1280" height="720" alt="" loading="lazy" decoding="async"><span class="film-play">${t.video.play}</span></button>
    <noscript><a href="https://www.youtube.com/watch?v=${YOUTUBE_ID}">${t.video.open}</a></noscript>
  </div>
  <div class="wrap"><p class="small film-note">${fill(t.film.note)}</p></div>
</section>

<section class="apps" aria-labelledby="apps-title">
  <div class="wrap apps-grid">
    <div class="apps-copy">
      <h2 id="apps-title">${t.apps.h2}</h2>
      <p>${t.apps.p}</p>
      <dl class="points">
        ${t.apps.points.map(([h, p]) => `<div><dt>${h}</dt><dd>${p}</dd></div>`).join("\n        ")}
      </dl>
    </div>
    <div class="apps-shots">
      <img class="shot-win" src="/img/windows-panel.webp" width="360" height="720" alt="${text(t.apps.altWin)}" loading="lazy" decoding="async">
      <img class="shot-phone" src="/img/android-app.webp" width="540" height="1200" alt="${text(t.apps.altAndroid)}" loading="lazy" decoding="async">
    </div>
  </div>
</section>

<section class="why" aria-labelledby="why-title">
  <div class="wrap why-grid">
    <div class="why-copy">
      <h2 id="why-title">${t.why.h2}</h2>
      ${t.why.p.map((p) => `<p>${p}</p>`).join("\n      ")}
    </div>
    <dl class="points">
      ${t.why.points.map(([h, p]) => `<div><dt>${h}</dt><dd>${p}</dd></div>`).join("\n      ")}
    </dl>
  </div>
</section>

${videoSection}
<section class="setup" id="setup" aria-labelledby="setup-title">
  <div class="wrap">
    <h2 id="setup-title">${s.h2}</h2>
    <p class="intro">${s.intro.replace("{offer}", offer)}</p>
    <ol class="steps">
      <li class="step">
        <h3>${s.s1.h3}</h3>
        <p>${s.s1.p}</p>
        ${step1}
      </li>
      <li class="step">
        <h3>${s.s2.h3}</h3>
        ${step2}
      </li>
      <li class="step" id="test">
        <h3>${s.s3.h3}</h3>
        <p>${s.s3.p}</p>
        ${testPanel}
      </li>
    </ol>
  </div>
</section>

<section class="pcs" id="pc-to-pc" aria-labelledby="pcs-title">
  <div class="wrap">
    <h2 id="pcs-title">${P.h2}</h2>
    <p class="intro">${P.intro}</p>
    <ol class="steps">
      <li class="step" data-mark="A">
        <h3>${P.a1h}</h3>
        ${pcA}
        <p>${P.a1p}</p>
      </li>
      <li class="step" data-mark="B">
        <h3>${P.bh}</h3>
        ${pcB}
        <p>${P.bp}</p>
      </li>
      <li class="step" data-mark="A">
        <h3>${P.a2h}</h3>
        <p>${P.a2p}</p>
        ${cmd(t, "ping 10.77.0.1", "B&gt;")}
        <p class="small">${fill(P.a2note)}</p>
      </li>
      <li class="step" data-mark="↻">
        <h3>${P.nh}</h3>
        <p>${P.np}</p>
        ${pcNext}
        <p class="small">${P.nnote}</p>
      </li>
    </ol>
  </div>
</section>

<section class="faq" id="faq" aria-labelledby="faq-title">
  <div class="wrap faq-wrap">
    <h2 id="faq-title">${t.faq.h2}</h2>
    <div class="faq-list">
${faqItems}
    </div>
  </div>
</section>
`;

  const jsonld = [
    {
      "@context": "https://schema.org",
      "@type": "SoftwareApplication",
      name: "PostQPN",
      url: `${SITE}/${t.dir}`,
      description: plain(t.meta.description),
      applicationCategory: "SecurityApplication",
      operatingSystem: "Windows, macOS, Linux, Android",
      offers: { "@type": "Offer", price: "0", priceCurrency: "EUR" },
      license: "https://opensource.org/licenses/MIT",
      isAccessibleForFree: true,
      downloadUrl: DL.desktop,
      codeRepository: REPO,
      inLanguage: t.hreflang,
      publisher: { "@type": "Organization", name: "PacifAIst", email: EMAIL, url: SITE },
      citation: { "@type": "ScholarlyArticle", name: t.paper.title, url: ARXIV },
    },
    {
      "@context": "https://schema.org",
      "@type": "FAQPage",
      inLanguage: t.hreflang,
      mainEntity: t.faq.items.map(([q, a]) => ({
        "@type": "Question",
        name: plain(q),
        acceptedAnswer: { "@type": "Answer", text: plain(a) },
      })),
    },
  ];
  return page(t, ctx, { title: t.meta.title, description: t.meta.description, path: "", onHome: true, jsonld }, body);
}

// ---- text pages

function textPage(t, ctx, p, path) {
  const body = `<section class="doc">
  <div class="wrap doc-wrap">
    <h1>${p.title}</h1>
    ${p.updated ? `<p class="small">${p.updated}</p>` : ""}
    ${p.sections
      .filter(([, , only]) => only !== "video" || SHOW_VIDEO || YOUTUBE_ID)
      .map(([h, x]) => `<h2>${h}</h2>\n    <p>${fill(x)}</p>`)
      .join("\n    ")}
  </div>
</section>`;
  return page(t, ctx, { title: p.metaTitle, description: p.metaDescription, path, onHome: false }, body);
}

export const privacy = (t, ctx) => textPage(t, ctx, t.privacy, "privacy/");
export const legal = (t, ctx) => textPage(t, ctx, t.legal, "legal/");

export function notFound(t, ctx) {
  const n = t.notFound;
  const body = `<section class="doc">
  <div class="wrap doc-wrap">
    <h1>${n.title}</h1>
    <p>${n.p}</p>
    <p><a class="btn btn-primary" href="/">${n.back}</a></p>
  </div>
</section>`;
  return page(t, ctx, { title: n.title, description: n.p, path: "", onHome: false, index: false }, body);
}
