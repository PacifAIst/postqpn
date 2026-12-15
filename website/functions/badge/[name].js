// SPDX-License-Identifier: MIT
//
// GET /badge/NAME: the security badges, fetched by our server and cached
// for an hour, so that visitors' browsers never contact the badge services.
// Only these four names: this is not an open proxy.

const BADGES = {
  codeql: "https://img.shields.io/github/check-runs/PacifAIst/postqpn/main?nameFilter=CodeQL%20%28go%29&label=CodeQL",
  semgrep: "https://img.shields.io/github/check-runs/PacifAIst/postqpn/main?nameFilter=Semgrep&label=Semgrep",
  snyk: "https://snyk.io/test/github/PacifAIst/postqpn/badge.svg",
  cejel: "https://img.shields.io/endpoint?url=https%3A%2F%2Fraw.githubusercontent.com%2FPacifAIst%2Fpostqpn%2Fbadges%2Fbadge.json",
};

export async function onRequestGet({ params }) {
  const url = BADGES[params.name];
  if (!url) return new Response("not found", { status: 404 });
  let res;
  try {
    res = await fetch(url, { cf: { cacheTtl: 3600, cacheEverything: true } });
  } catch {
    res = null;
  }
  if (!res || !res.ok) return new Response("badge unavailable", { status: 502, headers: { "cache-control": "no-store" } });
  return new Response(res.body, {
    headers: {
      "content-type": "image/svg+xml",
      "cache-control": "public, max-age=3600",
      "content-security-policy": "default-src 'none'; style-src 'unsafe-inline'",
    },
  });
}
