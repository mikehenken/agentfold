package dev.agentfold.app.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectDragGestures
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Send
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Computer
import androidx.compose.material.icons.filled.Inbox
import androidx.compose.material.icons.filled.Menu
import androidx.compose.material.icons.filled.MoreVert
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material.icons.filled.Stop
import androidx.compose.material.icons.outlined.Difference
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.window.Dialog
import android.widget.Toast
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.foundation.Canvas
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Paint
import android.graphics.Path as AndroidPath
import android.util.Base64
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts.PickVisualMedia
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.IntSize
import java.io.ByteArrayOutputStream
import kotlin.math.min
import kotlin.math.roundToInt
import dev.agentfold.app.AppState
import dev.agentfold.app.data.ChildSession
import dev.agentfold.app.data.DirEntry
import dev.agentfold.app.data.HostProfile
import dev.agentfold.app.data.SessionSummary
import dev.agentfold.app.ui.theme.Af
import dev.agentfold.app.ui.theme.AfMono
import java.util.UUID

@Composable
fun StatusChip(status: String) {
    val (color, label) = when (status) {
        "running" -> Af.statusOk to "Running"
        "needs_you" -> Af.statusWarn to "Needs you"
        "ready_review" -> Af.accent to "Review"
        "done" -> Af.chromeMuted to "Done"
        else -> Af.chromeFaint to status
    }
    Text(
        label,
        color = color,
        fontSize = 12.sp,
        fontWeight = FontWeight.Medium,
        modifier = Modifier
            .clip(RoundedCornerShape(999.dp))
            .background(color.copy(alpha = 0.12f))
            .padding(horizontal = 10.dp, vertical = 4.dp),
    )
}

@Composable
fun InboxScreen(state: AppState, onOpen: (String) -> Unit, onNew: () -> Unit) {
    Column(Modifier.fillMaxSize().background(Af.chatBg)) {
        Column(Modifier.fillMaxWidth().padding(start = 20.dp, end = 20.dp, top = 20.dp, bottom = 8.dp)) {
            Text("Agentfold", color = Af.chatText, fontSize = 22.sp, fontWeight = FontWeight.Medium)
            Text(
                when {
                    state.connecting -> "Connecting…"
                    state.health?.ok == true -> "Ready"
                    else -> "Bridge offline"
                },
                color = Af.chatMuted,
                fontSize = 13.sp,
            )
        }
        if (state.health?.ok != true) {
            Row(
                Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 12.dp, vertical = 4.dp)
                    .heightIn(min = 48.dp)
                    .clip(RoundedCornerShape(12.dp))
                    .clickable(enabled = !state.connecting) { state.connectLocal() }
                    .padding(horizontal = 8.dp)
                    .semantics { contentDescription = "Connect" },
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text("Connect", color = Af.chatText, fontSize = 16.sp)
            }
        }
        Row(
            Modifier
                .fillMaxWidth()
                .padding(horizontal = 12.dp, vertical = 4.dp)
                .heightIn(min = 48.dp)
                .clip(RoundedCornerShape(12.dp))
                .clickable(onClick = onNew)
                .padding(horizontal = 8.dp)
                .semantics { contentDescription = "New chat" },
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Icon(Icons.Default.Add, contentDescription = null, tint = Af.chatText)
            Spacer(Modifier.width(12.dp))
            Text("New chat", color = Af.chatText, fontSize = 16.sp)
        }
        state.error?.let {
            Text(
                it,
                color = Af.statusBad,
                modifier = Modifier.padding(horizontal = 20.dp, vertical = 8.dp),
            )
        }
        if (state.health?.ok != true) {
            SetupSteps()
        }
        Text(
            "Recents",
            color = Af.chromeFaint,
            fontSize = 12.sp,
            modifier = Modifier.padding(start = 20.dp, top = 16.dp, bottom = 4.dp),
        )
        LazyColumn(contentPadding = PaddingValues(bottom = 24.dp)) {
            if (state.sessions.isEmpty()) {
                item {
                    Text(
                        "Chats you start show up here.",
                        color = Af.chatMuted,
                        modifier = Modifier.padding(horizontal = 20.dp, vertical = 12.dp),
                    )
                }
            }
            items(
                count = state.sessions.size,
                key = { i -> "sess-${state.sessions[i].id}-$i" },
            ) { i ->
                SessionRow(state.sessions[i]) { onOpen(state.sessions[i].id) }
            }
        }
    }
}

@Composable
fun SessionSidebar(
    state: AppState,
    pane: String,
    onSelectPane: (String) -> Unit,
    onOpen: (String) -> Unit,
    onOpenReview: (String) -> Unit = { _ -> },
    onNew: () -> Unit,
    onCollapse: (() -> Unit)? = null,
) {
    val selectedId = state.currentSession?.id
    val host = if (state.activeHost.kind == "local") "localhost" else state.activeHost.name.ifBlank { "remote" }
    var showArchived by rememberSaveable { mutableStateOf(false) }
    Column(Modifier.fillMaxSize().background(Af.chromeBg)) {
        Row(
            Modifier.fillMaxWidth().padding(start = 20.dp, top = 8.dp, end = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Column(Modifier.weight(1f)) {
                Text("Chats", color = Af.chatText, fontSize = 20.sp, fontWeight = FontWeight.Medium)
                Text(
                    when {
                        state.connecting -> "Connecting…"
                        state.health?.ok == true -> host
                        else -> "Bridge offline"
                    },
                    color = Af.chromeFaint,
                    fontSize = 13.sp,
                    modifier = Modifier.padding(top = 2.dp, bottom = 8.dp),
                )
            }
            if (onCollapse != null) {
                IconButton(
                    onClick = onCollapse,
                    modifier = Modifier.size(48.dp).semantics { contentDescription = "Collapse sidebar" },
                ) {
                    Icon(Icons.AutoMirrored.Filled.ArrowBack, null, tint = Af.chatMuted)
                }
            }
        }
        if (state.health?.ok != true) {
            Text(
                "Connect",
                color = Af.chatText,
                fontSize = 15.sp,
                modifier = Modifier
                    .padding(horizontal = 12.dp, vertical = 2.dp)
                    .clip(RoundedCornerShape(10.dp))
                    .clickable(enabled = !state.connecting) { state.connectLocal() }
                    .padding(horizontal = 8.dp, vertical = 10.dp)
                    .semantics { contentDescription = "Connect" },
            )
        }
        Row(
            Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()).padding(horizontal = 12.dp, vertical = 4.dp),
            horizontalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            val open = state.sessions.firstOrNull { it.id == selectedId }
            val reviewLabel = when {
                open == null || open.changes == 0 -> "Files"
                open.added > 0 || open.removed > 0 -> "+${open.added} −${open.removed}"
                else -> "Files ${open.changes}"
            }
            listOf(
                Dest.Hosts to "Hosts",
                Dest.Review to reviewLabel,
                Dest.Settings to "Settings",
            ).forEach { (id, label) ->
                val on = if (id == Dest.Review) state.sessionTool == "review" else pane == id
                Text(
                    label,
                    color = if (on) Af.chatText else Af.chromeFaint,
                    fontSize = 13.sp,
                    modifier = Modifier
                        .clip(RoundedCornerShape(999.dp))
                        .background(if (on) Af.chromeSurface else Color.Transparent)
                        .clickable { onSelectPane(id) }
                        .padding(horizontal = 10.dp, vertical = 6.dp)
                        .semantics { contentDescription = if (id == Dest.Review) "Files changed" else label },
                )
            }
        }
        state.error?.let {
            Text(it, color = Af.statusBad, fontSize = 13.sp, modifier = Modifier.padding(horizontal = 20.dp, vertical = 6.dp))
        }
        LazyColumn(Modifier.weight(1f), contentPadding = PaddingValues(bottom = 8.dp)) {
            if (state.sessions.isEmpty()) {
                item {
                    Text(
                        if (state.archivedSessions.isEmpty()) "Chats you start show up here." else "No active chats.",
                        color = Af.chatMuted,
                        fontSize = 14.sp,
                        modifier = Modifier.padding(horizontal = 20.dp, vertical = 12.dp),
                    )
                }
            }
            items(count = state.sessions.size, key = { i -> "side-${state.sessions[i].id}-$i" }) { i ->
                val s = state.sessions[i]
                SidebarSessionRow(
                    s,
                    selected = s.id == selectedId,
                    host = host,
                    onClick = { onOpen(s.id) },
                    onReview = { onOpenReview(s.id) },
                    onOpenChild = { childId -> state.openChild(childId, s.id) },
                    onRefreshChildren = { state.refreshChildren(s.id) },
                    onArchive = { state.setArchived(s.id, true) },
                    onDelete = { state.deleteSession(s.id) },
                )
            }
            if (state.archivedSessions.isNotEmpty()) {
                item(key = "archived-header") {
                    Text(
                        if (showArchived) "Archived" else "Archived · ${state.archivedSessions.size}",
                        color = Af.chromeFaint,
                        fontSize = 13.sp,
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable { showArchived = !showArchived }
                            .padding(horizontal = 20.dp, vertical = 12.dp)
                            .semantics { contentDescription = if (showArchived) "Hide archived chats" else "Show archived chats" },
                    )
                }
                if (showArchived) {
                    items(count = state.archivedSessions.size, key = { i -> "arch-${state.archivedSessions[i].id}-$i" }) { i ->
                        val s = state.archivedSessions[i]
                        SidebarSessionRow(
                            s,
                            selected = s.id == selectedId,
                            host = host,
                            onClick = { onOpen(s.id) },
                            onReview = { onOpenReview(s.id) },
                            onOpenChild = { childId -> state.openChild(childId, s.id) },
                            onRefreshChildren = { state.refreshChildren(s.id) },
                            onArchive = { state.setArchived(s.id, false) },
                            onDelete = { state.deleteSession(s.id) },
                        )
                    }
                }
            }
        }
        Box(Modifier.fillMaxWidth().padding(bottom = 16.dp, top = 8.dp), contentAlignment = Alignment.Center) {
            Row(
                Modifier
                    .clip(RoundedCornerShape(999.dp))
                    .background(Color.White)
                    .clickable(onClick = onNew)
                    .padding(horizontal = 18.dp, vertical = 12.dp)
                    .semantics { contentDescription = "New session" },
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text("+", color = Color.Black, fontSize = 16.sp, fontWeight = FontWeight.Medium)
                Spacer(Modifier.width(8.dp))
                Text("New session", color = Color.Black, fontSize = 15.sp, fontWeight = FontWeight.Medium)
            }
        }
    }
}

@Composable
private fun SidebarSessionRow(
    s: SessionSummary,
    selected: Boolean,
    host: String,
    onClick: () -> Unit,
    onReview: () -> Unit,
    onOpenChild: (String) -> Unit,
    onRefreshChildren: () -> Unit,
    onArchive: () -> Unit,
    onDelete: () -> Unit,
) {
    val status = when (s.status) {
        "running" -> "Running"
        "needs_you" -> "Needs you"
        "dropped" -> "Dropped"
        else -> ""
    }
    val preview = s.preview.lineSequence().firstOrNull { it.isNotBlank() }?.trim()?.take(42).orEmpty()
    var menu by remember(s.id) { mutableStateOf(false) }
    var confirmDelete by remember(s.id) { mutableStateOf(false) }
    Row(
        Modifier
            .fillMaxWidth()
            .padding(horizontal = 8.dp, vertical = 2.dp)
            .clip(RoundedCornerShape(12.dp))
            .background(if (selected) Af.chromeSurface else Color.Transparent),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(
            Modifier
                .weight(1f)
                .padding(start = 12.dp, top = 10.dp, bottom = 10.dp),
        ) {
            Column(
                Modifier
                    .fillMaxWidth()
                    .clickable(onClick = onClick)
                    .semantics { contentDescription = s.title.ifBlank { "Chat" } },
            ) {
                Text(s.title.ifBlank { "New chat" }, color = Af.chatText, fontSize = 15.sp, maxLines = 1)
                Text(
                    when {
                        (s.status == "running" || s.live) && preview.isNotBlank() -> preview
                        status.isBlank() && !s.live -> host
                        s.live && status.isBlank() -> "Running · $host"
                        else -> "$status · $host"
                    },
                    color = if (s.status == "running" || s.live) Af.statusOk else Af.chromeFaint,
                    fontSize = 12.sp,
                    maxLines = 1,
                )
            }
        if (s.children.isNotEmpty()) {
            var open by rememberSaveable(s.id) { mutableStateOf(false) }
            val n = s.children.size
            val label = if (n == 1) "1 subagent" else "$n subagents"
            Text(
                if (open) "Hide $label" else label,
                color = Af.accent,
                fontSize = 13.sp,
                modifier = Modifier
                    .padding(top = 6.dp)
                    .clip(RoundedCornerShape(8.dp))
                    .clickable { open = !open }
                    .padding(vertical = 4.dp)
                    .semantics { contentDescription = if (open) "Hide subagents" else "Show subagents" },
            )
            if (open) {
                LaunchedEffect(s.id) { onRefreshChildren() }
                childrenNewestFirst(s.children).forEach { child ->
                    val name = child.title.ifBlank { "Subagent" }
                    val age = relativeAge(child.updatedAt)
                    Row(
                        Modifier.padding(top = 4.dp, start = 8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(
                            name,
                            color = Af.accent,
                            fontSize = 13.sp,
                            maxLines = 1,
                            modifier = Modifier
                                .weight(1f, fill = false)
                                .clip(RoundedCornerShape(8.dp))
                                .then(
                                    if (child.id.isNotBlank()) {
                                        Modifier.clickable {
                                            onRefreshChildren()
                                            onOpenChild(child.id)
                                        }
                                    } else {
                                        Modifier
                                    },
                                )
                                .padding(vertical = 4.dp)
                                .semantics {
                                    contentDescription = if (child.id.isNotBlank()) "Open subagent $name" else name
                                },
                        )
                        if (age.isNotBlank()) {
                            Text(
                                age,
                                color = Af.chromeFaint,
                                fontSize = 11.sp,
                                maxLines = 1,
                                modifier = Modifier.padding(start = 6.dp),
                            )
                        }
                        if (child.type == "in_progress") {
                            Text(
                                "Running",
                                color = Af.statusOk,
                                fontSize = 12.sp,
                                modifier = Modifier.padding(start = 8.dp),
                            )
                        }
                    }
                }
            }
        }
        }
        if (s.changes > 0) {
            Text(
                if (s.added == 0 && s.removed == 0) "${s.changes}" else "+${s.added} −${s.removed}",
                color = Af.statusOk,
                fontSize = 12.sp,
                modifier = Modifier
                    .clip(RoundedCornerShape(999.dp))
                    .clickable(onClick = onReview)
                    .padding(horizontal = 8.dp, vertical = 6.dp)
                    .semantics { contentDescription = "Review changes" },
            )
        }
        Text(relativeAge(s.updatedAt), color = Af.chromeFaint, fontSize = 12.sp, modifier = Modifier.padding(start = 4.dp))
        Box {
            IconButton(
                onClick = { menu = true },
                modifier = Modifier.size(40.dp).semantics { contentDescription = "Chat menu" },
            ) {
                Icon(Icons.Default.MoreVert, null, tint = Af.chromeFaint)
            }
            DropdownMenu(expanded = menu, onDismissRequest = { menu = false }) {
                DropdownMenuItem(
                    text = { Text(if (s.archived) "Unarchive" else "Archive") },
                    onClick = {
                        menu = false
                        onArchive()
                    },
                )
                DropdownMenuItem(
                    text = { Text("Delete") },
                    onClick = {
                        menu = false
                        confirmDelete = true
                    },
                )
            }
        }
    }
    if (confirmDelete) {
        ConfirmDeleteDialog(
            title = s.title.ifBlank { "this chat" },
            onDismiss = { confirmDelete = false },
            onConfirm = {
                confirmDelete = false
                onDelete()
            },
        )
    }
}

@Composable
fun PaneScaffold(showMenu: Boolean, onMenu: () -> Unit, content: @Composable () -> Unit) {
    Column(Modifier.fillMaxSize().background(Af.chatBg)) {
        if (showMenu) {
            IconButton(onClick = onMenu, modifier = Modifier.size(48.dp).semantics { contentDescription = "Chats" }) {
                Icon(Icons.Default.Menu, null, tint = Af.chatMuted)
            }
        }
        Box(Modifier.weight(1f)) { content() }
    }
}

@Composable
fun EmptyChat(onNew: () -> Unit, onMenu: (() -> Unit)? = null) {
    Box(Modifier.fillMaxSize().background(Af.chatBg)) {
        if (onMenu != null) {
            IconButton(
                onClick = onMenu,
                modifier = Modifier.align(Alignment.TopStart).size(48.dp).semantics { contentDescription = "Chats" },
            ) {
                Icon(Icons.Default.Menu, null, tint = Af.chatMuted)
            }
        }
        Column(Modifier.align(Alignment.Center), horizontalAlignment = Alignment.CenterHorizontally) {
            Text("No chat open", color = Af.chatMuted, fontSize = 16.sp)
            Spacer(Modifier.height(12.dp))
            Text(
                "New session",
                color = Color.Black,
                fontSize = 15.sp,
                fontWeight = FontWeight.Medium,
                modifier = Modifier
                    .clip(RoundedCornerShape(999.dp))
                    .background(Color.White)
                    .clickable(onClick = onNew)
                    .padding(horizontal = 18.dp, vertical = 12.dp)
                    .semantics { contentDescription = "New session" },
            )
        }
    }
}

private fun childrenNewestFirst(children: List<ChildSession>): List<ChildSession> =
    children.sortedByDescending { childUpdatedMillis(it.updatedAt) }

private fun childUpdatedMillis(iso: String): Long {
    if (iso.isBlank()) return Long.MIN_VALUE
    return try {
        java.time.Instant.parse(iso).toEpochMilli()
    } catch (_: Exception) {
        Long.MIN_VALUE
    }
}

private fun relativeAge(iso: String): String {
    if (iso.isBlank()) return ""
    val then = try {
        java.time.Instant.parse(iso)
    } catch (_: Exception) {
        return ""
    }
    val mins = java.time.Duration.between(then, java.time.Instant.now()).toMinutes().coerceAtLeast(0)
    return when {
        mins < 1 -> "now"
        mins < 60 -> "${mins}m"
        mins < 60 * 24 -> "${mins / 60}h"
        else -> "${mins / (60 * 24)}d"
    }
}

@Composable
fun SessionRow(s: SessionSummary, onClick: () -> Unit) {
    Row(
        Modifier
            .fillMaxWidth()
            .heightIn(min = 56.dp)
            .clickable(onClick = onClick)
            .padding(horizontal = 20.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(Modifier.weight(1f)) {
            Text(
                s.title.ifBlank { "New chat" },
                color = Af.chatText,
                fontSize = 16.sp,
                maxLines = 1,
            )
            val preview = s.preview.ifBlank { s.mode }
            Text(
                preview.take(80),
                color = Af.chatMuted,
                fontSize = 14.sp,
                maxLines = 1,
            )
        }
        if (s.status == "running" || s.status == "needs_you") {
            Spacer(Modifier.width(8.dp))
            StatusChip(s.status)
        }
    }
}

@Composable
fun ChatScreen(
    state: AppState,
    onReview: () -> Unit,
    onAnnotate: () -> Unit,
    onBack: () -> Unit,
    showBack: Boolean = true,
) {
    val wide = LocalConfiguration.current.screenWidthDp >= 600
    if (!wide && state.sessionTool.isNotBlank()) {
        SessionToolPane(state) { state.closeTool() }
        return
    }
    val chat = @Composable { ChatColumn(state, onReview, onAnnotate, onBack, showBack) }
    if (wide && state.sessionTool.isNotBlank()) {
        Row(Modifier.fillMaxSize().background(Af.chatBg)) {
            Box(Modifier.weight(1.15f).fillMaxHeight().clipToBounds()) { chat() }
            Box(Modifier.weight(0.85f).fillMaxHeight().clipToBounds()) { SessionToolPane(state) { state.closeTool() } }
        }
    } else {
        chat()
    }
}

@Composable
private fun ChatColumn(
    state: AppState,
    onReview: () -> Unit,
    onAnnotate: () -> Unit,
    onBack: () -> Unit,
    showBack: Boolean,
) {
    var worktreeOpen by remember { mutableStateOf(false) }
    var worktreeName by remember { mutableStateOf("") }
    val sess = state.currentSession
    val host = if (state.activeHost.kind == "local") "localhost" else state.activeHost.name.ifBlank { "remote" }
    val folder = sess?.cwd?.substringAfterLast('/')?.ifBlank { sess.cwd }.orEmpty()
    Column(Modifier.fillMaxSize().background(Af.chatBg)) {
        Box(Modifier.fillMaxWidth().heightIn(min = 56.dp), contentAlignment = Alignment.Center) {
            Column(horizontalAlignment = Alignment.CenterHorizontally, modifier = Modifier.padding(horizontal = 96.dp)) {
                Text(sess?.title ?: "Chat", color = Af.chatText, fontSize = 16.sp, maxLines = 1)
                Text(
                    if (folder.isBlank()) host else "$host · $folder",
                    color = Af.chromeFaint,
                    fontSize = 12.sp,
                    maxLines = 1,
                )
                if (state.diffs.isNotEmpty()) {
                    val plus = state.diffs.sumOf { it.changeCounts().first }
                    val minus = state.diffs.sumOf { it.changeCounts().second }
                    Text(
                        "Files changed ${state.diffs.size}  +$plus −$minus",
                        color = Af.statusOk,
                        fontSize = 12.sp,
                        maxLines = 1,
                        modifier = Modifier
                            .clip(RoundedCornerShape(999.dp))
                            .clickable(onClick = onReview)
                            .padding(horizontal = 8.dp, vertical = 2.dp)
                            .semantics { contentDescription = "Open changes" },
                    )
                }
            }
            if (showBack) {
                IconButton(
                    onClick = onBack,
                    modifier = Modifier.align(Alignment.CenterStart).size(48.dp).semantics { contentDescription = "Chats" },
                ) {
                    Icon(Icons.Default.Menu, null, tint = Af.chatMuted)
                }
            }
            SessionOverflow(
                session = sess,
                onReview = onReview,
                onAnnotate = onAnnotate,
                onFork = { state.forkSession() },
                onFiles = { state.openFiles() },
                onTerminal = { state.openTerminal() },
                onSummarize = { state.summarizeSession() },
                onWorktree = { worktreeName = ""; worktreeOpen = true },
                onAddFolder = { state.beginAddFolder() },
                onArchive = {
                    val current = sess
                    if (current != null && current.id.isNotEmpty()) state.setArchived(current.id, !current.archived)
                },
                onDelete = {
                    val current = sess
                    if (current != null && current.id.isNotEmpty()) state.deleteSession(current.id)
                },
                archived = sess?.archived == true,
                modifier = Modifier.align(Alignment.CenterEnd),
            )
        }
        val kids = sess?.children.orEmpty().filter { it.id.isNotBlank() }
        if (kids.isNotEmpty()) {
            Row(
                Modifier.horizontalScroll(rememberScrollState()).padding(horizontal = 12.dp, vertical = 4.dp),
                horizontalArrangement = Arrangement.spacedBy(6.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text("Subagents", color = Af.chromeFaint, fontSize = 12.sp, modifier = Modifier.padding(end = 2.dp))
                kids.forEach { child ->
                    Text(
                        child.title.ifBlank { child.type.ifBlank { "Subagent" } },
                        color = Af.chatText,
                        fontSize = 13.sp,
                        maxLines = 1,
                        modifier = Modifier
                            .clip(RoundedCornerShape(999.dp))
                            .background(Af.chromeSurfaceHi)
                            .clickable { state.openChild(child.id, sess?.id.orEmpty()) }
                            .padding(horizontal = 12.dp, vertical = 6.dp)
                            .semantics { contentDescription = "Open subagent ${child.title.ifBlank { child.type }}" },
                    )
                }
            }
        }
        Column(Modifier.weight(1f).fillMaxWidth()) {
            ChatTranscript(sess, state, Modifier.weight(1f))
            Column(Modifier.fillMaxWidth()) {
                if (sess?.status == "dropped") {
                    Row(
                        Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 16.dp, vertical = 8.dp)
                            .clip(RoundedCornerShape(12.dp))
                            .background(Af.chromeSurface)
                            .padding(horizontal = 14.dp, vertical = 10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(
                            "Connection dropped",
                            color = Af.chatText,
                            modifier = Modifier.weight(1f),
                        )
                        ActionChip("Resume") { state.resumeDropped() }
                    }
                }
                val draft = state.draftFor(sess?.id.orEmpty())
                ChatComposer(
                    sessionId = sess?.id.orEmpty(),
                    draft = draft,
                    onDraft = { state.setDraft(sess?.id.orEmpty(), it) },
                    running = sess?.status == "running" || sess?.status == "needs_you",
                    queued = state.queueFor(sess?.id.orEmpty()),
                    onRemoveQueued = { state.removeQueued(sess?.id.orEmpty(), it) },
                    onSendQueued = { state.sendQueuedNow(it) },
                    skills = state.skills,
                    subagents = state.subagents,
                    mcp = state.mcp,
                    sessionMode = sess?.mode ?: draft.mode,
                    sessionModel = sess?.model.orEmpty(),
                    sessionApproval = sess?.approval.orEmpty(),
                    sessionMultitask = sess?.multitask == true,
                    models = state.models,
                    onMode = { state.setControls(mode = it) },
                    onModel = { state.setControls(model = it) },
                    onApproval = { state.setControls(approval = it) },
                    onMultitask = { state.setMultitask(!(sess?.multitask ?: false)) },
                    onStop = { state.cancelSession() },
                    onSend = { text, json -> state.sendPrompt(text, json, false) },
                    onSendNow = { text, json -> state.sendPrompt(text, json, true) },
                    modifier = Modifier.weight(1f, fill = false),
                )
            }
        }
    }
    if (worktreeOpen) {
        Dialog(onDismissRequest = { worktreeOpen = false }) {
            Column(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(16.dp))
                    .background(Af.chromeSurface)
                    .padding(16.dp),
            ) {
                Text("New worktree", color = Af.chatText, fontSize = 18.sp)
                Text(
                    "Creates a git worktree and opens it as a new session.",
                    color = Af.chromeMuted,
                    fontSize = 13.sp,
                    modifier = Modifier.padding(top = 6.dp, bottom = 12.dp),
                )
                BasicTextField(
                    value = worktreeName,
                    onValueChange = { worktreeName = it },
                    textStyle = TextStyle(color = Af.chatText, fontSize = 16.sp),
                    cursorBrush = SolidColor(Af.accent),
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(12.dp))
                        .background(Af.composer)
                        .padding(12.dp),
                )
                Row(Modifier.fillMaxWidth().padding(top = 12.dp), horizontalArrangement = Arrangement.End) {
                    Text(
                        "Cancel",
                        color = Af.chromeMuted,
                        modifier = Modifier.clickable { worktreeOpen = false }.padding(12.dp),
                    )
                    Text(
                        "Create",
                        color = Af.accent,
                        modifier = Modifier.clickable {
                            if (worktreeName.isNotBlank()) {
                                state.createWorktree(worktreeName)
                                worktreeOpen = false
                            }
                        }.padding(12.dp),
                    )
                }
            }
        }
    }
}

@Composable
private fun SessionOverflow(
    session: dev.agentfold.app.data.SessionDetail?,
    onReview: () -> Unit,
    onAnnotate: () -> Unit,
    onFork: () -> Unit,
    onFiles: () -> Unit,
    onTerminal: () -> Unit,
    onSummarize: () -> Unit,
    onWorktree: () -> Unit,
    onAddFolder: () -> Unit,
    onArchive: () -> Unit,
    onDelete: () -> Unit,
    archived: Boolean,
    modifier: Modifier = Modifier,
) {
    val context = LocalContext.current
    val clipboard = LocalClipboardManager.current
    var open by remember { mutableStateOf(false) }
    var plans by remember { mutableStateOf(false) }
    var confirmDelete by remember { mutableStateOf(false) }
    fun copy(label: String, value: String) {
        clipboard.setText(AnnotatedString(value))
        Toast.makeText(context, label, Toast.LENGTH_SHORT).show()
    }
    Box(modifier) {
        IconButton(
            onClick = { open = true },
            modifier = Modifier.size(48.dp).semantics { contentDescription = "Session menu" },
        ) {
            Icon(Icons.Default.MoreVert, null, tint = Af.chatMuted)
        }
        DropdownMenu(expanded = open, onDismissRequest = { open = false }) {
            DropdownMenuItem(text = { Text("Plans") }, onClick = { open = false; plans = true })
            DropdownMenuItem(text = { Text("Files") }, onClick = { open = false; onFiles() })
            DropdownMenuItem(text = { Text("Terminal") }, onClick = { open = false; onTerminal() })
            DropdownMenuItem(text = { Text("Summarize") }, onClick = { open = false; onSummarize() })
            DropdownMenuItem(text = { Text("Worktree") }, onClick = { open = false; onWorktree() })
            DropdownMenuItem(text = { Text("Add folder") }, onClick = { open = false; onAddFolder() })
            DropdownMenuItem(text = { Text("Files changed") }, onClick = { open = false; onReview() })
            DropdownMenuItem(text = { Text("Annotate") }, onClick = { open = false; onAnnotate() })
            DropdownMenuItem(
                text = { Text("Export session") },
                onClick = {
                    open = false
                    val text = exportSession(session)
                    val send = android.content.Intent(android.content.Intent.ACTION_SEND).apply {
                        type = "text/plain"
                        putExtra(android.content.Intent.EXTRA_SUBJECT, session?.title ?: "Agentfold session")
                        putExtra(android.content.Intent.EXTRA_TEXT, text)
                    }
                    context.startActivity(android.content.Intent.createChooser(send, "Export session"))
                },
            )
            DropdownMenuItem(
                text = { Text("Copy session ID") },
                onClick = { open = false; copy("Copied session ID", session?.id.orEmpty()) },
            )
            DropdownMenuItem(
                text = { Text("Copy path") },
                onClick = { open = false; copy("Copied path", session?.cwd.orEmpty()) },
            )
            DropdownMenuItem(text = { Text("Fork") }, onClick = { open = false; onFork() })
            DropdownMenuItem(
                text = { Text(if (archived) "Unarchive" else "Archive") },
                onClick = { open = false; onArchive() },
            )
            DropdownMenuItem(
                text = { Text("Delete") },
                onClick = { open = false; confirmDelete = true },
            )
        }
    }
    if (confirmDelete) {
        ConfirmDeleteDialog(
            title = session?.title?.ifBlank { "this chat" } ?: "this chat",
            onDismiss = { confirmDelete = false },
            onConfirm = {
                confirmDelete = false
                onDelete()
            },
        )
    }
    if (plans) {
        SessionPlansDialog(session?.prompts.orEmpty().filter { it.method == "create_plan" }) { plans = false }
    }
}

@Composable
private fun ConfirmDeleteDialog(title: String, onDismiss: () -> Unit, onConfirm: () -> Unit) {
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("Delete chat") },
        text = { Text("Delete $title from this phone? The transcript file is removed. This does not delete other chats.") },
        confirmButton = {
            TextButton(onClick = onConfirm) { Text("Delete") }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) { Text("Cancel") }
        },
    )
}

@Composable
private fun SessionPlansDialog(plans: List<dev.agentfold.app.data.ClientPrompt>, onDismiss: () -> Unit) {
    val newestFirst = plans.asReversed()
    val activeId = newestFirst.firstOrNull { it.outcome.isEmpty() }?.id
        ?: newestFirst.firstOrNull { it.outcome == "accepted" }?.id
    Dialog(onDismissRequest = onDismiss) {
        Column(
            Modifier
                .fillMaxWidth()
                .heightIn(max = 560.dp)
                .clip(RoundedCornerShape(16.dp))
                .background(Af.chromeSurface)
                .padding(16.dp)
                .verticalScroll(rememberScrollState()),
        ) {
            Text("Plans", color = Af.chatText, fontSize = 18.sp, fontWeight = FontWeight.Medium)
            if (newestFirst.isEmpty()) {
                Text("No plans for this chat.", color = Af.chromeMuted, modifier = Modifier.padding(top = 12.dp))
            }
            newestFirst.forEach { plan ->
                val active = plan.id == activeId
                Text(
                    plan.name.ifBlank { plan.title.ifBlank { "Plan" } },
                    color = Af.chatText,
                    fontWeight = FontWeight.Medium,
                    modifier = Modifier.padding(top = 16.dp),
                )
                Text(
                    when {
                        active && plan.outcome.isEmpty() -> "Active"
                        active -> "Active · accepted"
                        plan.outcome == "accepted" -> "Accepted"
                        plan.outcome == "rejected" -> "Rejected"
                        else -> "Waiting"
                    },
                    color = if (active) Af.statusOk else Af.chromeFaint,
                    fontSize = 12.sp,
                )
                if (plan.overview.isNotBlank()) {
                    Text(plan.overview, color = Af.chromeMuted, fontSize = 14.sp, modifier = Modifier.padding(top = 4.dp))
                }
                if (plan.plan.isNotBlank()) {
                    Text(plan.plan, color = Af.chatText, fontSize = 13.sp, lineHeight = 18.sp, modifier = Modifier.padding(top = 6.dp))
                }
            }
        }
    }
}

private fun exportSession(session: dev.agentfold.app.data.SessionDetail?): String {
    if (session == null) return ""
    val body = session.events.mapNotNull { ev ->
        when (ev.type) {
            "user" -> "You: ${ev.text.trim()}"
            "assistant" -> "Agent: ${ev.text.trim()}"
            else -> null
        }
    }.filter { it.length > 5 }.takeLast(40).joinToString("\n\n")
    return buildString {
        append(session.title.ifBlank { "Chat" })
        append("\nID: ")
        append(session.id)
        append("\nPath: ")
        append(session.cwd)
        if (body.isNotBlank()) {
            append("\n\n")
            append(body)
        }
    }
}

@Composable
fun ModeChip(mode: String, onClick: () -> Unit) {
    Text(
        mode,
        color = Af.chromeBg,
        fontSize = 12.sp,
        fontWeight = FontWeight.Medium,
        modifier = Modifier
            .heightIn(min = 48.dp)
            .clip(RoundedCornerShape(999.dp))
            .background(Af.accent)
            .clickable(onClick = onClick)
            .padding(horizontal = 12.dp, vertical = 14.dp)
            .semantics { contentDescription = "Mode $mode" },
    )
}

@Composable
fun ActionChip(label: String, onClick: () -> Unit) {
    Text(
        label,
        color = Af.chromeText,
        modifier = Modifier
            .heightIn(min = 48.dp)
            .clip(RoundedCornerShape(10.dp))
            .background(Af.chromeSurfaceHi)
            .clickable(onClick = onClick)
            .padding(horizontal = 12.dp, vertical = 12.dp),
    )
}

@Composable
fun HostsScreen(state: AppState) {
    var name by remember { mutableStateOf("") }
    var url by remember { mutableStateOf("http://127.0.0.1:8788") }
    var token by remember { mutableStateOf("") }
    var sshHost by remember { mutableStateOf("") }
    var sshUser by remember { mutableStateOf("") }

    Column(
        Modifier
            .fillMaxSize()
            .background(Af.chromeBg)
            .verticalScroll(rememberScrollState())
            .padding(16.dp),
    ) {
        Text("Hosts", color = Af.chromeText, fontSize = 28.sp, fontWeight = FontWeight.SemiBold)
        Spacer(Modifier.height(12.dp))
        state.hostList.forEach { h ->
            Row(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(if (h.id == state.activeHost.id) Af.chromeSurfaceHi else Af.chromeSurface)
                    .clickable { state.selectHost(h) }
                    .padding(14.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Icon(Icons.Default.Computer, null, tint = Af.accent)
                Spacer(Modifier.width(12.dp))
                Column(Modifier.weight(1f)) {
                    Text(h.name, color = Af.chromeText, fontWeight = FontWeight.Medium)
                    Text("${h.kind} · ${h.baseUrl}", color = Af.chromeMuted, fontSize = 13.sp)
                    if (h.kind == "ssh" && h.sshHost.isNotBlank()) {
                        Text("${h.sshUser}@${h.sshHost}", color = Af.chromeFaint, fontSize = 12.sp)
                    }
                }
            }
            Spacer(Modifier.height(8.dp))
        }
        HorizontalDivider(color = Af.chromeBorder)
        Spacer(Modifier.height(16.dp))
        Text("Bridge token (local)", color = Af.chromeMuted, fontSize = 13.sp)
        Field(token, "Paste token from ~/.config/agentfold/token") { token = it }
        Spacer(Modifier.height(8.dp))
        ActionChip("Save token") { state.setBridgeToken(token) }
        Spacer(Modifier.height(24.dp))
        Text("Add SSH host", color = Af.chromeText, fontWeight = FontWeight.Medium)
        Field(name, "Display name") { name = it }
        Field(url, "Bridge URL (tunneled)") { url = it }
        Field(sshHost, "SSH hostname") { sshHost = it }
        Field(sshUser, "SSH user") { sshUser = it }
        Spacer(Modifier.height(8.dp))
        ActionChip("Save host") {
            if (name.isNotBlank()) {
                state.upsertHost(
                    HostProfile(
                        id = UUID.randomUUID().toString().take(8),
                        name = name,
                        kind = "ssh",
                        baseUrl = url,
                        sshHost = sshHost,
                        sshUser = sshUser,
                        token = token,
                    )
                )
                name = ""; sshHost = ""; sshUser = ""
            }
        }
    }
}

@Composable
fun Field(value: String, placeholder: String, onChange: (String) -> Unit) {
    BasicTextField(
        value = value,
        onValueChange = onChange,
        textStyle = TextStyle(color = Af.chromeText, fontSize = 16.sp),
        cursorBrush = SolidColor(Af.accent),
        modifier = Modifier
            .fillMaxWidth()
            .padding(vertical = 6.dp)
            .heightIn(min = 48.dp)
            .clip(RoundedCornerShape(12.dp))
            .background(Af.chromeSurface)
            .padding(12.dp),
        decorationBox = { inner ->
            if (value.isEmpty()) Text(placeholder, color = Af.chromeFaint)
            inner()
        },
    )
}

@Composable
fun ReviewScreen(state: AppState, onFollowUp: (String) -> Unit) {
    Column(Modifier.fillMaxSize().background(Af.chromeBg)) {
        FileChangeTitle(
            state.diffs,
            Modifier.padding(start = 16.dp, top = 16.dp, end = 16.dp, bottom = 8.dp),
        )
        ChangesPane(state, Modifier.weight(1f).fillMaxWidth())
        if (state.diffs.isNotEmpty()) {
            val path = state.diffs.first().path
            Text(
                "Follow up",
                color = Af.accent,
                modifier = Modifier.padding(16.dp).clickable { onFollowUp("Revise the change in $path.") },
            )
        }
    }
}

@Composable
fun AnnotateScreen(onSend: (String) -> Unit, onClose: () -> Unit) {
    val context = LocalContext.current
    val strokes = remember { mutableStateListOf<List<Offset>>() }
    var current by remember { mutableStateOf<List<Offset>>(emptyList()) }
    var photo by remember { mutableStateOf<Bitmap?>(null) }
    var canvasSize by remember { mutableStateOf(androidx.compose.ui.geometry.Size.Zero) }
    val picker = rememberLauncherForActivityResult(PickVisualMedia()) { uri ->
        if (uri == null) return@rememberLauncherForActivityResult
        context.contentResolver.openInputStream(uri)?.use { stream ->
            photo = BitmapFactory.decodeStream(stream)
        }
    }
    Column(Modifier.fillMaxSize().background(Af.chromeBg)) {
        Row(Modifier.padding(8.dp), verticalAlignment = Alignment.CenterVertically) {
            IconButton(onClick = onClose, modifier = Modifier.size(48.dp).semantics { contentDescription = "Close annotate" }) {
                Icon(Icons.Default.Close, null, tint = Af.chromeText)
            }
            Text("Annotate", color = Af.chromeText, fontWeight = FontWeight.Medium, modifier = Modifier.weight(1f))
            ActionChip("Photo") {
                picker.launch(PickVisualMediaRequest(PickVisualMedia.ImageOnly))
            }
            Spacer(Modifier.width(8.dp))
            ActionChip("Send") {
                val bytes = renderAnnotation(photo, canvasSize, strokes.toList() + listOf(current))
                val b64 = Base64.encodeToString(bytes, Base64.NO_WRAP)
                onSend("""[{"name":"annotation.jpg","mime":"image/jpeg","data":"$b64"}]""")
            }
        }
        Text("Pick a screenshot, draw on it, then send the marked image.", color = Af.chromeMuted, modifier = Modifier.padding(horizontal = 16.dp))
        Spacer(Modifier.height(8.dp))
        Canvas(
            Modifier
                .fillMaxWidth()
                .weight(1f)
                .padding(16.dp)
                .clip(RoundedCornerShape(16.dp))
                .background(Af.chatAssistant)
                .onSizeChanged { canvasSize = androidx.compose.ui.geometry.Size(it.width.toFloat(), it.height.toFloat()) }
                .pointerInput(Unit) {
                    detectDragGestures(
                        onDragStart = { current = listOf(it) },
                        onDragEnd = {
                            strokes.add(current)
                            current = emptyList()
                        },
                        onDrag = { change, _ ->
                            change.consume()
                            current = current + change.position
                        },
                    )
                },
        ) {
            val bmp = photo
            if (bmp != null) {
                val fit = imageFit(size, bmp.width.toFloat(), bmp.height.toFloat())
                drawImage(
                    bmp.asImageBitmap(),
                    dstOffset = IntOffset(fit.left.roundToInt(), fit.top.roundToInt()),
                    dstSize = IntSize(fit.width.roundToInt().coerceAtLeast(1), fit.height.roundToInt().coerceAtLeast(1)),
                )
            }
            fun drawStroke(pts: List<Offset>) {
                if (pts.size < 2) return
                val path = Path().apply {
                    moveTo(pts.first().x, pts.first().y)
                    pts.drop(1).forEach { lineTo(it.x, it.y) }
                }
                drawPath(path, Color(0xFFE8D5C4), style = Stroke(width = 6f))
            }
            strokes.forEach { drawStroke(it) }
            drawStroke(current)
        }
    }
}

private data class Fit(val left: Float, val top: Float, val width: Float, val height: Float, val scale: Float)

private fun imageFit(canvas: androidx.compose.ui.geometry.Size, bw: Float, bh: Float): Fit {
    if (bw <= 0f || bh <= 0f || canvas.width <= 0f || canvas.height <= 0f) {
        return Fit(0f, 0f, canvas.width, canvas.height, 1f)
    }
    val scale = min(canvas.width / bw, canvas.height / bh)
    val w = bw * scale
    val h = bh * scale
    return Fit((canvas.width - w) / 2f, (canvas.height - h) / 2f, w, h, scale)
}

private fun renderAnnotation(photo: Bitmap?, canvas: androidx.compose.ui.geometry.Size, strokes: List<List<Offset>>): ByteArray {
    val base = photo?.copy(Bitmap.Config.ARGB_8888, true)
        ?: Bitmap.createBitmap(
            canvas.width.roundToInt().coerceAtLeast(1),
            canvas.height.roundToInt().coerceAtLeast(1),
            Bitmap.Config.ARGB_8888,
        ).also { it.eraseColor(0xFF141414.toInt()) }
    val fit = if (photo == null) {
        Fit(0f, 0f, base.width.toFloat(), base.height.toFloat(), 1f)
    } else {
        imageFit(canvas, base.width.toFloat(), base.height.toFloat())
    }
    val paint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = 0xFFE8D5C4.toInt()
        style = Paint.Style.STROKE
        strokeWidth = (6f / fit.scale).coerceAtLeast(2f)
        strokeCap = Paint.Cap.ROUND
        strokeJoin = Paint.Join.ROUND
    }
    val c = android.graphics.Canvas(base)
    strokes.forEach { pts ->
        if (pts.size < 2) return@forEach
        val path = AndroidPath()
        val first = toBitmap(pts.first(), fit)
        path.moveTo(first.x, first.y)
        pts.drop(1).forEach {
            val p = toBitmap(it, fit)
            path.lineTo(p.x, p.y)
        }
        c.drawPath(path, paint)
    }
    val out = ByteArrayOutputStream()
    base.compress(Bitmap.CompressFormat.JPEG, 80, out)
    if (photo != null) base.recycle()
    return out.toByteArray()
}

private fun toBitmap(pt: Offset, fit: Fit): Offset {
    return Offset((pt.x - fit.left) / fit.scale, (pt.y - fit.top) / fit.scale)
}

@Composable
fun SettingsScreen(state: AppState) {
    val context = LocalContext.current
    val health = state.health
    LaunchedEffect(health?.ok) {
        if (health?.ok == true) state.loadAccount()
    }
    val ready = health?.ok == true
    Column(
        Modifier
            .fillMaxSize()
            .background(Af.chatBg)
            .verticalScroll(rememberScrollState())
            .padding(bottom = 28.dp),
    ) {
        Text(
            "Settings",
            color = Af.chatText,
            fontSize = 22.sp,
            fontWeight = FontWeight.Medium,
            modifier = Modifier.padding(start = 20.dp, end = 20.dp, top = 20.dp, bottom = 4.dp),
        )
        SettingsLabel("Connection")
        SettingsGroup {
            SettingsRow(
                title = when {
                    state.connecting -> "Connecting…"
                    ready -> "Connected"
                    else -> "Not connected"
                },
                detail = when {
                    ready && health?.mock == true -> "Practice mode · ${prettyAddress(state.activeHost.baseUrl)}"
                    ready && health?.agentLoginKnown == true && health.agentLoggedIn -> "Agent is signed in · ${prettyAddress(state.activeHost.baseUrl)}"
                    ready && health?.agentLoginKnown == true -> "Agent is not signed in · run agent login on the host"
                    ready -> prettyAddress(state.activeHost.baseUrl)
                    state.error != null -> state.error ?: "Not connected"
                    else -> "The bridge on this phone is not running"
                },
            )
            SettingsDivider()
            SettingsRow(
                title = if (state.connecting) "Reconnecting…" else "Reconnect",
                detail = "Look for the bridge on this phone again",
                onClick = { if (!state.connecting) state.reconnect() },
            )
        }
        if (!ready) {
            SetupSteps()
            SettingsLabel("Bridge")
            SettingsGroup {
                SettingsRow(
                    title = if (state.connecting) "Starting…" else "Start bridge",
                    detail = "Starts the agent on this phone, then connects",
                    onClick = { if (!state.connecting) state.reconnect() },
                )
            }
        }
        if (ready) {
            SettingsLabel("Account")
            SettingsGroup {
                SettingsRow(
                    title = "Agent account",
                    detail = state.accountText.ifBlank { "Checking the signed-in agent…" }.lineSequence().first(),
                )
            }
        }
        SettingsLabel("Notifications")
        SettingsGroup {
            SettingsRow(
                title = "Alerts",
                detail = "When the agent needs a decision",
                onClick = {
                    context.startActivity(
                        android.content.Intent(android.provider.Settings.ACTION_APP_NOTIFICATION_SETTINGS).apply {
                            putExtra(android.provider.Settings.EXTRA_APP_PACKAGE, context.packageName)
                        },
                    )
                },
            )
        }
        SettingsLabel("About")
        SettingsGroup {
            SettingsRow("Agentfold", "Chats with the agent on this phone")
            SettingsDivider()
            SettingsRow("License", "Apache-2.0")
        }
        Text(
            "Not affiliated with Cursor.",
            color = Af.chatMuted,
            fontSize = 13.sp,
            modifier = Modifier.padding(horizontal = 20.dp, vertical = 14.dp),
        )
    }
}

@Composable
private fun SetupSteps() {
    Column(Modifier.padding(horizontal = 20.dp, vertical = 8.dp)) {
        Text("Set up this phone", color = Af.chatText, fontSize = 16.sp, fontWeight = FontWeight.Medium)
        Text(
            "Install Termux from F-Droid. The Play Store copy cannot run the bridge.",
            color = Af.chatMuted,
            fontSize = 14.sp,
            modifier = Modifier.padding(top = 8.dp),
        )
        Text(
            "In Termux, set allow-external-apps to true, then restart Termux.",
            color = Af.chatMuted,
            fontSize = 14.sp,
            modifier = Modifier.padding(top = 6.dp),
        )
        Text(
            "In the Ubuntu guest, run scripts/install-host.sh, then agent login. Start bridge then opens that guest. A token is only required when the bridge is on another machine.",
            color = Af.chatMuted,
            fontSize = 14.sp,
            modifier = Modifier.padding(top = 6.dp),
        )
    }
}

@Composable
private fun SettingsLabel(text: String) {
    Text(
        text,
        color = Af.chromeFaint,
        fontSize = 12.sp,
        modifier = Modifier.padding(start = 20.dp, top = 18.dp, bottom = 6.dp),
    )
}

@Composable
private fun SettingsGroup(content: @Composable () -> Unit) {
    Column(
        Modifier
            .padding(horizontal = 16.dp)
            .clip(RoundedCornerShape(16.dp))
            .background(Af.composer),
    ) {
        content()
    }
}

@Composable
private fun SettingsDivider() {
    HorizontalDivider(color = Af.chatBorder, modifier = Modifier.padding(start = 16.dp))
}

@Composable
private fun SettingsRow(title: String, detail: String, onClick: (() -> Unit)? = null) {
    Column(
        Modifier
            .fillMaxWidth()
            .heightIn(min = 56.dp)
            .then(if (onClick != null) Modifier.clickable(onClick = onClick) else Modifier)
            .padding(horizontal = 16.dp, vertical = 12.dp)
            .semantics { if (onClick != null) contentDescription = title },
    ) {
        Text(title, color = Af.chatText, fontSize = 16.sp)
        Text(detail, color = Af.chatMuted, fontSize = 13.sp)
    }
}

private fun prettyAddress(url: String): String =
    url.removePrefix("https://").removePrefix("http://").trimEnd('/')

@Composable
fun DirPicker(
    path: String,
    parent: String,
    dirs: List<DirEntry>,
    onOpen: (String) -> Unit,
    onUp: () -> Unit,
    onUse: () -> Unit,
    onClose: () -> Unit,
    title: String = "Project",
) {
    Column(Modifier.fillMaxSize().background(Af.chromeBg)) {
        Row(Modifier.padding(8.dp), verticalAlignment = Alignment.CenterVertically) {
            IconButton(onClick = onClose, modifier = Modifier.size(48.dp).semantics { contentDescription = "Close" }) {
                Icon(Icons.AutoMirrored.Filled.ArrowBack, null, tint = Af.chromeText)
            }
            Text(title, color = Af.chromeText, fontWeight = FontWeight.Medium, modifier = Modifier.weight(1f))
            ActionChip("Use this folder") { if (path.isNotBlank()) onUse() }
        }
        Text(
            path.ifBlank { "Looking for folders…" },
            color = Af.chromeMuted,
            fontSize = 13.sp,
            modifier = Modifier.padding(horizontal = 20.dp, vertical = 6.dp),
        )
        LazyColumn(Modifier.weight(1f)) {
            if (parent.isNotBlank()) {
                item {
                    Text(
                        "Up",
                        color = Af.chromeText,
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable(onClick = onUp)
                            .padding(horizontal = 20.dp, vertical = 14.dp),
                    )
                }
            }
            items(count = dirs.size, key = { i -> dirs[i].path }) { i ->
                val dir = dirs[i]
                Row(
                    Modifier
                        .fillMaxWidth()
                        .clickable { onOpen(dir.path) }
                        .padding(horizontal = 20.dp, vertical = 14.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(dir.name, color = Af.chromeText, modifier = Modifier.weight(1f))
                    if (dir.project) Text("project", color = Af.chromeFaint, fontSize = 12.sp)
                }
            }
        }
    }
}

object Dest {
    const val Inbox = "inbox"
    const val Hosts = "hosts"
    const val Review = "review"
    const val Settings = "settings"
    const val Chat = "chat"
    const val Annotate = "annotate"
}

data class NavItem(val route: String, val label: String, val icon: androidx.compose.ui.graphics.vector.ImageVector)

val bottomItems = listOf(
    NavItem(Dest.Inbox, "Inbox", Icons.Default.Inbox),
    NavItem(Dest.Hosts, "Hosts", Icons.Default.Computer),
    NavItem(Dest.Review, "Review", Icons.Outlined.Difference),
    NavItem(Dest.Settings, "Settings", Icons.Default.Settings),
)
