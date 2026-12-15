# postqpn.com

The PostQPN website: one page in English, Spanish and Chinese, plus a
privacy policy and a legal notice. Static HTML, CSS and a little JavaScript,
built by a script without dependencies, hosted on Cloudflare Pages.

- No cookies, no analytics, no third-party scripts or fonts. The only
  third-party requests are the YouTube video (privacy-enhanced mode, loaded
  when the visitor scrolls to it, or on a click with reduced motion) and the
  WebRTC check (Cloudflare's STUN server, on a click).
- Two Cloudflare Pages Functions: `/api/ip` (the connection check reads the
  visitor's address, place and network from Cloudflare and sends them back,
  nothing stored) and `/badge/NAME` (the four security badges, fetched by the
  server and cached for an hour, so visitors never contact the badge
  services).

## Build and preview

Node 18 or newer, nothing to install:

```sh
cd website
node build.mjs        # writes dist/
node serve.mjs        # http://localhost:8787
```

`serve.mjs` answers `/api/ip` with an example (203.0.113.10, an address
reserved for documentation) and the badges with placeholders.

## Files

| Path | What |
|---|---|
| `src/site.mjs` | Every link in one place: the downloads, the video id, the donation page, the IndexNow key |
| `src/i18n/en.mjs`, `es.mjs`, `zh.mjs` | All the text, one file per language, with the same keys |
| `src/pages.mjs` | The pages (home, privacy, legal, 404) as functions of a language's text |
| `static/` | Copied as is: CSS, JavaScript, fonts (OFL licences next to them), images, `_headers` (security headers and caching) |
| `functions/` | The two Cloudflare Pages Functions |
| `build.mjs` | Writes `dist/`: the pages per language, `sitemap.xml` (with hreflang), `robots.txt`, the IndexNow key file |

The video section is hidden (`SHOW_VIDEO = false` in `src/site.mjs`) until
the PostQPN video exists; then set `YOUTUBE_ID` and `SHOW_VIDEO = true` (the
privacy page's video paragraph follows the same switch). A text: the same
key in all three language files.

## Downloads

The download buttons and commands point to the newest **GitHub release**:
`https://github.com/PacifAIst/postqpn/releases/latest/download/` +
`postqpn-desktop.zip`, `postqpn-windows.zip` (the Windows app alone),
`postqpn-android-arm64.apk`, `postqpn-android.apk`, `SHA256SUMS`. They work once a release with these four files is published
(the owner decides when; until then the guides' Actions downloads stay the
way to get test builds).

## Deploy on Cloudflare Pages (owner, once)

1. **Domain.** In Cloudflare, *Add a domain*: `postqpn.com` (Free plan).
   Cloudflare shows two nameservers. In Namecheap: *Domain List*,
   `postqpn.com`, *Manage*, *Nameservers*: *Custom DNS*, enter the two
   Cloudflare nameservers, save. It takes from minutes to a few hours.
2. **Project.** Cloudflare, *Workers & Pages*, *Create*, *Pages*,
   *Connect to Git*: allow access to `PacifAIst/postqpn`, then:
   - Production branch: `main`
   - Framework preset: *None*
   - Build command: `node build.mjs`
   - Build output directory: `dist`
   - Root directory: `website`
   - Environment variable: `NODE_VERSION` = `22`
   - Build watch paths (under *Settings*, *Build*): include `website/*`,
     so that pushes which only change the app do not rebuild the site
3. **Custom domain.** In the project, *Custom domains*, *Set up a custom
   domain*: `postqpn.com`, then again `www.postqpn.com`. Cloudflare adds the
   DNS records itself. Then, under *Rules*, *Redirect Rules*, the template
   *Redirect from WWW to root*.
4. **Check.** Open https://postqpn.com, press *Check my connection*, open
   the three languages. Every push to `main` that changes `website/`
   publishes the site again within a minute or two.

The `_headers` file sets the Content Security Policy, HSTS and caching. If
something is blocked in the browser console after a change, the CSP there
is the place to look.
