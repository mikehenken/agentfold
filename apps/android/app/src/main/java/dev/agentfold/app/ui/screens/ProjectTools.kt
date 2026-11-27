package dev.agentfold.app.ui.screens

import android.graphics.BitmapFactory
import android.util.Base64
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Close
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.isCtrlPressed
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.TextRange
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.TextFieldValue
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import dev.agentfold.app.AppState
import dev.agentfold.app.ui.theme.Af
import dev.agentfold.app.ui.theme.AfMono

@Composable
fun SessionToolPane(state: AppState, onClose: () -> Unit) {
    LaunchedEffect(state.sessionTool) {
        state.watchShells(state.sessionTool == "terminal")
    }
    Column(Modifier.fillMaxSize().background(Af.chromePanel)) {
        Row(Modifier.fillMaxWidth().heightIn(min = 56.dp), verticalAlignment = Alignment.CenterVertically) {
            IconButton(
                onClick = {
                    if (state.sessionTool == "files" && state.viewPath.isNotBlank()) state.closeTreeFile()
                    else onClose()
                },
                modifier = Modifier.size(48.dp).semantics { contentDescription = "Back" },
            ) {
                Icon(Icons.AutoMirrored.Filled.ArrowBack, null, tint = Af.chromeText)
            }
            if (state.sessionTool == "review") {
                FileChangeTitle(state.diffs, Modifier.weight(1f).padding(end = 12.dp))
            } else {
                Text(
                    when (state.sessionTool) {
                        "terminal" -> "Terminal"
                        else -> "Files"
                    },
                    color = Af.chromeText,
                    fontSize = 16.sp,
                    modifier = Modifier.weight(1f),
                )
            }
            if (state.sessionTool == "terminal") {
                IconButton(
                    onClick = { state.newShell() },
                    modifier = Modifier.size(48.dp).semantics { contentDescription = "New terminal" },
                ) {
                    Icon(Icons.Default.Add, null, tint = Af.chromeText)
                }
            }
        }
        state.toolNote?.let {
            Text(it, color = Af.statusWarn, fontSize = 13.sp, modifier = Modifier.padding(horizontal = 16.dp, vertical = 6.dp))
        }
        when (state.sessionTool) {
            "terminal" -> TerminalPane(state, Modifier.weight(1f).fillMaxWidth())
            "review" -> ChangesPane(state, Modifier.weight(1f).fillMaxWidth())
            else -> FilePane(state, Modifier.weight(1f).fillMaxWidth())
        }
    }
}

@Composable
private fun FilePane(state: AppState, modifier: Modifier = Modifier) {
    if (state.viewPath.isNotBlank() && state.viewError == null) {
        FileViewer(state, modifier)
        return
    }
    Column(modifier.fillMaxSize()) {
        Text(
            state.treePath.ifBlank { "Looking for files…" },
            color = Af.chromeMuted,
            fontSize = 12.sp,
            modifier = Modifier.padding(horizontal = 16.dp, vertical = 6.dp),
        )
        val roots = buildList {
            state.currentSession?.cwd?.takeIf { it.isNotBlank() }?.let { add(it) }
            state.currentSession?.extraDirs.orEmpty().forEach { if (it.isNotBlank()) add(it) }
        }
        if (roots.isNotEmpty()) {
            Row(
                Modifier.horizontalScroll(rememberScrollState()).padding(horizontal = 12.dp, vertical = 4.dp),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                roots.forEach { path ->
                    Text(
                        path.substringAfterLast('/').ifBlank { path },
                        color = Af.chatText,
                        fontSize = 13.sp,
                        modifier = Modifier
                            .clip(RoundedCornerShape(999.dp))
                            .background(Af.chromeSurfaceHi)
                            .clickable { state.loadTree(path) }
                            .padding(horizontal = 12.dp, vertical = 6.dp),
                    )
                }
            }
        }
        state.viewError?.let {
            Text(it, color = Af.statusBad, fontSize = 13.sp, modifier = Modifier.padding(horizontal = 16.dp, vertical = 8.dp))
        }
        Column(Modifier.weight(1f).verticalScroll(rememberScrollState())) {
            if (state.treeParent.isNotBlank()) {
                TreeRow("Up", true) { state.loadTree(state.treeParent) }
            }
            state.treeDirs.forEach { dir ->
                TreeRow(dir.name + if (dir.project) "  ·  project" else "", true) { state.loadTree(dir.path) }
            }
            state.treeFiles.forEach { file ->
                TreeRow(file.name, false) { state.openTreeFile(file.path) }
            }
        }
    }
}

@Composable
private fun TreeRow(label: String, folder: Boolean, onClick: () -> Unit) {
    Text(
        label,
        color = if (folder) Af.chromeText else Af.chatText,
        fontSize = 15.sp,
        modifier = Modifier
            .fillMaxWidth()
            .clickable(onClick = onClick)
            .padding(horizontal = 16.dp, vertical = 12.dp),
    )
}

@Composable
private fun FileViewer(state: AppState, modifier: Modifier = Modifier) {
    val name = state.viewName
    val markdown = name.endsWith(".md", true) || name.endsWith(".markdown", true)
    var preview by remember(state.viewPath) { mutableStateOf(false) }
    val highlighted = remember(state.viewPath, state.viewText) { highlightSource(name, state.viewText) }
    Column(modifier.fillMaxSize().padding(horizontal = 16.dp, vertical = 8.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(name, color = Af.chromeMuted, fontSize = 12.sp, modifier = Modifier.weight(1f))
            if (markdown) {
                ViewChip("Source", !preview) { preview = false }
                ViewChip("Preview", preview) { preview = true }
            }
        }
        if (state.viewTruncated) {
            Text("Showing the first 200KB.", color = Af.chromeFaint, fontSize = 12.sp, modifier = Modifier.padding(top = 4.dp))
        }
        if (markdown && preview) {
            Column(Modifier.weight(1f).verticalScroll(rememberScrollState())) {
                ChatMarkdown(previewMarkdown(state.viewText))
            }
        } else {
            Box(
                Modifier
                    .weight(1f)
                    .verticalScroll(rememberScrollState())
                    .horizontalScroll(rememberScrollState()),
            ) {
                Text(highlighted, style = AfMono.copy(fontSize = 13.sp, lineHeight = 18.sp), softWrap = false)
            }
        }
    }
}

@Composable
private fun ViewChip(label: String, on: Boolean, onClick: () -> Unit) {
    Text(
        label,
        color = if (on) Af.chatText else Af.chromeFaint,
        fontSize = 12.sp,
        fontWeight = if (on) FontWeight.Medium else FontWeight.Normal,
        modifier = Modifier
            .padding(start = 6.dp)
            .clip(RoundedCornerShape(999.dp))
            .background(if (on) Af.chromeSurfaceHi else Af.chromePanel)
            .clickable(onClick = onClick)
            .padding(horizontal = 10.dp, vertical = 4.dp)
            .semantics { contentDescription = label },
    )
}

private fun previewMarkdown(text: String): String {
    if (!text.startsWith("---")) return text
    val end = text.indexOf("\n---", startIndex = 3)
    if (end < 0) return text
    return text.substring(end + 4).trimStart()
}

@Composable
fun ChangesPane(state: AppState, modifier: Modifier = Modifier) {
    val files = state.diffs
    var selected by remember { mutableStateOf("") }
    val current = files.firstOrNull { it.path == selected } ?: files.firstOrNull()
    LaunchedEffect(files) {
        if (current == null || files.none { it.path == selected }) {
            selected = files.firstOrNull()?.path.orEmpty()
        }
    }
    if (files.isEmpty() || current == null) {
        Text(
            "No file changes in this chat yet.",
            color = Af.chromeMuted,
            fontSize = 14.sp,
            modifier = modifier.padding(16.dp),
        )
        return
    }
    val index = files.indexOfFirst { it.path == current.path }.coerceAtLeast(0)
    val (filePlus, fileMinus) = current.changeCounts()
    val fileCounts = if (filePlus == 0 && fileMinus == 0) "" else "  +$filePlus −$fileMinus"
    Column(modifier.fillMaxSize()) {
        Row(
            Modifier.fillMaxWidth().padding(horizontal = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            TermKey("‹", false) {
                selected = files[(index - 1).floorMod(files.size)].path
            }
            Column(Modifier.weight(1f).padding(horizontal = 6.dp)) {
                Text(current.path.substringAfterLast('/'), color = Af.chatText, fontSize = 14.sp, maxLines = 1)
                Text(
                    "${index + 1}/${files.size}  ·  ${current.status.ifBlank { "edit" }}$fileCounts",
                    color = Af.chromeFaint,
                    fontSize = 12.sp,
                    maxLines = 1,
                )
            }
            TermKey("›", false) {
                selected = files[(index + 1).floorMod(files.size)].path
            }
        }
        Text(
            current.path,
            color = Af.chromeMuted,
            fontSize = 11.sp,
            maxLines = 2,
            modifier = Modifier.padding(horizontal = 12.dp, vertical = 4.dp),
        )
        ReviewPicture(state, current, Modifier.fillMaxWidth().padding(horizontal = 12.dp))
        Column(Modifier.weight(1f).verticalScroll(rememberScrollState()).padding(bottom = 8.dp)) {
            val all = current.patch.lineSequence().filter { it.isNotEmpty() }.toList()
            val lines = all.take(400)
            if (lines.isEmpty() && !isReviewImage(current)) {
                Text("No line diff for this file.", color = Af.chromeFaint, fontSize = 13.sp, modifier = Modifier.padding(12.dp))
            }
            lines.forEach { line ->
                val (fg, bg) = diffInk(line)
                Text(
                    line,
                    color = fg,
                    style = AfMono.copy(fontSize = 12.sp, lineHeight = 16.sp, color = fg),
                    modifier = Modifier.fillMaxWidth().background(bg).padding(horizontal = 12.dp, vertical = 1.dp),
                )
            }
            if (all.size > lines.size) {
                Text(
                    "${all.size - lines.size} more lines",
                    color = Af.chromeFaint,
                    fontSize = 12.sp,
                    modifier = Modifier.padding(horizontal = 12.dp, vertical = 8.dp),
                )
            }
        }
        Text(
            "Ask about this file",
            color = Af.accent,
            fontSize = 13.sp,
            modifier = Modifier
                .padding(horizontal = 12.dp, vertical = 8.dp)
                .clickable {
                    state.sendPrompt("Revise the change in ${current.path}.")
                    state.closeTool()
                }
                .semantics { contentDescription = "Ask about this file" },
        )
    }
}

@Composable
fun FileChangeTitle(files: List<dev.agentfold.app.data.DiffFile>, modifier: Modifier = Modifier) {
    var plus = 0
    var minus = 0
    files.forEach {
        val (added, removed) = it.changeCounts()
        plus += added
        minus += removed
    }
    Row(modifier, verticalAlignment = Alignment.CenterVertically) {
        Text(
            if (files.isEmpty()) "Files changed" else "Files changed ${files.size}",
            color = Af.chromeText,
            fontSize = 16.sp,
            maxLines = 1,
            modifier = Modifier.weight(1f),
        )
        if (plus > 0) Text("+$plus", color = Af.statusOk, fontSize = 13.sp)
        if (minus > 0) Text(" −$minus", color = Af.statusBad, fontSize = 13.sp)
    }
}

@Composable
private fun ReviewPicture(state: AppState, file: dev.agentfold.app.data.DiffFile, modifier: Modifier = Modifier) {
    if (!isReviewImage(file)) return
    val path = file.path
    var bitmap by remember(path) { mutableStateOf<android.graphics.Bitmap?>(null) }
    LaunchedEffect(path) {
        val fromDisk = if (isReviewImagePath(path)) state.reviewImage(path) else null
        val bytes = fromDisk ?: sessionImage(state, path)
        bitmap = bytes?.let { BitmapFactory.decodeByteArray(it, 0, it.size) }
    }
    val picture = bitmap ?: return
    Image(
        bitmap = picture.asImageBitmap(),
        contentDescription = path.substringAfterLast('/'),
        contentScale = ContentScale.Fit,
        modifier = modifier
            .padding(bottom = 8.dp)
            .heightIn(max = 280.dp)
            .clip(RoundedCornerShape(12.dp))
            .background(Af.chromeBg),
    )
}

private fun sessionImage(state: AppState, path: String): ByteArray? {
    val ev = state.currentSession?.events?.lastOrNull {
        it.kind == "image" && it.image.isNotBlank() && (it.command == path || it.text == path)
    } ?: return null
    return runCatching { Base64.decode(ev.image, Base64.DEFAULT) }.getOrNull()
}

private fun isReviewImage(file: dev.agentfold.app.data.DiffFile): Boolean {
    return file.status == "image" || isReviewImagePath(file.path)
}

private fun isReviewImagePath(path: String): Boolean {
    val ext = path.substringAfterLast('.', "").lowercase()
    return ext == "png" || ext == "jpg" || ext == "jpeg" || ext == "webp" || ext == "gif"
}

private fun diffInk(line: String): Pair<androidx.compose.ui.graphics.Color, androidx.compose.ui.graphics.Color> {
    val clear = androidx.compose.ui.graphics.Color.Transparent
    return when {
        line.startsWith("+++") || line.startsWith("---") -> Af.chromeFaint to clear
        line.startsWith("+") -> Af.statusOk to androidx.compose.ui.graphics.Color(0x223DDC97)
        line.startsWith("-") -> Af.statusBad to androidx.compose.ui.graphics.Color(0x22E06B5E)
        line.startsWith("@@") -> Af.accent to clear
        else -> Af.chromeMuted to clear
    }
}

private fun Int.floorMod(size: Int): Int {
    if (size <= 0) return 0
    val m = this % size
    return if (m < 0) m + size else m
}

@Composable
private fun TerminalPane(state: AppState, modifier: Modifier = Modifier) {
    val terms = remember { mutableMapOf<String, TermEmulator>() }
    val applied = remember { mutableMapOf<String, String>() }
    val active = state.shells.firstOrNull { it.id == state.activeShellId } ?: state.shells.lastOrNull()
    val output = active?.let { state.shellScroll[it.id] }.orEmpty()
    val term = active?.let { terms.getOrPut(it.id) { TermEmulator(80, 24) } }
    LaunchedEffect(active?.id, output) {
        val id = active?.id ?: return@LaunchedEffect
        val screen = terms.getOrPut(id) { TermEmulator(80, 24) }
        val prev = applied[id].orEmpty()
        if (output == prev) return@LaunchedEffect
        if (prev.isNotEmpty() && output.startsWith(prev)) screen.feed(output.substring(prev.length))
        else {
            screen.reset()
            screen.feed(output)
        }
        applied[id] = output
        val reply = screen.takeReply()
        if (reply.isNotEmpty()) state.writeShell(reply)
    }
    var ctrl by remember { mutableStateOf(false) }
    Column(modifier.fillMaxSize()) {
        Row(
            Modifier.horizontalScroll(rememberScrollState()).padding(horizontal = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            state.shells.forEach { sh ->
                Row(
                    Modifier
                        .padding(end = 6.dp)
                        .clip(RoundedCornerShape(8.dp))
                        .background(if (sh.id == active?.id) Af.chromeSurfaceHi else Af.chromePanel)
                        .clickable { state.selectShell(sh.id) }
                        .padding(start = 10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(sh.title, color = Af.chatText, fontSize = 13.sp)
                    IconButton(
                        onClick = { state.closeShell(sh.id) },
                        modifier = Modifier.size(36.dp).semantics { contentDescription = "Close ${sh.title}" },
                    ) {
                        Icon(Icons.Default.Close, null, tint = Af.chatMuted, modifier = Modifier.size(14.dp))
                    }
                }
            }
        }
        if (term == null) {
            Text(
                "No terminal yet.",
                color = Af.chromeMuted,
                fontSize = 14.sp,
                modifier = Modifier.padding(16.dp),
            )
        } else {
            TerminalScreen(
                term = term,
                shellKey = active?.id.orEmpty(),
                alive = active?.alive != false,
                ctrl = ctrl,
                onCtrl = { ctrl = !ctrl },
                onWrite = { text ->
                    val already = text.any { it == '\u001b' || it == '\u007f' }
                    val encoded = if (already) text else encodeTerminalInput(text, ctrl, term.bracketedPaste)
                    if (ctrl && !already) ctrl = false
                    state.writeShell(encoded)
                },
                onResize = { cols, rows -> state.resizeShell(cols, rows) },
                modifier = Modifier.weight(1f).fillMaxWidth(),
            )
        }
    }
}

@Composable
private fun TerminalScreen(
    term: TermEmulator,
    shellKey: String,
    alive: Boolean,
    ctrl: Boolean,
    onCtrl: () -> Unit,
    onWrite: (String) -> Unit,
    onResize: (Int, Int) -> Unit,
    modifier: Modifier = Modifier,
) {
    val keyboard = LocalSoftwareKeyboardController.current
    val focus = remember { FocusRequester() }
    val mono = AfMono.copy(fontSize = 13.sp, lineHeight = 16.sp, color = Af.chatText)
    val anchor = "\u200b"
    var draft by remember { mutableStateOf(TextFieldValue(anchor, TextRange(anchor.length))) }
    Column(modifier.background(Af.chromePanel)) {
        BoxWithConstraints(
            Modifier
                .weight(1f)
                .fillMaxWidth()
                .onPreviewKeyEvent { event ->
                    if (event.type != KeyEventType.KeyDown) return@onPreviewKeyEvent false
                    val bytes = hardwareBytes(event.key, event.isCtrlPressed || ctrl, term.appCursor) ?: return@onPreviewKeyEvent false
                    onWrite(bytes)
                    true
                }
                .pointerInput(Unit) {
                    detectTapGestures(onTap = {
                        focus.requestFocus()
                        keyboard?.show()
                    })
                },
        ) {
            val measurer = rememberTextMeasurer()
            val sample = measurer.measure(AnnotatedString("00000000"), style = mono)
            val charW = (sample.size.width / 8).coerceAtLeast(1)
            val charH = sample.size.height.coerceAtLeast(1)
            val cols = (constraints.maxWidth / charW).coerceIn(20, 240)
            val rows = (constraints.maxHeight / charH).coerceIn(4, 80)
            LaunchedEffect(cols, rows) {
                term.resize(cols, rows)
                onResize(cols, rows)
            }
            val gen = term.generation
            val scroll = rememberScrollState()
            val sideways = rememberScrollState()
            var stick by remember { mutableStateOf(true) }
            LaunchedEffect(scroll) {
                snapshotFlow { Triple(scroll.isScrollInProgress, scroll.value, scroll.maxValue) }
                    .collect { (moving, value, max) ->
                        if (!moving) stick = max == 0 || value >= max - 24
                    }
            }
            LaunchedEffect(gen) {
                if (stick) scroll.scrollTo(scroll.maxValue)
            }
            Text(
                term.snapshot(),
                style = mono,
                softWrap = false,
                modifier = Modifier
                    .fillMaxSize()
                    .verticalScroll(scroll)
                    .horizontalScroll(sideways)
                    .padding(horizontal = 8.dp, vertical = 6.dp),
            )
            BasicTextField(
                value = draft,
                onValueChange = { next ->
                    val previous = draft.text
                    val incoming = next.text
                    val extra = when {
                        incoming.startsWith(anchor) && previous.startsWith(anchor) -> terminalDelta(previous, incoming)
                        incoming.length < anchor.length -> "\u007f"
                        else -> terminalDelta(previous.removePrefix(anchor), incoming)
                    }
                    if (extra.isNotEmpty()) onWrite(extra)
                    draft = if (incoming.startsWith(anchor) && incoming.length <= 240) {
                        next
                    } else if (incoming.startsWith(anchor)) {
                        val keep = anchor + incoming.takeLast(40)
                        TextFieldValue(keep, TextRange(keep.length))
                    } else {
                        TextFieldValue(anchor, TextRange(anchor.length))
                    }
                },
                textStyle = TextStyle(color = Color.Transparent, fontSize = 13.sp),
                cursorBrush = SolidColor(Color.Transparent),
                keyboardOptions = KeyboardOptions(
                    capitalization = KeyboardCapitalization.None,
                    keyboardType = KeyboardType.Ascii,
                    imeAction = ImeAction.None,
                ),
                modifier = Modifier
                    .align(Alignment.BottomStart)
                    .fillMaxWidth()
                    .height(48.dp)
                    .focusRequester(focus),
            )
        }
        if (!alive) {
            Text("Shell closed", color = Af.chromeFaint, fontSize = 12.sp, modifier = Modifier.padding(horizontal = 12.dp, vertical = 4.dp))
        }
        Row(
            Modifier.horizontalScroll(rememberScrollState()).padding(horizontal = 8.dp, vertical = 6.dp),
            horizontalArrangement = Arrangement.spacedBy(6.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            TermKey("Esc", ctrl = false) { onWrite("\u001b") }
            TermKey("Tab", ctrl = false) { onWrite("\t") }
            TermKey("Ctrl", ctrl = ctrl, onClick = onCtrl)
            TermKey("⌫", ctrl = false) { onWrite("\u007f") }
            TermKey("←", ctrl = false) { onWrite(if (term.appCursor) "\u001bOD" else "\u001b[D") }
            TermKey("↑", ctrl = false) { onWrite(if (term.appCursor) "\u001bOA" else "\u001b[A") }
            TermKey("↓", ctrl = false) { onWrite(if (term.appCursor) "\u001bOB" else "\u001b[B") }
            TermKey("→", ctrl = false) { onWrite(if (term.appCursor) "\u001bOC" else "\u001b[C") }
        }
    }
    LaunchedEffect(shellKey) {
        focus.requestFocus()
    }
}

private fun terminalDelta(previous: String, incoming: String): String {
    if (incoming.startsWith(previous)) return incoming.substring(previous.length)
    if (previous.startsWith(incoming)) return "\u007f".repeat(previous.length - incoming.length)
    val common = previous.zip(incoming).takeWhile { (a, b) -> a == b }.count()
    return "\u007f".repeat(previous.length - common) + incoming.substring(common)
}

@Composable
private fun TermKey(label: String, ctrl: Boolean, onClick: () -> Unit) {
    Text(
        label,
        color = if (ctrl) Af.accent else Af.chatText,
        fontSize = 13.sp,
        modifier = Modifier
            .clip(RoundedCornerShape(8.dp))
            .background(if (ctrl) Af.chromeSurfaceHi else Af.chromeSurface)
            .clickable(onClick = onClick)
            .padding(horizontal = 10.dp, vertical = 8.dp)
            .semantics { contentDescription = label },
    )
}

private fun hardwareBytes(key: Key, ctrl: Boolean, appCursor: Boolean): String? = when (key) {
    Key.Enter, Key.NumPadEnter -> "\r"
    Key.Backspace -> "\u007f"
    Key.Tab -> "\t"
    Key.Escape -> "\u001b"
    Key.DirectionUp -> if (appCursor) "\u001bOA" else "\u001b[A"
    Key.DirectionDown -> if (appCursor) "\u001bOB" else "\u001b[B"
    Key.DirectionRight -> if (appCursor) "\u001bOC" else "\u001b[C"
    Key.DirectionLeft -> if (appCursor) "\u001bOD" else "\u001b[D"
    Key.C -> if (ctrl) "\u0003" else null
    Key.D -> if (ctrl) "\u0004" else null
    else -> null
}
