# Google Play: the kit

Everything needed to publish the Android app on Google Play. **Not used for
now** (owner, 2026-12-15): the app is distributed as the APK on the website
and in the GitHub release; this kit stays ready for later.

| File | What |
|---|---|
| `listing.md` | Store listing in English, Spanish and Chinese (name, short and full description), category, contacts; `check_lengths.py` checks Play's limits |
| `declarations.md` | Answers for every Play Console form: app access (reviewer note), ads, content rating, target audience, data safety, the VpnService declaration, the foreground service, notifications |
| `graphics/` | Icon 512×512, feature graphic 1024×500, two phone screenshots per language (1080×1920) |

## 1. The account: it must be an organization

Google Play requires developers of **apps approved to use the VpnService
class** to register as an **Organization** (Play Console Requirements,
support.google.com/googleplay/android-developer/answer/10788890, section
1.3), with a **D-U-N-S number** (section 2.1.2). A personal developer
account cannot publish PostQPN.

What that needs (owner):

- A D-U-N-S number for the organization (free from Dun & Bradstreet; it can
  take days to weeks). Sole traders can usually get one too.
- A Play Console account of type *Organization* (US$25 once), with the
  organization's legal name and address, a website (postqpn.com works) and
  a contact phone and e-mail. Google verifies them.
- An organization account is **not** subject to the 12-testers-for-14-days
  rule that new personal accounts have, so the app can go to production after
  internal testing.

Until then the app is available as a direct download (the APK on
postqpn.com and in the GitHub release). Other routes that need no Play
account: F-Droid (it builds from source; our build needs the NDK and
gomobile, which F-Droid supports but takes work) and Obtainium (users follow
the GitHub releases).

## 2. The App Bundle and the upload key

The `android` workflow builds `postqpn-android.aab` (artifact
`postqpn-android-aab`) next to the APKs (`android/build.sh`, step 8): the
same code, resources and native libraries, packed and validated by
bundletool 1.18.3 (pinned by SHA-256). It is not signed in CI (the
repository has no key secrets). Sign it with the **upload key**, the fixed
key the test APKs already use, on the owner's PC:

```powershell
$env:JAVA_HOME = 'C:\Program Files\Android\Android Studio\jbr'
& "$env:JAVA_HOME\bin\keytool.exe" -list -keystore $env:USERPROFILE\postqpn\android-test.keystore -storepass:file $env:USERPROFILE\postqpn\android-test.keystore.pass   # shows the alias
& "$env:JAVA_HOME\bin\jarsigner.exe" -keystore $env:USERPROFILE\postqpn\android-test.keystore -storepass:file $env:USERPROFILE\postqpn\android-test.keystore.pass postqpn-android.aab ALIAS
& "$env:JAVA_HOME\bin\jarsigner.exe" -verify postqpn-android.aab
```

In Play Console, *Play App Signing* is on by default: Google keeps the app
signing key and signs the APKs it serves; the upload key only proves the
upload comes from us. If the upload key is ever lost, Google can reset it.

Every upload needs a higher version code: `android/build.sh` uses the commit
count, so a build from a newer commit always qualifies.

## 3. Steps in Play Console (once the organization account exists)

1. *Create app*: name **PostQPN: self-hosted VPN**, default language
   English (United States), **App**, **Free**, accept the declarations.
2. *Set up your app*: fill each form from `declarations.md`.
3. *Main store listing*: texts from `listing.md` (add Spanish and Chinese
   as translations), graphics from `graphics/`.
4. *Testing > Internal testing*: create a release, upload the signed
   `postqpn-android.aab`, add yourself as tester, install from the opt-in
   link and check pairing, connect, kill switch and always-on.
5. *Production*: create a release from the same bundle, countries (all, or
   leave out those where VPNs are restricted), send for review. VPN apps get
   a closer review; the reviewer note in `declarations.md` explains how to
   test.

## 4. Before each release

- `python docs/play/check_lengths.py` after any listing change.
- New screenshots when the screen changes (the emulator; see
  `launch/video-script.md` for the connected screen from a phone).
- The privacy policy (https://postqpn.com/privacy/) must still describe the
  app.
