# 星麦局域网部署

本目录的初始化脚本只用于**全新、独立**的 Music Assistant 实例。已有资料库请使用有权使用的服务用户，直接配置只读令牌文件和设备码，不运行初始化脚本。

1. 构建电视 APK 后运行 `./package-nas.sh`，解压到一个空目录。在解包目录执行 `cp .env.example .env`，填写 NAS 的局域网 IPv4 地址 `STARMIC_HOST`，以及部署账号的 `STARMIC_UID`、`STARMIC_GID`（分别用 `id -u`、`id -g` 查询）。需要电视自动发现与免码入房时，再填写受信任的 `STARMIC_LAN_CIDR`，网段必须包含 NAS 地址。不要修改旧服务目录。
2. 本版本验证的 Music Assistant 为 [2.11.2](https://github.com/music-assistant/server/releases/tag/2.11.2)，amd64 官方镜像摘要为 `sha256:71a9acf159c3b5ec6acc1fdc6da1cf3dea8a21e61c53bfb94028cfc03c5a97c4`，镜像配置 ID 为 `sha256:1a73fa63258c38a909658124e655729ed1e37f1e4617fb90bef7d65e24843b52`。经校验后在本机标记为 `starmic-library:2.11.2`。不要直接改为 latest。
3. 在服务用户的私有目录中执行以下命令。管理端口固定绑定 NAS 回环地址，初始化过程中也不对局域网公开。不要挂载原曲库。

```sh
umask 077
mkdir -m 700 data secrets library sync updates
sha256sum -c SHA256SUMS
docker compose -p starmic-online up -d --no-build library
# 待 127.0.0.1:19325/info 就绪
python3 -B setup.py
docker compose -p starmic-online up -d --build starmic playlist-sync
```

4. 初始化生成独立管理员和普通服务账号，密码在 private/，星麦进程仅挂载 secrets/。八位电视设备码仅作备用。电视上的 QQ 音乐授权二维码和邀请点歌二维码分别用于不同场景，后者不授予音乐账号管理权限。
5. 星麦容器使用 host 网络发送 UDP 39321 广播，仅包含版本及 9321 端口。服务通过 STARMIC_ADDR 绑定家庭 IP。资料库单独使用网桥，管理入口仍局限于 127.0.0.1:19325。STARMIC_LAN_CIDR 设为受信任的局域网网段时，该网段可直连点歌、控制和注册电视。启用后必须信任整个网段，不要向访客开放。清空 STARMIC_LAN_CIDR 并重建星麦容器可关闭免码和广播，已签发会话仍到期失效。自动发现不跨子网，不扫描其他设备。
6. 星麦电视应用只接收内存中的实时音频。资料库的设置、账号授权状态、媒体元数据和播放队列可在 library/ 留存，临时缓存目录挂在内存中。未实现歌曲离线下载。此局域网版本的电视和遥控 HTTP 流量不加密，不要暴露到公网。
7. 停止这一套独立服务用 `docker compose -p starmic-online stop`，保留数据。旧版未接入资料库，回退旧版会失去真实音频能力。


## 歌单同步

0.5 版在星麦专用资料库所在网络命名空间运行独立的 playlist-sync。只挂载同步脚本、初始化时在 private/ 生成的资料库所有者密码（只读），以及仅由当前服务用户使用的 sync/ 目录。它没有监听 TCP 端口。星麦容器只读挂载 sync/，通过 Unix 套接字发送固定的同步指令。网页不能指定账号、任务名或资料库命令。登录资料库后只触发当前唯一 QQ 来源的歌单同步任务，查询状态后在 finally 中结束该次会话。操作最短间隔 30 秒。默认定时任务不变。

已有安装升级时预先在部署目录创建权限为 0700 的 sync/，确认 private/owner-password 是本实例的文件，容器 UID 与目录属主一致。升级命令可用 docker compose -p starmic-online up -d --no-deps playlist-sync starmic。重建 library 时也应一起重建 playlist-sync。没有本人授权使用此同步服务时只运行 starmic 与 library，仍可读取自动同步的列表。

## 电视安装包发布

0.6 起，主服务读取镜像自带的 StarMic-TV.json 和 StarMic-TV.apk。绑定的 updates/ 目录只读，目录中有独立发布的签名清单时，按其 SHA-256 查询同目录的不可变文件。版本接口和下载入口都只供配置中的家庭局域网使用。电视端使用本机证书独立验证清单和安装包。禁用对公网的端口转发。

在构建机的仓库根目录用 `cp .env.example .env` 生成私有配置。填写 `STARMIC_HOST`、`STARMIC_SSH_USER` 和 `STARMIC_REMOTE_DIR`（NAS 上星麦部署目录的绝对路径，不含空格），并用已信任的旧 APK 运行 `apksigner verify --print-certs`，将证书 SHA-256 小写十六进制值填入 `STARMIC_CERT_SHA256`。配置使用不带引号的单行 `KEY=value`。脚本通过 SSH 严格核对主机密钥，请先确认本机已信任正确的 NAS 主机。密码、证书私钥及 .env 均不随安装包发布。

单独发布时先在 android/AndroidManifest.xml 中增加 versionCode 并更新 versionName，再在本机仓库根目录执行以下命令。

```sh
(cd android && ./build.sh)
./deploy/upload-tv.sh
```

脚本限定在本机已知的签名证书和本套 NAS 上工作。NAS 的 publish_tv.py 拒绝版本倒退、同版本换包和摘要不符的文件，在写入 APK 后原子替换清单。发布完成会从局域网读回清单和 APK 对照，无须重新启动容器。完整升级主服务时也要执行 python3 -B publish_tv.py . 将新安装包发布到 updates/，如果已有更高版本则保留高版本。勿将签名密钥放在服务器上。
