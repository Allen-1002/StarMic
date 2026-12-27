#!/bin/bash
# APK-only release via an existing, trusted SSH connection.
set -euo pipefail
cd "$(dirname "$0")/.."
# Read only literal KEY=value entries. Do not evaluate shell code from .env.
setting() {
  local value="${!1:-}"
  if [[ -z "$value" && -f .env ]]; then
    value=$(awk -v k="$1" 'index($0,k "=")==1 { print substr($0,length(k)+2); exit }' .env)
  fi
  [[ -n "$value" ]] || { echo "Missing setting: $1" >&2; return 1; }
  printf '%s' "$value"
}
host=$(setting STARMIC_HOST)
user=$(setting STARMIC_SSH_USER)
remote=$(setting STARMIC_REMOTE_DIR)
cert=$(setting STARMIC_CERT_SHA256)
[[ $host =~ ^[0-9]+(\.[0-9]+){3}$ && $user =~ ^[a-zA-Z_][a-zA-Z0-9_.-]*$ &&
   $remote =~ ^/[a-zA-Z0-9_./-]+$ && $remote != *..* && $cert =~ ^[a-f0-9]{64}$ ]] ||
  { echo 'Invalid TV publishing settings' >&2; exit 1; }

sdk="${ANDROID_HOME:-${ANDROID_SDK_ROOT:-$HOME/Library/Android/sdk}}"
if [[ -x /opt/homebrew/opt/openjdk@17/libexec/openjdk.jdk/Contents/Home/bin/java ]]; then
  export JAVA_HOME=/opt/homebrew/opt/openjdk@17/libexec/openjdk.jdk/Contents/Home
  export PATH="$JAVA_HOME/bin:$PATH"
fi
bt="$sdk/build-tools/${BUILD_TOOLS_VERSION:-35.0.0}"
cd android/build
actual=$("$bt/apksigner" verify --print-certs StarMic-TV.apk | awk '/certificate SHA-256 digest:/ {print $NF}')
[[ $actual == "$cert" ]] || { echo 'Unexpected signing certificate' >&2; exit 1; }
python3 -B - <<'PY'
from pathlib import Path
import json, hashlib
release = json.loads(Path("StarMic-TV.json").read_bytes())
if release["sha256"] != hashlib.sha256(Path("StarMic-TV.apk").read_bytes()).hexdigest():
    raise SystemExit("Rebuild the APK and signed manifest together")
PY
COPYFILE_DISABLE=1 tar --format=ustar -czf - StarMic-TV.apk StarMic-TV.json |
  ssh -T -o StrictHostKeyChecking=yes "$user@$host" "cd '$remote' || exit 1; "'
    set -eu
    test -f publish_tv.py
    stage=$(mktemp -d ./tv-upload.XXXXXXXX)
    trap "rm -f \"$stage/StarMic-TV.apk\" \"$stage/StarMic-TV.json\"; rmdir \"$stage\"" EXIT
    tar -xzf - -C "$stage" StarMic-TV.apk StarMic-TV.json
    python3 -B publish_tv.py "$stage"
  '
url="http://$host:9321"
curl -fsS --noproxy "*" --max-time 10 "$url/api/tv/update" | python3 -c 'import json,sys; assert json.load(sys.stdin)==json.load(open("StarMic-TV.json"))'
curl -fsS --noproxy "*" --max-time 30 "$url/download/StarMic-TV.apk" | cmp - StarMic-TV.apk
echo 'NAS manifest and APK match.'
