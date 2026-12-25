package dev.margbug.mydouyin.tv.ui

import android.content.Context
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.TextFieldValue
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.media3.common.MediaItem
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.ui.PlayerView
import androidx.tv.material3.MaterialTheme
import androidx.tv.material3.Text
import dev.margbug.mydouyin.tv.core.CoreClient
import dev.margbug.mydouyin.tv.core.LocalEntry
import dev.margbug.mydouyin.tv.core.LocalItem
import dev.margbug.mydouyin.tv.core.LocalMeta
import dev.margbug.mydouyin.tv.core.LocalRoot
import dev.margbug.mydouyin.tv.ui.theme.TvColors
import kotlinx.coroutines.launch
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.intOrNull
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.longOrNull

/**
 * Full Android counterpart of desktop MyDyLocal / MyBiLocal: independent local modes
 * with their own tabs, likes, favorites, folders, follows, history, creator pages,
 * video info, recommender card and BiLocal data-source switch.
 */
@Composable
internal fun LocalLibraryScreen(
    client: CoreClient,
    mode: String,
    onBack: () -> Unit,
) {
    val isDy = mode != "biLocal"
    val scope = rememberCoroutineScope()
    val context = LocalContext.current
    var roots by remember(mode) { mutableStateOf<List<LocalRoot>>(emptyList()) }
    var rootId by remember(mode) { mutableStateOf("") }
    var path by remember(mode) { mutableStateOf("") }
    var entries by remember(mode) { mutableStateOf<List<LocalEntry>>(emptyList()) }
    var feed by remember(mode) { mutableStateOf<List<LocalItem>>(emptyList()) }
    var meta by remember(mode) { mutableStateOf(LocalMeta()) }
    var tab by remember(mode) { mutableStateOf(if (isDy) "recommend" else "dynamics") }
    var selectedFolder by remember(mode) { mutableStateOf("") }
    var authorPage by remember(mode) { mutableStateOf("") }
    var status by remember(mode) { mutableStateOf("") }
    var newRoot by remember(mode) { mutableStateOf(TextFieldValue("")) }
    var newFolder by remember(mode) { mutableStateOf(TextFieldValue("")) }
    var playing by remember(mode) { mutableStateOf<LocalItem?>(null) }
    var info by remember(mode) { mutableStateOf<LocalItem?>(null) }
    var infoText by remember(mode) { mutableStateOf("") }
    var infoName by remember(mode) { mutableStateOf(TextFieldValue("")) }
    var infoAvatar by remember(mode) { mutableStateOf(TextFieldValue("")) }
    var infoStatus by remember(mode) { mutableStateOf("") }
    var folderDialog by remember(mode) { mutableStateOf<LocalItem?>(null) }
    var settingsOpen by remember(mode) { mutableStateOf(false) }
    var recommenderName by remember(mode) { mutableStateOf(TextFieldValue("")) }

    val tabs = if (isDy) {
        listOf(
            "recommend" to "推荐", "liked" to "喜欢", "saved" to "收藏",
            "following" to "关注", "dynamics" to "动态", "history" to "历史",
            "folders" to "收藏夹", "roots" to "目录",
        )
    } else {
        listOf(
            "dynamics" to "动态", "history" to "历史", "folders" to "收藏夹",
            "liked" to "喜欢", "recommend" to "全部", "roots" to "目录",
        )
    }

    fun refreshRoots() {
        scope.launch {
            runCatching { client.localRoots() }.onSuccess { res ->
                roots = res.roots
                meta = meta.copy(biSharesDy = res.biSharesDy)
                if (rootId.isEmpty() && res.roots.isNotEmpty()) rootId = res.roots.first().id
            }.onFailure { status = it.message.orEmpty() }
        }
    }

    fun refreshMeta() {
        scope.launch {
            runCatching { client.localMeta(mode) }.onSuccess { res ->
                meta = res
                recommenderName = TextFieldValue(res.recommenderName.ifEmpty { "推荐给朋友" })
            }.onFailure { status = it.message.orEmpty() }
        }
    }

    fun refreshList() {
        if (rootId.isEmpty()) {
            entries = emptyList()
            return
        }
        scope.launch {
            runCatching { client.localList(rootId, path) }.onSuccess { res ->
                entries = res.entries
                status = ""
            }.onFailure { status = it.message.orEmpty() }
        }
    }

    fun refreshFeed() {
        if (tab == "roots") {
            refreshList()
            return
        }
        scope.launch {
            runCatching {
                when (tab) {
                    "folders" -> client.localFeed(mode, "folder", rootId, selectedFolder)
                    else -> client.localFeed(mode, tab, rootId, author = authorPage)
                }
            }.onSuccess {
                feed = it.items
                status = ""
            }.onFailure { status = it.message.orEmpty() }
        }
    }

    LaunchedEffect(Unit) { refreshRoots(); refreshMeta() }
    LaunchedEffect(rootId, path, tab, selectedFolder, authorPage) { refreshFeed() }

    fun interact(item: LocalItem, action: String, value: Boolean? = null, folder: String = "") {
        scope.launch {
            runCatching { client.localInteract(mode, item.key, action, value, folder) }
                .onSuccess { refreshFeed(); refreshMeta() }
                .onFailure { status = it.message.orEmpty() }
        }
    }

    fun addRoot() {
        val text = newRoot.text.trim()
        if (text.isEmpty()) return
        scope.launch {
            runCatching { client.localAddRoot(text.substringAfterLast('/'), text) }
                .onSuccess {
                    newRoot = TextFieldValue("")
                    refreshRoots()
                }.onFailure { status = it.message.orEmpty() }
        }
    }

    fun openInfo(item: LocalItem) {
        scope.launch {
            runCatching { client.localInfo(item.root.ifEmpty { rootId }, item.path) }.onSuccess { obj ->
                val width = obj["width"]?.jsonPrimitive?.intOrNull ?: 0
                val height = obj["height"]?.jsonPrimitive?.intOrNull ?: 0
                val duration = obj["durationSec"]?.jsonPrimitive?.intOrNull ?: 0
                val bitrate = obj["bitrate"]?.jsonPrimitive?.longOrNull ?: 0
                val codec = obj["codec"]?.jsonPrimitive?.contentOrNull.orEmpty()
                val size = obj["size"]?.jsonPrimitive?.longOrNull ?: 0
                val modified = obj["modified"]?.jsonPrimitive?.longOrNull ?: 0
                infoText = buildString {
                    appendLine(item.name)
                    appendLine("分辨率：${if (width > 0 && height > 0) "${width}x$height" else "未知"}")
                    appendLine("编码：${codec.ifEmpty { "未知" }}")
                    appendLine("时长：${duration}s  码率：${bitrate / 1000} kbps")
                    appendLine("大小：${size / 1024 / 1024} MB")
                    appendLine("修改时间：$modified")
                    appendLine("路径：${item.root.ifEmpty { rootId }} / ${item.path}")
                }
                infoName = TextFieldValue(item.name)
                infoAvatar = TextFieldValue(meta.creators[item.author].orEmpty())
                infoStatus = ""
                info = item
            }.onFailure { status = it.message.orEmpty() }
        }
    }

    fun saveRename(item: LocalItem) {
        scope.launch {
            runCatching { client.localRename(item.root.ifEmpty { rootId }, item.path, infoName.text.trim()) }
                .onSuccess {
                    info = null
                    refreshFeed()
                    refreshList()
                }.onFailure { infoStatus = it.message.orEmpty() }
        }
    }

    fun saveAvatar(item: LocalItem) {
        val avatar = infoAvatar.text.trim()
        scope.launch {
            runCatching {
                client.localUpdateMeta(mode, creator = item.author, creatorAvatar = avatar)
            }.onSuccess {
                info = null
                refreshMeta()
                refreshFeed()
            }.onFailure { infoStatus = it.message.orEmpty() }
        }
    }

    fun saveRecommender() {
        scope.launch {
            runCatching {
                client.localUpdateMeta(mode, recommenderName = recommenderName.text.trim())
            }.onSuccess { settingsOpen = false; refreshMeta() }
                .onFailure { status = it.message.orEmpty() }
        }
    }

    fun toggleShare() {
        scope.launch {
            runCatching { client.localUpdateMeta(mode, biSharesDy = !meta.biSharesDy) }
                .onSuccess { refreshRoots(); refreshMeta(); refreshFeed() }
                .onFailure { status = it.message.orEmpty() }
        }
    }

    Column(
        Modifier.fillMaxSize().background(TvColors.ground).safeDrawingPadding().padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            Pill("返回", onClick = onBack)
            Text(
                if (isDy) "MyDyLocal · 本地抖音" else "MyBiLocal · 本地B站",
                fontSize = 20.sp, fontWeight = FontWeight.Bold, color = MaterialTheme.colorScheme.onSurface,
            )
            Pill("刷新") { refreshRoots(); refreshMeta(); refreshFeed() }
            Pill("设置") { settingsOpen = true }
        }
        LazyRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            items(tabs) { (key, label) ->
                val active = key == tab
                Box(
                    Modifier.clip(RoundedCornerShape(8.dp))
                        .background(if (active) TvColors.focusPillFill else TvColors.surface)
                        .clickable {
                            tab = key
                            authorPage = ""
                            if (key == "folders" && selectedFolder.isEmpty()) selectedFolder = meta.folders.firstOrNull().orEmpty()
                        }
                        .padding(horizontal = 14.dp, vertical = 8.dp),
                ) {
                    Text(label, fontSize = 13.sp, fontWeight = if (active) FontWeight.Bold else FontWeight.Normal,
                        color = if (active) TvColors.focusPillText else MaterialTheme.colorScheme.onSurface)
                }
            }
        }
        if (status.isNotEmpty()) Text(status, color = Color(0xFFFF6B6B), fontSize = 13.sp)
        if (authorPage.isNotEmpty()) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Pill("全部作者") { authorPage = ""; refreshFeed() }
                Text("博主：$authorPage", fontSize = 14.sp, color = MaterialTheme.colorScheme.onSurface)
                val followed = meta.authors.firstOrNull { it.name == authorPage }?.followed == true
                Pill(if (followed) "已关注" else "关注") {
                    feed.firstOrNull()?.let { interact(it, "follow", !followed) }
                }
            }
        }
        if (tab == "roots") {
            LocalRootsPane(
                roots = roots,
                rootId = rootId,
                path = path,
                entries = entries,
                newRoot = newRoot,
                onNewRoot = { newRoot = it },
                onAddRoot = ::addRoot,
                onPickRoot = { rootId = it; path = "" },
                onRemoveRoot = { id ->
                    scope.launch {
                        runCatching { client.localRemoveRoot(id) }
                            .onSuccess { rootId = ""; refreshRoots() }
                            .onFailure { status = it.message.orEmpty() }
                    }
                },
                onPath = { path = it },
                onOpenVideo = { entry ->
                    val item = LocalItem(key = entry.key, root = rootId, path = entry.path, name = entry.name,
                        size = entry.size, author = entry.author)
                    playing = item
                    interact(item, "watch")
                },
                onInfoVideo = { entry ->
                    openInfo(LocalItem(key = entry.key, root = rootId, path = entry.path, name = entry.name,
                        size = entry.size, author = entry.author))
                },
            )
        } else {
            if (tab == "folders") {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    Pill("新建收藏夹") { selectedFolder = "新收藏夹"; newFolder = TextFieldValue("新收藏夹") }
                    LazyRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        items(meta.folders) { name ->
                            Pill(if (name == selectedFolder) "$name（当前）" else name) { selectedFolder = name }
                        }
                    }
                }
            }
            if (isDy && tab == "recommend" && authorPage.isEmpty()) {
                val recName = meta.recommenderName.ifEmpty { "推荐给朋友" }
                Row(
                    Modifier.fillMaxWidth().clip(RoundedCornerShape(10.dp)).background(TvColors.surface)
                        .clickable { settingsOpen = true }.padding(12.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    Text("推荐人：$recName", fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurface,
                        modifier = Modifier.weight(1f))
                    Text("点击修改", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
            if (feed.isEmpty()) {
                Text("这里还没有视频，先到「目录」添加本地视频文件夹，或换个栏目看看。",
                    color = MaterialTheme.colorScheme.onSurfaceVariant, fontSize = 13.sp)
            }
            LazyColumn(verticalArrangement = Arrangement.spacedBy(8.dp), contentPadding = PaddingValues(bottom = 24.dp)) {
                items(feed, key = { it.key }) { item ->
                    LocalItemRow(
                        item = item,
                        folderNames = meta.folders,
                        onPlay = { playing = item; interact(item, "watch") },
                        onAuthor = { authorPage = item.author },
                        onLike = { interact(item, "like", !item.liked) },
                        onSave = { interact(item, "save", !item.saved) },
                        onFollow = { interact(item, "follow", !item.followed) },
                        onFolder = { folderDialog = item },
                        onInfo = { openInfo(item) },
                    )
                }
            }
        }
    }

    playing?.let { entry ->
        LocalPlayerDialog(
            context = context,
            url = client.localPlayUrl(entry.root.ifEmpty { rootId }, entry.path),
            title = entry.name,
            item = entry,
            isDy = isDy,
            recommenderName = meta.recommenderName.ifEmpty { "推荐给朋友" },
            onLike = { interact(entry, "like", !entry.liked) },
            onSave = { interact(entry, "save", !entry.saved) },
            onFolder = { folderDialog = entry },
            onInfo = { openInfo(entry) },
            onClose = { playing = null; refreshFeed() },
        )
    }
    info?.let { entry ->
        LocalInfoDialog(
            entry = entry, infoText = infoText, name = infoName, avatar = infoAvatar,
            isDy = isDy, status = infoStatus,
            onName = { infoName = it }, onAvatar = { infoAvatar = it },
            onRename = { saveRename(entry) }, onAvatarSave = { saveAvatar(entry) },
            onClose = { info = null },
        )
    }
    folderDialog?.let { entry ->
        LocalFolderDialog(
            folders = meta.folders, newFolder = newFolder,
            folderItems = meta.folderItems, key = entry.key,
            onNewFolder = { newFolder = it },
            onToggle = { name ->
                val inFolder = meta.folderItems[name].orEmpty().contains(entry.key)
                scope.launch {
                    runCatching {
                        client.localInteract(mode, entry.key, "folder", folder = name, value = !inFolder)
                    }.onSuccess { refreshMeta(); refreshFeed() }
                        .onFailure { status = it.message.orEmpty() }
                }
            },
            onCreate = {
                val name = newFolder.text.trim()
                if (name.isEmpty()) return@LocalFolderDialog
                scope.launch {
                    runCatching { client.localInteract(mode, entry.key, "folder", folder = name) }
                        .onSuccess { newFolder = TextFieldValue(""); refreshMeta(); refreshFeed() }
                        .onFailure { status = it.message.orEmpty() }
                }
            },
            onClose = { folderDialog = null },
        )
    }
    if (settingsOpen) {
        Dialog(onDismissRequest = { settingsOpen = false }, properties = DialogProperties(usePlatformDefaultWidth = false)) {
            Column(
                Modifier.fillMaxWidth(0.85f).clip(RoundedCornerShape(14.dp)).background(TvColors.surface).padding(20.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                Text("本地模式设置", fontSize = 18.sp, fontWeight = FontWeight.Bold, color = MaterialTheme.colorScheme.onSurface)
                if (isDy) {
                    Text("左下角「推荐给朋友」卡片名称：", fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurface)
                    Input(recommenderName, "名称", Modifier.fillMaxWidth()) { recommenderName = it }
                    Pill("保存推荐人名称") { saveRecommender() }
                } else {
                    Text(
                        "MyBiLocal 数据：" + if (meta.biSharesDy) "共用 MyDyLocal 的本地喜欢与收藏" else "使用自己的独立数据",
                        fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurface,
                    )
                    Pill(if (meta.biSharesDy) "改为独立数据" else "改为共用 MyDyLocal 数据") { toggleShare() }
                }
                Text("视频信息可在列表中点「信息」查看并改名，博主头像也可在那里设置。",
                    fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                Pill("关闭") { settingsOpen = false }
            }
        }
    }
}

@Composable
private fun LocalRootsPane(
    roots: List<LocalRoot>,
    rootId: String,
    path: String,
    entries: List<LocalEntry>,
    newRoot: TextFieldValue,
    onNewRoot: (TextFieldValue) -> Unit,
    onAddRoot: () -> Unit,
    onPickRoot: (String) -> Unit,
    onRemoveRoot: (String) -> Unit,
    onPath: (String) -> Unit,
    onOpenVideo: (LocalEntry) -> Unit,
    onInfoVideo: (LocalEntry) -> Unit,
) {
    if (roots.isEmpty()) {
        Text("添加一个本地视频目录（Android 需使用应用可读取的路径，如 /sdcard/Movies）：",
            color = MaterialTheme.colorScheme.onSurface)
    }
    Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
        Input(newRoot, "目录路径", Modifier.weight(1f), onNewRoot)
        Pill("添加") { onAddRoot() }
    }
    LazyRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        items(roots) { r ->
            Pill("${r.name}${if (r.id == rootId) "（当前）" else ""}") { onPickRoot(r.id) }
        }
    }
    Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
        if (path.isNotEmpty()) Pill("上一级") { onPath(path.substringBeforeLast('/', "")) }
        if (rootId.isNotEmpty()) Pill("移除当前目录") { onRemoveRoot(rootId) }
        Text(if (path.isEmpty()) "根目录" else path, fontSize = 13.sp,
            color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
    LazyColumn(verticalArrangement = Arrangement.spacedBy(8.dp), contentPadding = PaddingValues(bottom = 24.dp)) {
        items(entries, key = { it.path }) { entry ->
            Row(
                Modifier.fillMaxWidth().clip(RoundedCornerShape(10.dp))
                    .background(TvColors.surface)
                    .clickable {
                        if (entry.isDir) onPath(entry.path) else onOpenVideo(entry)
                    }
                    .padding(12.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                Text(if (entry.isDir) "目录" else "视频", fontSize = 14.sp,
                    color = MaterialTheme.colorScheme.onSurface)
                Column(Modifier.weight(1f)) {
                    Text(entry.name, color = MaterialTheme.colorScheme.onSurface, fontWeight = FontWeight.Medium)
                    if (!entry.isDir) {
                        Text(
                            listOfNotNull(
                                entry.author.ifEmpty { null },
                                if (entry.size > 0) "${entry.size / 1024 / 1024} MB" else null,
                            ).joinToString(" · "),
                            fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
                if (!entry.isDir) Pill("信息") { onInfoVideo(entry) }
            }
        }
    }
}

@Composable
private fun LocalItemRow(
    item: LocalItem,
    folderNames: List<String>,
    onPlay: () -> Unit,
    onAuthor: () -> Unit,
    onLike: () -> Unit,
    onSave: () -> Unit,
    onFollow: () -> Unit,
    onFolder: () -> Unit,
    onInfo: () -> Unit,
) {
    Row(
        Modifier.fillMaxWidth().clip(RoundedCornerShape(10.dp)).background(TvColors.surface)
            .clickable(onClick = onPlay).padding(12.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        Column(Modifier.weight(1f)) {
            Text(item.name, color = MaterialTheme.colorScheme.onSurface, fontWeight = FontWeight.Medium, maxLines = 1)
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                if (item.author.isNotEmpty()) {
                    Text("博主：${item.author}", fontSize = 12.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.clickable(onClick = onAuthor))
                }
                if (item.durationSec > 0) {
                    Text("${item.durationSec}s", fontSize = 12.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                if (folderNames.isNotEmpty() && item.saved) {
                    Text("已收藏", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
        }
        Pill(if (item.liked) "已赞" else "赞") { onLike() }
        Pill(if (item.saved) "已藏" else "藏") { onSave() }
        Pill(if (item.followed) "已关" else "关") { onFollow() }
        Pill("夹") { onFolder() }
        Pill("信息") { onInfo() }
    }
}

@Composable
private fun LocalPlayerDialog(
    context: Context,
    url: String,
    title: String,
    item: LocalItem,
    isDy: Boolean,
    recommenderName: String,
    onLike: () -> Unit,
    onSave: () -> Unit,
    onFolder: () -> Unit,
    onInfo: () -> Unit,
    onClose: () -> Unit,
) {
    val player = remember { ExoPlayer.Builder(context).build() }
    DisposableEffect(player) { onDispose { player.release() } }
    LaunchedEffect(url) {
        player.setMediaItem(MediaItem.fromUri(url))
        player.prepare()
        player.play()
    }
    Dialog(onDismissRequest = onClose, properties = DialogProperties(usePlatformDefaultWidth = false)) {
        Column(
            Modifier.fillMaxSize(0.95f).clip(RoundedCornerShape(12.dp)).background(Color.Black).padding(8.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Pill("关闭") { onClose() }
                Text(title, color = Color.White, fontSize = 15.sp, maxLines = 1, modifier = Modifier.weight(1f))
                Pill(if (item.liked) "已赞" else "赞") { onLike() }
                Pill(if (item.saved) "已藏" else "藏") { onSave() }
                Pill("夹") { onFolder() }
                Pill("信息") { onInfo() }
            }
            AndroidView(
                factory = { ctx -> PlayerView(ctx).apply { this.player = player; useController = true } },
                modifier = Modifier.weight(1f).clip(RoundedCornerShape(8.dp)),
            )
            if (isDy) {
                Row(
                    Modifier.fillMaxWidth().clip(RoundedCornerShape(8.dp)).background(TvColors.surface).padding(10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    Text("推荐给朋友：$recommenderName", color = MaterialTheme.colorScheme.onSurface,
                        fontSize = 13.sp, modifier = Modifier.weight(1f))
                }
            }
        }
    }
}

@Composable
private fun LocalInfoDialog(
    entry: LocalItem,
    infoText: String,
    name: TextFieldValue,
    avatar: TextFieldValue,
    isDy: Boolean,
    status: String,
    onName: (TextFieldValue) -> Unit,
    onAvatar: (TextFieldValue) -> Unit,
    onRename: () -> Unit,
    onAvatarSave: () -> Unit,
    onClose: () -> Unit,
) {
    Dialog(onDismissRequest = onClose, properties = DialogProperties(usePlatformDefaultWidth = false)) {
        Column(
            Modifier.fillMaxWidth(0.9f).clip(RoundedCornerShape(14.dp)).background(TvColors.surface).padding(20.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Text("视频信息", fontSize = 18.sp, fontWeight = FontWeight.Bold, color = MaterialTheme.colorScheme.onSurface)
            Text(infoText, fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurface)
            Input(name, "文件名", Modifier.fillMaxWidth(), onName)
            if (isDy) {
                Text("推荐人名称可在设置中修改，博主头像在下方设置：",
                    fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            if (entry.author.isNotEmpty()) {
                Input(avatar, "博主头像地址", Modifier.fillMaxWidth(), onAvatar)
                Pill("保存博主头像") { onAvatarSave() }
            }
            if (status.isNotEmpty()) Text(status, color = Color(0xFFFF6B6B), fontSize = 12.sp)
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                Pill("重命名") { onRename() }
                Pill("关闭") { onClose() }
            }
        }
    }
}

@Composable
private fun LocalFolderDialog(
    folders: List<String>,
    newFolder: TextFieldValue,
    folderItems: Map<String, List<String>>,
    key: String,
    onNewFolder: (TextFieldValue) -> Unit,
    onToggle: (String) -> Unit,
    onCreate: () -> Unit,
    onClose: () -> Unit,
) {
    Dialog(onDismissRequest = onClose, properties = DialogProperties(usePlatformDefaultWidth = false)) {
        Column(
            Modifier.fillMaxWidth(0.8f).clip(RoundedCornerShape(14.dp)).background(TvColors.surface).padding(20.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Text("本地收藏夹", fontSize = 18.sp, fontWeight = FontWeight.Bold, color = MaterialTheme.colorScheme.onSurface)
            LazyColumn(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                items(folders) { name ->
                    val selected = folderItems[name].orEmpty().contains(key)
                    Pill(if (selected) "$name（已在）" else name) { onToggle(name) }
                }
            }
            Input(newFolder, "新建收藏夹名", Modifier.fillMaxWidth(), onNewFolder)
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                Pill("新建并收藏") { onCreate() }
                Pill("关闭") { onClose() }
            }
        }
    }
}

@Composable
private fun Pill(label: String, onClick: () -> Unit) {
    Box(
        Modifier.clip(RoundedCornerShape(8.dp)).background(TvColors.surface)
            .clickable(onClick = onClick).padding(horizontal = 12.dp, vertical = 7.dp),
    ) {
        Text(label, fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurface)
    }
}

@Composable
private fun Input(value: TextFieldValue, label: String, modifier: Modifier, onChange: (TextFieldValue) -> Unit) {
    androidx.compose.foundation.text.BasicTextField(
        value = value, onValueChange = onChange, singleLine = true,
        modifier = modifier.clip(RoundedCornerShape(8.dp)).background(TvColors.surface).padding(10.dp),
        textStyle = androidx.compose.ui.text.TextStyle(fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurface),
    )
}
