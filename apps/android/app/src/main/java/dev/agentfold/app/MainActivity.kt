package dev.agentfold.app

import android.Manifest
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.DrawerValue
import androidx.compose.material3.ModalDrawerSheet
import androidx.compose.material3.ModalNavigationDrawer
import androidx.compose.material3.Text
import androidx.compose.material3.rememberDrawerState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.content.ContextCompat
import androidx.core.view.WindowCompat
import dev.agentfold.app.service.AgentfoldService
import dev.agentfold.app.ui.screens.AnnotateScreen
import dev.agentfold.app.ui.screens.ChatScreen
import dev.agentfold.app.ui.screens.Dest
import dev.agentfold.app.ui.screens.DirPicker
import dev.agentfold.app.ui.screens.EmptyChat
import dev.agentfold.app.ui.screens.HostsScreen
import dev.agentfold.app.ui.screens.PaneScaffold
import dev.agentfold.app.ui.screens.ReviewScreen
import dev.agentfold.app.ui.screens.SessionSidebar
import dev.agentfold.app.ui.screens.SettingsScreen
import dev.agentfold.app.ui.theme.Af
import dev.agentfold.app.ui.theme.AgentfoldTheme
import kotlinx.coroutines.launch

class MainActivity : ComponentActivity() {
    private lateinit var state: AppState

    private val notifPermission = registerForActivityResult(
        ActivityResultContracts.RequestPermission()
    ) { /* no-op */ }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        WindowCompat.setDecorFitsSystemWindows(window, false)
        state = AppState(this)
        intent?.getStringExtra("token")?.trim()?.takeIf { it.isNotEmpty() }?.let { tok ->
            val base = intent.getStringExtra("baseUrl")?.trim().orEmpty()
                .ifBlank { "http://127.0.0.1:8788" }
            state.setBridgeToken(tok)
            state.upsertHost(
                state.activeHost.copy(
                    id = "local",
                    name = "This phone",
                    kind = "local",
                    baseUrl = base,
                    token = tok,
                )
            )
            state.selectHost(state.hosts.list().first { it.id == "local" })
        }
        if (Build.VERSION.SDK_INT >= 33 &&
            ContextCompat.checkSelfPermission(this, Manifest.permission.POST_NOTIFICATIONS)
            != PackageManager.PERMISSION_GRANTED
        ) {
            notifPermission.launch(Manifest.permission.POST_NOTIFICATIONS)
        }
        ContextCompat.startForegroundService(this, Intent(this, AgentfoldService::class.java))

        setContent {
            AgentfoldTheme {
                DisposableEffect(Unit) {
                    state.startPolling()
                    onDispose { }
                }
                Box(
                    Modifier
                        .fillMaxSize()
                        .background(Af.chatBg)
                        .windowInsetsPadding(WindowInsets.safeDrawing),
                ) {
                    AgentfoldRoot(state)
                }
            }
        }
    }
}

@Composable
fun AgentfoldRoot(state: AppState) {
    var pane by remember { mutableStateOf(Dest.Inbox) }
    var annotateOpen by remember { mutableStateOf(false) }
    var pickingDir by remember { mutableStateOf(false) }
    val startChat = {
        state.loadDirs("")
        pickingDir = true
        Unit
    }
    val wide = LocalConfiguration.current.screenWidthDp >= 600
    val drawerState = rememberDrawerState(DrawerValue.Closed)
    val scope = rememberCoroutineScope()
    var sidebarOpen by rememberSaveable { mutableStateOf(true) }
    var sidebarWidth by rememberSaveable { mutableStateOf(300f) }
    val revealSidebar = {
        if (wide) sidebarOpen = true
        else scope.launch { drawerState.open() }
        Unit
    }

    if (state.addingFolder) {
        DirPicker(
            path = state.dirPath,
            parent = state.dirParent,
            dirs = state.dirs,
            title = "Add folder",
            onOpen = { state.loadDirs(it) },
            onUp = { if (state.dirParent.isNotBlank()) state.loadDirs(state.dirParent) },
            onUse = {
                val cwd = state.dirPath
                if (cwd.isNotBlank()) state.addFolder(cwd) else state.addingFolder = false
            },
            onClose = { state.addingFolder = false },
        )
        return
    }

    if (pickingDir) {
        DirPicker(
            path = state.dirPath,
            parent = state.dirParent,
            dirs = state.dirs,
            onOpen = { state.loadDirs(it) },
            onUp = { if (state.dirParent.isNotBlank()) state.loadDirs(state.dirParent) },
            onUse = {
                val cwd = state.dirPath
                pickingDir = false
                if (cwd.isNotBlank()) state.newSession(cwd) { pane = Dest.Inbox }
            },
            onClose = { pickingDir = false },
        )
        return
    }

    if (annotateOpen) {
        AnnotateScreen(
            onSend = { meta ->
                state.sendPrompt("See annotated screenshot context.", meta)
                annotateOpen = false
                pane = Dest.Inbox
            },
            onClose = { annotateOpen = false },
        )
        return
    }

    val sidebar = @Composable {
        SessionSidebar(
            state = state,
            pane = pane,
            onSelectPane = { id ->
                if (id == Dest.Review) {
                    pane = Dest.Inbox
                    state.openReview()
                    scope.launch { drawerState.close() }
                } else {
                    pane = id
                }
            },
            onOpen = { id ->
                state.openSession(id)
                pane = Dest.Inbox
                scope.launch { drawerState.close() }
                Unit
            },
            onOpenReview = { id ->
                state.openSession(id, "review")
                pane = Dest.Inbox
                scope.launch { drawerState.close() }
            },
            onNew = {
                startChat()
                scope.launch { drawerState.close() }
                Unit
            },
            onCollapse = {
                if (wide) sidebarOpen = false
                else scope.launch { drawerState.close() }
            },
        )
    }
    val main = @Composable {
        when (pane) {
            Dest.Hosts -> PaneScaffold(!wide || !sidebarOpen, revealSidebar) { HostsScreen(state) }
            Dest.Review -> PaneScaffold(!wide || !sidebarOpen, revealSidebar) {
                ReviewScreen(state, onFollowUp = {
                    state.sendPrompt(it)
                    pane = Dest.Inbox
                })
            }
            Dest.Settings -> PaneScaffold(!wide || !sidebarOpen, revealSidebar) { SettingsScreen(state) }
            else -> {
                val sess = state.currentSession
                if (sess == null) {
                    EmptyChat(
                        onNew = startChat,
                        onMenu = if (wide && sidebarOpen) null else revealSidebar,
                    )
                } else {
                    ChatScreen(
                        state = state,
                        onReview = { state.openReview() },
                        onAnnotate = { annotateOpen = true },
                        onBack = revealSidebar,
                        showBack = !wide || !sidebarOpen,
                    )
                }
            }
        }
    }

    if (wide) {
        val maxWidth = (LocalConfiguration.current.screenWidthDp * 0.55f).coerceIn(360f, 560f)
        Row(Modifier.fillMaxSize().background(Af.chromeBg)) {
            if (sidebarOpen) {
                Box(Modifier.width(sidebarWidth.dp).fillMaxHeight()) { sidebar() }
                SidebarHandle(
                    onDrag = { delta ->
                        val next = sidebarWidth + delta
                        if (next < 180f) sidebarOpen = false
                        else sidebarWidth = next.coerceIn(220f, maxWidth)
                    },
                    onToggle = { sidebarOpen = false },
                )
            }
            Box(Modifier.weight(1f).fillMaxHeight().background(Af.chatBg)) { main() }
        }
    } else {
        ModalNavigationDrawer(
            drawerState = drawerState,
            drawerContent = {
                ModalDrawerSheet(
                    drawerContainerColor = Af.chromeBg,
                    modifier = Modifier.width(320.dp),
                ) { sidebar() }
            },
            scrimColor = Color.Black.copy(alpha = 0.55f),
        ) {
            Box(Modifier.fillMaxSize().background(Af.chatBg)) { main() }
        }
    }
}

@Composable
private fun SidebarHandle(onDrag: (Float) -> Unit, onToggle: () -> Unit) {
    val density = LocalDensity.current
    Box(
        Modifier
            .width(16.dp)
            .fillMaxHeight()
            .pointerInput(Unit) {
                detectHorizontalDragGestures { _, dragAmount ->
                    onDrag(with(density) { dragAmount.toDp().value })
                }
            }
            .semantics { contentDescription = "Resize sidebar" },
        contentAlignment = Alignment.Center,
    ) {
        Box(Modifier.align(Alignment.Center).width(1.dp).fillMaxHeight().background(Af.chromeBorder))
        Box(
            Modifier
                .size(28.dp)
                .clip(CircleShape)
                .background(Af.chromeSurface)
                .clickable(onClick = onToggle)
                .semantics { contentDescription = "Collapse sidebar" },
            contentAlignment = Alignment.Center,
        ) {
            Text("‹", color = Af.chatMuted, fontSize = 16.sp)
        }
    }
}
