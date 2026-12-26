package dev.margbug.mydouyin.tv.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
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
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.tv.material3.MaterialTheme
import androidx.tv.material3.Text
import dev.margbug.mydouyin.tv.core.CoreClient
import dev.margbug.mydouyin.tv.ui.theme.TvColors
import kotlinx.coroutines.launch
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import kotlinx.serialization.json.put

/**
 * Android counterpart of the desktop's localOpenListDialog / localOLFields
 * (internal/app/local_openlist_ui.go). Manages local folders and OpenList
 * connections independently of MyTV.
 */
@Composable
internal fun LocalManageFoldersDialog(
    client: CoreClient,
    onDismiss: () -> Unit,
    onChanged: () -> Unit,
) {
    val scope = rememberCoroutineScope()
    var dirs by remember { mutableStateOf<List<Pair<String, String>>>(emptyList()) }
    var ols by remember { mutableStateOf<List<JsonObject>>(emptyList()) }
    var editID by remember { mutableStateOf("") }
    var name by remember { mutableStateOf("") }
    var url by remember { mutableStateOf("") }
    var user by remember { mutableStateOf("") }
    var pass by remember { mutableStateOf("") }
    var token by remember { mutableStateOf("") }
    var root by remember { mutableStateOf("") }
    var msg by remember { mutableStateOf("") }
    var testing by remember { mutableStateOf(false) }
    var addingDir by remember { mutableStateOf(false) }
    var dirPath by remember { mutableStateOf("") }

    fun reload() {
        scope.launch {
            runCatching {
                val roots = client.localRoots().roots.map { it.id to it.path }
                val list = (client.localOLList()["openlists"] as? JsonArray)?.map { it.jsonObject }.orEmpty()
                dirs = roots
                ols = list
            }.onFailure { msg = it.message.orEmpty() }
        }
    }

    fun form(): JsonObject = buildJsonObject {
        put("id", editID)
        put("name", name.trim())
        put("baseUrl", url.trim())
        put("username", user.trim())
        put("password", pass)
        put("token", token.trim())
        put("rootPath", root.trim())
    }

    fun clearForm() {
        editID = ""
        name = ""; url = ""; user = ""; pass = ""; token = ""; root = ""
        msg = "填写新的 OpenList 连接"
    }

    fun save() {
        val raw = url.trim()
        if (raw.isEmpty()) {
            msg = "请填写 OpenList 地址"
            return
        }
        scope.launch {
            runCatching {
                val res = client.localOLSave(form())
                msg = res["message"]?.jsonPrimitive?.contentOrNull ?: "已保存，正在重新读取"
                reload(); onChanged()
            }.onFailure { msg = it.message.orEmpty() }
        }
    }

    fun test() {
        if (testing) return
        val raw = url.trim()
        if (raw.isEmpty()) {
            msg = "请填写 OpenList 地址"
            return
        }
        scope.launch {
            testing = true
            msg = "正在测试连接…"
            runCatching { client.localOLTest(form()) }
                .onSuccess { msg = it["message"]?.jsonPrimitive?.contentOrNull.orEmpty() }
                .onFailure { msg = "连接失败：" + it.message.orEmpty() }
            testing = false
        }
    }

    fun remove(id: String) {
        scope.launch {
            runCatching {
                val res = client.localOLDelete(id)
                msg = res["message"]?.jsonPrimitive?.contentOrNull ?: "已移除，正在重新读取"
                if (editID == id) clearForm()
                reload(); onChanged()
            }.onFailure { msg = it.message.orEmpty() }
        }
    }

    LaunchedEffect(Unit) { reload() }

    Dialog(onDismissRequest = onDismiss, properties = DialogProperties(usePlatformDefaultWidth = false)) {
        Column(
            Modifier.fillMaxWidth(0.72f).background(TvColors.surface).padding(20.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Text("管理文件夹", fontSize = 17.sp, fontWeight = FontWeight.Bold, color = TvColors.text)
            Text("管理本地文件夹与 OpenList 根路径，独立于 MyTV", fontSize = 12.sp, color = TvColors.textDim)
            Column(Modifier.weight(1f, fill = false).verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text("本地文件夹", fontSize = 13.sp, fontWeight = FontWeight.Bold, color = TvColors.text,
                        modifier = Modifier.weight(1f))
                    LocalFolderPill("添加本地文件夹") { addingDir = true }
                }
                dirs.forEach { (id, path) ->
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        Text(path, fontSize = 12.sp, color = TvColors.text, modifier = Modifier.weight(1f))
                        LocalFolderPill("移除") {
                            scope.launch {
                                runCatching { client.localRemoveRoot(id) }.onSuccess { reload(); onChanged() }
                                    .onFailure { msg = it.message.orEmpty() }
                            }
                        }
                    }
                }
                Text("OpenList", fontSize = 13.sp, fontWeight = FontWeight.Bold, color = TvColors.text)
                if (ols.isEmpty()) Text("还没有 OpenList，在下面填写地址后保存", fontSize = 12.sp, color = TvColors.textFaint)
                ols.forEach { o ->
                    val id = o["id"]?.jsonPrimitive?.contentOrNull.orEmpty()
                    val display = o["name"]?.jsonPrimitive?.contentOrNull.orEmpty().ifEmpty {
                        o["baseUrl"]?.jsonPrimitive?.contentOrNull.orEmpty().ifEmpty { "OpenList" }
                    }
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        Column(Modifier.weight(1f)) {
                            Text(display, fontSize = 13.sp, color = TvColors.text)
                            Text(o["baseUrl"]?.jsonPrimitive?.contentOrNull.orEmpty(), fontSize = 11.sp, color = TvColors.textFaint)
                        }
                        LocalFolderPill("编辑") {
                            val item = o
                            editID = id
                            name = item["name"]?.jsonPrimitive?.contentOrNull.orEmpty()
                            url = item["baseUrl"]?.jsonPrimitive?.contentOrNull.orEmpty()
                            user = item["username"]?.jsonPrimitive?.contentOrNull.orEmpty()
                            pass = item["password"]?.jsonPrimitive?.contentOrNull.orEmpty()
                            token = item["token"]?.jsonPrimitive?.contentOrNull.orEmpty()
                            root = item["rootPath"]?.jsonPrimitive?.contentOrNull.orEmpty()
                            msg = ""
                        }
                        LocalFolderPill("移除") { remove(id) }
                    }
                }
                Text(if (editID.isEmpty()) "新建 OpenList" else "编辑 OpenList",
                    fontSize = 13.sp, fontWeight = FontWeight.Bold, color = TvColors.text)
                LocalOLField("名称", name) { name = it }
                LocalOLField("OpenList 地址", url) { url = it }
                LocalOLField("用户名", user) { user = it }
                LocalOLField("密码", pass, secret = true) { pass = it }
                LocalOLField("Token", token, secret = true) { token = it }
                LocalOLField("根路径", root) { root = it }
            }
            if (msg.isNotEmpty()) Text(msg, fontSize = 12.sp, color = TvColors.textDim, maxLines = 2)
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                LocalFolderPill("刷新") {
                    scope.launch {
                        runCatching {
                            val res = client.localOLRefresh()
                            msg = res["message"]?.jsonPrimitive?.contentOrNull ?: "正在刷新本地与 OpenList…"
                            reload(); onChanged()
                        }.onFailure { msg = it.message.orEmpty() }
                    }
                }
                LocalFolderPill(if (testing) "正在测试连接…" else "测试连接") { test() }
                LocalFolderPill("新建") { clearForm() }
                LocalFolderPill("保存") { save() }
            }
        }
    }

    if (addingDir) {
        Dialog(onDismissRequest = { addingDir = false }, properties = DialogProperties(usePlatformDefaultWidth = false)) {
            Column(
                Modifier.fillMaxWidth(0.6f).background(TvColors.surface).padding(20.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                Text("添加本地文件夹", fontSize = 16.sp, fontWeight = FontWeight.Bold, color = TvColors.text)
                LocalOLField("目录路径", dirPath) { dirPath = it }
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    LocalFolderPill("保存") {
                        val text = dirPath.trim()
                        if (text.isNotEmpty()) {
                            scope.launch {
                                runCatching { client.localAddRoot(text.substringAfterLast('/'), text) }
                                    .onSuccess { addingDir = false; dirPath = ""; reload(); onChanged() }
                                    .onFailure { msg = it.message.orEmpty() }
                            }
                        }
                    }
                    LocalFolderPill("取消") { addingDir = false }
                }
            }
        }
    }
}

@Composable
private fun LocalFolderPill(label: String, onClick: () -> Unit) {
    Box(
        Modifier.clip(RoundedCornerShape(8.dp)).background(TvColors.surfaceHigh)
            .clickable(onClick = onClick).padding(horizontal = 12.dp, vertical = 7.dp),
    ) {
        Text(label, fontSize = 12.sp, color = TvColors.text)
    }
}

@Composable
private fun LocalOLField(label: String, value: String, secret: Boolean = false, onChange: (String) -> Unit) {
    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        Text(label, fontSize = 12.sp, color = TvColors.textDim, modifier = Modifier.fillMaxWidth(0.22f))
        BasicTextField(
            value = value, onValueChange = onChange, singleLine = true,
            visualTransformation = if (secret) PasswordVisualTransformation() else VisualTransformation.None,
            modifier = Modifier.fillMaxWidth().height(34.dp).clip(RoundedCornerShape(8.dp))
                .background(TvColors.ground).padding(horizontal = 10.dp, vertical = 8.dp),
            textStyle = MaterialTheme.typography.bodyMedium.copy(color = TvColors.text),
        )
    }
}
