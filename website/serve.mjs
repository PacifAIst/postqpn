// SPDX-License-Identifier: MIT
//
// Local preview of dist/: node build.mjs && node serve.mjs, then open
// http://localhost:8787. /api/ip answers with an example (203.0.113.10, an
// address reserved for documentation) and /badge/* with a placeholder, as
// the Cloudflare Pages Functions would online.

import { createServer } from "node:http";
import { readFile, stat } from "node:fs/promises";
import { extname, join, normalize } from "node:path";
import { fileURLToPath } from "node:url";

const dist = join(fileURLToPath(new URL(".", import.meta.url)), "dist");
const types = {
  ".html": "text/html; charset=utf-8", ".css": "text/css", ".js": "text/javascript",
  ".svg": "image/svg+xml", ".png": "image/png", ".webp": "image/webp", ".woff2": "font/woff2",
  ".xml": "application/xml", ".txt": "text/plain", ".ico": "image/x-icon",
};
const port = Number(process.env.PORT || 8787);

createServer(async (req, res) => {
  const url = new URL(req.url, "http://localhost");
  if (url.pathname === "/api/ip") {
    res.writeHead(200, { "content-type": "application/json" });
    return res.end(JSON.stringify({ ip: "203.0.113.10", country: "DE", region: "Saxony", city: "Falkenstein", asn: 64500, org: "Example VPS Hosting" }));
  }
  if (url.pathname.startsWith("/badge/")) {
    const name = url.pathname.slice(7);
    res.writeHead(200, { "content-type": "image/svg+xml" });
    return res.end(`<svg xmlns="http://www.w3.org/2000/svg" width="110" height="20"><rect width="110" height="20" rx="3" fill="#555"/><rect x="60" width="50" height="20" rx="3" fill="#4c1"/><text x="6" y="14" fill="#fff" font-family="Verdana" font-size="11">${name}</text><text x="66" y="14" fill="#fff" font-family="Verdana" font-size="11">passing</text></svg>`);
  }
  let file = normalize(join(dist, decodeURIComponent(url.pathname)));
  if (!file.startsWith(dist)) return res.writeHead(403).end();
  try {
    if ((await stat(file)).isDirectory()) file = join(file, "index.html");
    const body = await readFile(file);
    res.writeHead(200, { "content-type": types[extname(file)] || "application/octet-stream" });
    res.end(body);
  } catch {
    res.writeHead(404, { "content-type": "text/html; charset=utf-8" });
    res.end(await readFile(join(dist, "404.html")));
  }
}).listen(port, () => console.log(`http://localhost:${port}`));
