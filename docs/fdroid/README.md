# F-Droid

`org.pacifaist.postqpn.yml` is the build recipe for F-Droid's
[fdroiddata](https://gitlab.com/fdroid/fdroiddata) repository
(`metadata/org.pacifaist.postqpn.yml` there). The store texts, icon and
screenshots are in `fastlane/metadata/android/` in this repository, where
F-Droid reads them.

How F-Droid builds the app: from the release tag (`commit: v0.1.1`), with
Go from go.dev (checked by SHA-256), the Android SDK and NDK 27.3, and
`FDROID=1 bash android/build.sh`, which leaves the APK unsigned (F-Droid
signs it) and skips the App Bundle (bundletool is a prebuilt jar). The
version code is the number of commits at the tag; the version name is the
`VERSION` file.

The F-Droid build is signed with F-Droid's key, so it cannot update an
APK installed from the website or the GitHub release (and the other way
round): switching means uninstalling first.

Anti-feature: NonFreeNet (public STUN servers while pairing).

Updates are not detected automatically (`UpdateCheckMode: None`): the
version code is the commit count at the tag, computed at build time, so
F-Droid cannot read it from the source. Each release is a small merge
request to fdroiddata. The file must use LF line endings (F-Droid's checks
reject CRLF, which a browser editor on Windows can produce).

For the next release: add a build block with the new tag, `versionName`
(the `VERSION` file) and `versionCode` (`git rev-list --count <tag>`), and
a `fastlane/metadata/android/*/changelogs/<versionCode>.txt`.
