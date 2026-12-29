# 红果 7.5.1.32 APK 对照 MyHongguo SDK 完善度审计

> 审计日期：2026-12-29  
> APK 下载与分析机：Windows 主机 `msi`（`msi.local` / Tailscale `msi.tail554d0a.ts.net`）  
> 对照代码基线：`internal/hg`、`internal/hg/hgsign`、`internal/core/mode_hongguo.go`、`internal/app/hg_*.go`，以及 `go.mod` `replace` 指向的 `github.com/margbug01/openhongguo v0.4.2-0.20261203031615-37a904767800`（下文记作 **OHG**）。

---

## 1. APK 下载与样本核验（已完成，在 MSI 上）

- **下载链路**：红果官网 `https://novelquickapp.com/hongguo`（跳转 `https://hongguoduanju.com/`）页面默认 Android 下载链接 `https://novel8662.ugurl.cn/NukPJ` → `ugapk.com` → 官方分发 CDN `https://lf9-apk.ugapk.cn/...novelread_71853858a_v12267_75132_64c7....apk`（非第三方搬运站）。
- **MSI 本地保存路径**：`F:\Android\apks\hongguo-7.5.1.32\com.phoenix.read-7.5.1.32.apk`
- **包信息**（解析二进制 `AndroidManifest.xml` 得到）：
  - 包名：`com.phoenix.read`
  - `versionName`：**`7.5.1.32`**，`versionCode`：**`75132`**
  - `minSdkVersion`：21，`targetSdkVersion` / `compileSdkVersion`：35
  - 文件大小：`168,401,427` 字节（160.6 MB），含 29 个 DEX（约 12.5 万个类）
  - APK SHA-256：`9b7df600168a108a514795778cca794f94f190f55f17cb704af1ff4e337a4dde`
  - 签名证书：`CN=novel, OU=fq, O=fq, L=sz, ST=gd, C=86`，证书 SHA-256：`1FE01F1425C72DC1CD158E05CB696CB9FC17259A70F9D233FC48E82E6510EC`（番茄/红果官方正式签名证书，`keytool` 验证通过）。
- **MSI 上保留的分析产物**（方便后续继续看）：
  - 解压出的 native 签名库：`F:\Android\apks\hongguo-7.5.1.32\libmetasec_ml.so`（`arm64-v8a`）
  - jadx 1.5.3 工具：`C:\Users\marg0\tools\jadx-1.5.3`（注意 PowerShell 下需 `$env:JAVA_HOME='F:\Android\jdk17'`）
  - 全量反编译 Java 源码（168,828 个 `.java` 文件）：`F:\Android\apks\hongguo-7.5.1.32\jadx-src\sources`
  - 注：未把 APK 拷回 macOS 工作区，也没改动仓库里现有的 YouTube 等在途代码。

---

## 2. 我们 SDK 现状：核心链路实测能跑，但称不上“完善”

### 2.1 架构与已覆盖接口

`internal/hg` 不是纯自研协议栈，而是三层组合：
1. **OHG `sdk.Client`**：负责目录/发现/详情/分集/搜索/榜单/评论读取/弹幕读取/V5 播放等基础接口，默认同名参数写死 `7.3.9.32 (73932)`。
2. **`internal/hg` 自有实现**：账号（历史、追剧书架、预约）、登录（官网扫码 + 桌面 WebView Cookie）、评论/剧评/回复分页、本地四路播放回退与重签（`v5_player`、`v5`、`video_tab`、`legacy`）、CENC 密钥解包（`spade_a`）。
3. **`internal/hg/hgsign`**：纯 Go 的 Gorgon / Helios / Medusa v5 / Gorgon / Argus 551 签名实现（另有评论专用 `fqCommentSignHeaders`）。

我们 SDK 目前实际调用的 API（含经 OHG 间接调用的）约 **44–45 个规范化路径**，覆盖：
- 书城与发现：`bookmall/tab`、`bookmall/cell/change`、`plan/v1/`
- 搜索：`search/tab`、`search/suggest`、`search/cue`
- 详情与分集：`novel/player/video_detail/v1/`、`multi_video_detail/player/v1`、`album_detail/v1/`
- 播放取流：`novel/player/multi_video_model/player/v1`、`multi_video_model/v1`、`video_tab/multi_video_model/v1`、`novel/player/video_model/v1/`（以及响应动态下发的 `fallback_api`）
- 用户资产：`bookshelf/video/info`、`list`、`update`，`read_history/list`、`update`，`read_progress/upload`，`subscribe/list`（上新 tab 5 与我的预约 tab 13）、`uncover_subscribe`、`subscribe/delete`
- 互动读取：`comment/list`、`reply/list`、发弹幕（`comment/add` 带 `comment_type=20`）、演员/账号资料（`profile/get`、`user/profile/:id`）

### 2.2 真实接口健康度（`go run ./cmd/hgdiag` 实测）

本次在本机运行 `cmd/hgdiag` 直连红果线上环境，结果 **Overall: PASS**：

| 检查项 | 实测结果 |
|---|---|
| R2 签名热配置 | OK，`rev=2`，routes=`v5_player,v5,video_tab,legacy`，`flags=0000`、`status=369`、版本 `7.4.3.32/74332` |
| 目录与选集控制组 | OK：`Discover("推荐")=8` 条，`ListEpisodes` 正常返回 1000 集剧 |
| 本地四路播放 | 全部 HTTP 200 且非空：`v5_player` 24.6KB、`v5` 24.6KB、`video_tab` 22.2KB、`legacy` 24.7KB；每路 5 条流、`keyOK=yes` |
| 最终解析与密钥 | `Resolve` OK，5 条流，`spade_a` 解出 32 hex 字符内容密钥 |
| CDN 拉流 | HTTP 206 正常（`Content-Type: video/mp4`） |

**结论**：匿名找剧 → 详情/选集 → 取流 → 解出 CENC 密钥 → 拉 CDN 流的主链路**当前可用**。不完善之处主要在**签名完整度与版本一致性、部分高价值官方接口未接、Core/移动端层能力落后于桌面端、社交写互动缺失**这几块。

---

## 3. 对照 7.5.1.32 APK 的具体差距

我们在 MSI 上用 Python 并行扫描了全部 166,712 个反编译 `.java` 文件，提取出 **985 个 `@RpcOperation` / `$METHOD` RPC 端点**和 **68 个 Retrofit 端点**（官方大量使用 `@RpcOperation("$GET ...")` + `@RpcParams(true)` + `@RpcSerializer(SerializeType.JSON)`，路径形如 `v:version` 由运行时替换）。

### 3.1 签名与身份层（能用但偏脆，风控升级时最容易出问题）

1. **版本号四套并存，落后官方多个小版本**：
   - 账号与目录 SDK：`7.3.9.32 / 73932`（`internal/hg/account.go:25-26`、`OHG/internal/protocol/app.go:7-8`），OHG 播放 V5 也是 `7.4.3.32`。
   - 本地四路播放与 R2 热配置：`7.4.3.32 / 74332`（`playback_config.go:44-45`）。
   - 评论读取外层 query/UA：`7.3.5.32 / 73532`（`comments.go:358-366`）。
   - 官方 APK 当前版本：`7.5.1.32 / 75132`（小米商店同日公开版还是 `7.4.9.32`，官网直链已发到 `7.5.1.32`）。
   - 注意：版本号不是越新越好，**播放线路对版本/签名组合敏感**（当前 `7.4.3.32` 实测稳定），升级版本常量必须逐路回归验证。

2. **评论读取签名器存在跨层身份矛盾**：
   - `internal/hg/comments.go:915-918`：Argus 内部 bean 写死 `aid="3019"`、版本 `6.8.1.32`、SDK 串 `v04.07.01-ml-android`、license `1611921764`；而外层 HTTP query 却是 `aid=8662`、`version_name=7.3.5.32`。
   - 发 POST 评论列表时 `X-SS-STUB` 为空字符串（`comments.go:805`），且不携带 `x-medusa`、`x-helios`。
   - 目前走 `api5-normal-sinfonlineb.fqnovel.com` 还放行，但这是典型的指纹不自洽，服务端一旦收紧评论网关就会挂。

3. **纯 Go Medusa 签名版本落后两代，且只有部分变体**：
   - 我们 `hgsign` 的 Medusa 是 `v04.10.03-ml-android`、环境版本 `v04.10.03.04-bugfix`（`medusa_v5.go`）。
   - 7.5.1.32 包内 `libmetasec_ml.so` 二进制字符串实测为 `v04.10.05-ml-android`、`v04.10.05.05-bugfix-ml-android`（**这个 `.so` 与抖音 41.7.0 的 `libmetasec_ml.so` SHA-256 完全相同**：`14D1872EAC39105DE09EA0AADBB52B5C65766790DF8F866EB73CD0FE33668E33`）。
   - 普通 `SignGET/SignPOST` 发出的 `x-argus`、`x-ladon` 是 4 字节时间戳桩（`hgsign/request.go:79-80`）。我们用 MSI 上 unidbg 加载 native `.so` 实测发现：**native 库本身在这套 v04.10.05 下发出的 `X-Argus`/`X-Ladon` 也是 4 字节**，真正的差异在于 native 还会发 **`X-Perseus`（约 492B）** 和完整的 **`X-Medusa`（约 320B）**——我们纯 Go 实现**完全不发 `X-Perseus`**。
   - Medusa v5 field 13 有 16 个摘要变体，`hgsign` 只实现了变体 5 和 12（`f13_v5.go`），靠递增 `_rticket` 重掷哈希：普通请求最多步进 256ms，**若 256 次都不中，代码不报错，会拿零值 `medusaIn` 继续封装**（`request.go:50-65`）；`SignPlaybackV5` 步进 1024ms，失败报 `playback V5 signing branch unavailable`。
   - Medusa 环境字段大量为确定性伪随机或 `!notset!` 占位，缺两个设备 token 及环境字段 2/3/5/13/16/17/22/23（`medusa_device.go`）。

4. **设备档案与 Token 丢弃**：
   - 注册响应里的 `device_token` 被显式丢弃（`OHG/sdk/client.go:374` 置空、`register.go:194` 注释），后续请求也不带 `device_token`/`klink_egdi`；整个红果链路不生成、不携带 `msToken`。
   - 本地播放四路**强制去掉 Cookie、`x-tt-token`、`Authorization`**（`playback_fallback.go:597-599`），所以即使用户已登录，本地取流仍按纯匿名风控判定（容易撞匿名限流/空 200，再靠重注册设备和 R2 热配置恢复）。

5. **远端签名服务接入面太窄，且抖音 signer 不能直接通用**：
   - `cfg.SignerURL` 只配在 `remoteSDK` 上，只在**本地四路播放全失败后的最后兜底** `resolveRemotePlayback` 才调用（`client.go:956-981`）。目录主客户端 `c.sdk`、账号接口、评论接口、本地四路播放都不用远端 signer。
   - 实测 MSI 上已在跑的抖音 unidbg signer（`127.0.0.1:19831`，以抖音 `aid=1128` + 抖音 license 初始化）签红果请求：`hot-search/v1` 返回 `code=0`，但 `search/tab` 和 `multi_video_model/player/v1` 均返回 **HTTP 200 空 body**。说明不能直接把抖音配置 signer 套在红果上。
   - 若走 native signer 路线，应该用红果自己的参数初始化：`libmetasec_ml.so` + `appId="8662"` + 红果 `MSConfig` license（在 `com\dragon\read\app\launch\task\n3.java` 中构造：`new MSConfig.Builder(AppProperty.getAppIdString(), "10CS/42gNkYsyh4LRwuHcdVaVjG2i5BUsDfHUqCVBaxa/Bx60+...", a())`）。好在这个 native `.so` 和抖音 41.7.0 是同一个二进制，现有 `opendy/signer` 的 unidbg 加载框架理论上可复用（需改 `Metasec.java` 里写死的 `PACKAGE = "com.ss.android.ugc.aweme"`、版本和 license config，并做实测验证）。

---

### 3.2 对 MyHongguo 有直接价值的接口缺口（附实测结果）

以下接口都在 7.5.1.32 APK 中存在，但我们的 SDK 未接入。前 4 组已用我们项目自己的 `hgsign.SignGET` 在真实红果服务器上测试（全新匿名注册设备，无登录态）：

| 能力 | 官方 7.5.1.32 端点 | 官方请求参数（从 APK Request POJO 提取） | 用我们现有 `hgsign` 实测结果 | 能补我们什么短板 |
|---|---|---|---|---|
| **官方相关/推荐剧** | `GET /reading/bookapi/video_tab/video_recommend_book/v1/` | `video_series_id`、`vs_id_type` | **通**：HTTP 200，`code=0`，约 66KB，`data.book_info` 直接返回 **10 部剧**（传 `video_series_id=<sid>&vs_id_type=1`） | 目前漫剧推荐只能拿 `plan`（上游常回真人剧 `show_type=401`）+ 本地搜索凑；同原著归并靠标题清洗启发式（`related.go`）。这个接口值得优先接入 |
| **演员/明星专用资料与作品** | `GET /reading/user/celebrity/homepage/v1/` | `encrypted_celebrity_id` | 端点存在，参数为 `encrypted_celebrity_id`（未单独试调用） | 替代通用 `profile/get` 拿演员主页 |
| | `GET /reading/user/celebrity/works/v1/` | `encrypted_celebrity_ids`（支持多个）、`offset`、`count`、`req_scene` | 同上 | 批量拉一个或多个演员的作品列表 |
| | `GET /reading/user/celebrity/list/v1/` | `list_type`、`series_id`、`comic_celebrity_id`、`gender`、`gender_type`、`offset`、`count` | **通**：HTTP 200，`code=0`，约 352KB，`data.celebrity_map_list` 按首字母分组，每项含 `celebrity_id`、`encrypted_celebrity_id`（`#c8662_...`）、昵称、头像、简介 | 提供 `encrypted_celebrity_id` 来源；传对应 `list_type` + `series_id` 可拿剧集卡司表。现在桌面端拿不到演员 `userID` 时退化成按演员名字搜作品，容易混同名 |
| **演员/用户搜索** | `GET /reading/bookapi/search/user-info/v1/`、`GET /reading/user/search/v1/` | 前者：`query/offset/passback/search_source/user_is_login/count`；后者在 `UserApiService` | 未单独实测 | 直接搜人，比搜剧卡片准确 |
| **云端关注演员/创作者** | `POST /reading/ugc/general/follow/v1/`（另有 `multi_follow`、`follow/get_user_relation`） | `relative_id`、`relative_type`、`action_type`、`user_id`、`is_cancelled`、`follow_source`、`relative_id_list` | 未实测（写接口需登录） | 现在桌面演员页没有关注按钮；出品方“关注”只写本地 `hongguo-producers.json`，不同步云端 |

> 补充说明：
> - 还测了 `GET /reading/bookapi/detail/related_book/v1/?book_id=<series_id>`：返回 `code=0`，但 `data` 只有 52 字节（近空）——它参数名是 `book_id`，可能面向小说原著关联或特定场景，不如 `video_recommend_book` 直接有效。
> - 还测了 `GET /reading/bookapi/search/hot-search/v1/`（参数 `limit/from/bookstore_tab_type`）：匿名返回 `code=0 SUCCESS`（约 906B）。我们现在热搜是借 `plan/v1/`（`from=search_input_page`）拿的，可评估换成或补上这个专用热搜接口（另有 `hot-tag/v1`）。

#### 播放与详情接口变体（可扩充回退链 / 场景参数）

| 端点 | 请求模型 / 关键参数 | 现状与实测 |
|---|---|---|
| `GET /reading/bookapi/video_tab/video_model/v1/` | `video_id`、`video_id_type` 等（单剧模型） | SDK 目前只接了 `video_tab/multi_video_model/v1/`，没接 `video_tab/video_model`；用 `hgsign.SignGET` 实测返回 HTTP 200 `code=0`（6750B）。正式纳入回退链时建议用播放专用 `SignPlaybackV5` 再压测 |
| `GET /reading/bookapi/video_tab/video_detail/v1/`、`GET /reading/bookapi/video_tab/multi_video_detail/v1/` | `video_tab` 场景下的详情 GET 变体 | APK 中存在，SDK 未接 |
| `POST /reading/distribution/video_model_lite/v1/` | `MGetVideoModelLiteRequest`：`video_ids`、`audio_ids`、`channel` | **轻量批量取流模型**接口，静态发现未实测，适合作为低负载探测/兜底候选 |
| `POST /novel/player/multi_video_detail/dynamic_data/v1/`、`POST /novel/player/multi_video_detail/v1/` | `series_id`、`mixed_series_id_map`、`biz_param`、`content_type`、`dr_scene` | 批量详情的其他场景变体（SDK 只接了 `:dr_scene = player`） |
| **`dr_scene` 取值** | 从 APK 代码扫到的 `dr_scene` 赋值有 **`player`、`mixed_detail`、`preload`** 三种 | 我们 `playback_fallback.go:504` **写死 `"dr_scene": "player"`**！`preload`（预加载场景）和 `mixed_detail`（详情页混排场景）完全没用上——预取相邻集和详情页批量预解析时，用对应官方场景参数可能更贴近官方行为、减少风控（需实测验证） |
| 详情页补充字段 | `GET /reading/bookapi/detail/rank/v1/`（详情页榜单排名标签）、`GET /reading/bookapi/book_extra/v1/`、`GET /reading/bookapi/multi-detail/v1/` | SDK 均未接，属于锦上添花 |

#### 搜索能力与过滤（`search` 缺口）

1. **固定综合 tab，没用 SDK 已有的 tab**：
   - `internal/hg/client.go:492-497` 调 `Search` 时 `Tab` 恒为空 → 固定 `tab_type="11"`（综合）。
   - OHG 已支持但 `internal/hg` 没暴露的搜索 tab：剧集 `29`、视频 `30`、讨论 `31`、小说 `1`、用户 `27`、听书 `2`（`OHG/internal/protocol/app.go:70-75`），以及只看未看过滤 `SearchFilterUnwatched`（`search_range_unread`）。
   - `core` 更只写死 `hg.SearchAll`（`mode_hongguo.go:1496-1502`），没实现 `SearchFiltered` / `SearchMulti`，HTTP `/api/v1/search` 的过滤参数对红果无效。
2. **翻页与热搜的官方接口**：
   - 官方翻页用 `GET /reading/bookapi/search/cell/change/v1/`（`GetSearchCellChangeRequest`：`cell_id`、`change_type`、`options_through_info`、`selected_idx`、`session_id`、`next_offset`、`cache_page_key`、`last_book_id`、`last_search_page_query`、`last_consume_interval` 等），而不是一直对 `tab` 接口递增 `offset`。
   - 官方新版搜索页是 `GET /reading/bookapi/search/page/v1/`（`GetSearchPageRequest` 字段包含 `count`、`passback`、`only_feed`、`only_large_card`、`is_first_enter_search`、`search_id` 等）。实测 `search/page/v1/` 和 `search/tab/v` 用我们 `hgsign` 都能返回 `code=0`（约 54KB / 88KB）。
   - **实测要点：搜索接口对 query 参数顺序严格敏感**（`OHG` 注释 `Order is part of the signature`），一旦把有序 pairs 用无序 map 重排编码，立即返回 HTTP 200 空 body。新接入搜索接口时必须沿用 `OHG` 的有序 `DeviceQueryPairs` 前缀。
   - 我们搜索经常“请求 20/40 条只拿到 5 条剧”，一个原因是客户端把综合结果里的讨论帖、用户卡、小说卡等全部丢弃，只保留剧集卡和合集卡（`client.go` 搜索解析逻辑）。若开放独立剧集 tab `29`（或在综合 tab 下用 `only_feed` 参数）可缓解。

#### 评论、剧评、弹幕的写互动（我们只做了只读 + 发弹幕）

官方 7.5.1.32 `CommentApiService` 与 UGC 接口具备完整写能力：

| 功能 | 官方端点 | 官方 POJO 关键字段 | 我们的状态 |
|---|---|---|---|
| 发普通剧集评论 | `POST /novel/commentapi/comment/add/v1/` | `AddCommentRequest`：`text`、`rich_text`、`image_data`（图片评论）、`comment_type`、`group_type`、`data_type`、`commit_source` | 该接口我们**只用来发弹幕**（`comment_type=20`），没有普通评论发布入口；core `PostComment` 返回“该平台暂不支持发表评论” |
| 回复评论 | `POST /novel/commentapi/reply/add/v1/` | `AddReplyRequest`：`reply_to_comment_id`、`reply_to_userid`、`reply_to_replyid`、`parent_reply_id`、`group_id`、`text` | 只读 `reply/list`，不能回复 |
| 评论点赞 / 操作 | `POST /novel/commentapi/comment/do_action/v1/` | `DoActionRequest`：`object_id`、`object_type`、`action_type`、`action_category`、`comment_id` | `LikeComment` 返回“不支持” |
| 删评论 / 举报 / 改评论 | `comment/del/v1/`、`comment/report/v1/`、`comment/update/v1/` | `DelCommentRequest`：`comment_id/service_id/data_type/aid` | 均未实现（自己的评论删不了） |
| 评论表情面板 | `GET /reading/ugc/comment/emoticon/v1/` | — | 未接（只映射了内置抖音表情） |
| 发剧评打分 | `POST /reading/ugc/novel_comment/add/v1/` | `CreateNovelCommentRequest`：**`score`**、`text`、`group_id`、`book_id`、`comment_type` | 只读剧评和均分，不能打分写剧评 |
| 剧评点赞 / 删剧评 / 剧评回复 | `/reading/ugc/novel_comment/digg`、`/del`、`/reading/ugc/reply/add` | `DiggRequest`：`comment_id`、`book_id`、`target_type`、`digg_type`、`service_id` | 只展示 `digg_count`，不能点赞 |

- 弹幕细节：我们 `SendDanmaku`（仅桌面接入，core 无路由）固定白色 `#FFFFFF`、滚动类型 `danmaku_type=1`（代码注释写了 2 顶部、3 底部但未开放），无客户端频率限制（仅单飞标志）。APK 中也没有找到单独的弹幕点赞/置顶接口字面量（弹幕点赞可能复用 `do_action`）。
- **上游限制而非 SDK 缺陷**：匿名设备拉弹幕只能拿到精选子集（实测 8093 条里只能翻到 35–297 条），这是服务端按设备下发的，官方客户端同样受限，不能算作 SDK 解析不完善。

#### 追剧书架、历史进度、预约提醒细节

- **云收藏 `book_type` 写死 2**：`internal/hg/account.go:645` `SetCloudFavorite` 请求体里 `"book_type": 2`，即便对 PUGC 单视频（1001）、合集（1003）操作也传 2；而历史进度上报是按 `BookTypeForContent` 映射 2/3/4 的（`types.go:53-64`）。混合内容类型下云追剧可能归错书架类型，建议改为按内容类型映射。
- **缺追剧分组/收藏夹与置顶**：官方有 `/reading/distribution/bookshelf_folder/list`、`detail`、`create_with_books`、`update`、`item/update` 以及 `bookshelf/topping`（置顶）。我们没有收藏夹/分组/置顶概念，core `Interact` 除 `collect`/`follow` 外一律报 `ErrUnsupported("红果只支持追剧")`（`mode_hongguo.go:1942-1951`），连剧集 `like` 都不支持。
- **历史进度同步方式偏重**：我们读云端历史是用 `read_history/list` 对 `book_type` 2/3/4 各最多翻 2000 条（`cloud_history.go:53-82`）。官方另有 `POST /reading/bookapi/read_progress/get/v:version/`（`GetReadProgressRequest`：`book_types`、`limit`、`last_min_read_timestamp_ms_list`——**支持按上次同步水位增量拉取**）、`read_progress/recent`、`read_progress/sync`、`read_progress/item/sync`（`SyncItemReadProgressRequest`：`book_id/book_type/items`）以及 `GET /reading/user/browsing_history/tab`。`read_progress/get` 的增量水位机制可大幅减少轮询量（未实测，静态确认字段）。
- **预约提醒开关与 Core 缺口**：官方有 `POST /reading/user/remind/op/v:version/`（`OpUserRemindRequest`：`remind_item_type`、`remind_item_list`、`op_type`）。我们 core 只有查预约/删预约/同步，**没有创建预约接口**；core 的预约 tab 强制要求登录（`mode_hongguo.go:577`），桌面才有匿名本地预约和上线通知。

#### 榜单、分类、同 IP 与多季边界（已有部分缓解，仍有结构性边界）

- **演员榜在 Core 被丢弃**：`mode_hongguo.go:442-445` 直接跳过 `SeriesID == ""` 的条目，所以演员榜（`ranklist_celebrity`）在 core Feed 里一行都不剩（桌面端正常展示演员榜）。
- **多季接口缺真分页游标**：OHG `ListEpisodes` 遇到非空 `opts.Cursor` 直接报 `"episode pagination is not verified"`，首页 `HasMore` 恒为 false（`OHG/sdk/series.go:88-101`）。我们 `client.go` 虽写了 `maxEpisodePages=30` 循环，实际只发一次 `video_detail`；超长剧若官方单页截断，没有后备分页接口（可考虑 `video_tab/multi_video_detail` 或 `directory/all_items` 验证）。
- **季数集数口径偏差**：上游 `EpisodeCount` 偶尔比真实集数多 1–3 集（如 92 vs 91），`ListedAt` 只对本机拉过详情的剧纠偏；纯云端同步下来未打开的剧仍显示差一集没看完。
- **上新类型判定在客户端本地做**：上游 `subscribe/list`（tab 5）不支持按类型过滤，我们只能靠 `content_type`（且非 1004 一律归真人剧，`1002` 虚拍短剧在部分显示文案里也归漫剧，`mode_hongguo.go:1066`）。
- **`SameIP` 未按注释过滤 book_type**：`same_ip.go:18-47` 合并了 `byApp["8662"]` 下所有 book_type 的 ID，而不仅是注释说的 203/205；无 `RelatedNovel` 且核心剧名不同的同源改编剧仍无法自动归并（`PROGRESS.md:1887`）。
- **登录/多账号差异**：core `Auth` 只声明 `CanQR`（`mode_hongguo.go:2255`），不支持导入 Cookie / 手机号（`ImportAuth` 501）、不支持多账号切换；扫码遇到 `QRRefreshed` 被当成过期处理；官网触发 `captcha` 验证时扫码直接报错。另外 `Logout` 只删本地会话文件，不调用官方登出接口。

### 3.3 Core（Web / TV / 移动端 HTTP 层）落后于桌面端的具体项

这些都属于 `internal/core/mode_hongguo.go` 适配层不完善，而非官方接口做不到：

| 项目 | 桌面端 | Core / 移动端 |
|---|---|---|
| 上新日历 | 有（`NewReleases`） | `Channels()` 只列 7 个频道，无「上新」（`:215-242`） |
| 搜索过滤 | 真人剧/漫剧/AI剧/影视剧过滤 | 写死 `SearchAll`，无 `SearchFiltered` |
| 演员榜 | 展示并可进演员页 | 过滤掉 `SeriesID==""` 条目（`:442`） |
| 演员关注 / 出品方云端关注 | 演员页无关注按钮；出品方仅本地关注 | 出品方仅本机 `hongguo-producers.json`，不同步云端 |
| 详情缓存刷新 | — | `getSeries`/`listEpisodes` 缓存命中即返回，忽略 `DetailQuery.Refresh`（`:1137-1162`） |
| 片头片尾跳过记忆 | — | 未实现 `skipSetter`，接口报“这个平台不能设置片头片尾” |
| 进度条缩略图预览 | 已用 `big_thumbs`（`pb.Frames`）实现悬停预览 | 未实现 `seekPreviewer`，未在 `PlaySession` 设 `SeekPreviewEndpoint`（`:1602-1611`）——数据已解析只是没接出来 |
| 发弹幕 | 支持 | `hgAccount` 接口无 `SendDanmaku`，无 HTTP 路由 |
| 发评论/回复/点赞 | 均不支持 | 均不支持（`ErrUnsupported`） |
| 登录方式 | 扫码 + 官网 WebView（手机号/海外区号/滑块） | 仅扫码；不支持多账号 |

### 3.4 端侧解码与下载边界（上游/系统能力约束）

- **CENC 只支持 `cenc`（AES-128-CTR）**，不支持 `cbcs`（`internal/media/cenc.go:987-990` 直接报 `unsupported protection scheme`）。目前实测片源全是 `cenc` 没问题，若未来红果切 `cbcs` 片源需补解密方案。
- **ByteVC2（VVC/H.266）无软解**：靠 `device_level=0/use_os_player=true` 编码协商 + `fallback_api` 改 `codec_type=3` 尝试拿 HEVC；仍拿不到时桌面只能跳外部播放器，core 返回 501。`PROGRESS.md` 记录红果目前片源几乎全是 HEVC（连低档位都声明 Level 6.2，代码已做 Level 降级改写 `hevc_level.go`），ByteVC2 占比不高。
- **下载无断点续传**：桌面 `.part` 每次 `os.Create` 从头写（`hg_download.go:837-897`），core 启动时清理全部未完成 `.part` 目录（`downloads.go:79-90`）；同名不同剧可能共用剧名目录（多季已分子目录，同名不同剧未加 ID 后缀）。
- **HEIC 封面**：桌面 macOS ImageIO / Windows 纯 Go `h265/heic` 解码，core 图片代理按 `Accept` 协商转 JPEG，这块已比较完善。

### 3.5 官方 APK 有、但属于产品范围刻意不做的（不应算 SDK 不完善）

- **小说正文阅读、听书 TTS、静态漫画阅读、IM 私聊/群聊、社区论坛发帖、商城/带货、抖音支付收银台/绑卡/提现、VIP 会员购买、金币签到任务体系**（APK 里约一半以上的 `$POST`/`$GET` 端点属于这些域：`/reading/reader/*`、`/reading/ugc/im/*`、`/gateway-bytepay/*`、`/luckycat/novel/v1/task/*`、`/reading/user/vip/*` 等）。
- 我们项目定位清晰：小说与听书联动到 **MyFanqie**，静态漫画有独立的 `mode_comic`，短剧模式不碰 IM/支付/钱包是合理取舍。
- **广告解锁剧集**属于可讨论的边界：官方有 `POST /reading/bookapi/item/content/unlock/v1/`（`BookItemContentUnlockRequest`：`book_id`、`item_id`、`unlock_mode`、`chapter_num`、`source`、`video_source`、`from_item_id`）和配套广告权益接口（`/reading/commerceapi/...`）。但激励解锁依赖真实广告观看回执，单独调 `unlock` 接口不能跳过鉴权；我们也明确承诺不绕过付费/鉴权。除非大量目标剧集被 `4001` 鉴权码挡住，否则不必优先做。

---

## 4. 建议的补齐优先级路线图

### P0：已实测匿名可通、改动小、收益直接
1. **接入官方相关推荐 `GET /reading/bookapi/video_tab/video_recommend_book/v1/`**：参数 `video_series_id` + `vs_id_type`。优先用于漫剧详情相关漫剧推荐和剧集页相关推荐，替代目前 `plan` + 名称搜索拼凑（本次实测单剧返回 10 条 `book_info`）。
2. **接入演员专用链**：先用 `celebrity/list`（确定单剧卡司对应的 `list_type` 参数值）或 `search/user-info` 拿到 `encrypted_celebrity_id` / `userID`，再接 `celebrity/homepage` 与 `celebrity/works`（支持 `encrypted_celebrity_ids` 批量）替换演员姓名搜索兜底；桌面演员页补「关注」按钮，云端走 `POST /reading/ugc/general/follow`。
3. **修 Core 层明显落差**（不依赖上游新接口）：
   - 演员榜不再过滤 `SeriesID == ""`；
   - `Detail` 支持 `DetailQuery.Refresh` 绕过缓存；
   - `PlaySession` 接上已解析好的 `pb.Frames`（实现 `SeekPreviewEndpoint` / `seekPreviewer`）；
   - `Channels()` 补「上新」、`Search` 实现 `SearchFiltered` 并暴露剧集独立 tab `29` 与 `SearchFilterUnwatched`；
   - 修复 `SetCloudFavorite` `book_type` 按 `BookTypeForContent` 映射。

### P1：体验对齐与回退链加固（需登录态或专项压测）
4. **播放回退与场景参数**：把 `video_tab/video_model`、`video_tab/multi_video_detail` 纳入回退链；测试 `dr_scene="preload"`（批量预取相邻集时）和 `dr_scene="mixed_detail"`（详情页预解析时）对比 `"player"` 的命中率与风控率；静态验证 `/reading/distribution/video_model_lite/v1/` 是否适合做快速取流兜底。
5. **评论写互动闭环**：接入普通评论发布（复用 `/novel/commentapi/comment/add/v1/` 但按普通评论的 `comment_type/group_type`）、回复（`reply/add`）、评论点赞（`do_action`）、剧评打分（`novel_comment/add` 带 `score`）与点赞（`novel_comment/digg`），并在 core 实现 `PostComment`/`LikeComment` 与弹幕发送路由。上线前必须用登录会话实测这些 POST 是否强制要求完整 Medusa/`X-Perseus`/`msToken`。
6. **历史增量同步**：验证 `POST /reading/bookapi/read_progress/get` 的 `last_min_read_timestamp_ms_list` 水位增量拉取，替代全量 2000 条分页轮询。

### P2：签名与身份层根治（决定抗风控上限）
7. **消除评论签名器指纹矛盾**：统一外层与 Argus 内层的 `aid`（8662）、版本号、metasec 版本串，补正确的 `X-SS-STUB`（body MD5）。
8. **补齐纯 Go 签名短板或接入红果 native signer**：
   - 短期纯 Go：补齐 Medusa field 13 其余 14 个变体（杜绝 `_rticket` 盲扫 256 次失败后用零值封包的隐患）、补 `X-Perseus`、保留注册返回的 `device_token`。
   - 中长期 native：复用 `opendy/signer` 的 unidbg 框架（`Metasec.java`），单独起一个**红果专用 signer**（加载刚提取的 `libmetasec_ml.so`——与抖音同二进制，`appId="8662"`，license 用红果 `MSConfig` 的那串 `10CS/42g...`，`PACKAGE` 改为 `com.phoenix.read`、版本 `7.5.1.32`）。验证通过后，把 `remoteSigner` 不只用于最后兜底，而是作为可选的全局签名后端覆盖目录/账号/本地四路播放。
9. **版本号收敛**：账号/目录 `7.3.9.32`、评论 `7.3.5.32`、播放 `7.4.3.32` 四套并存，建议在专项压测后收敛到一套稳定版本（如 `7.4.5.32` 或 `7.5.1.32`，但必须实测 `video_model` 对 `version_name`/`x-medusa` 组合的接受度，播放热配置保留回滚能力）。

---

## 附：本次审计验证方法摘要

1. **APK 获取**：MSI 上用 Python `urllib` 跟随官网短链 302 重定向链至 `lf9-apk.ugapk.cn` 官方 CDN 下载，校验 `Content-Length`、SHA-256、`keytool -printcert -jarfile`。
2. **Manifest 与权限**：自写 AXML chunk 解析读取 `versionName=7.5.1.32`、`versionCode=75132`、`minSdk=21`、`targetSdk=35`。
3. **静态接口提取**：jadx 1.5.3（`-j 12 --no-res`）反编译 29 个 DEX，再用 Python 多线程正则扫描全部 `.java` 提取 `@RpcOperation("$METHOD path")` 和 Retrofit `@GET/@POST` 端点，并解析 `@SerialName` / `@SerializedName` 得到各 Request POJO 字段。
4. **线上动态验证**：
   - 在 macOS 用仓库自带 `cmd/hgdiag`（`-direct=true`）验证现有 SDK 四路播放 + 解密密钥 + CDN 206 全通；
   - 用临时 Go 程序（`defer os.RemoveAll` 临时目录注册全新匿名设备，不触碰用户真实 `hongguo-device.json`）调用 `internal/hg/hgsign` 签名请求官方新端点验证可用性；
   - 在 MSI 调用本地 `127.0.0.1:19831` unidbg native signer 对比 native 头（确认 `X-Perseus` 存在、`X-Argus/Ladon` 为 4 字节）及抖音配置 signer 对红果接口的局限。

---

## 5. 三批实施落地与验证结果（2026-12-29 已完成）

> 未做任何 git commit/push；未改动仓库中外部并行会话在途的 YouTube / 抖音 / CCTV 改动。

### 第一批（已完成）

1. **官方相关推荐 `RecommendSeries` 并接入 `SeriesRecommend`**
   - 新增 `(*Client).RecommendSeries(ctx, seriesID, vsIDType int) ([]Series, error)`（`internal/hg/recommend_official.go`），请求 `GET /reading/bookapi/video_tab/video_recommend_book/v1/`，过滤自身/重复 ID，并分块补齐详情元数据。
   - `Client.SeriesRecommend`（`client.go`）改为优先调用它，失败或为空时完整回退原 `plan` 逻辑；桌面与 Core 的详情相关推荐自动受益。
   - **线上验证**：返回 10 条；抽样前 3 个 ID 调 `GetSeries` 全部 `err=<nil>` 且标题一致（确认为可播剧集 `series_id`，非小说 `book_id`）。
2. **演员专用链**
   - 新增 `SeriesCast(ctx, seriesID, offset, count int) ([]Person, error)`、`CelebrityHomepage(ctx, userID string) (Person, error)`、`CelebrityWorks(ctx, userID, cursor string) (Page[Series], error)`（`internal/hg/celebrity.go`），`Person` 新增可选 `EncryptedID` 字段，`Client` 内部缓存 `user_id ↔ celebrity_id/encrypted_id` 别名映射。
   - **线上验证**：真人剧 `SeriesCast` 返回真实演员（含演员简介），用 `p.UserID` 调 `CelebrityHomepage` 成功、`CelebrityWorks` 返回 20 部作品（服务端对 `offset` 忽略的行为已在内部通过扩大 `count` + 本地切片规避）。
   - **边界说明**：漫剧 `list_type=3`（MainCreators）返回的可能是「角色卡」（`comic_celebrity_id`、`actor_id` 为 null、角色人设简介），不是演员本人，拿角色卡去调 `homepage` 会报 `100103 PARAM_INVALID`（已写入方法注释）。
3. **`SetCloudFavorite` `book_type` 修复**
   - `account.go` 按 `Client.contentType` 缓存 + `BookTypeForContent` 映射（普通剧集/漫剧集仍为 `BookTypeSeries=2`，PUGC 为 `BookTypeSingle=4`，合集为 `BookTypeAlbum=3`），`AccountService` 在 `auth.go` 保存 `client` 回指并对 `nil` 安全回退 2。
4. **Core 层对齐（`internal/core/mode_hongguo.go` 等）**
   - 演员榜不再丢弃：演员行输出标准用户卡（`Extra["kind"]="user"`），支持 `Detail` 演员主页、`author:<key>` 作品 Feed，并在底层拒绝 `actor:` ID 进入播放。
   - `DetailQuery.Refresh` 真正绕过并写回缓存。
   - `PlaySession` 设置 `SeekPreviewEndpoint` 并实现 `SeekPreview`（LRU 缓存 + 图片代理，帧来自 `pb.Frames`）。
   - `Channels()` 新增「上新」频道（`new_releases`），支持日期 `Filters`、分页与待上线 `reservationOnly` 标记。
   - 实现 `SearchFiltered`：支持类型过滤、剧集独立 tab `29`、`unwatched`（带本地历史兜底），底层走 `SearchWithOptions`。线上实测 `tab="29"` 单次返回 **20 部**剧集（突破综合 tab 截断），分页游标正常。

### 第二批（已完成）

1. **播放回退加固与 native signer 本地层（`playback_*.go`）**
   - 新增第五路内部本地线路 `video_tab_single`（`GET /reading/bookapi/video_tab/video_model/v1/`，`SignPlaybackV5` 签名），仅在主四路及编码协商失败后尝试，不进 R2 `Routes`，不污染原错误分类。线上 `SignPlaybackV5` 实测 24/24（100%）`code=0`、`keyOK`、CDN Range 206。
   - 新增 `playback_native_signer.go`：当 `SignerURL != ""` 时，在纯 Go 本地四路之后、`remoteSDK` 之前增加一轮 native-signed 本地尝试，透传 `X-Perseus` 等全部 native 头，同时发送 `X-Signer-Token` 与 `Authorization: Bearer` 两种 token 头；严格签「最终 URL + 最终 wire 字节」（gzip body 不二次改动），带 3s/8s 预算与纯 Go 预算预留。
   - **`dr_scene` A/B 结论**：干净低负载复测中 `player` 与 `preload` 批量预取均为 60/60 `modelsOK`、100% `keyOK`，无差异；`mixed_detail` 主要是详情接口场景。默认保留 `"player"`，`PlaybackConfig` 新增向后兼容可选字段 `dr_scene` 供远端签名配置覆盖。
   - **`video_model_lite` 结论**：实测 12 次均返回 `code=101000`，APK 中它服务 BGM/特效而非正片，未接入（正确排除）。
2. **评论/剧评写互动（`account_write.go`，精确枚举取自 7.5.1.32 APK 源码）**
   - `PostEpisodeComment`（`group_type=30`、`data_type=4`、`comment_type=0`、`commit_source=3`）、`ReplyEpisodeComment`（`reply/add`，`commit_source=9`）、`LikeCommentByID`（`do_action`，`action_type=8/9`、`object_type=2`）、`PostSeriesReview`（`novel_comment/add`，`score` 1–10）、`LikeSeriesReview`（`novel_comment/digg`，`target_type=1`、`digg_type=1/3`）。
   - Core 侧实现通用 `PostComment` / `LikeComment` 以及专属路由：
     - `POST /api/v1/hongguo/reviews`（剧评打分）、`POST /api/v1/hongguo/reviews/like`（剧评点赞）
     - `POST /api/v1/hongguo/danmaku`（发弹幕）、`POST /api/v1/hongguo/reservations`（创建预约）
   - 写接口未登录统一 `401 need_login`，参数错误 `400`，测试 mock 未扩展时 `501 unsupported`。**所有写单测均为本地 mock，未向线上发送任何真实评论/点赞/弹幕。**
3. **历史进度读取（`cloud_progress.go`）**
   - 线上探针证实 `POST /read_progress/get` 传 `book_types` 会报 `100103 PARAM_INVALID`；改用线上 `code=0` 通过的 **`GET /reading/bookapi/read_progress/list/v1/`**（`book_types` 与 `last_min_read_timestamp_ms_list` 逗号分隔字符串），实现 `CloudReadProgress`（支持 `data`/`video_data` 解析去重）。未改动默认 `CloudHistory` 主路径以免引入回归。

### 第三批（已完成可落地部分，诚实边界见下）

1. **评论签名器身份与 `X-SS-STUB` 修复（`comments.go`）**
   - 改为真实 body MD5 `X-SS-STUB`、Gorgon/Argus 绑定 body MD5，内外 `aid` 与 `version_name` 统一为 query 中的 `8662`/`7.3.5.32`，Ladon 同步传入 `aid`。
   - 线上对比发现：只加 `X-SS-STUB` 而不同步 Gorgon/Argus body 哈希、或把 `v04.07.01` 密码套到 `v04.10.03` 串会被服务端以 `code=110001` 拒绝；当前合入的完整一致组合在仓库自带 `HG_LIVE_COMMENTS=1 TestLiveHongguoComments` 下实测通过（本集评论、楼中楼回复、剧评列表全部正常读取）。
2. **`hgsign` 零值 Medusa 隐患消除（`hgsign/request.go` 等）**
   - 新增 `signRequestStrict` / `SignGETE` / `SignPOSTE`，每个时间窗搜索步数提高到 1024，失败自动步进 `nowMillis + 2048ms`（同步重算 `ts`/`_rticket`）重试最多 32 个窗口，**任何情况下不再拿零值 `medusaIn` 封包**（极端失败返回 nil headers / error）。正常命中的签名输出与原来逐字节一致。`doc.go` 注释已修正与实际一致。
3. **红果专用 native signer（`opendy/signer` + MSI 实测 + 文档）**
   - Java `Metasec`/`SignerServer` 支持 `SIGNER_PACKAGE`、`SIGNER_VERSION_NAME`、`SIGNER_UPDATE_VERSION_CODE`、`SIGNER_NATIVE_CONFIG_JSON`、`SIGNER_NATIVE_CONFIG_PATH` 环境变量覆盖，**默认抖音 41.7.0 行为不变**（已在隔离端口 19833 用默认环境变量实测回归通过）。
   - 在 MSI 隔离编译到 `hg-signer-classes`，用红果 `libmetasec_ml.so` + `appId="8662"` + 红果 license + `channel="update_64"` 的 17 元素 config 启动在 `19832` 端口实测通过 `OP_INIT` 与 `/ready`：
     - **GET 接口有效**：签名 `search/tab/v`（带 `X-Perseus` 约 456B 和 native 316B `X-Medusa`）返回 `code=0`（~71KB 搜索结果）；`video_tab/multi_video_model/v1/` GET 返回 `code=0` 且流 Range 206。
     - **局限（重要）**：播放 V5 POST（`multi_video_model/...`）服务端只认纯 Go `SignPlaybackV5` 的 1104 字符 playback V5 `x-medusa`，native `OP_SIGN` 的 316 字符标准 Medusa 在 V5 POST 上全部被空 200 丢弃（纯 Go 基线在该 path `player/v1` 也曾空 200，而 `multi_video_model/v1/` 纯 Go 正常）。因此 native signer 适合作为 GET 类接口或本地播放 native 兜底层（其中 `video_tab` GET 可用），播放 POST 主力仍需纯 Go playback V5 签名。
   - MSI 一键启动脚本与配置已留在 `F:\Android\apks\hongguo-7.5.1.32\start-hg-signer.ps1`、`native-config.hongguo.json`（不随进程常驻，用户需要时运行脚本即可；测试进程均已关闭，抖音 `19831` 未受影响）。详细使用文档见 [hongguo-native-signer.md](hongguo-native-signer.md)。
4. **版本号收敛结论（实测后保守保留）**
   - 播放 `7.4.3.32` / `7.4.5.32` / `7.5.1.32` 三组在干净轮转压测下全部 5/5 成功、`keyOK`、Range 206（证实此前偶发空 200 是设备级短时突发限流而非新版本被拒），保留稳定基线 `7.4.3.32` 不动。
   - 目录/账号保持 `7.3.9.32`（与 OHG 内部 `protocol.VersionName` 一致），评论内外已统一为 `7.3.5.32` 自洽，避免为了追新破坏当前可用的签名组合。

### 明确未做/遗留边界（如实说明）

- **纯 Go Medusa field 13 剩余 14 个变体与纯 Go `X-Perseus` 未强行实现**：它们位于 native metasec 的加密 VM 字节码中，凭空写伪算法只会被服务端拒绝；已通过 native signer 提供真实 `X-Perseus`，并把纯 Go 端「极端不命中发零值 medusa」的隐患彻底消除。
- **`device_token` 仍由外部依赖 OHG 丢弃**：OHG 在 module cache 中的 `ParseRegister` 主动置空，未通过篡改 module cache 或改 `go.mod` 到本地路径的方式绕过；当前实测不依赖它也能通过。
- **验证汇总**：
  - `go test -short ./internal/hg ./internal/hg/hgsign ./internal/core ./internal/hub ./internal/companion` 全部 PASS；
  - 新增测试 `-race` PASS；`GOOS=windows GOARCH=amd64 go vet` 在 `hg`、`hgsign`、`core` 全部 PASS；
  - `repo_invariants_test.go` 单独执行全部 PASS；
  - 线上只读验证：`TestLiveHongguoComments`（`HG_LIVE_COMMENTS=1`）通过、`CloudReadProgress` 线上返回成功、演员链与推荐链 smoke 通过。
  - `internal/app` 编译验证受**外部并行会话**在 `internal/app/app.go:7427` 引用 `c.DebugBeatAndQR`（`internal/dy` 尚未定义该方法的未提交在途改动）阻塞；报错中没有任何 `internal/hg` 相关符号，说明本次对 `internal/hg` 的全部公开 API 变更向后兼容桌面端。
