#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
# Builds the Android test app (docs/ANDROID.md) with the Android SDK's own
# tools and no Gradle: the Go core with gomobile (an AAR), the screen with
# aapt2, javac and d8, then zipalign and apksigner. Output:
# android/build/postqpn-android.apk (every ABI) and postqpn-android-arm64.apk
# (64-bit ARM phones only, smaller), signed with the fixed test key if it is
# configured, otherwise with a throwaway key made for this build (a new
# build then replaces an old one only after uninstalling it); and
# postqpn-android.aab, the App Bundle for Google Play (docs/play/README.md).
#
# Needs: Go (the version in go.mod), a JDK (javac, keytool), ANDROID_HOME
# with build-tools and a platform, and the NDK (ANDROID_NDK_HOME, or
# ANDROID_NDK_LATEST_HOME as on GitHub's runners).
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
OUT=${OUT:-$ROOT/android/build}
SDK=${ANDROID_HOME:-${ANDROID_SDK_ROOT:-}}
[ -n "$SDK" ] || { echo "android/build.sh: set ANDROID_HOME" >&2; exit 2; }
export ANDROID_HOME=$SDK
export ANDROID_NDK_HOME=${ANDROID_NDK_HOME:-${ANDROID_NDK_LATEST_HOME:-}}
[ -n "$ANDROID_NDK_HOME" ] || { echo "android/build.sh: set ANDROID_NDK_HOME (the NDK)" >&2; exit 2; }
BT=$SDK/build-tools/$(ls "$SDK/build-tools" | sort -V | tail -1)
PLATFORM=$(ls -d "$SDK"/platforms/android-* | grep -E '/android-[0-9]+$' | sort -V | tail -1) # newest stable, never a beta
[ -n "$PLATFORM" ] || { echo "android/build.sh: no stable platform in $SDK/platforms" >&2; exit 2; }
JAR=$PLATFORM/android.jar
MOBILE=$(cd "$ROOT" && go list -m -f '{{.Version}}' golang.org/x/mobile) # the version pinned in go.mod
VERSION=$(git -C "$ROOT" rev-parse --short HEAD 2>/dev/null || echo dev)
# The release number (VERSION at the repository root); test builds add the commit.
RELEASE=$(tr -d '[:space:]' < "$ROOT/VERSION")
VERSION_NAME="$RELEASE-$VERSION"
# FDROID=1: the build F-Droid runs from a release tag (docs/fdroid/): the
# version name is the release alone, the APK is left unsigned (F-Droid signs
# it), and there is no App Bundle (it would download bundletool, a prebuilt
# binary). Output: android/build/postqpn-android-unsigned.apk.
FDROID=${FDROID:-0}
[ "$FDROID" = 1 ] && VERSION_NAME="$RELEASE"
MIN_API=26
TARGET_API=36 # Google Play requires 36 for new apps and updates since 2026-08-31
# Rises with every commit, as Google Play requires of each upload.
VERSION_CODE=$(git -C "$ROOT" rev-list --count HEAD 2>/dev/null || echo 1)
echo "build-tools $(basename "$BT"), platform $(basename "$PLATFORM"), NDK $(basename "$ANDROID_NDK_HOME"), x/mobile $MOBILE, core $VERSION"

rm -rf "$OUT"
mkdir -p "$OUT/bin" "$OUT/aar" "$OUT/res" "$OUT/gen" "$OUT/classes" "$OUT/dex" "$OUT/apk"

# 1. gomobile and gobind, at the x/mobile version of go.mod.
GOBIN="$OUT/bin" go install "golang.org/x/mobile/cmd/gomobile@$MOBILE" "golang.org/x/mobile/cmd/gobind@$MOBILE"
export PATH="$OUT/bin:$PATH"
gomobile init

# 2. The Go core as an Android library: package mobile, as org.pacifaist.postqpn.mobile.
# arm64 and arm for phones; amd64 (x86-64) for emulators, where the app is tested.
(cd "$ROOT" && gomobile bind -target=android/arm64,android/arm,android/amd64${EXTRA_ABI:+,$EXTRA_ABI} -androidapi $MIN_API \
  -javapkg org.pacifaist.postqpn -trimpath \
  -ldflags "-s -w -X github.com/PacifAIst/postqpn/mobile.version=$RELEASE-android+$VERSION" \
  -o "$OUT/postqpn.aar" ./mobile)
(cd "$OUT/aar" && unzip -q ../postqpn.aar)

# 3. Resources and manifest.
"$BT/aapt2" compile --dir "$ROOT/android/res" -o "$OUT/res/res.zip"
"$BT/aapt2" link -I "$JAR" --manifest "$ROOT/android/AndroidManifest.xml" --java "$OUT/gen" \
  --min-sdk-version $MIN_API --target-sdk-version $TARGET_API \
  --version-code "$VERSION_CODE" --version-name "$VERSION_NAME" \
  -o "$OUT/apk/unaligned.apk" "$OUT/res/res.zip"

# 4. The screen (Java), against android.jar and the core's Java classes.
javac -encoding UTF-8 -source 8 -target 8 -Xlint:-options -bootclasspath "$JAR" \
  -classpath "$OUT/aar/classes.jar" -d "$OUT/classes" \
  $(find "$ROOT/android/src" "$OUT/gen" -name '*.java')

# 5. Dalvik bytecode.
"$BT/d8" --release --min-api $MIN_API --lib "$JAR" --output "$OUT/dex" \
  $(find "$OUT/classes" -name '*.class') "$OUT/aar/classes.jar"

# 6. The APKs: resources, classes.dex and the core's native libraries. The
# universal APK carries every ABI (phones, old 32-bit phones, emulators); the
# arm64 one only what nearly every phone since 2017 runs, at under half the
# download size.
(cd "$OUT/dex" && zip -q "$OUT/apk/unaligned.apk" classes.dex)
cp "$OUT/apk/unaligned.apk" "$OUT/apk/unaligned-arm64.apk"
mkdir -p "$OUT/apk/stage/lib" "$OUT/apk/stage-arm64/lib"
cp -r "$OUT/aar/jni/." "$OUT/apk/stage/lib/"
cp -r "$OUT/aar/jni/arm64-v8a" "$OUT/apk/stage-arm64/lib/"
(cd "$OUT/apk/stage" && zip -q -r "$OUT/apk/unaligned.apk" lib)
(cd "$OUT/apk/stage-arm64" && zip -q -r "$OUT/apk/unaligned-arm64.apk" lib)
"$BT/zipalign" -f -p 4 "$OUT/apk/unaligned.apk" "$OUT/apk/aligned.apk"
"$BT/zipalign" -f -p 4 "$OUT/apk/unaligned-arm64.apk" "$OUT/apk/aligned-arm64.apk"

if [ "$FDROID" = 1 ]; then
  cp "$OUT/apk/aligned.apk" "$OUT/postqpn-android-unsigned.apk"
  echo "F-Droid build: unsigned APK, version $VERSION_NAME ($VERSION_CODE)"
  ls -l "$OUT/postqpn-android-unsigned.apk"
  exit 0
fi

# 7. Sign. With the fixed test key (ANDROID_TEST_KEYSTORE_B64 and
# ANDROID_TEST_KEYSTORE_PASS, GitHub secrets in CI) every build installs over
# the previous one and keeps Android's VPN permission. Without it, a
# throwaway key made for this build: the previous build must be uninstalled.
if [ -n "${ANDROID_TEST_KEYSTORE_B64:-}" ] && [ -n "${ANDROID_TEST_KEYSTORE_PASS:-}" ]; then
  printf '%s' "$ANDROID_TEST_KEYSTORE_B64" | base64 -d >"$OUT/test.keystore"
  sign() {
    "$BT/apksigner" sign --ks "$OUT/test.keystore" --ks-pass env:ANDROID_TEST_KEYSTORE_PASS --key-pass env:ANDROID_TEST_KEYSTORE_PASS \
      --out "$2" "$1"
  }
  echo "signing with the fixed test key"
  FIXED_KEY=1
else
  keytool -genkeypair -keystore "$OUT/test.keystore" -storepass postqpn-test -keypass postqpn-test \
    -alias test -keyalg RSA -keysize 2048 -validity 365 -dname "CN=PostQPN test build" -noprompt >/dev/null 2>&1
  sign() {
    "$BT/apksigner" sign --ks "$OUT/test.keystore" --ks-pass pass:postqpn-test --key-pass pass:postqpn-test \
      --out "$2" "$1"
  }
  echo "signing with a throwaway key (no fixed test key configured)"
  FIXED_KEY=0
fi
sign "$OUT/apk/aligned.apk" "$OUT/postqpn-android.apk"
sign "$OUT/apk/aligned-arm64.apk" "$OUT/postqpn-android-arm64.apk"
# The TV download is the universal APK under its own name: many TVs and TV
# sticks run 32-bit Android, which the arm64 one does not install on.
cp "$OUT/postqpn-android.apk" "$OUT/postqpn-android-tv.apk"

# 8. The App Bundle for Google Play: the same classes, native libraries and
# resources as the universal APK, the resources linked in protobuf format,
# packed and checked by bundletool (pinned by version and SHA-256). Google
# Play makes and signs the APKs it serves (Play App Signing); the bundle
# itself carries the upload key: the fixed key when it is configured,
# otherwise no signature, to be signed with the upload key before an upload
# (docs/play/README.md).
BUNDLETOOL=1.18.3
BUNDLETOOL_SHA256=a099cfa1543f55593bc2ed16a70a7c67fe54b1747bb7301f37fdfd6d91028e29
curl -fsSL -o "$OUT/bin/bundletool.jar" "https://github.com/google/bundletool/releases/download/$BUNDLETOOL/bundletool-all-$BUNDLETOOL.jar"
echo "$BUNDLETOOL_SHA256  $OUT/bin/bundletool.jar" | sha256sum -c - >/dev/null
mkdir -p "$OUT/aab/module/manifest" "$OUT/aab/module/dex"
"$BT/aapt2" link --proto-format -I "$JAR" --manifest "$ROOT/android/AndroidManifest.xml" \
  --min-sdk-version $MIN_API --target-sdk-version $TARGET_API \
  --version-code "$VERSION_CODE" --version-name "$VERSION_NAME" \
  -o "$OUT/aab/proto.zip" "$OUT/res/res.zip"
(cd "$OUT/aab/module" && unzip -q ../proto.zip && mv AndroidManifest.xml manifest/)
cp "$OUT/dex/classes.dex" "$OUT/aab/module/dex/"
cp -r "$OUT/apk/stage/lib" "$OUT/aab/module/"
(cd "$OUT/aab/module" && zip -q -r ../base.zip .)
java -jar "$OUT/bin/bundletool.jar" build-bundle --modules="$OUT/aab/base.zip" --output="$OUT/postqpn-android.aab"
java -jar "$OUT/bin/bundletool.jar" validate --bundle="$OUT/postqpn-android.aab" >/dev/null
if [ "$FIXED_KEY" = 1 ]; then
  alias=$(keytool -list -keystore "$OUT/test.keystore" -storepass:env ANDROID_TEST_KEYSTORE_PASS | awk -F, '/PrivateKeyEntry/ {print $1; exit}')
  jarsigner -keystore "$OUT/test.keystore" -storepass:env ANDROID_TEST_KEYSTORE_PASS -keypass:env ANDROID_TEST_KEYSTORE_PASS \
    "$OUT/postqpn-android.aab" "$alias" >/dev/null
  echo "bundle signed with the fixed key"
else
  echo "bundle not signed: sign it with the upload key before uploading it to Google Play"
fi
rm -f "$OUT/test.keystore"
for apk in "$OUT/postqpn-android.apk" "$OUT/postqpn-android-arm64.apk"; do
  "$BT/apksigner" verify "$apk"
  ls -l "$apk"
  sha256sum "$apk"
done
ls -l "$OUT/postqpn-android.aab"
sha256sum "$OUT/postqpn-android.aab"
