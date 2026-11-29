package dev.agentfold.app.ui.screens

import android.content.Intent
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.net.Uri
import android.util.Base64
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Send
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.outlined.Description
import androidx.compose.material.icons.outlined.Edit
import androidx.compose.material.icons.outlined.Image
import androidx.compose.material.icons.outlined.MenuBook
import androidx.compose.material.icons.filled.ContentCopy
import androidx.compose.material.icons.filled.Share
import androidx.compose.material.icons.filled.Stop
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.key
import androidx.compose.runtime.snapshotFlow
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.input.nestedscroll.NestedScrollConnection
import androidx.compose.ui.input.nestedscroll.NestedScrollSource
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.TextRange
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.input.TextFieldValue
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import com.mikepenz.markdown.m3.Markdown
import com.mikepenz.markdown.m3.markdownColor
import com.mikepenz.markdown.m3.markdownTypography
import com.mikepenz.markdown.model.ReferenceLinkHandlerImpl
import dev.agentfold.app.AppState
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.withContext
import org.intellij.markdown.flavours.gfm.GFMFlavourDescriptor
import org.intellij.markdown.parser.MarkdownParser
import dev.agentfold.app.data.AskAnswer
import dev.agentfold.app.data.AskChoice
import dev.agentfold.app.data.Attachment
import dev.agentfold.app.data.ClientPrompt
import dev.agentfold.app.data.DiffLine
import dev.agentfold.app.data.ComposerDraft
import dev.agentfold.app.data.FileEdit
import dev.agentfold.app.data.CatalogItem
import dev.agentfold.app.data.ModelChoice
import dev.agentfold.app.data.PermOption
import dev.agentfold.app.data.QueuedMessage
import dev.agentfold.app.data.SessionDetail
import dev.agentfold.app.data.TranscriptEvent
import dev.agentfold.app.ui.theme.Af
import dev.agentfold.app.ui.theme.AfMono
import org.json.JSONArray
import org.json.JSONObject
import java.io.ByteArrayOutputStream

fun foldForDisplay(events: List<TranscriptEvent>): List<TranscriptEvent> {
    val out = mutableListOf<TranscriptEvent>()
    val buf = StringBuilder()
    fun flush() {
        if (buf.isNotEmpty()) {
            out += TranscriptEvent("assistant", buf.toString())
            buf.clear()
        }
    }
    for (e in events) {
        when (e.type) {
            "assistant_chunk" -> buf.append(e.text)
            "assistant" -> {
                val live = buf.toString()
                buf.clear()
                if (live.isNotEmpty() && live != e.text) out += TranscriptEvent("assistant", live)
                if (out.lastOrNull()?.type == "assistant" && out.last().text == e.text) continue
                out += e
            }
            "tool" -> {
                flush()
                val prev = out.lastOrNull()
                val thought = "thought" in e.kind.lowercase()
                if (thought && prev?.type == "tool" && "thought" in prev.kind.lowercase()) {
                    out[out.lastIndex] = prev.copy(text = prev.text + e.text)
                } else {
                    out += e
                }
            }
            "activity" -> {
                flush()
                val idx = out.indexOfLast { it.type == "activity" && it.toolId.isNotEmpty() && it.toolId == e.toolId }
                if (idx >= 0) out[idx] = e else out += e
            }
            else -> {
                flush()
                out += e
            }
        }
    }
    flush()
    return out
}

private sealed class ChatRow {
    data class Bubble(val ev: TranscriptEvent) : ChatRow()
    data class Work(val events: List<TranscriptEvent>) : ChatRow()
}

private data class EventStamp(val value: Long, val heavy: Boolean)

private class EventStamps {
    private var ref: List<TranscriptEvent>? = null
    private var stamp: EventStamp = EventStamp(0L, false)
    fun of(events: List<TranscriptEvent>): EventStamp {
        if (events === ref) return stamp
        ref = events
        stamp = eventStamp(events)
        return stamp
    }
}

private class FoldCache {
    private val stored = HashMap<String, Pair<Long, List<ChatRow>>>()
    private val order = mutableListOf<String>()
    fun get(id: String, sig: Long): List<ChatRow>? = stored[id]?.takeIf { it.first == sig }?.second
    fun peek(id: String): List<ChatRow>? = stored[id]?.second
    fun put(id: String, sig: Long, rows: List<ChatRow>) {
        stored[id] = sig to rows
        order.remove(id)
        order += id
        while (order.size > 5) stored.remove(order.removeAt(0))
    }
}

private data class ReadyRows(val id: String, val sig: Long, val rows: List<ChatRow>)

private fun eventStamp(events: List<TranscriptEvent>): EventStamp {
    var h = -3750763034362895579L
    var chars = 0
    h = mix(h, events.size)
    for (e in events) {
        chars += e.text.length + e.output.length + e.command.length
        h = mix(h, e.type.hashCode())
        h = mix(h, e.kind.hashCode())
        h = mix(h, e.status.hashCode())
        h = mix(h, e.toolId.hashCode())
        h = mixText(h, e.text)
        h = mixText(h, e.output)
        h = mixText(h, e.command)
        h = mix(h, e.todos.size)
        h = mix(h, e.attachments.size)
        h = mix(h, e.image.length)
        h = mix(h, e.edit?.added ?: 0)
        h = mix(h, e.edit?.removed ?: 0)
        h = mix(h, e.edit?.lines?.size ?: 0)
    }
    return EventStamp(h, events.size > 2_500 || chars > 400_000)
}

private fun mix(h: Long, v: Int): Long {
    var x = h xor (v.toLong() and 0xffffffffL)
    x *= 0x100000001b3L
    return x
}

private fun mixText(h: Long, text: String): Long {
    var x = mix(h, text.length)
    var i = 0
    while (i < text.length) {
        x = mix(x, text[i].code)
        i += 64
    }
    if (text.isNotEmpty()) x = mix(x, text[text.lastIndex].code)
    return x
}

private fun workStamp(events: List<TranscriptEvent>): Long {
    var h = -3750763034362895579L
    h = mix(h, events.size)
    for (e in events) {
        h = mix(h, e.kind.hashCode())
        h = mix(h, e.status.hashCode())
        h = mix(h, e.text.length)
        h = mix(h, e.output.length)
        h = mix(h, e.edit?.added ?: 0)
        h = mix(h, e.edit?.removed ?: 0)
    }
    return h
}

private fun groupTranscript(events: List<TranscriptEvent>): List<ChatRow> {
    val folded = foldForDisplay(events)
    val out = mutableListOf<ChatRow>()
    val work = mutableListOf<TranscriptEvent>()
    fun flush() {
        if (work.isNotEmpty()) {
            out += ChatRow.Work(work.toList())
            work.clear()
        }
    }
    for (e in folded) {
        if (e.type == "user" || e.type == "assistant") {
            flush()
            out += ChatRow.Bubble(e)
        } else {
            work += e
        }
    }
    flush()
    return out
}

private data class WorkSummary(val line: String, val added: Int, val removed: Int, val sheetTitle: String)

private fun summarizeWork(events: List<TranscriptEvent>): WorkSummary {
    var commands = 0
    var reads = 0
    var created = 0
    var edited = 0
    var others = 0
    var added = 0
    var removed = 0
    var failed = 0
    var thoughts = 0
    var agents = 0
    var images = 0
    var notes = 0
    for (e in events) {
        if (e.status == "failed" || e.output.trimEnd().lineSequence().lastOrNull()?.startsWith("exit ") == true) failed++
        when {
            e.kind == "system" -> notes++
            e.kind == "subagent" -> agents++
            e.kind == "image" -> images++
            "thought" in e.kind.lowercase() -> thoughts++
            e.type == "edit" && e.edit != null -> {
                added += e.edit.added
                removed += e.edit.removed
                if (e.edit.status == "added") created++ else edited++
            }
            e.kind == "execute" -> commands++
            e.kind == "read" -> reads++
            else -> others++
        }
    }
    val parts = mutableListOf<String>()
    if (commands == 1) parts += "Ran a command" else if (commands > 1) parts += "Ran $commands commands"
    if (created == 1) parts += "created a file" else if (created > 1) parts += "created $created files"
    if (edited == 1) parts += "edited a file" else if (edited > 1) parts += "edited $edited files"
    if (agents == 1) parts += "started a subagent" else if (agents > 1) parts += "started $agents subagents"
    if (images == 1) parts += "generated an image" else if (images > 1) parts += "generated $images images"
    if (reads > 0 && parts.isEmpty() && others == 0) {
        parts += if (reads == 1) "Read a file" else "Read $reads files"
    } else if (reads + others > 0) {
        parts += "used a tool"
    }
    if (parts.isEmpty() && notes > 0) parts += events.firstOrNull { it.kind == "system" }?.text?.ifBlank { null } ?: "Noted"
    if (parts.isEmpty() && thoughts > 0) parts += "Thought"
    if (parts.isEmpty()) parts += "Worked"
    val line = parts.joinToString(", ").replaceFirstChar { it.uppercase() }
    val tools = (events.size - thoughts).coerceAtLeast(0)
    val sheet = if (tools == 0) {
        "Thought"
    } else {
        buildString {
            append("Used $tools ")
            append(if (tools == 1) "tool" else "tools")
            if (failed > 0) append(" ($failed failed)")
            if (commands == 1) append(", ran a command")
            else if (commands > 1) append(", ran $commands commands")
        }
    }
    return WorkSummary(line, added, removed, sheet)
}

@Composable
fun ChatTranscript(session: SessionDetail?, state: AppState, modifier: Modifier = Modifier) {
    TranscriptList(session, state, modifier)
}

@Composable
private fun TranscriptList(session: SessionDetail?, state: AppState, modifier: Modifier = Modifier) {
    val sessionId = session?.id ?: "none"
    val events = session?.events.orEmpty()
    val stamps = remember { EventStamps() }
    val foldCache = remember { FoldCache() }
    val stamp = stamps.of(events)
    val inline = remember(sessionId, stamp.value) {
        val hit = foldCache.get(sessionId, stamp.value)
        when {
            hit != null -> hit
            stamp.heavy -> null
            else -> groupTranscript(events).also { foldCache.put(sessionId, stamp.value, it) }
        }
    }
    var ready by remember { mutableStateOf(ReadyRows("", 0L, emptyList())) }
    LaunchedEffect(sessionId, stamp.value) {
        val hit = foldCache.get(sessionId, stamp.value)
        val grouped = when {
            hit != null -> hit
            stamp.heavy -> withContext(Dispatchers.Default) { groupTranscript(events) }
            else -> groupTranscript(events)
        }
        if (hit == null) foldCache.put(sessionId, stamp.value, grouped)
        ready = ReadyRows(sessionId, stamp.value, grouped)
    }
    val rows = inline ?: when {
        ready.id == sessionId && (ready.sig == stamp.value || ready.rows.isNotEmpty()) -> ready.rows
        else -> foldCache.peek(sessionId).orEmpty()
    }
    val listState = key(sessionId) { rememberLazyListState() }
    val pending = session?.permissions.orEmpty().filter { it.outcome.isEmpty() }
        val asks = session?.prompts.orEmpty().filter { it.outcome.isEmpty() }
    val working = session?.status == "running" || session?.live == true
    val lastIsWork = rows.lastOrNull() is ChatRow.Work
    val showWorking = working && !lastIsWork
    var openWork by remember(sessionId) { mutableStateOf<List<TranscriptEvent>?>(null) }
    val tailSig = when (val t = rows.lastOrNull()) {
        is ChatRow.Bubble -> "${t.ev.type}:${t.ev.text.length}"
        is ChatRow.Work -> "${t.events.size}:${t.events.lastOrNull()?.status}:${t.events.lastOrNull()?.text?.length}"
        null -> ""
    }
    // Index 0 is the newest row. Follow it until the reader drags away.
    var stick by remember(sessionId) { mutableStateOf(true) }
    var userDrag by remember(sessionId) { mutableStateOf(false) }
    val tailGuard = remember(sessionId) {
        object : NestedScrollConnection {
            override fun onPreScroll(available: Offset, source: NestedScrollSource): Offset {
                if (source == NestedScrollSource.UserInput) userDrag = true
                return Offset.Zero
            }
        }
    }
    LaunchedEffect(listState) {
        snapshotFlow { listState.isScrollInProgress }.collect { moving ->
            if (moving || !userDrag) return@collect
            userDrag = false
            stick = listState.firstVisibleItemIndex == 0 && listState.firstVisibleItemScrollOffset <= 48
        }
    }
    LaunchedEffect(session?.id, rows.size, pending.size, asks.size, showWorking, tailSig) {
        if (rows.isEmpty() && pending.isEmpty() && asks.isEmpty() && !showWorking) return@LaunchedEffect
        val sent = (rows.lastOrNull() as? ChatRow.Bubble)?.ev?.type == "user"
        if (!stick && !sent) return@LaunchedEffect
        snapshotFlow { listState.layoutInfo.totalItemsCount }.first { it > 0 }
        listState.scrollToItem(0)
        if (sent) stick = true
    }
    openWork?.let { events ->
        WorkDialog(events, onOpenChild = { state.openChild(it) }) { openWork = null }
    }
    LazyColumn(
        modifier.fillMaxWidth().nestedScroll(tailGuard),
        state = listState,
        reverseLayout = true,
        verticalArrangement = Arrangement.spacedBy(10.dp),
        contentPadding = PaddingValues(horizontal = 12.dp, vertical = 12.dp),
    ) {
        if (showWorking) {
            item(key = "working-${session?.id}") {
                Box(Modifier.fillMaxWidth(), contentAlignment = Alignment.Center) {
                    Box(Modifier.widthIn(max = 720.dp).fillMaxWidth()) {
                        WorkingRow(session?.preview.orEmpty())
                    }
                }
            }
        }
        items(asks.size, key = { i -> "ask-${asks[i].id}" }) { i ->
            val ask = asks[i]
            Box(Modifier.fillMaxWidth(), contentAlignment = Alignment.Center) {
                Box(Modifier.widthIn(max = 720.dp).fillMaxWidth()) {
                    if (ask.method == "create_plan") {
                        PlanCard(ask) { outcome, plan -> state.resolvePrompt(ask.id, outcome, plan = plan) }
                    } else {
                        QuestionCard(ask) { outcome, answers -> state.resolvePrompt(ask.id, outcome, answers) }
                    }
                }
            }
        }
        items(pending.size, key = { i -> "perm-${pending[i].id}" }) { i ->
            val p = pending[i]
            Column(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(8.dp))
                    .background(Af.chromeSurface)
                    .padding(12.dp),
            ) {
                Text("Permission needed", color = Af.statusWarn, fontWeight = FontWeight.Medium)
                Text(p.summary, color = Af.chromeText)
                val choices = p.options.ifEmpty {
                    listOf(
                        PermOption("allow-once", "Allow once"),
                        PermOption("allow-always", "Always"),
                        PermOption("reject-once", "Reject"),
                    )
                }
                Row(
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    modifier = Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()).padding(top = 8.dp),
                ) {
                    choices.forEach { choice ->
                        ActionChip(choice.name) { state.resolvePermission(p.id, choice.id) }
                    }
                }
            }
        }
        items(
            count = rows.size,
            key = { i ->
                val dataIndex = rows.lastIndex - i
                val row = rows[dataIndex]
                when (row) {
                    is ChatRow.Bubble -> "$sessionId-b-$dataIndex-${row.ev.type}"
                    is ChatRow.Work -> "$sessionId-w-$dataIndex"
                }
            },
            contentType = { i ->
                if (rows[rows.lastIndex - i] is ChatRow.Bubble) "bubble" else "work"
            },
        ) { i ->
            val row = rows[rows.lastIndex - i]
            Box(Modifier.fillMaxWidth(), contentAlignment = Alignment.Center) {
                Box(Modifier.widthIn(max = 720.dp).fillMaxWidth()) {
                    when (row) {
                        is ChatRow.Bubble -> MessageBubble(row.ev)
                        is ChatRow.Work -> WorkLine(row.events, live = working && i == 0) { openWork = row.events }
                    }
                }
            }
        }
    }
}

@Composable
fun MessageBubble(ev: TranscriptEvent) {
    val clipboard = LocalClipboardManager.current
    val context = LocalContext.current
    val isUser = ev.type == "user"
    val isTool = ev.type == "tool"
    var menu by remember(ev.text) { mutableStateOf(false) }
    val copy = {
        if (ev.text.isNotBlank()) clipboard.setText(AnnotatedString(ev.text))
    }
    val share = {
        if (ev.text.isNotBlank()) {
            val send = Intent(Intent.ACTION_SEND).apply {
                type = "text/plain"
                putExtra(Intent.EXTRA_TEXT, ev.text)
            }
            context.startActivity(Intent.createChooser(send, "Share message"))
        }
    }
    Row(Modifier.fillMaxWidth(), horizontalArrangement = if (isUser) Arrangement.End else Arrangement.Start) {
        if (ev.type == "edit" && ev.edit != null) {
            FileChangeCard(ev.edit)
            return@Row
        }
        if (ev.type == "activity") {
            if (ev.kind == "todo" || ev.todos.isNotEmpty()) TodoCard(ev) else ActivityCard(ev)
            return@Row
        }
        if (isTool) {
            TraceBlock(ev)
            return@Row
        }
        Box {
            Column(
                Modifier
                    .then(if (isUser) Modifier.fillMaxWidth(0.88f) else Modifier.fillMaxWidth())
                    .combinedClickable(
                        onClick = {},
                        onLongClick = { if (ev.text.isNotBlank()) menu = true },
                    )
                    .then(
                        if (isUser) Modifier
                            .clip(RoundedCornerShape(20.dp))
                            .background(Af.chatUser)
                            .padding(horizontal = 16.dp, vertical = 12.dp)
                        else Modifier.padding(horizontal = 8.dp, vertical = 4.dp),
                    ),
            ) {
                ev.attachments.forEach { AttachmentPreview(it) }
                if (ev.text.isNotBlank()) {
                    if (isUser) {
                        Text(ev.text, color = Af.chatText, style = TextStyle(fontSize = 16.sp, lineHeight = 24.sp))
                    } else {
                        AssistantBody(ev.text)
                    }
                }
            }
            DropdownMenu(expanded = menu, onDismissRequest = { menu = false }) {
                DropdownMenuItem(
                    text = { Text("Copy") },
                    leadingIcon = { Icon(Icons.Default.ContentCopy, contentDescription = null, tint = Af.chatText) },
                    onClick = {
                        menu = false
                        copy()
                    },
                )
                DropdownMenuItem(
                    text = { Text("Share") },
                    leadingIcon = { Icon(Icons.Default.Share, contentDescription = null, tint = Af.chatText) },
                    onClick = {
                        menu = false
                        share()
                    },
                )
            }
        }
    }
}

@Composable
private fun AssistantBody(text: String) {
    val parts = remember(text) { splitFencedCode(text) }
    if (parts.none { it.second }) {
        ChatMarkdown(text)
        return
    }
    parts.forEach { (body, code) ->
        if (body.isBlank()) return@forEach
        if (code) CodeBlock(body) else ChatMarkdown(body)
    }
}

@Composable
internal fun ChatMarkdown(text: String) {
    // Parser, flavour, and link handler are remember-keys inside Markdown. New instances reparse.
    val flavour = remember { GFMFlavourDescriptor() }
    val parser = remember(flavour) { MarkdownParser(flavour) }
    val links = remember(text) { ReferenceLinkHandlerImpl() }
    val colors = markdownColor(
        text = Af.chatText,
        codeText = Af.chatText,
        codeBackground = Af.chromePanel,
        inlineCodeText = Af.chatText,
        inlineCodeBackground = Af.chromeSurfaceHi,
        linkText = Af.accent,
        dividerColor = Af.chatBorder,
    )
    val typography = markdownTypography(
        text = TextStyle(color = Af.chatText, fontSize = 16.sp, lineHeight = 26.sp),
        code = AfMono.copy(color = Af.chatText, fontSize = 13.sp, lineHeight = 18.sp),
    )
    Markdown(
        content = text,
        colors = colors,
        typography = typography,
        flavour = flavour,
        parser = parser,
        referenceLinkHandler = links,
    )
}

@Composable
private fun FileChangeCard(edit: FileEdit) {
    var open by remember(edit.path, edit.added, edit.removed) { mutableStateOf(false) }
    val name = edit.path.substringAfterLast('/').ifBlank { edit.path }
    val parent = edit.path.substringBeforeLast('/', "")
    Column(
        Modifier
            .padding(vertical = 4.dp)
            .fillMaxWidth()
            .clip(RoundedCornerShape(12.dp))
            .background(Af.composer)
            .border(1.dp, Af.chatBorder, RoundedCornerShape(12.dp)),
    ) {
        Row(
            Modifier
                .fillMaxWidth()
                .heightIn(min = 52.dp)
                .clickable { open = !open }
                .padding(horizontal = 12.dp, vertical = 8.dp)
                .semantics { contentDescription = if (open) "Collapse $name" else "Expand $name" },
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(if (open) "▾" else "▸", color = Af.chatMuted, fontSize = 14.sp)
            Column(Modifier.padding(start = 8.dp).weight(1f)) {
                Text(name, color = Af.chatText, fontSize = 15.sp, maxLines = 1)
                if (parent.isNotBlank()) {
                    Text(parent, color = Af.chromeFaint, fontSize = 12.sp, maxLines = 1)
                }
            }
            if (edit.status == "added") {
                Text("New", color = Af.accent, fontSize = 12.sp, modifier = Modifier.padding(end = 8.dp))
            }
            if (edit.added > 0) {
                Text("+${edit.added}", color = Af.statusOk, fontSize = 12.sp)
            }
            if (edit.removed > 0) {
                Text(" −${edit.removed}", color = Af.statusBad, fontSize = 12.sp)
            }
        }
        if (open) DiffLines(edit)
    }
}

@Composable
private fun WorkingRow(hint: String) {
    val line = hint.lineSequence().firstOrNull { it.isNotBlank() }?.trim()?.take(80).orEmpty()
    Row(
        Modifier
            .fillMaxWidth()
            .padding(horizontal = 8.dp, vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text("●", color = Af.statusOk, fontSize = 12.sp)
        Text(
            if (line.isBlank()) "Working" else line,
            color = Af.statusOk,
            fontSize = 13.sp,
            fontWeight = FontWeight.Medium,
            maxLines = 1,
            modifier = Modifier.padding(start = 8.dp),
        )
    }
}

@Composable
private fun WorkLine(events: List<TranscriptEvent>, live: Boolean, onOpen: () -> Unit) {
    val stamp = workStamp(events)
    val summary = remember(stamp) { summarizeWork(events) }
    Row(
        Modifier
            .fillMaxWidth()
            .heightIn(min = 40.dp)
            .clip(RoundedCornerShape(8.dp))
            .clickable(onClick = onOpen)
            .padding(horizontal = 8.dp, vertical = 6.dp)
            .semantics { contentDescription = summary.sheetTitle },
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(summary.line, color = Af.chatMuted, fontSize = 14.sp, maxLines = 1, modifier = Modifier.weight(1f, fill = false))
        if (summary.added > 0) {
            Text(" +${summary.added}", color = Af.statusOk, fontSize = 14.sp)
        }
        if (summary.removed > 0) {
            Text(" −${summary.removed}", color = Af.statusBad, fontSize = 14.sp)
        }
        if (live) {
            Text(" · running", color = Af.statusOk, fontSize = 13.sp)
        }
        Text("  ›", color = Af.chromeFaint, fontSize = 16.sp)
    }
}

@Composable
private fun WorkDialog(events: List<TranscriptEvent>, onOpenChild: (String) -> Unit, onClose: () -> Unit) {
    val summary = remember(workStamp(events)) { summarizeWork(events) }
    Dialog(onDismissRequest = onClose) {
        Column(
            Modifier
                .fillMaxWidth()
                .heightIn(max = 560.dp)
                .clip(RoundedCornerShape(18.dp))
                .background(Af.chromeSurface)
                .padding(horizontal = 8.dp, vertical = 8.dp),
        ) {
            Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.fillMaxWidth().padding(bottom = 4.dp)) {
                IconButton(onClick = onClose, modifier = Modifier.size(44.dp).semantics { contentDescription = "Close" }) {
                    Icon(Icons.Default.Close, contentDescription = null, tint = Af.chatMuted)
                }
                Text(
                    summary.sheetTitle,
                    color = Af.chatText,
                    fontSize = 16.sp,
                    fontWeight = FontWeight.Medium,
                    modifier = Modifier.weight(1f),
                )
            }
            Column(Modifier.verticalScroll(rememberScrollState()).padding(bottom = 8.dp)) {
                events.forEach { ev -> WorkDialogRow(ev, onOpenChild) }
            }
        }
    }
}

@Composable
private fun WorkDialogRow(ev: TranscriptEvent, onOpenChild: (String) -> Unit) {
    var open by remember(ev.toolId, ev.text.take(24)) { mutableStateOf(false) }
    val failed = ev.status == "failed" || ev.output.trimEnd().lineSequence().lastOrNull()?.startsWith("exit ") == true
    val (label, detail) = workLabel(ev)
    Column(Modifier.fillMaxWidth()) {
        Row(
            Modifier
                .fillMaxWidth()
                .heightIn(min = 44.dp)
                .clip(RoundedCornerShape(8.dp))
                .clickable { open = !open }
                .padding(horizontal = 12.dp, vertical = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(label, color = if (failed) Af.statusBad else Af.chatText, fontSize = 15.sp)
            if (detail.isNotBlank()) {
                Text(
                    detail,
                    color = if (failed) Af.statusBad else Af.chatMuted,
                    fontSize = 14.sp,
                    maxLines = 1,
                    modifier = Modifier.padding(start = 8.dp).weight(1f),
                )
            } else {
                Spacer(Modifier.weight(1f))
            }
            if (ev.type == "edit" && ev.edit != null) {
                if (ev.edit.added > 0) Text("+${ev.edit.added}", color = Af.statusOk, fontSize = 13.sp)
                if (ev.edit.removed > 0) Text(" −${ev.edit.removed}", color = Af.statusBad, fontSize = 13.sp)
            }
            if (ev.kind == "subagent" && ev.childSession.isNotBlank()) {
                Text(
                    "Open",
                    color = Af.accent,
                    fontSize = 13.sp,
                    modifier = Modifier
                        .padding(start = 8.dp)
                        .clickable { onOpenChild(ev.childSession) }
                        .semantics { contentDescription = "Open subagent" },
                )
            }
        }
        if (open) {
            when {
                ev.type == "edit" && ev.edit != null -> FileChangeCard(ev.edit)
                ev.kind == "todo" || ev.todos.isNotEmpty() -> TodoCard(ev)
                ev.kind == "subagent" && ev.command.isNotBlank() -> Text(
                    ev.command.trim().take(2000),
                    color = Af.chatMuted,
                    fontSize = 13.sp,
                    lineHeight = 18.sp,
                    modifier = Modifier.padding(start = 12.dp, end = 12.dp, bottom = 8.dp),
                )
                ev.output.isNotBlank() || ("thought" in ev.kind.lowercase() && ev.text.isNotBlank()) -> {
                    Text(
                        (if (ev.output.isNotBlank()) ev.output else ev.text).trim().take(4000),
                        color = Af.chatMuted,
                        fontSize = 13.sp,
                        lineHeight = 18.sp,
                        modifier = Modifier.padding(start = 12.dp, end = 12.dp, bottom = 8.dp),
                    )
                }
            }
        }
        if (ev.image.isNotBlank()) {
            val bmp = remember(ev.image) {
                runCatching {
                    val bytes = Base64.decode(ev.image, Base64.DEFAULT)
                    BitmapFactory.decodeByteArray(bytes, 0, bytes.size)
                }.getOrNull()
            }
            if (bmp != null) {
                Image(
                    bmp.asImageBitmap(),
                    contentDescription = ev.text.ifBlank { "Generated image" },
                    modifier = Modifier
                        .padding(horizontal = 12.dp, vertical = 4.dp)
                        .fillMaxWidth()
                        .heightIn(max = 220.dp)
                        .clip(RoundedCornerShape(8.dp)),
                    contentScale = ContentScale.Fit,
                )
            } else if (ev.command.isNotBlank()) {
                Text(ev.command, color = Af.chatMuted, fontSize = 12.sp, modifier = Modifier.padding(horizontal = 12.dp, vertical = 4.dp))
            }
        }
    }
}

@Composable
private fun QuestionCard(prompt: ClientPrompt, onReply: (String, List<AskAnswer>) -> Unit) {
    val questions = prompt.questions
    if (questions.isEmpty()) return
    var step by remember(prompt.id) { mutableStateOf(0) }
    val answers = remember(prompt.id) { mutableStateMapOf<String, AskAnswer>() }
    val q = questions[step.coerceIn(0, questions.lastIndex)]
    var picked by remember(prompt.id, q.id) { mutableStateOf(setOf<String>()) }
    var other by remember(prompt.id, q.id) { mutableStateOf(false) }
    var otherText by remember(prompt.id, q.id) { mutableStateOf("") }
    fun finish(answer: AskAnswer) {
        answers[q.id] = answer
        if (step < questions.lastIndex) {
            step += 1
        } else {
            val all = questions.map { question ->
                answers[question.id] ?: AskAnswer(question.id, emptyList())
            }
            onReply("answered", all)
        }
    }
    Column(
        Modifier
            .fillMaxWidth()
            .padding(horizontal = 8.dp, vertical = 6.dp)
            .clip(RoundedCornerShape(18.dp))
            .background(Af.chromeSurface)
            .border(1.dp, Af.chromeBorder, RoundedCornerShape(18.dp))
            .padding(horizontal = 16.dp, vertical = 14.dp),
    ) {
        Text(q.prompt.ifBlank { prompt.title.ifBlank { "Question" } }, color = Af.chatText, fontSize = 15.sp, lineHeight = 22.sp)
        if (questions.size > 1) {
            Text("${step + 1} of ${questions.size}", color = Af.chromeFaint, fontSize = 12.sp, modifier = Modifier.padding(top = 4.dp))
        }
        Spacer(Modifier.height(12.dp))
        q.options.forEachIndexed { index, opt ->
            val on = picked.contains(opt.id)
            OptionRow(
                badge = "${index + 1}",
                title = optionTitle(opt),
                detail = optionDetail(opt),
                selected = on,
                onClick = {
                    if (q.allowMultiple) {
                        picked = if (on) picked - opt.id else picked + opt.id
                        other = false
                    } else {
                        finish(AskAnswer(q.id, listOf(opt.id)))
                    }
                },
            )
        }
        if (q.allowMultiple && picked.isNotEmpty()) {
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End) {
                Text(
                    "Send",
                    color = Af.chatText,
                    fontSize = 14.sp,
                    fontWeight = FontWeight.Medium,
                    modifier = Modifier
                        .clip(RoundedCornerShape(8.dp))
                        .clickable { finish(AskAnswer(q.id, picked.toList())) }
                        .padding(horizontal = 12.dp, vertical = 8.dp),
                )
            }
        }
        Row(
            Modifier.fillMaxWidth().padding(top = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Row(
                Modifier.weight(1f).clip(RoundedCornerShape(10.dp)).clickable { other = true }.padding(vertical = 8.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Box(
                    Modifier.size(28.dp).clip(RoundedCornerShape(8.dp)).background(Af.chromePanel),
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(Icons.Outlined.Edit, null, tint = Af.chromeMuted, modifier = Modifier.size(16.dp))
                }
                if (other) {
                    BasicTextField(
                        value = otherText,
                        onValueChange = { otherText = it },
                        textStyle = TextStyle(color = Af.chatText, fontSize = 15.sp),
                        singleLine = true,
                        keyboardOptions = KeyboardOptions(imeAction = ImeAction.Send),
                        keyboardActions = KeyboardActions(onSend = {
                            val text = otherText.trim()
                            if (text.isNotEmpty()) finish(AskAnswer(q.id, listOf("other"), text))
                        }),
                        modifier = Modifier.weight(1f).padding(start = 12.dp),
                        decorationBox = { inner ->
                            if (otherText.isEmpty()) Text("Something else", color = Af.chromeFaint, fontSize = 15.sp)
                            inner()
                        },
                    )
                } else {
                    Text("Something else", color = Af.chromeMuted, fontSize = 15.sp, modifier = Modifier.padding(start = 12.dp))
                }
            }
            Text(
                "Skip",
                color = Af.chromeMuted,
                fontSize = 14.sp,
                modifier = Modifier
                    .clip(RoundedCornerShape(8.dp))
                    .clickable { onReply("skipped", emptyList()) }
                    .padding(horizontal = 10.dp, vertical = 8.dp),
            )
        }
    }
}

@Composable
private fun OptionRow(badge: String, title: String, detail: String, selected: Boolean, onClick: () -> Unit) {
    Row(
        Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(12.dp))
            .background(if (selected) Af.chromeSurfaceHi else Color.Transparent)
            .clickable(onClick = onClick)
            .padding(vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            Modifier.size(28.dp).clip(RoundedCornerShape(8.dp)).background(if (selected) Af.chromeBorder else Af.chromePanel),
            contentAlignment = Alignment.Center,
        ) {
            Text(badge, color = Af.chromeMuted, fontSize = 13.sp)
        }
        Column(Modifier.padding(start = 12.dp).weight(1f)) {
            Text(title, color = Af.chatText, fontSize = 15.sp, fontWeight = FontWeight.Medium, lineHeight = 20.sp)
            if (detail.isNotBlank()) {
                Text(detail, color = Af.chromeMuted, fontSize = 13.sp, lineHeight = 18.sp, modifier = Modifier.padding(top = 2.dp))
            }
        }
    }
}

private fun optionTitle(opt: AskChoice): String {
    if (opt.description.isNotBlank()) return opt.label.lineSequence().firstOrNull()?.trim().orEmpty().ifBlank { opt.label }
    return opt.label.lineSequence().firstOrNull()?.trim().orEmpty()
}

private fun optionDetail(opt: AskChoice): String {
    if (opt.description.isNotBlank()) return opt.description.trim()
    return opt.label.lineSequence().drop(1).joinToString("\n").trim()
}

@Composable
private fun PlanCard(prompt: ClientPrompt, onReply: ((String, String) -> Unit)?) {
    val open = prompt.outcome.isEmpty() && onReply != null
    var text by remember(prompt.id) { mutableStateOf(prompt.plan) }
    Column(
        Modifier
            .fillMaxWidth()
            .padding(horizontal = 8.dp, vertical = 6.dp)
            .clip(RoundedCornerShape(12.dp))
            .background(Af.chromeSurface)
            .padding(14.dp),
    ) {
        Text(prompt.name.ifBlank { prompt.title.ifBlank { "Plan" } }, color = Af.chromeText, fontWeight = FontWeight.Medium, fontSize = 16.sp)
        if (!open) {
            Text(
                if (prompt.outcome == "accepted") "Accepted" else "Rejected",
                color = if (prompt.outcome == "accepted") Af.statusOk else Af.chromeMuted,
                fontSize = 12.sp,
                modifier = Modifier.padding(top = 2.dp),
            )
        }
        if (prompt.overview.isNotBlank()) {
            Spacer(Modifier.height(6.dp))
            Text(prompt.overview, color = Af.chromeMuted, fontSize = 14.sp)
        }
        if (open || text.isNotBlank()) {
            Spacer(Modifier.height(8.dp))
            if (open) {
                Text("Edit the plan, then accept or reject.", color = Af.chromeFaint, fontSize = 12.sp)
                Spacer(Modifier.height(6.dp))
                BasicTextField(
                    value = text,
                    onValueChange = { text = it },
                    textStyle = TextStyle(color = Af.chatText, fontSize = 13.sp, lineHeight = 18.sp),
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(min = 96.dp, max = 240.dp)
                        .clip(RoundedCornerShape(10.dp))
                        .background(Af.chromePanel)
                        .padding(10.dp)
                        .verticalScroll(rememberScrollState()),
                )
            } else {
                Text(
                    text.take(4000),
                    color = Af.chromeText,
                    fontSize = 13.sp,
                    lineHeight = 18.sp,
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(max = 220.dp)
                        .verticalScroll(rememberScrollState()),
                )
            }
        }
        prompt.todos.take(8).forEach { todo ->
            Text("• ${todo.content}", color = Af.chromeMuted, fontSize = 13.sp, modifier = Modifier.padding(top = 4.dp))
        }
        if (open) {
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.padding(top = 12.dp)) {
                ActionChip("Accept") { onReply?.invoke("accepted", text) }
                ActionChip("Reject") { onReply?.invoke("rejected", text) }
            }
        }
    }
}

private fun workLabel(ev: TranscriptEvent): Pair<String, String> {
    val first = ev.text.lineSequence().firstOrNull { it.isNotBlank() }?.trim()?.take(72).orEmpty()
    return when {
        "thought" in ev.kind.lowercase() -> "Thought" to first
        ev.type == "edit" && ev.edit != null -> {
            val name = ev.edit.path.substringAfterLast('/').ifBlank { ev.edit.path }
            val verb = if (ev.edit.status == "added") "Created" else if (ev.edit.status == "deleted") "Deleted" else "Edited"
            verb to name
        }
        ev.kind == "execute" -> "Ran" to ev.command.ifBlank { first }
        ev.kind == "read" -> "Read" to ev.command.ifBlank { first }
        ev.kind == "search" -> "Searched" to ev.command.ifBlank { first }
        ev.kind == "fetch" -> "Fetched" to ev.command.ifBlank { first }
        ev.kind == "delete" -> "Deleted" to ev.command.ifBlank { first }
        ev.kind == "todo" -> "Tasks" to ""
        ev.kind == "subagent" -> "Subagent" to first
        ev.kind == "image" -> "Image" to first
        ev.kind == "system" -> "Note" to first
        else -> "Used" to first
    }
}

@Composable
private fun ActivityCard(ev: TranscriptEvent) {
    val running = ev.status == "pending" || ev.status == "in_progress"
    var open by remember(ev.toolId) { mutableStateOf(running) }
    val label = when (ev.kind) {
        "execute" -> "Command"
        "read" -> "Read"
        "search" -> "Search"
        "fetch" -> "Fetch"
        "delete" -> "Delete"
        "edit" -> "Edit"
        else -> if ("thought" in ev.kind.lowercase() || ev.text.isNotBlank()) "Note" else "Tool"
    }
    val headline = ev.command.ifBlank { ev.text.ifBlank { label } }
    val failed = ev.status == "failed" || ev.output.trimEnd().lineSequence().lastOrNull()?.startsWith("exit ") == true
    Column(
        Modifier
            .padding(vertical = 4.dp)
            .fillMaxWidth()
            .clip(RoundedCornerShape(12.dp))
            .background(Af.composer)
            .border(1.dp, Af.chatBorder, RoundedCornerShape(12.dp)),
    ) {
        Row(
            Modifier
                .fillMaxWidth()
                .heightIn(min = 48.dp)
                .clickable { open = !open }
                .padding(horizontal = 12.dp, vertical = 8.dp)
                .semantics { contentDescription = if (open) "Collapse $label" else "Expand $label" },
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(if (open) "▾" else "▸", color = Af.chatMuted, fontSize = 14.sp)
            Column(Modifier.padding(start = 8.dp).weight(1f)) {
                Text(label, color = Af.chatMuted, fontSize = 12.sp)
                Text(headline, color = Af.chatText, fontSize = 14.sp, maxLines = 1, style = AfMono.copy(fontSize = 14.sp))
            }
            Text(
                when {
                    running -> "Running"
                    failed -> "Failed"
                    else -> ""
                },
                color = when {
                    running -> Af.statusOk
                    failed -> Af.statusBad
                    else -> Color.Transparent
                },
                fontSize = 12.sp,
                modifier = Modifier.padding(start = 8.dp),
            )
        }
        if (open && (ev.output.isNotBlank() || ev.command.isNotBlank())) {
            val body = buildString {
                if (ev.kind == "execute" && ev.command.isNotBlank()) append(ev.command)
                if (ev.output.isNotBlank()) {
                    if (isNotEmpty()) append("\n\n")
                    append(ev.output.trimEnd())
                }
            }
            if (body.isNotBlank()) {
                Column(
                    Modifier
                        .padding(start = 12.dp, end = 12.dp, bottom = 10.dp)
                        .fillMaxWidth()
                        .heightIn(max = 240.dp)
                        .clip(RoundedCornerShape(8.dp))
                        .background(Af.chromePanel)
                        .verticalScroll(rememberScrollState())
                        .padding(horizontal = 10.dp, vertical = 8.dp),
                ) {
                    Text(
                        body,
                        style = AfMono.copy(color = Af.chatText, fontSize = 12.sp, lineHeight = 16.sp),
                        modifier = Modifier.horizontalScroll(rememberScrollState()),
                    )
                }
            }
        }
    }
}

@Composable
private fun TodoCard(ev: TranscriptEvent) {
    val running = ev.todos.any { it.status == "in_progress" || it.status == "pending" }
    var open by remember(ev.toolId) { mutableStateOf(running) }
    val done = ev.todos.count { it.status == "completed" }
    Column(
        Modifier
            .padding(vertical = 4.dp)
            .fillMaxWidth()
            .clip(RoundedCornerShape(12.dp))
            .background(Af.composer)
            .border(1.dp, Af.chatBorder, RoundedCornerShape(12.dp)),
    ) {
        Row(
            Modifier
                .fillMaxWidth()
                .heightIn(min = 48.dp)
                .clickable { open = !open }
                .padding(horizontal = 12.dp, vertical = 8.dp)
                .semantics { contentDescription = if (open) "Collapse tasks" else "Expand tasks" },
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(if (open) "▾" else "▸", color = Af.chatMuted, fontSize = 14.sp)
            Text("Tasks", color = Af.chatText, fontSize = 15.sp, modifier = Modifier.padding(start = 8.dp).weight(1f))
            Text("$done/${ev.todos.size}", color = Af.chatMuted, fontSize = 12.sp)
            if (ev.todos.any { it.status == "in_progress" }) {
                Text("Running", color = Af.statusOk, fontSize = 12.sp, modifier = Modifier.padding(start = 8.dp))
            }
        }
        if (open) {
            Column(Modifier.padding(start = 12.dp, end = 12.dp, bottom = 10.dp)) {
                ev.todos.forEach { todo ->
                    val mark = when (todo.status) {
                        "completed" -> "✓"
                        "in_progress" -> "●"
                        "cancelled" -> "–"
                        else -> "○"
                    }
                    val color = when (todo.status) {
                        "completed" -> Af.statusOk
                        "in_progress" -> Af.accent
                        else -> Af.chatMuted
                    }
                    Row(Modifier.fillMaxWidth().padding(vertical = 3.dp), verticalAlignment = Alignment.Top) {
                        Text(mark, color = color, fontSize = 14.sp, modifier = Modifier.width(18.dp))
                        Text(todo.content, color = if (todo.status == "completed") Af.chatMuted else Af.chatText, fontSize = 14.sp)
                    }
                }
            }
        }
    }
}

@Composable
private fun TraceBlock(ev: TranscriptEvent) {
    var open by remember(ev.text) { mutableStateOf(false) }
    val label = traceLabel(ev)
    val preview = ev.text.lineSequence().firstOrNull { it.isNotBlank() }?.trim()?.take(72).orEmpty()
    Column(Modifier.fillMaxWidth().padding(vertical = 2.dp)) {
        Row(
            Modifier
                .fillMaxWidth()
                .heightIn(min = 44.dp)
                .clickable { open = !open }
                .semantics { contentDescription = if (open) "Collapse $label" else "Expand $label" },
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Box(
                Modifier
                    .width(2.dp)
                    .height(16.dp)
                    .clip(RoundedCornerShape(2.dp))
                    .background(Af.accent.copy(alpha = 0.75f)),
            )
            Text(label, color = Af.chatMuted, fontSize = 13.sp, modifier = Modifier.padding(start = 10.dp))
            if (!open && preview.isNotBlank()) {
                Text(
                    preview,
                    color = Af.chromeFaint,
                    fontSize = 13.sp,
                    maxLines = 1,
                    modifier = Modifier.padding(start = 8.dp).weight(1f),
                )
            } else {
                Spacer(Modifier.weight(1f))
            }
            Text(if (open) "Hide" else "Show", color = Af.chromeFaint, fontSize = 12.sp, modifier = Modifier.padding(start = 8.dp))
        }
        if (open) {
            if (looksLikeCode(ev.text)) {
                CodeBlock(stripFence(ev.text))
            } else {
                Text(
                    ev.text.trim(),
                    color = Af.chatMuted,
                    fontSize = 14.sp,
                    lineHeight = 20.sp,
                    modifier = Modifier.padding(start = 12.dp, top = 2.dp, bottom = 6.dp),
                )
            }
        }
    }
}

private data class PaintedLine(val bg: Color, val fg: Color, val mark: String, val text: String)

private fun paintDiffLines(lines: List<DiffLine>): List<PaintedLine> = lines.map { line ->
    val (bg, fg, mark) = when (line.kind) {
        "add" -> Triple(Color(0x332E7D4F), Af.statusOk, "+")
        "del" -> Triple(Color(0x33A34B42), Af.statusBad, "−")
        "more" -> Triple(Color.Transparent, Af.chromeFaint, "…")
        else -> Triple(Color.Transparent, Af.chatMuted, " ")
    }
    PaintedLine(bg, fg, mark, line.text)
}

@Composable
private fun DiffLines(edit: FileEdit) {
    val painted = remember(edit.path, edit.added, edit.removed, edit.lines) { paintDiffLines(edit.lines) }
    Column(
        Modifier
            .fillMaxWidth()
            .heightIn(max = 320.dp)
            .verticalScroll(rememberScrollState())
            .padding(bottom = 8.dp),
    ) {
        painted.forEach { line -> DiffLineRow(line) }
    }
}

@Composable
private fun DiffLineRow(line: PaintedLine) {
    Text(
        "${line.mark} ${line.text}",
        color = line.fg,
        style = AfMono.copy(fontSize = 12.sp, lineHeight = 16.sp),
        modifier = Modifier
            .fillMaxWidth()
            .background(line.bg)
            .horizontalScroll(rememberScrollState())
            .padding(horizontal = 10.dp, vertical = 1.dp),
    )
}

@Composable
private fun CodeBlock(code: String) {
    val body = remember(code) { code.trimEnd() }
    if (body.isEmpty()) return
    Box(
        Modifier
            .padding(start = 12.dp, top = 4.dp, bottom = 8.dp)
            .fillMaxWidth()
            .clip(RoundedCornerShape(12.dp))
            .background(Af.chromePanel)
            .horizontalScroll(rememberScrollState())
            .padding(horizontal = 12.dp, vertical = 10.dp),
    ) {
        Text(body, style = AfMono.copy(color = Af.chatText, fontSize = 13.sp, lineHeight = 18.sp))
    }
}

private fun traceLabel(ev: TranscriptEvent): String {
    val kind = ev.kind.lowercase()
    if ("thought" in kind) return "Thought"
    if (kind == "tool_call" || kind == "tool_call_update") return "Tool"
    return if (looksLikeCode(ev.text)) "Code" else "Thought"
}

private fun looksLikeCode(text: String): Boolean {
    if ("```" in text) return true
    val lines = text.lines().map { it.trim() }.filter { it.isNotEmpty() }
    if (lines.size < 2) return false
    val marks = listOf("if ", "fi", "then", "#!/", "function ", "=>", "const ", "def ", "rm ", "pid=", "{", "}", "for ", "done")
    return lines.count { line -> marks.any { mark -> line.startsWith(mark) || mark in line } } >= 2
}

private fun stripFence(text: String): String {
    val trimmed = text.trim()
    if (!trimmed.startsWith("```")) return trimmed
    val firstBreak = trimmed.indexOf('\n')
    val last = trimmed.lastIndexOf("```")
    if (firstBreak < 0 || last <= firstBreak) return trimmed
    return trimmed.substring(firstBreak + 1, last).trimEnd()
}

private fun splitFencedCode(text: String): List<Pair<String, Boolean>> {
    val out = mutableListOf<Pair<String, Boolean>>()
    var i = 0
    while (i < text.length) {
        val start = text.indexOf("```", i)
        if (start < 0) {
            out += text.substring(i) to false
            break
        }
        if (start > i) out += text.substring(i, start) to false
        val fenceEnd = text.indexOf("```", start + 3)
        if (fenceEnd < 0) {
            out += text.substring(start) to false
            break
        }
        val inner = text.substring(start + 3, fenceEnd)
        val nl = inner.indexOf('\n')
        val code = if (nl >= 0) inner.substring(nl + 1) else inner
        out += code to true
        i = fenceEnd + 3
    }
    return out
}

@Composable
private fun AttachmentPreview(att: Attachment) {
    if (att.mime.startsWith("image/") && att.data.isNotBlank()) {
        val bmp = remember(att.data) {
            runCatching {
                val bytes = Base64.decode(att.data, Base64.DEFAULT)
                BitmapFactory.decodeByteArray(bytes, 0, bytes.size)
            }.getOrNull()
        }
        if (bmp != null) {
            Image(
                bitmap = bmp.asImageBitmap(),
                contentDescription = att.name.ifBlank { "Attachment" },
                modifier = Modifier
                    .fillMaxWidth()
                    .heightIn(max = 220.dp)
                    .clip(RoundedCornerShape(8.dp))
                    .padding(bottom = 8.dp),
                contentScale = ContentScale.Fit,
            )
            return
        }
    }
    Text(att.name.ifBlank { "Attachment" }, color = Af.accent, fontSize = 13.sp, modifier = Modifier.padding(bottom = 6.dp))
}

@Composable
fun ChatComposer(
    sessionId: String,
    draft: ComposerDraft,
    onDraft: (ComposerDraft) -> Unit,
    running: Boolean,
    queued: List<QueuedMessage>,
    onRemoveQueued: (Int) -> Unit,
    onSendQueued: (Int) -> Unit,
    skills: List<CatalogItem>,
    subagents: List<CatalogItem>,
    mcp: List<CatalogItem>,
    sessionMode: String,
    sessionModel: String,
    sessionApproval: String,
    sessionMultitask: Boolean,
    models: List<ModelChoice>,
    onMode: (String) -> Unit,
    onModel: (String) -> Unit,
    onApproval: (String) -> Unit,
    onMultitask: () -> Unit,
    onStop: () -> Unit,
    onSend: (String, String?) -> Unit,
    onSendNow: (String, String?) -> Unit,
    modifier: Modifier = Modifier,
) {
    val context = LocalContext.current
    var field by remember(sessionId) {
        val cursor = if (draft.cursor < 0) draft.text.length else draft.cursor.coerceIn(0, draft.text.length)
        mutableStateOf(TextFieldValue(draft.text, TextRange(cursor)))
    }
    var pending by remember(sessionId) { mutableStateOf(draft.attachments) }
    var mode by remember(sessionId) { mutableStateOf(sessionMode.ifBlank { draft.mode.ifBlank { "agent" } }) }
    var modelOpen by remember(sessionId) { mutableStateOf(false) }
    var modelQuery by remember(sessionId) { mutableStateOf("") }
    LaunchedEffect(sessionMode) {
        if (sessionMode.isNotBlank()) mode = sessionMode
    }
    val composerFocus = remember { FocusRequester() }
    var picker by remember(sessionId) { mutableStateOf<String?>(null) }
    fun publish(text: String = field.text, atts: List<Attachment> = pending, nextMode: String = mode) {
        onDraft(ComposerDraft(text, atts, nextMode, field.selection.end))
    }
    val mention = activeMention(field.text)
    val photoPicker = rememberLauncherForActivityResult(ActivityResultContracts.PickVisualMedia()) { uri ->
        if (uri != null) context.loadAttachment(uri)?.let {
            pending = (pending + it).take(6)
            publish(atts = pending)
        }
    }
    val filePicker = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { uri ->
        if (uri != null) context.loadAttachment(uri)?.let {
            pending = (pending + it).take(6)
            publish(atts = pending)
        }
    }
    val suggestions = when (mention?.kind) {
        "skill" -> skills.filter { it.name.contains(mention.query, true) || it.description.contains(mention.query, true) }
        "subagent" -> subagents.filter { it.name.contains(mention.query, true) || it.description.contains(mention.query, true) }
        "mcp" -> mcp.filter {
            it.name.contains(mention.query, true) ||
                it.server.contains(mention.query, true) ||
                it.description.contains(mention.query, true)
        }
        else -> emptyList()
    }
    val queuedScroll = rememberScrollState()
    Column(
        modifier
            .fillMaxWidth()
            .background(Af.chatBg)
            .imePadding()
            .padding(start = 12.dp, end = 12.dp, bottom = 10.dp, top = 4.dp),
    ) {
        if (modelOpen) {
            val shown = models.filter {
                modelQuery.isBlank() || it.id.contains(modelQuery, true) || it.name.contains(modelQuery, true)
            }
            Column(
                Modifier
                    .weight(1f, fill = false)
                    .fillMaxWidth()
                    .heightIn(max = 280.dp)
                    .padding(bottom = 8.dp)
                    .clip(RoundedCornerShape(16.dp))
                    .background(Af.composer)
                    .border(1.dp, Af.chatBorder, RoundedCornerShape(16.dp)),
            ) {
                BasicTextField(
                    value = modelQuery,
                    onValueChange = { modelQuery = it },
                    textStyle = TextStyle(color = Af.chatText, fontSize = 15.sp),
                    cursorBrush = SolidColor(Af.accent),
                    modifier = Modifier.fillMaxWidth().padding(horizontal = 14.dp, vertical = 12.dp),
                    decorationBox = { inner ->
                        Box {
                            if (modelQuery.isEmpty()) Text("Search models", color = Af.chromeFaint, fontSize = 15.sp)
                            inner()
                        }
                    },
                )
                LazyColumn(Modifier.weight(1f)) {
                    item {
                        ModelRow("Auto", "Default", sessionModel.isBlank() || sessionModel == "auto") {
                            onModel("auto")
                            modelOpen = false
                        }
                    }
                    items(shown.size, key = { i -> shown[i].id }) { i ->
                        val item = shown[i]
                        if (item.id == "auto") return@items
                        ModelRow(item.name, item.id, item.id == sessionModel) {
                            onModel(item.id)
                            modelOpen = false
                        }
                    }
                }
            }
        }
        if (picker != null) {
            val items = when (picker) {
                "skill" -> skills.map { it.copy(kind = "skill") }
                "mcp" -> mcp
                else -> subagents.map { it.copy(kind = "subagent") }
            }
            CatalogList(
                title = when (picker) {
                    "skill" -> "Skills"
                    "mcp" -> "MCP"
                    else -> "Agents"
                },
                items = items,
                onPick = { item ->
                    val token = mentionToken(item)
                    val base = field.text.trimEnd()
                    val text = (if (base.isEmpty()) token else "$base $token") + " "
                    field = TextFieldValue(text, TextRange(text.length))
                    publish(text = text)
                    picker = null
                    composerFocus.requestFocus()
                },
                grouped = picker == "mcp",
                modifier = Modifier.weight(1f, fill = false),
            )
        } else if (mention != null) {
            CatalogList(
                title = when (mention.kind) {
                    "skill" -> "Skills"
                    "mcp" -> "MCP"
                    else -> "Agents"
                },
                items = suggestions,
                onPick = { item ->
                    val token = mentionToken(item)
                    val text = field.text.substring(0, mention.start) + token + " "
                    field = TextFieldValue(text, TextRange(text.length))
                    publish(text = text)
                    composerFocus.requestFocus()
                },
                grouped = mention.kind == "mcp",
                modifier = Modifier.weight(1f, fill = false),
            )
        }
        if (queued.isNotEmpty()) {
            Column(
                Modifier
                    .weight(1f, fill = false)
                    .fillMaxWidth()
                    .heightIn(max = 132.dp)
                    .verticalScroll(queuedScroll)
                    .padding(bottom = 6.dp),
                verticalArrangement = Arrangement.spacedBy(4.dp),
            ) {
                queued.forEachIndexed { index, item ->
                    Row(
                        Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(12.dp))
                            .background(Af.chromeSurface)
                            .padding(start = 12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text("Queued", color = Af.statusWarn, fontSize = 12.sp)
                        Text(
                            item.text,
                            color = Af.chatText,
                            fontSize = 14.sp,
                            maxLines = 1,
                            modifier = Modifier.padding(start = 8.dp).weight(1f),
                        )
                        Text(
                            "Now",
                            color = Af.chatText,
                            fontSize = 13.sp,
                            modifier = Modifier
                                .clip(RoundedCornerShape(999.dp))
                                .border(1.dp, Af.chatBorder, RoundedCornerShape(999.dp))
                                .clickable { onSendQueued(index) }
                                .padding(horizontal = 12.dp, vertical = 8.dp)
                                .semantics { contentDescription = "Send queued message now" },
                        )
                        IconButton(
                            onClick = { onRemoveQueued(index) },
                            modifier = Modifier.size(40.dp).semantics { contentDescription = "Remove queued message" },
                        ) {
                            Icon(Icons.Default.Close, contentDescription = null, tint = Af.chatMuted, modifier = Modifier.size(16.dp))
                        }
                    }
                }
            }
        }
        Box(Modifier.fillMaxWidth(), contentAlignment = Alignment.Center) {
            Column(
                Modifier
                    .widthIn(max = 720.dp)
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(26.dp))
                    .background(Af.composer)
                    .border(1.dp, Af.chatBorder, RoundedCornerShape(26.dp))
                    .padding(horizontal = 6.dp, vertical = 6.dp),
            ) {
                Row(
                    Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()).padding(start = 8.dp, top = 4.dp, bottom = 2.dp),
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    ComposerChip(mode.replaceFirstChar { it.uppercase() }, "Mode $mode") {
                        mode = when (mode) {
                            "agent" -> "plan"
                            "plan" -> "ask"
                            else -> "agent"
                        }
                        publish(nextMode = mode)
                        onMode(mode)
                    }
                    ComposerChip(
                        if (sessionMultitask) "Multitask on" else "Multitask",
                        if (sessionMultitask) "Multitask is on" else "Multitask is off",
                        on = sessionMultitask,
                        onClick = onMultitask,
                    )
                    ComposerChip(modelLabel(sessionModel, models), "Model") {
                        modelOpen = !modelOpen
                        modelQuery = ""
                    }
                    ComposerChip(
                        when (sessionApproval) {
                            "force" -> "Run"
                            "auto" -> "Auto"
                            else -> "Ask"
                        },
                        when (sessionApproval) {
                            "force" -> "Run tools without asking"
                            "auto" -> "Auto-review on the next agent start"
                            else -> "Ask before tools"
                        },
                    ) {
                        onApproval(
                            when (sessionApproval) {
                                "force" -> "auto"
                                "auto" -> "ask"
                                else -> "force"
                            },
                        )
                    }
                }
                if (pending.isNotEmpty()) {
                    Row(
                        Modifier.horizontalScroll(rememberScrollState()).padding(start = 8.dp, top = 6.dp, bottom = 4.dp),
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        pending.forEach { att ->
                            Row(
                                Modifier
                                    .clip(RoundedCornerShape(999.dp))
                                    .background(Af.chromeSurfaceHi)
                                    .padding(start = 12.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Text(att.name, color = Af.chatText, fontSize = 13.sp, maxLines = 1, modifier = Modifier.widthIn(max = 140.dp))
                                IconButton(
                                    onClick = {
                                        pending = pending.filterNot { it == att }
                                        publish(atts = pending)
                                    },
                                    modifier = Modifier.size(40.dp).semantics { contentDescription = "Remove ${att.name}" },
                                ) {
                                    Icon(Icons.Default.Close, contentDescription = null, tint = Af.chatMuted, modifier = Modifier.size(16.dp))
                                }
                            }
                        }
                    }
                }
                BasicTextField(
                    value = field,
                    onValueChange = {
                        field = it
                        publish(text = it.text)
                    },
                    textStyle = TextStyle(color = Af.chatText, fontSize = 16.sp, lineHeight = 22.sp),
                    cursorBrush = SolidColor(Af.accent),
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(min = 44.dp, max = 160.dp)
                        .padding(horizontal = 12.dp, vertical = 8.dp)
                        .focusRequester(composerFocus),
                    decorationBox = { inner ->
                        Box {
                            if (field.text.isEmpty()) Text("Message", color = Af.chromeFaint, fontSize = 16.sp)
                            inner()
                        }
                    },
                )
                val canSend = field.text.isNotBlank() || pending.isNotEmpty()
                fun clearAnd(send: (String, String?) -> Unit) {
                    val text = field.text.trim()
                    if (text.isEmpty() && pending.isEmpty()) return
                    val json = if (pending.isEmpty()) null else attachmentsJson(pending)
                    field = TextFieldValue("")
                    pending = emptyList()
                    publish(text = "", atts = emptyList())
                    send(text.ifBlank { "See attached." }, json)
                }
                Row(
                    Modifier.fillMaxWidth().padding(start = 4.dp, end = 4.dp, bottom = 2.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Row(
                        Modifier.weight(1f).horizontalScroll(rememberScrollState()),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        ComposerIcon(Icons.Outlined.Image, "Attach photo") {
                            photoPicker.launch(
                                androidx.activity.result.PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly),
                            )
                        }
                        ComposerIcon(Icons.Outlined.Description, "Attach file") { filePicker.launch(arrayOf("*/*")) }
                        ComposerMark("/", "Skills", picker == "skill") {
                            picker = if (picker == "skill") null else "skill"
                        }
                        ComposerMark("@", "Agents", picker == "subagent") {
                            picker = if (picker == "subagent") null else "subagent"
                        }
                        ComposerMark("#", "MCP", picker == "mcp") {
                            picker = if (picker == "mcp") null else "mcp"
                        }
                    }
                    if (running) {
                        IconButton(onClick = onStop, modifier = Modifier.size(40.dp).semantics { contentDescription = "Stop agent" }) {
                            Icon(Icons.Default.Stop, contentDescription = null, tint = Af.chatText, modifier = Modifier.size(20.dp))
                        }
                    }
                    if (running && canSend) {
                        Text(
                            "Now",
                            color = Af.chatText,
                            fontSize = 13.sp,
                            modifier = Modifier
                                .padding(end = 4.dp)
                                .clip(RoundedCornerShape(999.dp))
                                .border(1.dp, Af.chatBorder, RoundedCornerShape(999.dp))
                                .clickable { clearAnd(onSendNow) }
                                .padding(horizontal = 12.dp, vertical = 8.dp)
                                .semantics { contentDescription = "Send now" },
                        )
                    }
                    Box(
                        Modifier
                            .padding(4.dp)
                            .size(36.dp)
                            .clip(CircleShape)
                            .background(if (canSend) Af.accent else Af.chromeSurfaceHi)
                            .clickable(enabled = canSend) { clearAnd(if (running) onSend else onSend) }
                            .semantics { contentDescription = if (running) "Queue message" else "Send" },
                        contentAlignment = Alignment.Center,
                    ) {
                        Icon(
                            Icons.AutoMirrored.Filled.Send,
                            contentDescription = null,
                            tint = if (canSend) Color(0xFF141414) else Af.chromeFaint,
                            modifier = Modifier.size(18.dp),
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun ComposerIcon(
    icon: androidx.compose.ui.graphics.vector.ImageVector,
    label: String,
    onClick: () -> Unit,
) {
    IconButton(onClick = onClick, modifier = Modifier.size(40.dp).semantics { contentDescription = label }) {
        Icon(icon, contentDescription = null, tint = Af.chatMuted, modifier = Modifier.size(22.dp))
    }
}

@Composable
private fun ComposerChip(label: String, description: String, on: Boolean = false, onClick: () -> Unit) {
    Text(
        label,
        color = if (on) Af.accent else Af.chatText,
        fontSize = 13.sp,
        maxLines = 1,
        modifier = Modifier
            .clip(RoundedCornerShape(999.dp))
            .background(Af.chromeSurfaceHi)
            .clickable(onClick = onClick)
            .padding(horizontal = 12.dp, vertical = 8.dp)
            .semantics { contentDescription = description },
    )
}

private fun modelLabel(id: String, models: List<ModelChoice>): String {
    if (id.isBlank() || id == "auto") return "Auto"
    val name = models.firstOrNull { it.id == id }?.name?.substringBefore(" (") ?: id
    return if (name.length > 22) name.take(20) + "…" else name
}

@Composable
private fun ModelRow(title: String, detail: String, selected: Boolean, onClick: () -> Unit) {
    Column(
        Modifier
            .fillMaxWidth()
            .heightIn(min = 48.dp)
            .clickable(onClick = onClick)
            .padding(horizontal = 14.dp, vertical = 8.dp),
    ) {
        Text(title, color = if (selected) Af.statusOk else Af.chatText, fontSize = 15.sp, maxLines = 1)
        if (detail.isNotBlank() && detail != title) {
            Text(detail, color = Af.chatMuted, fontSize = 12.sp, maxLines = 1)
        }
    }
}

@Composable
private fun ComposerMark(mark: String, label: String, selected: Boolean, onClick: () -> Unit) {
    Box(
        Modifier
            .padding(horizontal = 2.dp)
            .size(40.dp)
            .clip(CircleShape)
            .background(if (selected) Af.chromeSurfaceHi else Color.Transparent)
            .clickable(onClick = onClick)
            .semantics { contentDescription = label },
        contentAlignment = Alignment.Center,
    ) {
        Text(mark, color = if (selected) Af.chatText else Af.chatMuted, fontSize = 16.sp, fontWeight = FontWeight.Medium)
    }
}

private data class Mention(val kind: String, val query: String, val start: Int)

private fun activeMention(text: String): Mention? {
    val match = Regex("""(?:^|\s)([/@#])([^\s/@#]*)$""").find(text) ?: return null
    val mark = match.groups[1] ?: return null
    return Mention(
        kind = when (mark.value) {
            "/" -> "skill"
            "#" -> "mcp"
            else -> "subagent"
        },
        query = match.groupValues[2],
        start = mark.range.first,
    )
}

private fun mcpStatusText(status: String): String = when (status.lowercase()) {
    "ready" -> "Ready"
    "configured", "" -> "Checking"
    "requires_authentication", "requires authentication" -> "Needs login"
    "disabled" -> "Disabled"
    "unapproved" -> "Not approved"
    else -> status
}

private fun mentionToken(item: CatalogItem): String = when (item.kind) {
    "skill" -> "/${item.name}"
    "mcp" -> if (item.server.isNotBlank() && item.name != item.server) "#${item.server}/${item.name}" else "#${item.name}"
    else -> "@${item.name}"
}

@Composable
private fun CatalogList(
    title: String,
    items: List<CatalogItem>,
    onPick: (CatalogItem) -> Unit,
    grouped: Boolean,
    modifier: Modifier = Modifier,
) {
    Column(
        modifier
            .fillMaxWidth()
            .heightIn(max = 260.dp)
            .padding(bottom = 8.dp)
            .clip(RoundedCornerShape(16.dp))
            .background(Af.composer)
            .border(1.dp, Af.chatBorder, RoundedCornerShape(16.dp)),
    ) {
        Text(title, color = Af.chatMuted, fontSize = 12.sp, modifier = Modifier.padding(start = 14.dp, top = 10.dp, bottom = 4.dp))
        if (items.isEmpty()) {
            Text(
                if (title == "MCP") "No MCP servers configured." else "None available yet.",
                color = Af.chromeFaint,
                modifier = Modifier.padding(horizontal = 14.dp, vertical = 12.dp),
            )
            return@Column
        }
        LazyColumn(Modifier.weight(1f)) {
            items(items.size, key = { i -> "${items[i].kind}-${items[i].server}-${items[i].name}-$i" }) { i ->
                val item = items[i]
                if (grouped && item.kind == "mcp" && (i == 0 || items[i - 1].server != item.server)) {
                    Text(
                        item.server.ifBlank { item.name } + "  ·  " + mcpStatusText(item.status),
                        color = if (item.status.equals("ready", true)) Af.statusOk else Af.statusWarn,
                        fontSize = 12.sp,
                        modifier = Modifier.padding(start = 14.dp, top = 8.dp, bottom = 2.dp),
                    )
                }
                Column(
                    Modifier
                        .fillMaxWidth()
                        .heightIn(min = 48.dp)
                        .clickable { onPick(item) }
                        .padding(horizontal = 14.dp, vertical = 8.dp),
                ) {
                    Text(mentionToken(item), color = Af.chatText, fontSize = 15.sp)
                    val detail = when {
                        item.kind == "mcp" && item.name == item.server -> mcpStatusText(item.status)
                        item.description.isNotBlank() -> item.description
                        else -> ""
                    }
                    if (detail.isNotBlank()) {
                        Text(detail, color = Af.chatMuted, fontSize = 13.sp, maxLines = 2)
                    }
                }
            }
        }
    }
}

private fun attachmentsJson(items: List<Attachment>): String {
    val arr = JSONArray()
    items.forEach { a ->
        arr.put(JSONObject().put("name", a.name).put("mime", a.mime).put("data", a.data))
    }
    return arr.toString()
}

private fun android.content.Context.loadAttachment(uri: Uri): Attachment? = runCatching {
    val mime = contentResolver.getType(uri) ?: "application/octet-stream"
    val name = uri.lastPathSegment?.substringAfterLast('/') ?: "attachment"
    if (mime.startsWith("image/")) {
        val raw = contentResolver.openInputStream(uri)?.use { it.readBytes() } ?: return null
        val bmp = BitmapFactory.decodeByteArray(raw, 0, raw.size) ?: return null
        val scaled = scaleDown(bmp, 1600)
        val out = ByteArrayOutputStream()
        scaled.compress(Bitmap.CompressFormat.JPEG, 80, out)
        if (scaled !== bmp) scaled.recycle()
        Attachment(name = name.substringBeforeLast('.') + ".jpg", mime = "image/jpeg", data = Base64.encodeToString(out.toByteArray(), Base64.NO_WRAP))
    } else {
        val bytes = contentResolver.openInputStream(uri)?.use { it.readBytes() } ?: return null
        val capped = if (bytes.size > 200_000) bytes.copyOf(200_000) else bytes
        Attachment(name = name, mime = mime, data = Base64.encodeToString(capped, Base64.NO_WRAP))
    }
}.getOrNull()

private fun scaleDown(src: Bitmap, maxEdge: Int): Bitmap {
    val w = src.width
    val h = src.height
    val edge = maxOf(w, h)
    if (edge <= maxEdge) return src
    val scale = maxEdge.toFloat() / edge
    return Bitmap.createScaledBitmap(src, (w * scale).toInt().coerceAtLeast(1), (h * scale).toInt().coerceAtLeast(1), true)
}
