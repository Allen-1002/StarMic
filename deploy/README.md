# 星麦局域网部署

本目录的完整初始化流程只用于**全新、独立**的 Music Assistant 实例。已有资料库请使用有权使用的服务用户，直接配置只读令牌文件和设备码，不运行初始化脚本。

1. 从 [GitHub Releases](https://github.com/Allen-1002/StarMic/releases/latest) 下载 `StarMic-Server-amd64.tar.gz`。按下文“公开发布和服务更新”核验清单签名和压缩包摘要，再解压到一个空目录。自行构建时，先构建电视 APK，再运行 `./package-nas.sh`。在解包目录执行 `cp .env.example .env`，填写 NAS 的局域网 IPv4 地址 `STARMIC_HOST`，以及部署账号的 `STARMIC_UID`、`STARMIC_GID`（分别用 `id -u`、`id -g` 查询）。需要电视自动发现与免码入房时，再填写受信任的 `STARMIC_LAN_CIDR`，网段必须包含 NAS 地址。不要修改旧服务目录。
2. 本版本验证的 Music Assistant 为 [2.11.2](https://github.com/music-assistant/server/releases/tag/2.11.2)，amd64 官方镜像摘要为 `sha256:71a9acf159c3b5ec6acc1fdc6da1cf3dea8a21e61c53bfb94028cfc03c5a97c4`，镜像配置 ID 为 `sha256:1a73fa63258c38a909658124e655729ed1e37f1e4617fb90bef7d65e24843b52`。在 amd64 NAS 运行 `docker pull ghcr.io/music-assistant/server:2.11.2`，核对镜像后执行 `docker tag ghcr.io/music-assistant/server:2.11.2 starmic-library:2.11.2`。不要直接改为 latest。
3. 在服务用户的私有目录中执行以下命令。管理端口固定绑定 NAS 回环地址，初始化过程中也不对局域网公开。不要挂载原曲库。

部署包中的 `LICENSE` 为星麦的 MIT 许可证，`THIRD_PARTY_NOTICES.txt` 保留服务端第三方组件的声明。电视 APK 的 `assets/LICENSE` 随包分发。

```sh
umask 077
mkdir -m 700 data secrets library sync updates mv
mkdir -m 700 sync/words sync/video
sha256sum -c SHA256SUMS
docker compose -p starmic-online up -d --no-build library
# 待 127.0.0.1:19325/info 就绪
python3 -B setup.py
docker compose -p starmic-online up -d --build starmic playlist-sync word-timing video-session
```

4. 管理后台位于 `/admin/`，首次启动时在 `data/admin-setup-code` 生成八位一次性设置码，输入设置码后创建 8 至 128 个字符的管理密码。原来的 `secrets/admin_password` 文件仍需保留，保持 0600 权限，仅在首次设密时可替代设置码。仅在可信局域网使用，管理页面和点歌页均不应向公网转发。初始化生成独立管理员和普通服务账号，密码在 private/，管理员密码文件位于 private/，管理后台不要求资料库管理员密码。八位电视设备码仅作备用。电视上的 QQ 音乐授权二维码和邀请点歌二维码分别用于不同场景，后者不授予音乐账号管理权限。
5. 星麦容器使用 host 网络发送 UDP 39321 广播，仅包含版本及 9321 端口。服务通过 STARMIC_ADDR 绑定家庭 IP。资料库单独使用网桥，管理入口仍局限于 127.0.0.1:19325。STARMIC_LAN_CIDR 设为受信任的局域网网段时，该网段可直连点歌、控制和注册电视。启用后必须信任整个网段，不要向访客开放。清空 STARMIC_LAN_CIDR 并重建星麦容器可关闭免码和广播，已签发会话仍到期失效。自动发现不跨子网，不扫描其他设备。
6. 星麦电视应用只接收内存中的实时音频。资料库的设置、账号授权状态、媒体元数据和播放队列可在 library/ 留存，临时缓存目录挂在内存中。未实现歌曲离线下载。此局域网版本的电视和遥控 HTTP 流量不加密，不要暴露到公网。
7. 停止这一套独立服务用 `docker compose -p starmic-online stop`，保留数据。旧版未接入资料库，回退旧版会失去真实音频能力。


## 逐字时间服务

0.7.2 的 word-timing 使用现有资料库镜像内的 QQ 音乐 SDK。它只读取当前歌曲的 MID 并查询同步文本，未挂载账号目录、NAS 密码或歌曲文件。进程采用非特权用户，使用临时内存目录，不开放 TCP 端口。星麦通过 Unix 套接字读取时间轴。将后台歌词来源选为“音乐资料库”可停用后续的外部补查。

从 0.7.1 升级时，后台更新只替换服务端程序和网页，不会自动创建辅助容器。请从核验后的同版本部署包复制 word_timing.py，并将包中 compose.yaml 的 word-timing 服务合并到现有部署，保持其余服务及私有配置。使用原部署用户在项目目录执行下面的命令。如果原有 sync/ 已映射至 /sync，主服务无需新增挂载。

```sh
mkdir -p -m 700 sync/words
docker compose -p starmic-online up -d --no-build --no-deps word-timing
```

更新后，服务端根据已有的 STARMIC_SYNC_SOCKET 寻找相邻的 words/timing.sock，也可通过 STARMIC_WORD_SOCKET 指定套接字。辅助服务不可用时仍可播放歌曲。仅启用逐字时间服务时，电视 0.7.1（版本号 10）即可接收时标。

## 歌单同步

0.5 版在星麦专用资料库所在网络命名空间运行独立的 playlist-sync。只挂载同步脚本、初始化时在 private/ 生成的资料库所有者密码（只读），以及仅由当前服务用户使用的 sync/ 目录。它没有监听 TCP 端口。星麦容器只读挂载 sync/，通过 Unix 套接字发送固定的同步指令。网页不能指定账号、任务名或资料库命令。登录资料库后只触发当前唯一 QQ 来源的歌单同步任务，查询状态后在 finally 中结束该次会话。操作最短间隔 30 秒。默认定时任务不变。

已有安装升级时预先在部署目录创建权限为 0700 的 sync/，确认 private/owner-password 是本实例的文件，容器 UID 与目录属主一致。升级命令可用 docker compose -p starmic-online up -d --no-deps playlist-sync starmic。重建 library 时也应一起重建 playlist-sync。没有本人授权使用此同步服务时只运行 starmic 与 library，仍可读取自动同步的列表。

## 从已有版本升级

旧版没有 GitHub 服务端更新器。首次升级应在空闲时备份原部署目录和数据库，将本包解压到独立目录并核对 SHA256SUMS。复用已有的 `data/`、`library/`、`secrets/`、`private/`、`updates/`、`sync/` 和原有 .env 值，新增可读的 `mv/` 目录。使用新版 compose.yaml 和 Dockerfile，确保原有资料库镜像标签已就绪。保留实际的 NAS 地址、UID 和 GID。仅运行 `python3 -B setup.py --admin-only` 创建管理密码，已有密码不覆盖。核实配置后只重建星麦主服务，避免重置音乐账号。

## 公开发布和服务更新

- 发布包位于 [GitHub Releases](https://github.com/Allen-1002/StarMic/releases)。服务端下载 `StarMic-Server-amd64.tar.gz`，安卓电视下载 `StarMic-TV.apk`。公开包不含家庭网络配置、服务密码、账号或私钥。旧 Android 客户端仍可通过 NAS 的原更新入口获取兼容 APK。
- 发布机先构建签名 APK，再运行 `./deploy/make-release.sh`。使用 OpenSSL 3 或更高版本，私钥只在本地 `.local/release-ed25519.pem`，也可指定 STARMIC_RELEASE_KEY。公钥是随源码分发的 deploy/release.pub。发布的 tag 为 v 加 release.json 内的 version，上传 out/public 内的七个文件并设为正式版本。单独发电视包时也递增标签和 versionCode，可用 STARMIC_RELEASE_VERSION 指定新标签对应的版本号，serverVersion 保持原值，STARMIC_MIN_SERVER 指定兼容下限。
- 首次安装应从受信任的独立来源核验公钥。在解包前用 `openssl pkeyutl -verify -rawin -pubin -inkey release.pub -in release.json -sigfile release.sig` 检查签名，再核对清单中的安装包摘要和大小。SHA256SUMS 用于检查传输完整性。
- 后台检查正式版，自动同步兼容的电视包。服务端需管理员明确确认安装。更新启动器使用容器原有的非特权用户，不需要宿主机 SSH 或 Docker 套接字。它仅运行签名清单中指定并校验的服务二进制文件，不会执行下载包中的脚本。更新前备份星麦数据库，健康检查失败恢复旧服务及数据库，保留当前和前两份已安装版本目录。内置版本仍留在容器镜像中。数据库与更新目录需要可写，且 `data/releases` 需允许执行程序。
- 自动更新范围限于当前部署协议支持的 Linux amd64 星麦服务程序、内嵌网页和电视安装包。启动器、Docker 配置、根证书、同步助手和资料库镜像升级需另行部署。不要手工清空 `data/releases`。仅下载未确认的版本不会自动安装。
- 首次设密后设置码自动删除，原始随机密码不再具有登录或改密权限。管理密码通过独立随机盐和 PBKDF2-HMAC-SHA256 校验，保存在星麦 SQLite 数据库中。改密需验证现有密码，其他后台会话会立即失效。后台登录最长 8 小时。使用同一局域网时仍应保护网络与管理密码。若 NAS 无法访问 GitHub，保留现有服务和电视包，稍后重试即可。

## 在线视频会话

首次启用 0.8 需要在已有的星麦项目中增加 video-session 辅助容器。主服务更新器不执行下载的脚本，也不会修改 Docker 配置。先备份部署目录和数据库，在空闲时复制经过核验的 video_session.py，合并新版 compose.yaml 中的 video-session 服务及环境设置，保留原有账号数据、管理设置、卷和 .env。

```sh
mkdir -p -m 700 sync/video
docker compose -p starmic-online up -d --no-build --no-deps video-session
```

主服务默认从原有 STARMIC_SYNC_SOCKET 旁的 video/session.sock 连接，也可用 STARMIC_VIDEO_SOCKET 指定。路径使用相同 UID。助手不暴露网络端口，不挂载账号文件，只有一个 Unix 套接字目录可写。在线画面要求电视 APK 至少为 0.8.0，管理员在控制台查看电视版本与“在线 MV”状态。就绪表示助手在线，不能保证每个视频可播。

如有需要，在“播放设置”关闭在线 MV。旧版电视、未安装助手或网络受限时，原有音频与本地画面仍可用。后台近期活动可区分首帧、来源拒绝、网络或解码失败。

### 更新已有视频助手

0.8.0 已安装视频助手时，修复地址选择只需替换 `video_session.py` 并单独重建 `video-session`。网页后台只更新主服务和兼容的 APK，不会替换宿主机的脚本。电视 0.8.0 无需重装即可使用修复。以下步骤适用于使用默认 Compose 配置、单独维护部署目录的安装。

从 [0.8.1 下载页](https://github.com/Allen-1002/StarMic/releases/tag/v0.8.1) 获取服务端压缩包，按上面的发布说明核验签名和压缩包摘要，再解压到独立目录。在原部署目录执行下列命令，将第一行替换为实际解压路径。已单独更新过相同助手的安装无需重复操作。

```sh
release=/path/to/verified-release
(
  set -eu
  (cd "$release" && sha256sum -c SHA256SUMS)
  test -f video_session.py
  test -d sync/video
  if cmp -s video_session.py "$release/video_session.py"; then
    echo "视频助手已是此版本"
    exit 0
  fi
  backup=$(mktemp -d ./mv-backup.XXXXXX)
  cp -p video_session.py "$backup/"
  cp "$release/video_session.py" "$backup/new.py"
  chmod 644 "$backup/new.py"
  mv "$backup/new.py" video_session.py
  echo "旧助手备份位于 $backup"
  docker compose -p starmic-online up -d --no-deps --no-build --force-recreate video-session
)
```

在后台确认在线 MV 状态恢复，随后可在电视上重试。若启动失败，可从上面输出的备份目录恢复原脚本，再次单独重建该服务。仅更新助手时，原部署包自带的校验清单仍对应旧发布版，新助手应与解压目录中的脚本比对。切换前已经失败的歌曲需要手动重试或关闭后再打开 MV。

## MV 片源

星麦在启动时读取只读挂载的 `mv/index.json`。不使用本地视频时可保留空目录。仅使用本人有权播放的视频，文件使用目录内相对路径。示例采用虚构信息。

```json
{"videos":[
  {"file":"example.mp4","songMid":"001Example1234","quality":"1080p","offsetMs":0},
  {"file":"sample.mp4","title":"示例曲目","artist":"示例歌手","durationMs":180000,"quality":"720p","offsetMs":500}
]}
```

优先使用歌曲 MID。没有 MID 的记录要求显示歌名、歌手一致且时长相差不超过 1 秒。不同清晰度各占一条记录。偏移量以毫秒计，正数让画面提前，负数让画面延迟。建议使用 H.264 MP4。修改目录后在歌房空闲时重启主服务。电视只读取与已点录音匹配的画面。已配置的本地视频优先，音频仍由资料库提供。

## 电视安装包发布

0.6 起，主服务读取镜像自带的 StarMic-TV.json 和 StarMic-TV.apk。0.7 起星麦可将已验证的电视包写入 updates/，目录中有独立发布的签名清单时，按其 SHA-256 查询同目录的不可变文件。版本接口和下载入口都只供配置中的家庭局域网使用。电视端使用本机证书独立验证清单和安装包。禁用对公网的端口转发。

在构建机的仓库根目录用 `cp .env.example .env` 生成私有配置。填写 `STARMIC_HOST`、`STARMIC_SSH_USER` 和 `STARMIC_REMOTE_DIR`（NAS 上星麦部署目录的绝对路径，不含空格），并用已信任的旧 APK 运行 `apksigner verify --print-certs`，将证书 SHA-256 小写十六进制值填入 `STARMIC_CERT_SHA256`。配置使用不带引号的单行 `KEY=value`。脚本通过 SSH 严格核对主机密钥，请先确认本机已信任正确的 NAS 主机。密码、证书私钥及 .env 均不随安装包发布。

如果选择通过 SSH 单独发布，先在 android/AndroidManifest.xml 中增加 versionCode 并更新 versionName，再在本机仓库根目录执行以下命令。

```sh
(cd android && ./build.sh)
./deploy/upload-tv.sh
```

脚本限定在本机已知的签名证书和本套 NAS 上工作。NAS 的 publish_tv.py 拒绝版本倒退、同版本换包和摘要不符的文件，在写入 APK 后原子替换清单。发布完成会从局域网读回清单和 APK 对照，无须重新启动容器。完整升级主服务时也要执行 python3 -B publish_tv.py . 将新安装包发布到 updates/，如果已有更高版本则保留高版本。勿将签名密钥放在服务器上。
