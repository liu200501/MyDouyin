# 红果专用 native signer（`libmetasec_ml.so` + unidbg）使用与实测说明

本文说明如何把仓库内 `opendy/signer`（Java + unidbg 加载 `libmetasec_ml.so` 的签名 HTTP 服务）配置成**红果（`com.phoenix.read`）专用 native signer**，以及在本仓库 Windows 主机（`msi`）上的真实线上实测结论。

## 1. 红果与抖音 `libmetasec_ml.so` 的关系

- 红果 `7.5.1.32`（`com.phoenix.read-7.5.1.32.apk`）的 `lib/arm64-v8a/libmetasec_ml.so` 与抖音 `41.7.0`（`com.ss.android.ugc.aweme_41.7.0.apk`）的同名库**逐字节完全相同**：
  - SHA-256：`14d1872eac39105de09ea0aadbb52b5c65766790df8f866eb73cd0fe33668e33`
  - 大小：`3,661,928` 字节
- 库内 Metasec 版本字符串为 `v04.10.05-ml-android` / `v04.10.05.05-bugfix-ml-android`，native config 元素 4 的 SDK 版本串与抖音一致为 `"v04.10.05.05-bugfix"`。
- **结论**：native `.so` 二进制本身是同一个；区分抖音还是红果，完全由 **`OP_INIT` 传入的 native config JSON（aid、license、channel 等）** 与 **Java 层模拟的包名 / versionName / updateVersionCode** 决定。

### 1.1 如何从红果 APK 提取 `.so`

在 macOS / Linux / PowerShell 下用任意 zip 工具解压即可（文件在 APK 内的 `lib/arm64-v8a/libmetasec_ml.so`）：

```bash
python3 - <<'PY'
import zipfile, hashlib
apk = "com.phoenix.read-7.5.1.32.apk"
out = "libmetasec_ml.so"
with zipfile.ZipFile(apk) as z, open(out, "wb") as f:
    f.write(z.read("lib/arm64-v8a/libmetasec_ml.so"))
b = open(out, "rb").read()
print(len(b), hashlib.sha256(b).hexdigest())
PY
```

在 `msi` 上该库已提取至 `F:\Android\apks\hongguo-7.5.1.32\libmetasec_ml.so`。

## 2. 红果 native init config JSON 的构造来源与格式

### 2.1 Java 层来源（红果 APK jadx 源码）

红果 Metasec 启动任务在 `com\dragon\read\app\launch\task\n3.java`：

```java
MSConfig.Builder builder = new MSConfig.Builder(
    AppProperty.getAppIdString(),
    "10CS/42gNkYsyh4LRwuHcdVaVjG2i5BUsDfHUqCVBaxa/...", // 完整 license，304 字符
    a());                                                // 隐私已确认且非青少年/基本模式时为 99999（未确认时 5，青少年 290）
builder.setClientType(0);
builder.setChannel(SingleAppContext.inst(App.context()).getChannel());
...
MSManagerUtils.init(context, builder.build());
```

- `AppProperty.getAppIdString()` = `"8662"`。
- `MSConfig.Builder` 继承 `ms.bd.c.e3` / `ms.bd.c.g3`。真正传给 native `OP_INIT`（`w3.a(67108865, 0, 0L, nativeValue, null)`，见 `ms.bd.c.u3.c()` 第 110-112 行）的字符串由 `g3.toNativeValue()` 用 `org.json.JSONArray` 生成——注意它是 **17 个元素**（索引 0..16，不是 18 个）：

| 索引 | 字段 | 红果取值 | 说明 |
| --- | --- | --- | --- |
| 0 | `mAppID` | `"8662"` | aid |
| 1 | `mSubAppID` | `""` | 默认空 |
| 2 | `mSDKID` | `""` | 默认空 |
| 3 | `mLicensetStr` | `"10CS/42g..."` | 红果 license（见下） |
| 4 | SDK 版本 | `"v04.10.05.05-bugfix"` | 源码由 `w3.a(16777217, ..., "519a5f", byte[]{...})` 解密得到；同一 `.so` 与抖音同值 |
| 5 | `mChannel` | `"update_64"` | `assets/ss.properties` 的 `meta_umeng_channel = update_64`（`assets/custom_build.properties` 亦为 `umeng_channels = update_64`），官网直装包渠道 |
| 6 | `mDeviceID` | `""` | 初始化时留空，签名前由 `OP_SET_DEVICE_ID` 写入 |
| 7 | `mBDDeviceID` | `""` | 默认空 |
| 8 | `mInstallID` | `""` | 签名前由 `OP_SET_INSTALL_ID` 写入 |
| 9 | `mSessionID` | `""` | 默认空 |
| 10 | `mClientType` | `"0"` | `n3` 显式 `builder.setClientType(0)` |
| 11 | `mOVRegionType` | `"-1"` | 默认值 `-1` |
| 12 | `mCollectMode` | `"99999"` | `a()` 在隐私确认后的普通模式返回 `99999`（也可测 `5`，`OP_INIT` 均成功且搜索均 `code=0`） |
| 13 | `mFetchedDid` | `""` | `n3` 用 `setFetchedDidInterface` 回调而非 `setFetchedDid`，字段默认空 |
| 14 | `mOrigin` | `"0"` | 字段默认 `0`（`setFetchedDid` 才会置 1） |
| 15 | `mCustomInfo` | `[]` | 空 map 拍平的 `[k,v,...]` |
| 16 | `mAdvanceInfo` | `[]` | 空 map 拍平的 `[k,v,...]`（抖音此处是 `["tk_key","douyin"]`；红果 `n3` 未调用 `addAdvanceInfo`，实测填 `[]` 或抖音值均不影响 `OP_INIT` 与搜索签名） |

红果 304 字符 license（完整值，位于 `n3.java` 第 79 行）：

```
10CS/42gNkYsyh4LRwuHcdVaVjG2i5BUsDfHUqCVBaxa/Bx60+MQutso9T7Ps/7BndgAAaVpcAAujIDjnIJHII740GgosokBd09F6HCAKmqaazJTJ2rc04TNl663tZDc6cEiCsesc73XvCq/XcM0s5BbW8VhXBjzutaaL+a9WT3a5mtor2CRVX3DT5KKaSSVqNXsH9JW+LnbyzIZeLlzHvvhhigsIgRC0K4ANnZAR49HZswPeF73VDxugL2v8aWxtx2jAA0wuFsx6fN5oMDk5aG0RMVzgu0RIyoMGQaF3LK7ezON
```

前缀 `10CS/42gNkYsyh4LRwuHcdVaVjG2i5BUsDfHUqCVBaxa/`，长度 `304`。在 MSI 上自行从 jadx 源码精确提取的方式：

```python
import re
p = r"F:\Android\apks\hongguo-7.5.1.32\jadx-src\sources\com\dragon\read\app\launch\task\n3.java"
m = re.search(r'new MSConfig\.Builder\([^,]+,\s*"([^"]+)"', open(p, encoding="utf-8").read())
print(m.group(1), len(m.group(1)))  # 长度 304
```

### 2.2 落盘的 config JSON 内容

`F:\Android\apks\hongguo-7.5.1.32\native-config.hongguo.json`（单行紧凑 JSON，共 17 个元素）：

```json
["8662","","","10CS/42gNkYsyh4LRwuHcdVaVjG2i5BUsDfHUqCVBaxa/Bx60+MQutso9T7Ps/7BndgAAaVpcAAujIDjnIJHII740GgosokBd09F6HCAKmqaazJTJ2rc04TNl663tZDc6cEiCsesc73XvCq/XcM0s5BbW8VhXBjzutaaL+a9WT3a5mtor2CRVX3DT5KKaSSVqNXsH9JW+LnbyzIZeLlzHvvhhigsIgRC0K4ANnZAR49HZswPeF73VDxugL2v8aWxtx2jAA0wuFsx6fN5oMDk5aG0RMVzgu0RIyoMGQaF3LK7ezON","v04.10.05.05-bugfix","update_64","","","","","0","-1","99999","","0",[],[]]
```

## 3. Java signer 支持的环境变量与默认兼容性

`Metasec` / `SignerServer` 新增全部走环境变量覆盖，**缺省值与抖音 41.7.0 原逻辑 100% 一致**：

| 环境变量 | 默认值 | 作用 |
| --- | --- | --- |
| `SIGNER_SO_PATH` | `lib/arm64-v8a/libmetasec_ml.so` | native `.so` 路径（原有） |
| `SIGNER_HOST` | `127.0.0.1` | 监听地址（原有） |
| `SIGNER_PORT` | `19831` | 监听端口（原有；红果专用建议 `19832`，避开抖音 `19831`） |
| `SIGNER_TOKEN` | `""` | 非空时校验请求头 `Authorization: Bearer <token>`；非回环地址必须设置（原有） |
| `SIGNER_PACKAGE` | `com.ss.android.ugc.aweme` | 包名：回调 `0x10002`、`getPackageName()`、`MetasecEmulator` 进程名、`/data/app/<pkg>/base.apk`、`/data/user/0/<pkg>/files/.msdata` 全部随之改变 |
| `SIGNER_VERSION_NAME` | `41.7.0` | 回调 `0x10001` 返回的 versionName |
| `SIGNER_UPDATE_VERSION_CODE` | `41070100` | 回调 `0x10008` 返回的 updateVersionCode（红果 `7.5.1.32` 对应 manifest meta-data `UPDATE_VERSION_CODE=75132`，填 `75132`） |
| `SIGNER_NATIVE_CONFIG_JSON` | `""` | 直接传完整 native config JSON 字符串（**优先级最高**） |
| `SIGNER_NATIVE_CONFIG_PATH` | `""` | native config JSON 文件路径（优先级次于 `JSON`、高于 classpath） |
| `SIGNER_TRACE` / `SIGNER_TRACE_JNI` | 空 | 非空时输出 native 回调 / JNI 调试日志（原有） |

- native config 优先级：`SIGNER_NATIVE_CONFIG_JSON` > `SIGNER_NATIVE_CONFIG_PATH` > classpath `/native-config.json`。显式设置了文件路径但读不到文件时进程直接报错退出，不会静默回退抖音配置。
- 其他抖音字符串排查：
  - `tk_key`、`channel` 均不在 Java 代码中，而是在 native config 数组元素 16（advanceInfo）与元素 5（channel）里，用上面的 config 环境变量即可覆盖。
  - `MetasecEmulator` 本身只接收构造函数传入的 `processName`（现在传入 `SIGNER_PACKAGE`），无其他写死的抖音包名；硬件环境模拟为 Xiaomi 14（`23127PN0CC`，Android 14 / SDK 34，`http.agent` 同机型），与红果测试设备 query 一致。
  - 回调 `0x1000000e` 返回 `Long(2)`、路径 `base.apk` / `.msdata` 均已随 `SIGNER_PACKAGE` 联动。

### 3.1 `device_id` / `iid` 如何进入 native

`Metasec.sign(url, body)` 每次签名前都会调用 `syncIdentity(url)`：从 URL query 中解析 `device_id` 和 `iid`，若与当前缓存值不同，则对 native handle 调用 `OP_SET_DEVICE_ID`（`0x2000002`，对应 `r3.setDeviceID` 的 `33554434`）和 `OP_SET_INSTALL_ID`（`0x2000003`，`33554435`）——与真实 APK `ms.bd.c.r3.setDeviceID/setInstallID` 的字节码完全一致。因此 **URL query 里携带的 `device_id`/`iid` 会被 native 直接采用**（前提是它们非空且变化时调用一次；空值不会触发覆盖）。

`OP_SIGN`（`0x2000006` = `33554438`）对应 `r3.getFeatureHash(String url, byte[] body)`：
- 签名对象是传入的完整 URL 字符串和 `body` 字节（实测传入空 body 与传入 gzip body，返回的 `X-Medusa` 和 `X-Gorgon` 都不同，说明 body 参与哈希）。**发送给红果服务器的 URL 必须与发给 `/feature-hash` 的 `url` 完全一致（不要二次 URL 编码或改 ts），POST 的 body 也必须是同一字节序列**。
- 对红果参数返回 7 个头：`X-Argus`、`X-Gorgon`、`X-Helios`、`X-Khronos`、`X-Ladon`、`X-Medusa`、`X-Perseus`。
  - `X-Argus`（8 字符 base64）与 `X-Ladon`（8 字符 base64）在该 native 模式下是 4 字节桩；
  - `X-Medusa` 是 316 字符的 native v04.10 Medusa（区别于纯 Go `hgsign` 的 1104 字符 playback V5 Medusa）；
  - `X-Perseus` 存在，base64 长度约 448–464；
  - `X-Khronos` 由 native 取当前秒级时间，与 URL 里预先写好的 `ts` 可能相差 1–2 秒（实测 query `ts=1798540963`、native `X-Khronos=1798540965`），线上服务器照样返回 `code=0`，**不需要为了对齐 `ts` 重新签名**（对齐测试 `B4` 也返回 `code=0`）。

## 4. 编译与启动方式

### 4.1 编译（Windows `msi` 示例，隔离目录不污染抖音 signer）

抖音 signer 正在 `F:\Android\apks\opendy-signer\classes` 运行（监听 `127.0.0.1:19831`），**不要覆盖该目录的 class，也不要动 `19831` 进程**。把改好的 3 个 `.java` 编译到独立目录：

```powershell
$out = "F:\Android\apks\hongguo-7.5.1.32\hg-signer-classes"
New-Item -ItemType Directory -Force -Path $out | Out-Null
$jars = "F:\Android\apks\opendy-signer\build\install\opendy-signer\lib\*"
& "F:\Android\jdk17\bin\javac.exe" -encoding UTF-8 -cp $jars -d $out `
  opendy\signer\src\main\java\com\opendy\signer\Metasec.java `
  opendy\signer\src\main\java\com\opendy\signer\MetasecEmulator.java `
  opendy\signer\src\main\java\com\opendy\signer\SignerServer.java
# 把抖音默认 config 放到隔离 classpath 根目录，便于不带覆盖变量时回归抖音默认行为
Copy-Item opendy\signer\src\main\resources\native-config.json "$out\native-config.json" -Force
```

### 4.2 启动红果专用 signer

MSI 上已留好一键脚本 `F:\Android\apks\hongguo-7.5.1.32\start-hg-signer.ps1`（前台运行，`Ctrl+C` 或关窗即停止）：

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File F:\Android\apks\hongguo-7.5.1.32\start-hg-signer.ps1
```

手工等价 PowerShell：

```powershell
$env:SIGNER_HOST = "127.0.0.1"
$env:SIGNER_PORT = "19832"
$env:SIGNER_SO_PATH = "F:\Android\apks\hongguo-7.5.1.32\libmetasec_ml.so"
$env:SIGNER_PACKAGE = "com.phoenix.read"
$env:SIGNER_VERSION_NAME = "7.5.1.32"
$env:SIGNER_UPDATE_VERSION_CODE = "75132"
$env:SIGNER_NATIVE_CONFIG_PATH = "F:\Android\apks\hongguo-7.5.1.32\native-config.hongguo.json"
$env:SIGNER_TOKEN = ""   # 仅监听本机回环时可留空
$cp = "F:\Android\apks\hongguo-7.5.1.32\hg-signer-classes;F:\Android\apks\opendy-signer\build\install\opendy-signer\lib\*"
& "F:\Android\jdk17\bin\java.exe" -cp $cp com.opendy.signer.SignerServer
```

- 启动约 **9.5 秒**（`Metasec` 构造里完成 `OP_INIT`、`OP_GET_HANDLE` 和 8 秒 worker pump 后才开始监听 HTTP，因此 `GET http://127.0.0.1:19832/ready` 返回 `{"ready":true}` 即代表 native 初始化已成功）。红果 native config 实测 `OP_INIT` 一次返回 `true`。
- 调用签名：`POST http://127.0.0.1:19832/feature-hash`，JSON `{"url":"https://...完整URL...","body_hex":""}`（GET 传 `""`；POST 传线上实际发送字节的 hex，V5 为 gzip 后的字节）。

## 5. 与 `internal/hg` 的 `SignerURL` 配合

在 `internal/hg` 中构造客户端：

```go
c, err := hg.New(hg.Config{
    ProfileDir:  profileDir,
    Direct:      true,
    SignerURL:   "http://127.0.0.1:19832", // 红果 native signer 地址
    SignerToken: "",                       // 与 Java SIGNER_TOKEN 对应（见下方注意）
})
```

需要注意三条链路的不同用法（本分支并行改动后）：

1. **本地播放链路的 native 签名轮次（并行代理新增 `internal/hg/playback_native_signer.go`）**：
   - 当配置了 `SignerURL` 时，纯 Go 本地播放四路之后、`remoteSDK` 兜底之前，会走 `resolveNativeLocalPlayback`。
   - 它向 `<SignerURL>/feature-hash`（若 `SignerURL` 已以 `/feature-hash` 结尾则不重复追加）发送 `POST {"url":..., "body_hex":...}`，同时发送 `X-Signer-Token` 和 `Authorization: Bearer <token>`（因此 `hg.Config.SignerToken` 与 Java `SIGNER_TOKEN` 能直接对上）。
   - 它会替换 7 个签名头（含 `x-perseus`），保留本地 UA / `Content-Type` / `Content-Encoding: gzip` / Cookie 处理，并在 native 未返回 `X-Ss-Stub` 时对线上发送的 gzip 字节补算大写 MD5。
   - 超时预算：单次 signer 请求 3 秒、native 本地轮次总预算 8 秒，给 `client.go` 原 `remoteSDK` 兜底预留约 4 秒。
2. **`remoteSDK` 最后兜底（OHG `sdk.Options.SignerURL`）**：
   - `hg` 还会用 `SignerURL` 创建一个远端 SDK 客户端 `remoteSDK`，仅在本地链路失败且错误符合回退条件时（`resolveRemotePlayback`）调用，以及 OHG `sdk` 内部 `remote_signer.go` 包装层触发（请求头里已有 `x-medusa` 时）。
   - 注意：依赖版本里 OHG 的 `sdk/remote_signer.go` 只发送 `X-Signer-Token` 请求头（不发 `Authorization`），且只回拷 6 个头（`x-gorgon, x-medusa, x-helios, x-khronos, x-argus, x-ladon`，**不含 `x-perseus`**）。若这条 `remoteSDK` 链路也要走 Java `SignerServer`，最简单的方式是 **Java 侧只监听 `127.0.0.1` 且保持 `SIGNER_TOKEN` 为空**（回环下无 token 鉴权）；若设了 `SIGNER_TOKEN`，OHG 这条老链路会因只发 `X-Signer-Token` 而收到 401（新加的 `playback_native_signer.go` 两个头都发，不受影响）。
3. **账号 / 目录 / 搜索主链路**：
   - 仍然使用纯 Go `hgsign` 与本地 `c.sdk`（`SignerURL` 不会把它们切到 native signer）。实测纯 Go 搜索本身完全可用（见第 6 节 A1）。
   - 若你想手动用红果 native signer 签名搜索或播放 GET，也可以直接调 `http://127.0.0.1:19832/feature-hash`，然后**大小写不敏感地合并** native 返回的头（不要同时残留旧的 `x-medusa` 和新来的 `X-Medusa`），保持 URL 与 body 原样发出即可——这是本次线上实测验证通过的方式。

## 6. MSI 线上实测结果（真实匿名设备、直连无代理）

测试准备：
- 在本机 Mac 用项目 `hg.New(hg.Config{ProfileDir: ..., Direct: true, PlaybackConfigURL: "-"})` 新注册了一台红果匿名游客设备（`device_id=3181313295130988`、`iid=3181313295135084`，`ttreq` 等注册 Cookie 齐全），本地纯 Go 搜索 `query=战神, tab_type=11` 返回 6 条结果。
- 测试向量含 `OHG DeviceQueryPairs` 顺序的完整公共参数 + `SignedSearchPairsFor` 搜索业务参数（`version_code/version_name` 分别测 `73932/7.3.9.32` 与 `75132/7.5.1.32`），以及 `Discover` + `ListEpisodes` 拿到的真实剧集 ID（如 `7657390822735760408`，漫剧 `content_type=1004`）。
- 所有请求在 `msi` 上用 `requests.Session(trust_env=False)` 直连 `https://api5-normal-sinfonlinea.fqnovel.com`。测试期间用户抖音 signer（PID 27000，端口 `19831`）未受影响；隔离类目录 `hg-signer-classes` 测试端口只用 `19832` / `19833`。

### A 组：对照组（搜索 `GET /reading/bookapi/search/tab/v`）

| 用例 | 条件 | HTTP | body 长度 | code / message | 结果数 | X-Perseus / X-Medusa |
| --- | --- | --- | --- | --- | --- | --- |
| A0 | 不带任何签名头（带 UA + Cookie） | 200 | 0（空 200） | 无（空 body） | 0 | 未发 |
| A1（`7.3.9.32/73932`） | 纯 Go `hgsign.SignGET` 现场签名（设备 query 原样，追加 `ts`/`_rticket`）+ `ttreq` Cookie | 200 | 71,006 | `0` / `SUCCESS` | 6（`search_tabs` 7 个） | 纯 Go 不带 X-Perseus / 1104 字符 |
| A1（`7.5.1.32/75132`） | 同上，query 版本号换为 `75132` | 200 | 76,658 | `0` / `SUCCESS` | 6 | 同上 |

→ 设备本身未被风控，纯 Go 链路完全正常；未签名请求返回空 200，可用来对比 native 签名效果。

### B 组：红果 native signer 签名 GET（带 `X-Perseus` 与 native 完整 `X-Medusa`）

| 用例 | 接口与参数 | HTTP | body 长度 | code / message | 数据情况 | 线上实际发出的头（`r.request.headers` 核验） |
| --- | --- | --- | --- | --- | --- | --- |
| B1 | 搜索 `search/tab/v`，`73932/7.3.9.32` + `ts`/`_rticket`，带 Cookie | 200 | 70,960 | `0` / `SUCCESS` | 6 条搜索结果、7 个 tab | `X-Perseus` 在（长 456），`X-Medusa` 在（native 316 字符），`X-Gorgon` 52，`X-Argus` 8 |
| B2 | 搜索 `search/tab/v`，`75132/7.5.1.32` + `ts`/`_rticket`，**不带 Cookie** | 200 | 74,064 | `0` / `SUCCESS` | 6 条搜索结果 | `X-Perseus` 在（长 452），`X-Medusa` 316 |
| B3 | **播放 GET** `/reading/bookapi/video_tab/multi_video_model/v1/`（`playbackVideoTabPairs` 顺序 + `ts`/`_rticket`） | 200 | 17,245 | `0` / `SUCCESS` | `video_model` 存在、`spade_a` 存在、解析到 11 个 URL | `X-Perseus` 在（长 464），`X-Medusa` 316 |

- B3 返回的真实流地址进一步做了 HTTP `Range: bytes=0-63` 探测：CDN `v11-reading-videocdn302.qznovelvod.com` 返回 **HTTP 206**、64 字节，头部 hex `0000001c6674797069736f6d00000200`（MP4 `ftypisom` box 头），证明流可真实拉取（CENC 加密播放所需的 key 按正常播放模型处理）。
- 补充：B1/B2 不带 Cookie 的 B2 也能通过；另外 `init_did_origin1`、`collect5_did`、`adv_tk_origin1` 三组 native config 变体下搜索也全部 `code=0`（约 71–74 KB）。
- B 组中曾有一组 `B5` 返回 `code=101, message=ALL_CONTENT_SHOWN`（42 字节）：原因是那组误用了播放 `V5` query 顺序/参数去请求搜索接口（缺搜索 tab 参数），属于正常业务码而非签名拒绝。

### C 组：红果 native signer 签名播放 POST（未通过条件与根因分析）

| 用例 | 接口 / body | 签名条件 | HTTP | body 长度 | 结果 |
| --- | --- | --- | --- | --- | --- |
| C0（纯 Go 基线） | `POST /novel/player/multi_video_model/player/v1`，gzip V5 body | 纯 Go `SignPlaybackV5` | 200 | 0（空 200） | 纯 Go 在此 path 也为空 200 |
| C0b（纯 Go 基线） | `POST /novel/player/multi_video_model/v1/`，同一 gzip V5 body（`mixed_video_id_map: {"1004":[epID]}`） | 纯 Go `SignPlaybackV5`（1104 字符 v5 medusa，无 Gorgon/Argus/Ladon） | 200 | 20,273 | `code=0`（`请求成功`），`video_model`/`spade_a` 齐全，流 Range 206 `ftyp` |
| C1–C4（首轮） | `POST /novel/player/multi_video_model/player/v1`，`v5_pairs`（74332/75132，有/无 `ts`，有/无 Cookie） | native 全部 7 头 + `x-ss-stub` | 200 | 0（空 200） | 空 200 |
| C 后续多组 | `POST /novel/player/multi_video_model/v1/`，`v5_pairs_74332` / `75132` | native 仅 `X-Medusa/X-Helios/X-Khronos`、含/不含 `X-Perseus`、带全套 7 头；填 `_rticket` 原位（无 `ts`）或追加 `ts` | 200 | 0（空 200） | 全部空 200 |
| C body 假设组 | `POST /novel/player/multi_video_model/v1/` | 签名时分别传空 body / gzip body / 解压后原始 JSON；线上发送对应 gzip 或未压缩 JSON | 200 | 0（空 200） | 全部空 200（native 输出的 medusa/gorgon 确认随 body 改变） |
| C config 组 | `POST /novel/player/multi_video_model/v1/` | config 预填 `mDeviceID`/`mInstallID`/`mFetchedDid`+`mOrigin=1`、`mCollectMode=5`、或 `tk_key` 变体 | 200 | 0（空 200） | 播放 POST 均空 200（同进程搜索仍 `code=0`） |
| 旧版 POST | `POST /novel/player/video_model/v1/`（legacy JSON body） | native `OP_SIGN`（或纯 Go `SignPOST` 桩 Argus） | 200 | 0（空 200） | 两者都空 200（纯 Go `SignPlaybackLegacy` 的真 551 Argus 才能走该 legacy 路线） |

**结论与局限**：
1. 红果 native `libmetasec_ml.so` + 红果 `MSConfig` license 在 unidbg 下初始化与签名完全可用，且签出的请求（含 `X-Perseus` 与完整 native `X-Medusa`）在线上 **GET 接口稳定返回 `code=0` 的真实数据而非空 200**：
   - 搜索 `GET /reading/bookapi/search/tab/v`：`code=0`，返回 6 条结果（~71 KB）。
   - 播放 `GET /reading/bookapi/video_tab/multi_video_model/v1/`：`code=0`，含 `video_model` 与 `spade_a`，流 URL Range 请求返回 206。
2. 红果 **播放 V5 POST** 对签名格式有额外要求：它在线上只认纯 Go `SignPlaybackV5` 那类 1104 字符 playback V5 `x-medusa`（带干净设备标志位）形态；native `OP_SIGN`（`getFeatureHash`）产出的 316 字符标准 Metasec `X-Medusa` 在播放 POST 上会被服务端静默以空 200 丢弃（搜索 GET 与 video_tab GET 则接受）。另外 `/novel/player/multi_video_model/player/v1` 这个 path 对纯 Go 与 native 都返回空 200，实际可用 V5 POST path 是 `/novel/player/multi_video_model/v1/`。
3. 因此当前推荐分工：账号/目录/播放主链路继续用纯 Go `hgsign`（其中 `hgsign` 已完成零值 medusa 加固）；`SignerURL` 挂本红果 native signer 可作为带 `X-Perseus` 的 native 播放兜底尝试（失败不会覆盖纯 Go 错误分类），或在需要 native 签名 / `X-Perseus` 时手动调 `/feature-hash` 签搜索与 video_tab GET。

### 抖音默认行为回归验证

在隔离类目录上用**默认抖音身份**（只设 `SIGNER_PORT=19833` 与 `SIGNER_SO_PATH`，不设 `SIGNER_PACKAGE`/`SIGNER_VERSION_NAME`/`SIGNER_UPDATE_VERSION_CODE`/`SIGNER_NATIVE_CONFIG_*`）启动一次：
- `/ready` 9.24 秒通过，`OP_INIT` 用 classpath `/native-config.json` 成功；
- `/feature-hash` 对抖音 URL 正常返回含 `X-Medusa`、`X-Perseus` 在内的 7 个头；
- 测试后进程已终止。用户原有的 `F:\Android\apks\opendy-signer\classes` 未改动（class 修改时间仍为当天凌晨 `1:39:15`），PID `27000` 抖音 signer 全程运行未受影响。
