# Google Play Console: the declarations and forms

Answers for every form Play Console asks for before the first release, in
the order of *Dashboard > Set up your app*. They describe the app as built
from this repository (`android/AndroidManifest.xml`: INTERNET,
ACCESS_NETWORK_STATE, FOREGROUND_SERVICE, FOREGROUND_SERVICE_SPECIAL_USE,
POST_NOTIFICATIONS; a VpnService with `foregroundServiceType="specialUse"`;
`allowBackup="false"`).

## App access

*Is all or some functionality restricted?* **All functionality is
available without special access** (no account, no login). Add this note for
the reviewers:

> PostQPN is a VPN client for the user's own server, like the official
> WireGuard app. It has no account and no login. To connect, the reviewer
> needs a Linux server running PostQPN: `postqpn invite --text --foreground
> --offer-exit` on the server prints an invite code; in the app, tap
> "Paste invite and connect" and paste it, then paste the reply code the app
> copies back into the server window. Instructions with screenshots:
> https://postqpn.com (step 1 installs the server in one command).
> Source code: https://github.com/PacifAIst/postqpn

## Ads

**No**, the app contains no ads.

## Content rating (IARC questionnaire)

Category: **All other app types** (utility). Answer **No** to every
question: no violence, fear, sexuality, gambling, drugs, alcohol, tobacco,
crude humour or profanity; users cannot interact or exchange content with
each other in the app; it does not share the user's location; no digital
purchases; no unrestricted internet access *in the app* (it is a VPN, not a
browser). Expected rating: Everyone / PEGI 3.

## Target audience and content

Age groups: **18 and over** (a VPN for adults running their own server;
keeps the app out of the Families policy). *Could the app appeal to
children?* **No**.

## News app, government app, health, financial features

**No** to each.

## Data safety

| Question | Answer |
|---|---|
| Does your app collect or share any of the required user data types? | **No** |
| Is all of the user data collected by your app encrypted in transit? | (not asked when nothing is collected) |
| Do you provide a way for users to request that their data be deleted? | (not asked) |

Why "No": the app sends nothing to its developers or to any third party.
It connects only to the server the user set up and runs (the tunnel), and,
while pairing, to public STUN servers (Google, Cloudflare) that only tell
the device its own public address. Remembered servers, settings and usage
counters stay on the device (`allowBackup="false"`, so not even Android's
cloud backup copies them). The official WireGuard app declares the same.
Privacy policy URL: https://postqpn.com/privacy/

## VPN service (VpnService declaration)

*Is VpnService your app's core functionality?* **Yes**: the app is a VPN.

Description to enter:

> PostQPN is a VPN client. Its core function is an encrypted tunnel from the
> device to a server that the user sets up and controls (their own VPS),
> using WireGuard with a post-quantum key exchange (X-Wing: ML-KEM-768 +
> X25519). VpnService creates the tunnel interface and, when the user
> connects with "Use as VPN" on, routes the device's traffic through it to
> the user's server; all traffic between the device and the server is
> encrypted. The app does not collect user data, does not inspect, modify,
> redirect or monetize traffic, shows no ads, and contacts no server of its
> developers. A "Kill switch" option keeps traffic inside the tunnel while
> it reconnects; Android's Always-on VPN is supported.

The store listing documents the VpnService use (the paragraph "How PostQPN
uses the VPN permission" in `listing.md`), as the policy requires.

## Foreground service (Android 14+ declaration)

Type: **Special use** (`FOREGROUND_SERVICE_SPECIAL_USE`, subtype in the
manifest: "Keeps the user's own VPN tunnel running while the app is in the
background.").

Description to enter:

> The VpnService runs as a foreground service while a VPN session is active
> so that the user's tunnel keeps working when the app is in the
> background. It shows a persistent notification with the connection state
> and stops when the user taps Disconnect. Without it, Android would stop
> the tunnel and the device's traffic would be cut (kill switch) or leave
> unprotected.

If Play asks for a video: record the phone screen while you connect, go to
the home screen (the notification stays), and disconnect.

## Notifications permission

POST_NOTIFICATIONS shows the connection-state notification of the
foreground service. No other notifications.

## App category and contact details

Category **Tools**; e-mail hello@pacifaist.com; website https://postqpn.com.
