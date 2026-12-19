// SPDX-License-Identifier: MIT
// PostQPN website: tabs, copy buttons, the key-pump demonstration, the
// connection check and the video. No dependencies, no trackers.
"use strict";

const reduced = window.matchMedia("(prefers-reduced-motion: reduce)").matches;

// ---- tabs: arrow keys, Home/End; the visitor's system is picked first

// Windows first for everyone (most visitors); only phones (Android) and
// Macs get their own tab first. Linux users pick Linux themselves: browsers
// in virtual machines and tools also report Linux, and then the general
// public would land on the wrong instructions.
function detectOS() {
  const p = (navigator.userAgentData && navigator.userAgentData.platform) || navigator.userAgent || "";
  if (/android/i.test(p)) return "android";
  if (/win/i.test(p)) return "windows";
  if (/macintosh|mac ?os|^mac/i.test(p)) return "macos";
  return "windows";
}

function initTabs() {
  const os = detectOS();
  for (const box of document.querySelectorAll("[data-tabs]")) {
    const tabs = [...box.querySelectorAll('[role="tab"]')];
    const select = (tab, focus) => {
      for (const t of tabs) {
        const on = t === tab;
        t.setAttribute("aria-selected", on);
        t.tabIndex = on ? 0 : -1;
        document.getElementById(t.getAttribute("aria-controls")).hidden = !on;
      }
      if (focus) tab.focus();
    };
    tabs.forEach((tab, i) => {
      tab.addEventListener("click", () => select(tab, false));
      tab.addEventListener("keydown", (e) => {
        const n = tabs.length;
        const to = { ArrowRight: (i + 1) % n, ArrowLeft: (i - 1 + n) % n, Home: 0, End: n - 1 }[e.key];
        if (to !== undefined) {
          e.preventDefault();
          select(tabs[to], true);
        }
      });
    });
    if (box.dataset.fixed !== undefined) continue; // this set keeps its first tab
    const mine = tabs.find((t) => t.dataset.os === os);
    if (mine) select(mine, false);
  }
}

// ---- copy buttons: one per command line

function initCopy() {
  for (const btn of document.querySelectorAll("[data-copy]")) {
    const label = btn.querySelector("span");
    const idle = label.textContent;
    const done = btn.dataset.done || "Copied";
    btn.addEventListener("click", async () => {
      const line = btn.parentElement.querySelector(".line").textContent;
      try {
        await navigator.clipboard.writeText(line);
      } catch {
        const r = document.createRange();
        r.selectNodeContents(btn.parentElement.querySelector(".line"));
        const s = getSelection();
        s.removeAllRanges();
        s.addRange(r);
        document.execCommand("copy");
        s.removeAllRanges();
      }
      label.textContent = done;
      btn.classList.add("done");
      clearTimeout(btn._t);
      btn._t = setTimeout(() => {
        label.textContent = idle;
        btn.classList.remove("done");
      }, 1800);
    });
  }
}

// ---- the key pump: a random key that lives 120 s, like PostQPN's

function hexKey() {
  const b = crypto.getRandomValues(new Uint8Array(16));
  const h = [...b].map((x) => x.toString(16).padStart(2, "0")).join("");
  return h.match(/.{4}/g).join(" ");
}

function initPump() {
  const box = document.querySelector("[data-pump]");
  if (!box) return;
  const PERIOD = 120;
  const arc = box.querySelector("[data-arc]");
  const left = box.querySelector("[data-left]");
  const key = box.querySelector("[data-key]");
  const oldRow = box.querySelector("[data-old]");
  const oldKey = box.querySelector("[data-oldkey]");
  // Keys do not start when the page opens: join the rhythm somewhere.
  let remaining = 25 + Math.floor(Math.random() * 90);
  key.textContent = hexKey();
  const draw = () => {
    arc.style.strokeDashoffset = String(1000 - (remaining / PERIOD) * 1000);
    left.textContent = `${Math.floor(remaining / 60)}:${String(remaining % 60).padStart(2, "0")}`;
  };
  draw();
  setInterval(() => {
    remaining -= 1;
    if (remaining <= 0) {
      oldKey.textContent = key.textContent;
      oldRow.hidden = false;
      key.textContent = hexKey();
      remaining = PERIOD;
      box.classList.remove("fresh");
      void box.offsetWidth;
      box.classList.add("fresh");
    }
    draw();
  }, 1000);
}

// ---- the connection check

const PRIVATE = /^(10\.|127\.|169\.254\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.|100\.(6[4-9]|[7-9]\d|1[01]\d|12[0-7])\.|fc|fd|fe80:|::1$)/i;

function webrtcAddresses() {
  return new Promise((resolve) => {
    if (!window.RTCPeerConnection) return resolve(null);
    const found = new Set();
    let pc;
    try {
      pc = new RTCPeerConnection({ iceServers: [{ urls: "stun:stun.cloudflare.com:3478" }] });
    } catch {
      return resolve(null);
    }
    const finish = () => {
      try { pc.close(); } catch {}
      resolve([...found]);
    };
    const timer = setTimeout(finish, 4000);
    pc.onicecandidate = (e) => {
      if (!e.candidate) {
        clearTimeout(timer);
        return finish();
      }
      const parts = e.candidate.candidate.split(" ");
      const ip = parts[4];
      if (ip && !ip.endsWith(".local") && !PRIVATE.test(ip)) found.add(ip);
    };
    pc.createDataChannel("check");
    pc.createOffer().then((o) => pc.setLocalDescription(o)).catch(finish);
  });
}

function initTester() {
  const box = document.querySelector("[data-tester]");
  if (!box) return;
  const s = JSON.parse(box.dataset.strings);
  const btn = box.querySelector("[data-run]");
  const idle = btn.textContent;
  const set = (row, value, state) => {
    const r = box.querySelector(`[data-row="${row}"]`);
    r.querySelector(".val").textContent = value;
    r.querySelector(".dot").className = "dot" + (state ? ` dot-${state}` : "");
    r.querySelector(".val").classList.toggle("mono", row === "ip" && state === "done");
  };
  const regions = (() => {
    try { return new Intl.DisplayNames([s.locale], { type: "region" }); } catch { return null; }
  })();
  btn.addEventListener("click", async () => {
    btn.disabled = true;
    btn.textContent = s.running;
    for (const r of ["ip", "network", "place", "webrtc"]) set(r, "…", "");
    let me = null;
    try {
      const res = await fetch("/api/ip", { cache: "no-store" });
      if (!res.ok) throw new Error(res.status);
      me = await res.json();
      set("ip", me.ip || "?", "done");
      set("network", [me.asn ? `AS${me.asn}` : "", me.org || ""].join(" ").trim() || "?", "done");
      const country = me.country && regions ? regions.of(me.country) : me.country;
      set("place", [me.city, me.region, country].filter(Boolean).join(", ") || "?", "done");
    } catch {
      for (const r of ["ip", "network", "place"]) set(r, s.error, "warn");
    }
    const ips = await webrtcAddresses();
    if (ips === null) {
      set("webrtc", s.webrtcOff, "");
    } else if (ips.length === 0) {
      set("webrtc", s.webrtcNone, "ok");
    } else if (me && me.ip) {
      const v6 = (a) => a.includes(":");
      const other = ips.filter((a) => v6(a) === v6(me.ip) && a !== me.ip);
      if (other.length) set("webrtc", s.webrtcLeak.replace("{ips}", other.join(", ")), "warn");
      else set("webrtc", s.webrtcOk, "ok");
    } else {
      set("webrtc", ips.join(", "), "");
    }
    btn.disabled = false;
    btn.textContent = s.again || idle;
  });
}

// ---- the video: loads from YouTube only when it is reached (or clicked)

function initVideo() {
  const box = document.querySelector("[data-video]");
  if (!box) return;
  const id = box.dataset.video;
  const load = (autoplay) => {
    if (box.querySelector("iframe")) return;
    const f = document.createElement("iframe");
    const q = autoplay
      ? `autoplay=1&mute=1&loop=1&playlist=${id}&playsinline=1&rel=0&cc_load_policy=0&iv_load_policy=3`
      : `autoplay=1&rel=0&playsinline=1&cc_load_policy=0&iv_load_policy=3`;
    f.src = `https://www.youtube-nocookie.com/embed/${id}?${q}`;
    f.title = box.dataset.title;
    f.allow = "autoplay; encrypted-media; picture-in-picture; fullscreen";
    f.referrerPolicy = "strict-origin-when-cross-origin";
    box.appendChild(f);
    const play = box.querySelector("[data-play]");
    if (play) play.remove();
  };
  box.querySelector("[data-play]").addEventListener("click", () => load(false));
  if (reduced || !("IntersectionObserver" in window)) return; // only on a click
  const io = new IntersectionObserver(
    (entries) => {
      if (entries.some((e) => e.isIntersecting)) {
        io.disconnect();
        load(true);
      }
    },
    { rootMargin: "150px" },
  );
  io.observe(box);
}

// ---- the film: loads and plays (muted) when it is on screen; sound and
// full-screen buttons. With reduced motion it waits for the sound button.
function initFilm() {
  const v = document.querySelector("[data-film]");
  if (!v) return;
  const box = document.querySelector("[data-film-box]");
  const snd = document.querySelector("[data-sound]");
  const load = () => {
    if (!v.src) v.src = v.dataset.src;
  };
  snd.addEventListener("click", () => {
    load();
    v.muted = !v.muted;
    snd.setAttribute("aria-pressed", String(!v.muted));
    snd.querySelector("span").textContent = v.muted ? snd.dataset.on : snd.dataset.off;
    v.play().catch(() => {});
  });
  document.querySelector("[data-full]").addEventListener("click", () => {
    load();
    if (box.requestFullscreen) box.requestFullscreen().catch(() => {});
    else if (v.webkitEnterFullscreen) v.webkitEnterFullscreen();
  });
  if (reduced || !("IntersectionObserver" in window)) return;
  new IntersectionObserver(
    (entries) => {
      for (const e of entries) {
        if (e.isIntersecting) {
          load();
          v.play().catch(() => {});
        } else if (!v.paused) v.pause();
      }
    },
    { threshold: 0.35 },
  ).observe(box);
}

// ---- the visitor's place in the header (the same check as below).
function initWhere() {
  const box = document.querySelector("[data-where]");
  if (!box) return;
  fetch("/api/ip", { cache: "no-store" })
    .then((r) => (r.ok ? r.json() : null))
    .then((me) => {
      if (!me || !me.country) return;
      let country = me.country;
      try { country = new Intl.DisplayNames([document.documentElement.lang], { type: "region" }).of(me.country); } catch {}
      box.querySelector("[data-where-text]").textContent = [me.city, country].filter(Boolean).join(", ");
      box.hidden = false;
    })
    .catch(() => {});
}

initFilm();
initWhere();
initTabs();
initCopy();
initPump();
initTester();
initVideo();
