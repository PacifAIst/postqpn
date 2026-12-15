// SPDX-License-Identifier: MIT
//
// Builds the website into dist/: one page set per language, the sitemap,
// robots.txt and the static files. No dependencies: node build.mjs
// (Cloudflare Pages runs the same command; see README.md).

import { createHash } from "node:crypto";
import { cpSync, mkdirSync, readFileSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

import { home, legal, notFound, privacy } from "./src/pages.mjs";
import en from "./src/i18n/en.mjs";
import es from "./src/i18n/es.mjs";
import zh from "./src/i18n/zh.mjs";
import { SITE, INDEXNOW_KEY } from "./src/site.mjs";

const root = dirname(fileURLToPath(import.meta.url));
const out = join(root, "dist");
const langs = [en, es, zh];
// The CSS and JS links carry a hash of their content (?v=…), so that browsers
// fetch them again after every change (_headers lets them cache for a day).
const v = createHash("sha256")
  .update(readFileSync(join(root, "static/css/site.css")))
  .update(readFileSync(join(root, "static/js/site.js")))
  .digest("hex")
  .slice(0, 10);

rmSync(out, { recursive: true, force: true });
mkdirSync(out, { recursive: true });
cpSync(join(root, "static"), out, { recursive: true });

function write(path, html) {
  const file = join(out, path);
  mkdirSync(dirname(file), { recursive: true });
  writeFileSync(file, html);
}

// Every page exists in every language: [file under the language's
// folder, builder, path inside the language's folder].
const pages = [
  ["index.html", home, ""],
  ["privacy/index.html", privacy, "privacy/"],
  ["legal/index.html", legal, "legal/"],
];

const urls = [];
for (const t of langs) {
  for (const [file, build, path] of pages) {
    write(t.dir + file, build(t, { langs, path, v }));
  }
  urls.push(...pages.map(([, , path]) => path));
}
// One 404 page, in English (Cloudflare Pages serves /404.html).
write("404.html", notFound(en, { langs, path: "", v }));

// Sitemap: each page once per language, with its translations.
const unique = [...new Set(urls)];
const today = new Date().toISOString().slice(0, 10);
let sm = '<?xml version="1.0" encoding="UTF-8"?>\n';
sm += '<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">\n';
for (const path of unique) {
  for (const t of langs) {
    sm += `  <url>\n    <loc>${SITE}/${t.dir}${path}</loc>\n    <lastmod>${today}</lastmod>\n`;
    for (const a of langs) {
      sm += `    <xhtml:link rel="alternate" hreflang="${a.hreflang}" href="${SITE}/${a.dir}${path}"/>\n`;
    }
    sm += `    <xhtml:link rel="alternate" hreflang="x-default" href="${SITE}/${path}"/>\n  </url>\n`;
  }
}
sm += "</urlset>\n";
write("sitemap.xml", sm);
write("robots.txt", `User-agent: *\nAllow: /\n\nSitemap: ${SITE}/sitemap.xml\n`);
// IndexNow (Bing, Yandex, Seznam, Naver): the key file proves the site is ours.
write(`${INDEXNOW_KEY}.txt`, INDEXNOW_KEY);

const count = (dir) =>
  readdirSync(dir, { withFileTypes: true }).reduce((n, e) => n + (e.isDirectory() ? count(join(dir, e.name)) : 1), 0);
console.log(`built ${count(out)} files into dist/`);
