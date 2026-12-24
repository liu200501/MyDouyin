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
 * Playable local library (the Android counterpart of desktop MyDyLocal / MyBiLocal).
 * Roots are directories the core can read; browsing, playback, likes, saves, follows
 * and history use the core's local endpoints and stay isolated per [mode].
 */
@Composable
internal fun LocalLibraryScreen(
    client: CoreClient,
    mode: String,
    onBack: () -> Unit,
) {
    val scope = rememberCoroutineScope()
    val context = LocalContext.current
    var roots by remember { mutableStateOf<List<LocalRoot>>(emptyList()) }
    var rootId by remember { mutableStateOf("") }
    var path by remember { mutableStateOf("") }
    var entries by remember { mutableStateOf<List<LocalEntry>>(emptyList()) }
    var status by remember { mutableStateOf("") }
    var newRoot by remember { mutableStateOf(TextFieldValue("")) }
    var playing by remember { mutableStateOf<LocalEntry?>(null) }
    var info by remember { mutableStateOf<LocalEntry?>(null) }
    var infoText by remember { mutableStateOf("") }
    var infoName by remember { mutableStateOf(TextFieldValue("")) }
    var infoStatus by remember { mutableStateOf("") }

    fun refreshRoots() {
        scope.launch {
            runCatching { client.localRoots() }.onSuccess { res ->
                roots = res.roots
                if (rootId.isEmpty() && res.roots.isNotEmpty()) rootId = res.roots.first().id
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

    LaunchedEffect(Unit) { refreshRoots() }
    LaunchedEffect(rootId, path) { refreshList() }

    fun interact(entry: LocalEntry, action: String) {
        scope.launch {
            runCatching { client.localInteract(mode, entry.key, action) }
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

    fun openInfo(entry: LocalEntry) {
        scope.launch {
            runCatching { client.localInfo(rootId, entry.path) }.onSuccess { obj ->
                val width = obj["width"]?.jsonPrimitive?.intOrNull ?: 0
                val height = obj["height"]?.jsonPrimitive?.intOrNull ?: 0
                val duration = obj["durationSec"]?.jsonPrimitive?.intOrNull ?: 0
                val bitrate = obj["bitrate"]?.jsonPrimitive?.longOrNull ?: 0
                val codec = obj["codec"]?.jsonPrimitive?.contentOrNull.orEmpty()
                val size = obj["size"]?.jsonPrimitive?.longOrNull ?: 0
                val modified = obj["modified"]?.jsonPrimitive?.longOrNull ?: 0
                infoText = buildString {
                    appendLine(entry.name)
                    appendLine("分辨率：${if (width > 0 && height > 0) "${width}×$height" else "未知"}")
                    appendLine("编码：${codec.ifEmpty { "未知" }}")
                    appendLine("时长：${duration}s　码率：${bitrate / 1000} kbps")
                    appendLine("大小：${size / 1024 / 1024} MB")
                    appendLine("修改时间：$modified")
                    appendLine("路径：$rootId / ${entry.path}")
                }
                infoName = TextFieldValue(entry.name)
                infoStatus = ""
                info = entry
            }.onFailure { status = it.message.orEmpty() }
        }
    }

    fun saveRename(entry: LocalEntry) {
        scope.launch {
            runCatching { client.localRename(rootId, entry.path, infoName.text.trim()) }
                .onSuccess {
                    info = null
                    refreshList()
                }.onFailure { infoStatus = it.message.orEmpty() }
        }
    }

    Column(
        Modifier.fillMaxSize().background(TvColors.ground).safeDrawingPadding().padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            Pill("返回", onClick = onBack)
            Text(
                if (mode == "biLocal") "MyBiLocal · 本地B站" else "MyDyLocal · 本地抖音",
                fontSize = 20.sp, fontWeight = FontWeight.Bold, color = MaterialTheme.colorScheme.onSurface,
            )
            Pill("刷新") { refreshRoots(); refreshList() }
        }
        if (roots.isEmpty()) {
            Text("添加一个本地视频目录（Android 需使用应用可读取的路径，如 /sdcard/Movies）：", color = MaterialTheme.colorScheme.onSurface)
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                Input(newRoot, "目录路径", Modifier.weight(1f)) { newRoot = it }
                Pill("添加") { addRoot() }
            }
        } else {
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                roots.forEach { r ->
                    Pill("${r.name}${if (r.id == rootId) "（当前）" else ""}") {
                        rootId = r.id
                        path = ""
                    }
                }
            }
        }
        if (path.isNotEmpty()) {
            Pill("上一级") { path = path.substringBeforeLast('/', "") }
        }
        Text(if (path.isEmpty()) "根目录" else path, fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
        if (status.isNotEmpty()) Text(status, color = Color(0xFFFF6B6B), fontSize = 13.sp)
        LazyColumn(verticalArrangement = Arrangement.spacedBy(8.dp), contentPadding = PaddingValues(bottom = 24.dp)) {
            items(entries, key = { it.path }) { entry ->
                Row(
                    Modifier.fillMaxWidth().clip(RoundedCornerShape(10.dp))
                        .background(TvColors.surface)
                        .clickable {
                            if (entry.isDir) path = entry.path else playing = entry
                        }
                        .padding(12.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    Text(if (entry.isDir) "目录" else "视频", fontSize = 14.sp)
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
                    if (!entry.isDir) {
                        Pill("赞") { interact(entry, "like") }
                        Pill("藏") { interact(entry, "save") }
                        Pill("关") { interact(entry, "follow") }
                        Pill("信息") { openInfo(entry) }
                    }
                }
            }
        }
    }

    playing?.let { entry ->
        LocalPlayerDialog(context, url = client.localPlayUrl(rootId, entry.path), title = entry.name) {
            playing = null
        }
    }
    info?.let { entry ->
        Dialog(onDismissRequest = { info = null }, properties = DialogProperties(usePlatformDefaultWidth = false)) {
            Column(
                Modifier.fillMaxWidth(0.9f).clip(RoundedCornerShape(14.dp)).background(TvColors.surface).padding(20.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                Text("视频信息", fontSize = 18.sp, fontWeight = FontWeight.Bold, color = MaterialTheme.colorScheme.onSurface)
                Text(infoText, fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurface)
                Input(infoName, "文件名", Modifier.fillMaxWidth()) { infoName = it }
                if (infoStatus.isNotEmpty()) Text(infoStatus, color = Color(0xFFFF6B6B), fontSize = 12.sp)
                Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    Pill("重命名") { saveRename(entry) }
                    Pill("关闭") { info = null }
                }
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

@Composable
private fun LocalPlayerDialog(context: Context, url: String, title: String, onClose: () -> Unit) {
    val player = remember { ExoPlayer.Builder(context).build() }
    DisposableEffect(player) {
        onDispose { player.release() }
    }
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
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                Pill("关闭") { onClose() }
                Text(title, color = Color.White, fontSize = 15.sp, maxLines = 1)
            }
            AndroidView(
                factory = { ctx ->
                    PlayerView(ctx).apply {
                        this.player = player
                        useController = true
                    }
                },
                modifier = Modifier.fillMaxSize().clip(RoundedCornerShape(8.dp)),
            )
        }
    }
}
