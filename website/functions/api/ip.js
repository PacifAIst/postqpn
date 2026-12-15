// SPDX-License-Identifier: MIT
//
// GET /api/ip: what the visitor's connection looks like from outside, for
// the connection check on the home page. Cloudflare Pages Function: the
// address is the one the request came from; the place and network are
// Cloudflare's estimate (request.cf). Nothing is stored or logged here.

export function onRequestGet({ request }) {
  const cf = request.cf || {};
  const body = {
    ip: request.headers.get("CF-Connecting-IP") || "",
    country: cf.country || "",
    region: cf.region || "",
    city: cf.city || "",
    asn: cf.asn || 0,
    org: cf.asOrganization || "",
  };
  return new Response(JSON.stringify(body), {
    headers: {
      "content-type": "application/json; charset=utf-8",
      "cache-control": "no-store",
      "x-robots-tag": "noindex",
    },
  });
}
