#!/bin/bash
# Instrument timing in a disposable copy only. Native extractor, codec, frame
# selection, display and watchdog decisions are never replaced or slowed down.
set -euo pipefail
cd "$(dirname "$0")/.."
input="${1:-.}"
name="${2:-current}"
[[ "$name" =~ ^[A-Za-z0-9_-]+$ ]] || exit 2
mkdir -p build
stage=$(mktemp -d "$PWD/build/preroll.XXXXXXXX")
trap 'rm -rf -- "$stage"' EXIT
cp -R "$input"/{src,res,tests,build.sh,AndroidManifest.xml} "$stage/"
cp tests/FixtureTransport.java "$stage/src/app/starmic/tv/VideoTransport.java"
mkdir -p "$stage/res/raw"
printf '%s' "synthetic-interleaved" > "$stage/res/raw/preroll_probe.txt"
python3 - "$stage/src/app/starmic/tv" <<'PY'
from pathlib import Path
import re,sys
root=Path(sys.argv[1])
p=root/'MovieLayer.java'
s=p.read_text()
pattern=r'(?:int\s+)?(\w+)\s*=\s*\w+\.dequeueOutputBuffer\(\s*(\w+)\s*,[^;]+;'
matches=list(re.finditer(pattern,s))
if len(matches)!=1: raise SystemExit("Inspect decoder output hook for this renderer")
m=matches[0]; index,info=m.groups()
hook='\n                if ('+index+'>=0) PrerollProbe.decoded('+info+',target());'
s=s[:m.end()]+hook+s[m.end():]
for token,event in [('input.prepare();','session'),('extractor.setDataSource(input);','extractor'),('codec.start();','codec'),('pacer.seek(pos);','floor')]:
    if token in s:
        s=s.replace(token,token+' PrerollProbe.event("'+event+'",target(),0,0);',1)
s=s.replace('source.seekTo(Math.min(pos,Long.MAX_VALUE/1000)*1000,\n                            MediaExtractor.SEEK_TO_PREVIOUS_SYNC);','source.seekTo(Math.min(pos,Long.MAX_VALUE/1000)*1000,\n                            MediaExtractor.SEEK_TO_PREVIOUS_SYNC); PrerollProbe.event("sync",target(),source.getSampleTime()/1000,0);',1)
s=s.replace('job.report("ready");','PrerollProbe.latch(); job.report("ready");')
p.write_text(s)
(root/'PrerollProbe.java').write_text('''package app.starmic.tv;
import android.media.MediaCodec;
import android.os.SystemClock;
import android.util.Log;
final class PrerollProbe {
    private static final long origin=SystemClock.elapsedRealtime();
    private static int count;
    private static boolean latched;
    static void event(String phase,long target,long pts,int size) {
        Log.i("PrerollProbe",phase+" "+(SystemClock.elapsedRealtime()-origin)+" "+count+" "+target+" "+pts+" "+size);
    }
    static void latch() {
        if (!latched) { latched=true;event("texture",0,0,0); }
    }
    static void decoded(MediaCodec.BufferInfo b,long position) {
        if ((b.flags & (MediaCodec.BUFFER_FLAG_CODEC_CONFIG | MediaCodec.BUFFER_FLAG_END_OF_STREAM))!=0) return;
        if (count++%10==0) event("frame",position,b.presentationTimeUs/1000,b.size);
    }
}''')
PY
export STARMIC_DEBUG_KEYSTORE="$PWD/build/preroll-test.jks"
unset STARMIC_KEY_PASS_FILE
(cd "$stage"; ./build.sh --emulator)
cp "$stage/build/StarMic-TV-emulator.apk" "build/preroll-$name.apk"
