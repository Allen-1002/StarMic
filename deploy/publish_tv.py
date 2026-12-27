"""Local NAS publisher. No HTTP upload endpoint or application signing key."""
import hashlib
import json
import os
from pathlib import Path
import re
import sys
import tempfile

ROOT = Path(__file__).resolve().parent
NAME = 'StarMic-TV.json'

def release(src):
    manifest = (src / NAME).read_bytes()
    v = json.loads(manifest)
    apk = src / 'StarMic-TV.apk'
    if (v.get('packageName') != 'app.starmic.tv' or type(v.get('versionCode')) is not int
            or not 0 < v['versionCode'] <= 2147483647
            or not re.fullmatch(r'[0-9][A-Za-z0-9.+-]{0,47}', v['versionName'])
            or len(manifest) > 4096 or len(v['signature']) < 128
            or not 0 < apk.stat().st_size == v['size'] <= 32 * 1024 * 1024
            or hashlib.sha256(apk.read_bytes()).hexdigest() != v['sha256']):
        raise ValueError("Invalid TV package")
    return v, apk, manifest

def atomic(path, data):
    with tempfile.NamedTemporaryFile(dir=path.parent, delete=False) as f:
        tmp = Path(f.name)
        try:
            f.write(data)
            f.flush()
            os.fsync(f.fileno())
            os.replace(tmp, path)
        finally:
            if tmp.exists():
                tmp.unlink()

def publish(src):
    import fcntl
    dest = ROOT / 'updates'
    dest.mkdir(mode=0o700, exist_ok=True)
    with (dest / '.lock').open('a') as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        v, apk, manifest = release(src)
        for current in (ROOT / NAME, dest / NAME):
            if current.is_file():
                old = json.loads(current.read_bytes())
                if old['versionCode'] > v['versionCode'] or (
                        old['versionCode'] == v['versionCode'] and old['sha256'] != v['sha256']):
                    raise ValueError("Increase Android versionCode before publishing")
        data = apk.read_bytes()
        if hashlib.sha256(data).hexdigest() != v['sha256']:
            raise ValueError("Package changed during publication")
        atomic(dest / (v['sha256'] + '.apk'), data)
        atomic(dest / NAME, manifest)
        print('Published StarMic TV', v['versionName'], v['versionCode'])

if __name__ == '__main__':
    if sys.argv[1:] == ['--check']:
        release(ROOT)
    elif len(sys.argv) == 2:
        publish(Path(sys.argv[1]).resolve())
    else:
        sys.exit('usage: python3 publish_tv.py DIRECTORY')
