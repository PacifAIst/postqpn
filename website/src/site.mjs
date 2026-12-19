// SPDX-License-Identifier: MIT
//
// Everything the pages link to, in one place.

export const SITE = "https://postqpn.com";
export const REPO = "https://github.com/PacifAIst/postqpn";
export const DONATE = "https://whydonate.com/en/fundraising/support-100-free-open-source-github-repositories/";
export const EMAIL = "hello@pacifaist.com";
export const ARXIV = "https://arxiv.org/abs/2612.18453";
export const IPLEAK = "https://ipleak.net/";

// F-Droid: "" while the submission is in review (the site shows "coming
// soon"); then https://f-droid.org/packages/org.pacifaist.postqpn/
export const FDROID_URL = "";
// F-Droid needs 6 months of maintenance (closed 2026-12-18): no badge until
// we resubmit (about May 2027). true shows the "coming soon" badge again.
export const SHOW_FDROID = false;

// The VPS we test PostQPN on: VenoCloud's PostQPN plans, with the discount
// code POSTQPN in the links (affiliate links: owner, 2026-12-16).
export const VENO = {
  lite: "https://venocloud.com/hub/o/nvwngp4rfm/postqpnlite/POSTQPN",
  plus: "https://venocloud.com/hub/o/94andvh9uz/postqpnplus/POSTQPN",
};

// The video. Temporary (owner, 2026-12-15): replace the id when the
// PostQPN video is online.
export const YOUTUBE_ID = "6RGPlvZHIVw"; // the PostQPN video (owner, 2026-12-19)
// The video section is hidden until the PostQPN video exists (owner,
// 2026-12-15): true shows it (and its paragraph in the privacy policy).
export const SHOW_VIDEO = false;

// Downloads: the newest GitHub release's files. They exist once a release
// is published (README.md, "Downloads").
const LATEST = `${REPO}/releases/latest/download`;
export const DL = {
  desktop: `${LATEST}/postqpn-desktop.zip`,
  windows: `${LATEST}/postqpn-windows.zip`, // the Windows app alone (tray, command line, wintun.dll)
  apk: `${LATEST}/postqpn-android-arm64.apk`,
  apkAll: `${LATEST}/postqpn-android.apk`,
  sums: `${LATEST}/SHA256SUMS`,
};

// IndexNow key (public by design: build.mjs publishes it as /KEY.txt).
export const INDEXNOW_KEY = "fe769fe005532baf9cf6c39956c316e3";
