#!/bin/bash
# Build test-only decoder variants in throwaway directories. Real sources
# and real signing keys are never modified. Supply an extracted tag for 'old'.
set -euo pipefail
cd "$(dirname "$0")/.."
input="${1:-.}"
name="${2:-current}"
mode="${3:-paced}"
[[ "$name" =~ ^[A-Za-z0-9_-]+$ ]] || exit 2
case "$mode" in paced|zero|natural) ;; *) exit 2 ;; esac
mkdir -p build
stage=$(mktemp -d "$PWD/build/frame.XXXXXXXX")
trap 'rm -rf -- "$stage"' EXIT
cp -R "$input"/{src,res,tests,build.sh,AndroidManifest.xml} "$stage/"
cp tests/FixtureTransport.java "$stage/src/app/starmic/tv/VideoTransport.java"
mkdir -p "$stage/res/raw"
printf '%s' "synthetic-first-frame-$mode" > "$stage/res/raw/frame_probe.txt"
python3 - "$stage/src/app/starmic/tv/MovieLayer.java" "$mode" <<'PY'
from pathlib import Path
import re,sys
p=Path(sys.argv[1]); mode=sys.argv[2]
s=p.read_text()
# Hook the OUTPUT boundary only. Do not change the renderer, its timestamps
# or its timing decisions. The actual extractor, Surface and codec remain live.
pattern=r'(?:int\s+)?(\w+)\s*=\s*\w+\.dequeueOutputBuffer\(\s*(\w+)\s*,[^;]+;'
matches=list(re.finditer(pattern,s))
if len(matches)!=1: raise SystemExit("Inspect decoder output hook for this renderer")
m=matches[0]; index,info=m.groups()
hook='\n                if ('+index+'>=0) FrameProbe.decoded('+info+');'
s=s[:m.end()]+hook+s[m.end():]
p.write_text(s)
probe='''package app.starmic.tv;
import android.media.MediaCodec;
import android.os.SystemClock;
import android.util.Log;
final class FrameProbe {
    private static long previous, first;
    private static int count;
    static void decoded(MediaCodec.BufferInfo buffer) {
        if ((buffer.flags & (MediaCodec.BUFFER_FLAG_CODEC_CONFIG | MediaCodec.BUFFER_FLAG_END_OF_STREAM))!=0) return;
        long now=SystemClock.elapsedRealtime();
        if (PACED && previous!=0) {
            long interval=40L + ((count%3)-1)*2L;
            long wait=previous+interval-now;
            if (wait>0) SystemClock.sleep(wait);
        }
        previous=SystemClock.elapsedRealtime();
        if (count==0) first=previous;
        if (ZERO) buffer.size=0;
        if (count++%20 == 0) Log.i("StarMicProbe","frames="+count+" elapsed="+(previous-first)
            +" pts="+(buffer.presentationTimeUs/1000)+" size="+buffer.size);
    }
}'''.replace('PACED',str(mode in ('paced','zero')).lower()).replace('ZERO',str(mode=='zero').lower())
p.with_name("FrameProbe.java").write_text(probe)
PY
export STARMIC_DEBUG_KEYSTORE="$PWD/build/frame-qa.jks"
unset STARMIC_KEY_PASS_FILE
(cd "$stage"; ./build.sh --emulator)
cp "$stage/build/StarMic-TV-emulator.apk" "build/frame-$name-$mode.apk"
