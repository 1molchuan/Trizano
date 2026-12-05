package top.onemolchuan.code.ui

import android.os.Build
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch
import top.onemolchuan.code.auth.Account
import java.net.URLDecoder

/** Splits a pasted Hub URL (optionally carrying `#bootstrap=<token>`) into base URL and bootstrap token. */
internal fun parseHubBootstrapInput(raw: String): Pair<String, String> {
    val trimmed = raw.trim()
    val hashIdx = trimmed.indexOf('#')
    if (hashIdx < 0) return trimmed.trimEnd('/') to ""
    val base = trimmed.substring(0, hashIdx).trimEnd('/')
    val fragment = trimmed.substring(hashIdx + 1)
    val token = fragment
        .split('&')
        .firstNotNullOfOrNull { part ->
            val eq = part.indexOf('=')
            if (eq > 0 && part.substring(0, eq) == "bootstrap") {
                URLDecoder.decode(part.substring(eq + 1), Charsets.UTF_8.name()).trim()
            } else {
                null
            }
        }
        .orEmpty()
    return base to token
}

/** Where a pairing stands, as the person sees it. */
private sealed interface Pairing {
    data object Idle : Pairing
    data object Starting : Pairing
    data class Code(val code: String, val proven: Boolean) : Pairing
}

/**
 * Pairs the phone with a hub: the device key signs the hub's challenge
 * behind the fingerprint, and the owner approves the code this screen shows.
 */
@Composable
fun SetupScreen(account: Account) {
    var url by remember { mutableStateOf("https://") }
    var title by remember { mutableStateOf("${Build.MANUFACTURER.replaceFirstChar { it.uppercase() }} ${Build.MODEL}") }
    var pairing by remember { mutableStateOf<Pairing>(Pairing.Idle) }
    var error by remember { mutableStateOf<String?>(null) }
    var job by remember { mutableStateOf<Job?>(null) }
    val scope = rememberCoroutineScope()

    val (cleanUrl, bootstrapToken) = parseHubBootstrapInput(url)

    fun pair() {
        error = null
        pairing = Pairing.Starting
        job = scope.launch {
            try {
                account.pair(
                    cleanUrl,
                    title.trim(),
                    bootstrap = bootstrapToken,
                    onCode = { pairing = Pairing.Code(it, proven = false) },
                    onProven = { pairing = (pairing as Pairing.Code).copy(proven = true) },
                )
            } catch (e: CancellationException) {
                pairing = Pairing.Idle
                throw e
            } catch (e: Exception) {
                error = reason(e)
                pairing = Pairing.Idle
            }
        }
    }

    AuthFrame(
        title = if (pairing is Pairing.Code) "等待批准" else "连接 Hub",
        subtitle = if (pairing is Pairing.Code) "让 Hub 的主人核对下面的验证码。" else "手机会生成专属设备密钥，每次登录需通过指纹或锁屏验证。",
    ) {
        when (val p = pairing) {
            is Pairing.Code -> {
                Text(
                    p.code.chunked(1).joinToString(" "),
                    style = MaterialTheme.typography.headlineMedium.copy(fontFamily = FontFamily.Monospace, fontWeight = FontWeight.Bold, letterSpacing = 2.sp),
                    modifier = Modifier.align(Alignment.CenterHorizontally).semantics { contentDescription = "验证码 ${p.code}" },
                )
                Row(Modifier.align(Alignment.CenterHorizontally), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    CircularProgressIndicator(Modifier.size(12.dp), strokeWidth = 1.5.dp)
                    Text(if (p.proven) "等待主人批准…" else "请验证指纹或锁屏…", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                Column(
                    Modifier
                        .fillMaxWidth()
                        .clip(ControlShape)
                        .background(LocalExtra.current.chip)
                        .padding(12.dp),
                    verticalArrangement = Arrangement.spacedBy(4.dp),
                ) {
                    Text("在已登录的浏览器里点「批准」，或在 Hub 机器上运行：", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    Text("trizano-carbon approve ${p.code}", style = Mono)
                }
                TextButton(onClick = { job?.cancel() }, modifier = Modifier.align(Alignment.CenterHorizontally)) { Text("取消") }
            }
            else -> {
                OutlinedTextField(
                    value = url,
                    onValueChange = { url = it },
                    label = { Text("Hub 地址") },
                    placeholder = { Text("https://code.example.com") },
                    singleLine = true,
                    shape = ControlShape,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri),
                    modifier = Modifier.fillMaxWidth(),
                )
                if (bootstrapToken.isNotEmpty()) {
                    Text(
                        "首台设备：验证通过后自动批准",
                        color = MaterialTheme.colorScheme.primary,
                        style = MaterialTheme.typography.bodySmall,
                    )
                }
                OutlinedTextField(
                    value = title,
                    onValueChange = { title = it },
                    label = { Text("设备名称（审批时显示）") },
                    singleLine = true,
                    shape = ControlShape,
                    modifier = Modifier.fillMaxWidth(),
                )
                error?.let { Text(it, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall) }
                Button(
                    onClick = ::pair,
                    enabled = pairing == Pairing.Idle && cleanUrl.length > "https://".length && title.isNotBlank(),
                    shape = CircleShape,
                    modifier = Modifier.fillMaxWidth(),
                ) { Text(if (pairing == Pairing.Starting) "正在连接…" else "配对设备") }
            }
        }
    }
}

/** The token is gone; the device key signs in again behind the fingerprint. */
@Composable
fun LockedScreen(account: Account, hubUrl: String) {
    var error by remember { mutableStateOf<String?>(null) }
    var busy by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    AuthFrame(title = "重新验证登录", subtitle = "使用设备密钥快速登录 $hubUrl。") {
        error?.let { Text(it, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall) }
        Button(
            onClick = {
                busy = true
                error = null
                scope.launch {
                    try {
                        account.login()
                    } catch (e: CancellationException) {
                        throw e
                    } catch (e: Exception) {
                        error = reason(e)
                    }
                    busy = false
                }
            },
            enabled = !busy,
            shape = CircleShape,
            modifier = Modifier.fillMaxWidth(),
        ) { Text(if (busy) "正在登录…" else "验证指纹并登录") }
        TextButton(onClick = account::forget, modifier = Modifier.fillMaxWidth()) { Text("忘记这个 Hub，重新配对") }
    }
}

@Composable
private fun AuthFrame(title: String, subtitle: String, content: @Composable androidx.compose.foundation.layout.ColumnScope.() -> Unit) {
    Column(
        Modifier
            .fillMaxSize()
            .background(MaterialTheme.colorScheme.background)
            .imePadding()
            .padding(20.dp),
        verticalArrangement = Arrangement.Center,
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Column(
            Modifier
                .widthIn(max = 420.dp)
                .fillMaxWidth()
                .raisedSurface(LargeShape, lift = 10.dp)
                .padding(22.dp),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            Row(
                Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    Logo(28.dp)
                    Text("Trizano", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)
                }
                Clawd("front", ClawdSize.Mark, rest = 7000)
            }
            Text(title, style = MaterialTheme.typography.titleLarge)
            Text(subtitle, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
            content()
        }
    }
}
