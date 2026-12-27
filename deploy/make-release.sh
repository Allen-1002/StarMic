#!/bin/bash
# Build one complete, signed, public release locally. Never upload credentials.
set -euo pipefail
cd "$(dirname "$0")/.."
key="${STARMIC_RELEASE_KEY:-.local/release-ed25519.pem}"
openssl pkey -in "$key" -pubout | cmp - deploy/release.pub
./package-nas.sh
dir=out/public
mkdir -p "$dir"
cp out/StarMic-Server-amd64.tar.gz out/nas/StarMic-TV.apk out/nas/StarMic-TV.json deploy/release.pub "$dir/"
python3 -B - <<'PY'
from pathlib import Path
import hashlib,json,re,os
p=Path("out/public")
def sha(path):return hashlib.sha256(path.read_bytes()).hexdigest()
current=re.search(r'const version = "([0-9.]+)"',Path('main.go').read_text()).group(1)
release=os.environ.get('STARMIC_RELEASE_VERSION',current)
minimum=os.environ.get('STARMIC_MIN_SERVER',current)
def semver(v):
    if not re.fullmatch(r'(0|[1-9][0-9]{0,6})(\.(0|[1-9][0-9]{0,6})){2}',v):raise ValueError(v)
    return tuple(map(int,v.split('.')))
if not semver(minimum)<=semver(current)<=semver(release):raise ValueError('Invalid release order')
tv=json.loads((p/'StarMic-TV.json').read_bytes())
assets={name:dict(size=(p/name).stat().st_size,sha256=sha(p/name)) for name in ('StarMic-Server-amd64.tar.gz','StarMic-TV.apk','StarMic-TV.json')}
data=dict(protocol=1,version=release,serverVersion=current,binarySha256=sha(Path('out/nas/starmic')),tvVersion=tv['versionName'],tvCode=tv['versionCode'],minServer=minimum,assets=assets,notes=Path('deploy/changes.txt').read_text().strip())
(p/'release.json').write_text(json.dumps(data,indent=2,ensure_ascii=False)+'\n')
PY
openssl pkeyutl -sign -rawin -inkey "$key" -in "$dir/release.json" -out "$dir/release.sig"
cd "$dir"
openssl pkeyutl -verify -rawin -pubin -inkey release.pub -in release.json -sigfile release.sig
shasum -a 256 release.pub release.json release.sig StarMic-TV.apk StarMic-TV.json StarMic-Server-amd64.tar.gz > SHA256SUMS
shasum -a 256 -c SHA256SUMS
