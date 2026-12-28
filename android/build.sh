#!/bin/bash
# Standalone SDK build. No Gradle, custom repositories, or downloaded dependencies.
set -euo pipefail
cd "$(dirname "$0")"
SDK="${ANDROID_HOME:-${ANDROID_SDK_ROOT:-$HOME/Library/Android/sdk}}"
BT="$SDK/build-tools/${BUILD_TOOLS_VERSION:-35.0.0}"
JAR="$SDK/platforms/android-35/android.jar"
if [[ -x /opt/homebrew/opt/openjdk@17/libexec/openjdk.jdk/Contents/Home/bin/java ]]; then
  export JAVA_HOME=/opt/homebrew/opt/openjdk@17/libexec/openjdk.jdk/Contents/Home
fi
export PATH="${JAVA_HOME:+"$JAVA_HOME/bin:"}$PATH"
[[ -x "$BT/aapt2" && -s "$JAR" ]] || { echo "Android SDK 35 / build-tools 35.0.0 required" >&2; exit 1; }
out=build
mkdir -p "$out"
stage=$(mktemp -d "$PWD/$out/work.XXXXXXXX")
trap 'rm -rf -- "$stage"' EXIT
mkdir -p "$stage"/{classes,dex,gen,tests,assets}
case "${1:-}" in
  "") address=""; apk="$out/StarMic-TV.apk" ;;
  --emulator) address="http://127.0.0.1:19321"; apk="$out/StarMic-TV-emulator.apk" ;;
  *) echo "usage: ./build.sh [--emulator]" >&2; exit 2 ;;
esac
# The published APK carries the project license as a plain-text asset.
if [[ -f ../LICENSE ]]; then
  cp ../LICENSE "$stage/assets/LICENSE"
elif [[ -z "${1:-}" ]]; then
  echo "Missing project LICENSE" >&2
  exit 1
fi
version=$(sed -n 's/.*android:versionName="\([^"]*\)".*/\1/p' AndroidManifest.xml)
[[ "$version" =~ ^[0-9][a-zA-Z0-9.+-]*$ ]] || exit 1
printf 'package app.starmic.tv; final class Defaults { static final String NAS = "%s", VERSION = "%s"; }\n' "$address" "$version" > "$stage/gen/Defaults.java"
javac --release 8 -encoding UTF-8 -d "$stage/tests" src/app/starmic/tv/{Timeline,VideoPolicy,VideoPacer,VideoTransport,VideoStream,LyricTiming,ControlVisibility,PcmProtocol,LanAddress}.java tests/{TimelineTest,VideoPolicyTest,VideoPacerTest,VideoStreamTest,LyricTimingTest,ControlVisibilityTest,PcmProtocolTest,LanAddressTest}.java
java -ea -cp "$stage/tests" app.starmic.tv.TimelineTest
java -ea -cp "$stage/tests" app.starmic.tv.VideoPolicyTest
java -ea -cp "$stage/tests" app.starmic.tv.VideoPacerTest
# Emulator fixtures replace the network factory. This unit test exercises
# the production factory with an in-memory URLStreamHandler.
if [[ -z "${1:-}" ]]; then
  java -ea -cp "$stage/tests" app.starmic.tv.VideoStreamTest
fi
java -ea -cp "$stage/tests" app.starmic.tv.LyricTimingTest
java -ea -cp "$stage/tests" app.starmic.tv.ControlVisibilityTest
java -ea -cp "$stage/tests" app.starmic.tv.PcmProtocolTest
java -ea -cp "$stage/tests" app.starmic.tv.LanAddressTest
"$BT/aapt2" compile --dir res -o "$stage/resources.zip"
"$BT/aapt2" link -I "$JAR" -A "$stage/assets" --manifest AndroidManifest.xml --java "$stage/gen" -o "$stage/app.apk" "$stage/resources.zip"
javac -encoding UTF-8 -source 8 -target 8 -bootclasspath "$JAR" -classpath "$JAR:$BT/core-lambda-stubs.jar" -d "$stage/classes" \
  src/app/starmic/tv/*.java "$stage/gen/Defaults.java" "$stage/gen/app/starmic/tv/R.java"
jar cf "$stage/classes.jar" -C "$stage/classes" .
"$BT/d8" --lib "$JAR" --min-api 24 --output "$stage/dex" "$stage/classes.jar"
(cd "$stage/dex" && zip -q -0 "$stage/app.apk" classes*.dex)
"$BT/zipalign" -f -p 4 "$stage/app.apk" "$stage/align.apk"
key="${STARMIC_DEBUG_KEYSTORE:-$HOME/.android/starmic-debug.jks}"
pass_file="${STARMIC_KEY_PASS_FILE:-$key.pass}"
if [[ -z "${STARMIC_KEY_PASS_FILE:-}" && -z "${STARMIC_DEBUG_KEYSTORE:-}" && -f ../.local/signing.pass ]]; then
  pass_file="$PWD/../.local/signing.pass"
fi
if [[ ! -f "$key" ]]; then
  if [[ ! -f "$pass_file" ]]; then
    (umask 077; set -C; mkdir -p "$(dirname "$pass_file")"; openssl rand -hex 24 > "$pass_file")
  fi
  (umask 077; mkdir -p "$(dirname "$key")"
   keytool -genkeypair -noprompt -keystore "$key" -alias starmicdebug -keyalg RSA -keysize 3072 \
     -validity 10000 -dname "CN=StarMic Debug" -storepass:file "$pass_file" -keypass:file "$pass_file")
fi
[[ -s "$pass_file" ]] || { echo "Existing key requires STARMIC_KEY_PASS_FILE" >&2; exit 1; }
"$BT/apksigner" sign --ks "$key" --ks-key-alias starmicdebug --ks-pass "file:$pass_file" \
  --v1-signing-enabled true --v2-signing-enabled true --v3-signing-enabled true --v4-signing-enabled false --out "$apk" "$stage/align.apk"
"$BT/apksigner" verify --verbose --print-certs "$apk"
"$BT/zipalign" -c -p 4 "$apk"
if [[ -z "${1:-}" ]]; then
  "$BT/aapt" dump badging "$apk" > "$stage/package.txt"
  java tools/SignUpdate.java "$apk" "$stage/package.txt" "$key" "$out/StarMic-TV.json" "$pass_file"
fi
shasum -a 256 "$apk"
