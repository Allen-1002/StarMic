#!/bin/sh
set -eu
cd "$(dirname "$0")"
test -s android/build/StarMic-TV.apk || { echo "Build android/build/StarMic-TV.apk first" >&2; exit 1; }
test -s android/build/StarMic-TV.json || { echo "Signed TV manifest missing" >&2; exit 1; }
mkdir -p out/nas
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -buildvcs=false -mod=readonly -trimpath -ldflags="-s -w" -o out/nas/starmic .
cp android/build/StarMic-TV.apk out/nas/StarMic-TV.apk
cp android/build/StarMic-TV.json out/nas/
cp LICENSE THIRD_PARTY_NOTICES.txt Dockerfile .dockerignore .env.example compose.yaml deploy/release.pub deploy/setup.py deploy/playlist_sync.py deploy/word_timing.py deploy/video_session.py deploy/publish_tv.py deploy/README.md out/nas/
python3 out/nas/publish_tv.py --check
cd out/nas
chmod 755 starmic
chmod 644 StarMic-TV.apk
shasum -a 256 starmic .dockerignore StarMic-TV.apk StarMic-TV.json Dockerfile .env.example compose.yaml release.pub setup.py playlist_sync.py word_timing.py video_session.py publish_tv.py README.md LICENSE THIRD_PARTY_NOTICES.txt > SHA256SUMS
COPYFILE_DISABLE=1 tar --format=ustar -czf ../StarMic-Server-amd64.tar.gz starmic .dockerignore StarMic-TV.apk StarMic-TV.json Dockerfile .env.example compose.yaml release.pub setup.py playlist_sync.py word_timing.py video_session.py publish_tv.py README.md LICENSE THIRD_PARTY_NOTICES.txt SHA256SUMS
