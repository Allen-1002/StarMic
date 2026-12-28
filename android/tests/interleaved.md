# 双轨 MP4 关键帧预读回归

只在可销毁的 Android 36 模拟器上运行。使用 1920×1080 分辨率，AVD 名称为 `StarMicPreroll`。关闭宿主音频，先处理系统首次全屏提示。每次测试清空此模拟器中星麦的测试会话。用独立 ADB 服务并明确指定模拟器序列号。主机仅监听 127.0.0.1 的 19481 和 19482 端口。

`tests/interleaved-clip.sh` 调用自制日出动画生成器，再用 FFmpeg、libx265 和 anullsrc 产生 44 秒双轨 MP4。视频为 1280×720、25 fps、hvc1、约 4.5 Mbps，每 10 秒一个关键帧。AAC 音轨为纯数字静音。另有两份直接复制视频流的对照，分别将索引移到文件头、移除静音轨。均不使用外部素材。

`tests/build-preroll-probe.sh` 在临时源码副本里装入只能访问测试回环的专用传输层，在主流程各阶段记录相对时钟、解码帧数和 PTS。不改变帧大小、解码速度、丢帧和选帧条件。使用独立临时签名，不向正式源代码加入探针。

在 Android 项目根目录，先将 v0.8.2 的独立快照放入 `build/tag/android`。先安装旧版，避免模拟器禁止降级。

```sh
tests/interleaved-clip.sh
tests/build-preroll-probe.sh build/tag/android old
node tests/interleaved-emulator.mjs emulator-5654 old fast timeout
node tests/interleaved-emulator.mjs emulator-5654 old slow timeout
node tests/interleaved-emulator.mjs emulator-5654 old fast measure head
node tests/interleaved-emulator.mjs emulator-5654 old fast measure video
tests/build-preroll-probe.sh . current
for speed in fast edge slow near; do
  node tests/interleaved-emulator.mjs emulator-5654 current "$speed" ready
done
node tests/interleaved-emulator.mjs emulator-5654 current fast ready head
```

- 电视一开始就在播放中，不做暂停或进度校正。模拟歌房最初为 16.9 秒，MV 偏移 +240 毫秒。播放器实际取帧时间还取决于网络和解码启动时间。near 将初始进度改为 9.4 秒。
- 片源会话延迟 650 毫秒，各段响应头按 80、48、117、71 毫秒循环延迟，之后按每 64 KiB 的节拍发送。fast、edge、slow 分别为 30、5.15、4.2 Mbps，near 采用 slow。各连接独立限速，不能当作精密的带宽整形。
- 最后一个参数可选 tail（默认，尾索引双轨）、head（首索引双轨）、video（尾索引单视频轨）。expect 使用 ready 时要求上报首帧，截图中能找到太阳且后续位置推进。timeout 要求超时且确有非零解码进度。measure 用于只记录结果，不指定成功或超时。
- 每次输出 `build/preroll-*.json` 和对应原始截图。太阳按 22 秒一轮移动，脚本从其位置估算画面时间，修正一次循环。大幅失步及 ADB 截图时延会影响估算，应同时看解码 PTS、范围请求记录与首次画面报告，不能把测试读数当作实体电视的精确同步时间。
