#!/bin/bash
# Controlled moving marker over synthetic video + digitally silent AAC.
set -euo pipefail
cd "$(dirname "$0")/.."
node tests/mv-fixture.mjs
ffmpeg -nostdin -loglevel error -y -threads 2 -stream_loop 1 -i build/clock.mp4 \
  -f lavfi -i anullsrc=channel_layout=stereo:sample_rate=48000 \
  -map 0:v:0 -map 1:a:0 -t 44 -vf 'fps=25,scale=1280:720:flags=bicubic,noise=alls=12:allf=t+u:all_seed=77' \
  -c:v libx265 -threads 2 -preset ultrafast \
  -x265-params 'pools=2:frame-threads=2:log-level=error:keyint=250:min-keyint=250:scenecut=0:bframes=3' \
  -tag:v hvc1 -pix_fmt yuv420p -b:v 4500k -maxrate 5M -bufsize 5M -c:a aac -b:a 128k \
  -max_interleave_delta 500000 build/interleaved.mp4
ffprobe -v error -show_entries stream=codec_name,codec_type,codec_tag_string,duration,width,height,bit_rate,avg_frame_rate -of json build/interleaved.mp4
ffprobe -v error -select_streams v -show_entries packet=pts_time,pos,flags -of csv=p=0 build/interleaved.mp4 | grep K
# The controls copy the same encoded video packets, changing only container layout.
ffmpeg -nostdin -loglevel error -y -i build/interleaved.mp4 -map 0 -c copy -movflags +faststart build/interleaved-faststart.mp4
ffmpeg -nostdin -loglevel error -y -i build/interleaved.mp4 -map 0:v:0 -c copy -an build/interleaved-video-only.mp4
