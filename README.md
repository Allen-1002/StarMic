<p align="center">
  <img src="web/mark.svg" width="68" alt="星麦">
</p>
<h1 align="center">星麦 StarMic</h1>
<p align="center"><strong>手机扫码点歌，电视全屏开唱。</strong></p>
<p align="center">
  <a href="https://github.com/Allen-1002/StarMic/releases/latest">下载最新版</a> ·
  <a href="deploy/README.md">部署 NAS</a> ·
  <a href="docs/USAGE.md">使用指南</a> ·
  <a href="LICENSE">MIT License</a>
</p>

星麦是一套运行在家庭局域网里的在线 KTV。家人用手机或电脑浏览器搜歌、排队和遥控，安卓电视在星麦里播放歌曲、显示同步歌词和 MV。NAS 负责连接已授权的音乐资料库和管理歌房，无需提前整理本地曲库。

![电视端全屏歌词与自制测试画面](docs/images/tv.png)

> **从 0.8.0 升级**　如果多首歌都提示“MV 暂不可用”，请先[更新视频助手](deploy/README.md#更新已有视频助手)。0.8.1 修正了视频地址选择。已单独换过助手的安装可跳过这一步，原电视 0.8.0 也能使用修复。

## 准备安装

| 设备 | 需要准备 | 如何开始 |
| --- | --- | --- |
| NAS | Linux amd64、Docker Compose、Python 3 | 下载 [服务端压缩包](https://github.com/Allen-1002/StarMic/releases/latest/download/StarMic-Server-amd64.tar.gz)，按[部署说明](deploy/README.md)配置独立的 Music Assistant |
| 电视或盒子 | Android 7.0 及以上 | 安装 [电视 APK](https://github.com/Allen-1002/StarMic/releases/latest/download/StarMic-TV.apk)，也可从已部署的 NAS 下载 |
| 手机或电脑 | 同一家庭网络中的浏览器 | 扫电视点歌码，或访问 `http://<NAS-IP>:9321/` |

将 `<NAS-IP>` 换成你的 NAS 局域网地址。星麦使用局域网 HTTP，开启免码入房前请确认该网段内的设备都可信。不要将服务端口转发到公网。

## 第一次开唱

1. **连接电视。** 打开星麦，选择自动发现的 NAS。没有发现时选「手动输入 IP」，下次启动会优先使用已保存的地址。
2. **连接 QQ 音乐。** 在电视上选「连接 QQ 音乐」，用本人手机上的 QQ 音乐 App 扫授权码。登录状态保存在音乐资料库，有效期间不必每次重扫。
3. **邀请大家点歌。** 打开「扫码点歌」，家人用手机相机扫码即可加入。同一受信任网段内只开着一台电视时，电脑访问点歌页会自动加入。
4. **点第一首。** 搜歌名、歌手，或打开「歌单」。点「＋」唱歌，点「点 MV」同时打开画面。歌房空闲时，第一首会开始播放。

<p align="center">
  <a href="docs/images/desktop.png"><img src="docs/images/desktop.png" width="74%" alt="电脑点歌与遥控"></a>
  <a href="docs/images/phone.png"><img src="docs/images/phone.png" width="21.4%" alt="手机遥控与歌词预览"></a>
</p>

截图来自星麦实际界面，使用虚构歌单和自制无声测试片段。

## 常用操作

| 想做什么 | 在哪里操作 |
| --- | --- |
| 换顺序或插歌 | 「已点」里拖动手柄，或点击手柄后再选位置。最多可排 100 首待唱歌曲。 |
| 上一首、下一首、重唱 | 打开「遥控」。暂停后可继续点歌，恢复时保留未结束的队列。 |
| 切换人声 | 「原唱 / 消人声」即时切换。需要独立伴奏时，点「搜伴奏」选择合适的录音。 |
| 校准歌词 | 「歌词同步」每次调 0.1 秒，最多提前或延后 3 秒。有逐字时间时逐字高亮，只有逐行时间时整句高亮。 |
| 校准画面 | [「画面同步」](docs/images/sync.png)按 0.1 秒或 1 秒调整，范围为正负 30 秒。只影响当前歌曲的画面。 |

播放 5 秒没有操作时，电视顶部的星麦标志、音量和来源会与底部进度、按钮一起淡出。歌名和歌手上移到左上角，下一首移到右上角。按一次方向键或确定键唤出，再按才执行操作。暂停和换歌时两栏自动恢复。

## 在线 MV

**播放 MV 提示超时或只有歌词？** 将电视升级至 0.8.4（版本号 15）。电视会保留常用的视频索引，减少从头播放或中途打开画面时的重复请求。服务端 0.8.1 可直接同步电视更新，无需重启。详见[双轨视频回归](docs/VALIDATION.md#电视-083-双轨视频)。

在「搜歌」里切换到「MV」，也可以在歌曲或歌单里点「查 MV」。星麦按录音版本匹配画面。电视原生解码视频轨，音频继续由资料库播放。视频失败时可以保留歌声和歌词。

| 看到的状态 | 含义与处理 |
| --- | --- |
| 仅有资料 | 搜到了视频资料，当前没有可点的匹配录音。点「搜歌曲」另选版本。 |
| 连接中 | 正在准备画面。电视报告显示第一帧后，网页会显示「在线 MV」。 |
| MV 播放信息不完整 | 先确认 NAS 上的[视频助手](deploy/README.md#更新已有视频助手)已更新，再重试。 |
| 平台未允许播放此 MV | 保留音频，或另选有权播放的版本。 |
| 电视不支持此 MV 编码 | 在后台将画质调至 720p 再试，或切回音频。 |

QQ 音乐通过 Music Assistant 的社区组件接入。视频助手不读取音频账号票据，在线 MV 的可用范围取决于视频提供方、网络和电视解码能力。已验证部分在线 MV 在安卓电视上连续出画。其他录音版本和设备仍可能有差异。详见[接入范围](docs/QQ-MUSIC.md#mv-接入边界)和[测试记录](docs/VALIDATION.md)。

## 管理与更新

- **后台**　打开 `http://<NAS-IP>:9321/admin/`，用 NAS 上 `data/admin-setup-code` 里的八位码设置管理密码。后台可修改密码、查看设备版本、管理画质和检查最近活动。
- **服务端**　管理员从 GitHub 下载签名版本，选择「空闲时安装」。有正在播放、暂停或未唱完的队列时会等待，连续空闲 90 秒才切换。
- **电视**　NAS 同步兼容的电视包。电视连接 NAS 后检查更新，由本人选择「立即更新」并确认系统安装。选了「稍后」可在「扫码点歌」里再次检查。
- **辅助服务**　后台不会执行下载包里的脚本。首次启用逐字歌词、在线 MV 或替换助手时，按[部署与回退指南](deploy/README.md)更新相应容器。

## 开发

需要 Go 1.24 或更高版本、JDK 17、Android SDK 35、Python 3 和 OpenSSL。网页随 Go 服务编译，日常使用不需要 Node.js。

```sh
go mod verify
go vet ./...
go test -race -count=1 ./...
python3 -B qa/video-session.py
(cd android && ./build.sh)
./package-nas.sh
```

[电视构建与模拟器](android/README.md) · [资料库和播放流程](docs/QQ-MUSIC.md) · [测试与验收](docs/VALIDATION.md)

## 许可证

Copyright (c) 2026 Shenghao Xu · [MIT License](LICENSE)

星麦代码采用 MIT 许可证。[第三方组件](THIRD_PARTY_NOTICES.txt)保留各自的许可和版权声明。项目许可不包含音乐、歌词、MV 或第三方服务的使用权。
