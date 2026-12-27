# 星麦如何连接 QQ 音乐

## 采用的路径

星麦的音频播放由用户授权的自托管 Music Assistant（MA）实例提供。它不是腾讯官方授权声明。选择这一方案的理由是可以保留手机和电脑点歌、电视独立应用内输出，而且无需在星麦中处理平台账号密码、解析媒体地址或复刻私有客户端。

[Music Assistant 中文文档](https://www.music-assistant.io/music-providers/qqmusic-zh/)列出 QQ 音乐 App 扫码、资料库和云端检索、会员权益及歌词等能力，注明提供方使用网页登录态，受平台变更和地域网络影响。请本人判断是否授权该第三方服务。能生成二维码不等于已通过账号、整曲或音质验证。

- 家庭网段直连的电视可发起资料库连接，外部网段保留设备码验证。星麦使用普通用户权限调用 MA 的[设置流程](https://github.com/music-assistant/server/blob/2.11.2/music_assistant/controllers/config/flows.py)。授权图像只允许发起流程的已绑定电视读取。拒绝或超时会结束流程。
- 手机和电脑可在家庭网段自动加入，或使用限时歌房二维码、六位码加入。浏览器不能请求授权图片、登录会话或音频字节。NAS 仅受理由当前房间检索返回的曲目标识，不能将外部 URL 当成歌曲提交。原始播放内容和歌词不写入星麦数据库。
- [资料库控制 API](https://www.music-assistant.io/api/)负责队列与状态。[Sendspin](https://www.music-assistant.io/player-support/sendspin/)使用单独的本机资料库用户令牌，在隔离容器网络内向星麦注册软件输出。已测试 MA 2.11.2 默认支持的 v1 传输，协议更新后需要重新验证。星麦到电视是家庭局域网 HTTP 连接。两段均未做端到端加密。
- 歌词优先采用当前录音附带的时间轴，缺失时按下方配置查询备用来源。伴奏需实际查找或在播放中启用消人声。此版本未接入自动伴奏识别或音轨分离。可在资料库内选择有权播放的伴奏录音，实际是否具备由个人账号和曲目决定。

## 其他路径的核查

[腾讯大屏接入指南](https://y.qq.com/music_developer/#/docs/tv#/demo)说明了合作方身份、设备端扫码和歌词组件。[通用 OpenAPI](https://y.qq.com/music_developer/#/docs/openapi#/overview)写明申请主体限制。[应用互联](https://y.qq.com/music_developer/#/docs/qplayaidl#/guide)同样需要分配的应用标识。公开文档中用于申请的项目信息包含公司名称、软件包名、图标。若未来使用官方组件，需要重新核对应用资格和真实回调。个人搜索 Key 不能替代整曲权限。

[腾讯 TV 外部拉起接口](https://y.qq.com/music_developer/#/docs/tv#/external)会把播放交给另一个应用。官网电视安装包 9.0.0.39 的公开清单有外部拉起入口，也有用于查询其他应用的 queries 声明。查询声明不能当成经过授权的可嵌入播放服务。星麦没有采用外跳路径。

## 真实账号验收

请在本人的电视上完成扫码，再尝试两首有实际播放权限的歌曲。核对曲目版本、音频持续时间、时间轴、暂停与续播、手动切歌及自然接歌。若仅试听、无歌词、权限失效或平台限制，请按实际结果判断，不应将其认作整曲成功。星麦的校准音测试不包含用户账号、受保护音乐或真实扬声器。


## 退出音乐账号

星麦通过 Music Assistant 的普通用户接口查询当前实例。仅在找到唯一 QQ 音乐来源时执行 [移除当前来源配置](https://github.com/music-assistant/server/blob/2.11.2/music_assistant/controllers/config/providers.py#L512-L547)，不会向 QQ 云端提交账号注销操作。该操作断开所有歌房共用的资料库连接，资料库会清理此来源的本地索引。若存在多个 QQ 音乐实例，星麦不会猜测应该移除哪一个。授权由 [资料库的设置流程](https://github.com/music-assistant/server/blob/2.11.2/music_assistant/providers/qqmusic/setup_flow.py) 保存，授权时长取决于平台实际状态。

## 0.4 原唱与伴奏的处理

[腾讯云 Android K 歌方案](https://www.tencentcloud.com/zh/document/product/1228/59948)对成对的原唱与伴奏采用同步播放后调节各自音量，双轨曲目可以选择轨道。星麦目前连接的 [Music Assistant 2.11.2 QQ 音乐组件](https://github.com/music-assistant/server/blob/2.11.2/music_assistant/providers/qqmusic/__init__.py)未对外提供可直接切换的配套伴奏轨。仅凭歌名、歌手或时长相近无法确认两条录音对齐。

- 原唱切换为消人声时，星麦在已有实时音频上比较立体声中间与侧面能量，按频段衰减居中并且左右接近的部分，优先保护低频和高频。1024 采样点分析窗带来约 21–23 毫秒处理延时，调度时已预留。音量和模式切换带短渐变。中置乐器、单声道、现场和混响较多的歌曲效果有差异。
- 独立伴奏走已有授权资料库搜索，只改变查询条件，保留现有播放与队列。版本与授权由用户按实际结果选择。未接入平台的原生双轨切换，也不会通过外部网站补齐音源。
- [Music Assistant 队列接口](https://github.com/music-assistant/server/blob/2.11.2/music_assistant/controllers/player_queues/controller.py#L1295-L1319)默认上一首受当前播放时长影响。星麦按队列索引选择前一项，重唱则指定当前条目从零播放，进度跳转以秒为单位。


## 0.5 歌单与歌词

[QQ 音乐组件](https://github.com/music-assistant/server/blob/2.11.2/music_assistant/providers/qqmusic/__init__.py#L543-L578)同步账号创建与收藏的歌单，目录按唯一实例过滤。星麦每次打开歌单页读取当前目录，列表刷新按钮只请求这个来源的歌单同步。资料库[默认每 12 小时执行](https://github.com/music-assistant/server/blob/2.11.2/music_assistant/models/music_provider.py#L1595-L1602)。详情刷新使用[曲目接口的 force_refresh 参数](https://github.com/music-assistant/server/blob/2.11.2/music_assistant/controllers/music/media/playlists.py#L249-L309)。仍可能受来源缓存、账号权限或网络影响。

原组件优先给出普通 LRC。0.7.2 支持在已有逐行时间时继续用同一录音的 MID 查询逐字时间。播放开始时先显示可用的逐行歌词，补查成功后再更新当前条目。超时、没有字级时间或换歌时不强行分配每个字的时长。

逐字辅助服务使用资料库自带的 QQ 音乐 SDK 的 get_lyric 接口请求 QRC 时标。只接受经资料库确认的本曲标识，不以相似歌名替换字级时钟。服务端保留原始停顿和延音，把无时长的连写字符附在相邻时间片段上。旧版电视若缺少字级时标会自行按字数估算，因此服务端将只有行时间的整行作为单一瞬时高亮片段发送。显示偏移仅在输出快照时应用一次。


## 歌词来源

`STARMIC_LYRICS` 仅影响当前正在播放的 QQ 音乐曲目。音频、权限与队列始终由资料库负责。网页不能指定歌词请求地址。

| 配置值 | 查找顺序 |
| --- | --- |
| `library` | 当前队列条目及资料库的曲目详情 |
| `qqmusic`（默认） | 资料库 → QQ 音乐歌曲 MID → QQ 音乐歌名与歌手检索 |
| `qqmusic+lrclib` | 上述来源均未找到后，再查询 LRCLIB |

同一首歌曲可能有资料库地址和平台地址，二者可通过 QQ 音乐歌曲 MID 对应。备用渠道参考桌面歌词项目的同步文本查找方式，支持 JSON、JSONP、Base64 和 LRC 时间标签。搜索时要求歌名、歌手及版本标识相符，时长差不超过 4 秒。缺少时长时不猜测其他录音。即便满足这些条件，不同发行版也可能出现偏移。

备用请求按需发送给 QQ 音乐，使用歌曲 MID 或歌名、歌手。开启 LRCLIB 后，第三方还可能收到专辑名和时长。查询独立于资料库授权客户端，不发送登录凭据，不接受重定向，不落盘保存歌词。切歌取消旧请求。QQ 备用接口未提供稳定性保证，查询失败不阻塞播放。

## 长暂停

Music Assistant 2.11.2 会在暂停超时后停止流，队列仍可保留当前条目。星麦按条目数和结束标志判断是否唱完，按当前条目编号与位置恢复，避免误将新点歌曲替换为首曲。主动清空、自然唱完和退出账号仍会清除相应的待唱状态。


## MV 接入边界

[Music Assistant 2.11.2 QQ 音乐组件](https://github.com/music-assistant/server/blob/2.11.2/music_assistant/providers/qqmusic/__init__.py#L731-L734)的播放接口只接受音轨。腾讯在[腾讯连连设备 SDK](https://cloud.tencent.com/document/product/1081/67456)中另有 MV 搜索和详情能力，星麦当前没有这套设备授权。

MV 分类只请求名称、歌手、标识、时长等检索信息。配置目录密钥时使用对应目录接口，否则尝试匿名元数据查询，可能受平台变化影响。搜索结果不会自动获得播放权限。可播放画面来自管理员提供的授权 MP4，终端不接收外部播放地址，视频与已有音轨基于同一时间轴同步。
