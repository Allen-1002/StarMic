# 首帧与追帧回归

本地回环服务只发送自制无声画面、模拟曲目状态和 SM01 心跳，不接触真实账号或媒体。仅可用独立、允许清空应用数据的 Android 36 模拟器。名称为 `StarMicFirstFrame` 或 `StarMicFirstFrameRelock`，屏幕为 1920×1080。首次启动后先关闭系统全屏提示。测试使用宿主机回环端口 19471 和 19472，ADB 仅对传入的模拟器序列号设置端口映射。

1. 在 Android 项目根目录运行 `tests/first-frame-clip.sh`。Node 22 和 FFmpeg 生成日出钟面，转为 1280×720、25 fps、hvc1、每 5 秒一个关键帧的无声视频。
2. 在 `build/baseline/android` 放入独立的 0.8.1 源码快照。对照组标签必须是 `old`，其他标签均测试当前版本。
3. 用独立测试证书构建，仅在 `build` 下的临时副本插入解码探针和回环传输。常规电视 APK 不编译探针。
4. 在同一台隔离模拟器上按顺序运行，不能并发复用回环端口。

```sh
tests/build-first-frame.sh build/baseline/android old paced
node tests/first-frame-emulator.mjs emulator-5650 old paced
for mode in paced natural zero; do
  tests/build-first-frame.sh . current "$mode"
  node tests/first-frame-emulator.mjs emulator-5650 current "$mode"
done
```

- `paced` 在每个真实解码输出之后将出帧间隔约束为 40 ms，并加入 2 ms 级抖动。房间初始进度为 1.4 秒，正常播放时开始加载画面。模拟会话延迟 650 ms，分段网络带有抖动。播放器需要从前一个关键帧解码，旧版可能始终追不上播放时钟，直至暂停才出现第一帧。
- `natural` 只记录解码时间戳，不施加解码限速。用于排除视频本身不可播放。
- `zero` 保留有效时间戳，仅将测试副本中看到的输出字节数归零。验证不可展示的输出不会误报首帧，修复版在持续无画面时应报告超时。这是故障模拟，不代表特定厂商设备一定有零字节行为。

结果位于 `build/frame-<标签>-<模式>.json` 和同前缀截图。时间从首次发放电视会话计，区分首个已显示回报、播放期间的两次画面测量和暂停后的读数。根据太阳横坐标估算视频时钟。屏幕抓取与宿主传输存在额外开销，毫秒读数只适合同环境比较，不能作为真实音画同步误差的精确测量。修复的核心断言是暂停前已经显示且画面确实向前播放。
