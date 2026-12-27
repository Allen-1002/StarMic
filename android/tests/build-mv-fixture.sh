#!/bin/bash
# Build a separate disposable emulator APK with no external media transport.
# No changes to the normal app tree and no production/test flags in that APK.
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p build
stage=$(mktemp -d "$PWD/build/fixture.XXXXXXXX")
trap 'rm -rf -- "$stage"' EXIT
cp -R src res tests build.sh AndroidManifest.xml "$stage/"
cp tests/FixtureTransport.java "$stage/src/app/starmic/tv/VideoTransport.java"
mkdir -p "$stage/res/raw"
printf '%s' 'synthetic-loopback' > "$stage/res/raw/fixture_transport.txt"
export STARMIC_DEBUG_KEYSTORE="$PWD/build/temporary-test.jks"
unset STARMIC_KEY_PASS_FILE
(cd "$stage"; ./build.sh --emulator)
cp "$stage/build/StarMic-TV-emulator.apk" build/StarMic-TV-fixture.apk
