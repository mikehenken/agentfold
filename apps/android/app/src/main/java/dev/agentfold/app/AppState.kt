package dev.agentfold.app

import android.content.Context
import android.content.Intent
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import dev.agentfold.app.data.BridgeClient
import dev.agentfold.app.data.DiffFile
import dev.agentfold.app.data.Health
import dev.agentfold.app.data.HostProfile
import dev.agentfold.app.data.HostStore
import dev.agentfold.app.data.ComposerDraft
import dev.agentfold.app.data.QueuedMessage
import dev.agentfold.app.data.SessionDetail
import dev.agentfold.app.data.SessionSummary
import dev.agentfold.app.data.ShellTab
import dev.agentfold.app.data.TranscriptEvent
import dev.agentfold.app.service.AgentfoldService
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlin.coroutines.coroutineContext
import org.json.JSONArray
import org.json.JSONObject
import java.io.File

class AppState(context: Context) {
    private val appContext = context.applicationContext
    private val scope = CoroutineScope(Dispatchers.Main.immediate)
    private val seenStatus = mutableMapOf<String, String>()
    private val seenPerms = mutableSetOf<String>()
    private val followJobs = mutableMapOf<String, Job>()
    private val composerPrefs = appContext.getSharedPreferences("agentfold_composer", android.content.Context.MODE_PRIVATE)
    val hosts = HostStore(appContext)

    var hostList by mutableStateOf(hosts.list())
    var activeHost by mutableStateOf(hosts.active())
    var health by mutableStateOf<Health?>(null)
    var sessions by mutableStateOf<List<SessionSummary>>(emptyList())
    var archivedSessions by mutableStateOf<List<SessionSummary>>(emptyList())
    var error by mutableStateOf<String?>(null)
    var currentSession by mutableStateOf<SessionDetail?>(null)
    var streamingText by mutableStateOf("")
    var diffs by mutableStateOf<List<DiffFile>>(emptyList())
    var gitStatus by mutableStateOf("")
    var annotatePath by mutableStateOf<String?>(null)
    var skills by mutableStateOf<List<dev.agentfold.app.data.CatalogItem>>(emptyList())
    var subagents by mutableStateOf<List<dev.agentfold.app.data.CatalogItem>>(emptyList())
    var mcp by mutableStateOf<List<dev.agentfold.app.data.CatalogItem>>(emptyList())
    var models by mutableStateOf<List<dev.agentfold.app.data.ModelChoice>>(emptyList())
    var connecting by mutableStateOf(false)
    var dirPath by mutableStateOf("")
    var dirParent by mutableStateOf("")
    var dirs by mutableStateOf<List<dev.agentfold.app.data.DirEntry>>(emptyList())
    var sessionTool by mutableStateOf("")
    var treePath by mutableStateOf("")
    var treeParent by mutableStateOf("")
    var treeDirs by mutableStateOf<List<dev.agentfold.app.data.DirEntry>>(emptyList())
    var treeFiles by mutableStateOf<List<dev.agentfold.app.data.DirEntry>>(emptyList())
    var viewPath by mutableStateOf("")
    var viewName by mutableStateOf("")
    var viewText by mutableStateOf("")
    var viewTruncated by mutableStateOf(false)
    var viewError by mutableStateOf<String?>(null)
    var shells by mutableStateOf<List<ShellTab>>(emptyList())
    var activeShellId by mutableStateOf("")
    var shellScroll by mutableStateOf<Map<String, String>>(emptyMap())
    var accountText by mutableStateOf("")
    var addingFolder by mutableStateOf(false)
    var toolNote by mutableStateOf<String?>(null)
    var drafts by mutableStateOf<Map<String, ComposerDraft>>(emptyMap())
        private set
    var queues by mutableStateOf<Map<String, List<QueuedMessage>>>(emptyMap())
        private set

    private var pollJob: Job? = null
    private var lastBridgeStart = 0L
    private var nextBridgeTry = 0L
    private var openJob: Job? = null
    private var wantedId: String? = null
    private val sessionCache = mutableMapOf<String, SessionDetail>()
    private var shellPoll: Job? = null
    private val shellNext = mutableMapOf<String, Int>()
    private val shellIo = Mutex()
    private val shellRevive = Mutex()
    private var shellSizeKey = ""
    private var shellCols = 80
    private var shellRows = 24
    private var shellReviveAt = 0L
    /** Set from the launch intent or a host the user just saved. Never fall through from it. */
    private var explicitBaseUrl: String? = null

    init {
        loadComposer()
    }
    private var tokenCache: String = ""

    fun client(): BridgeClient {
        val h = activeHost
        val pinned = explicitBaseUrl?.trim()?.trimEnd('/')?.takeIf { it.isNotEmpty() }
        val url = if (h.kind == "local" && pinned != null) pinned else h.baseUrl
        val tok = h.token.ifBlank { loadLocalToken() }
        return BridgeClient(url, tok)
    }

    private fun loadLocalToken(): String {
        if (tokenCache.isNotEmpty()) return tokenCache
        val paths = listOf(
            "/data/data/com.termux/files/home/.config/agentfold/token",
            File(appContext.filesDir, "bridge_token").absolutePath,
        )
        for (p in paths) {
            val f = File(p)
            if (f.canRead()) {
                tokenCache = f.readText().trim()
                return tokenCache
            }
        }
        return tokenCache
    }

    fun setBridgeToken(token: String) {
        storeToken(token)
        val local = activeHost.copy(token = tokenCache)
        if (local.id == "local") persistHost(local)
        refresh()
    }

    /**
     * Honor a launch extra before any refresh. An explicit baseUrl is the only
     * URL connectLocal may use; a token with no baseUrl still discovers 8788 then 8787.
     */
    fun applyLaunchIntent(intent: Intent?) {
        if (intent == null) return
        val base = intent.getStringExtra("baseUrl")?.trim().orEmpty()
        val tok = intent.getStringExtra("token")?.trim().orEmpty()
        if (tok.isEmpty() && base.isEmpty()) return
        if (tok.isNotEmpty()) storeToken(tok)
        val explicit = base.isNotEmpty()
        val url = if (explicit) {
            val pinned = base.trimEnd('/')
            explicitBaseUrl = pinned
            pinned
        } else {
            "http://127.0.0.1:8788"
        }
        val local = HostProfile(
            id = "local",
            name = "This phone",
            kind = "local",
            baseUrl = url,
            token = tok.ifBlank { if (activeHost.id == "local") activeHost.token else "" },
        )
        persistHost(local)
        selectHost(local)
    }

    private fun storeToken(token: String) {
        tokenCache = token.trim()
        File(appContext.filesDir, "bridge_token").writeText(tokenCache)
    }

    fun refresh() {
        scope.launch {
            try {
                error = null
                health = client().health()
                val all = client().listSessions()
                sessions = all.filter { !it.archived }.sortedByDescending { it.updatedAt }
                archivedSessions = all.filter { it.archived }.sortedByDescending { it.updatedAt }
                archivedSessions.forEach { seenStatus[it.id] = it.status }
                noteStatuses(sessions)
                runCatching { client().catalog() }.getOrNull()?.let { cat ->
                    skills = cat.skills
                    subagents = cat.subagents
                    mcp = cat.mcp
                }
                runCatching { client().models() }.getOrNull()?.let { if (it.isNotEmpty()) models = it }
            } catch (e: Exception) {
                health = null
                error = e.message ?: "Bridge unreachable"
            }
        }
    }

    fun startPolling() {
        pollJob?.cancel()
        pollJob = scope.launch {
            if (activeHost.kind == "local") connectLocal() else refresh()
            while (true) {
                val downRemote = activeHost.kind == "ssh" && health?.ok != true
                delay(if (downRemote) 30_000 else 2_000)
                if (health?.ok == true) refresh()
                else if (activeHost.kind == "local" && System.currentTimeMillis() >= nextBridgeTry) connectLocal()
                else if (activeHost.kind != "local") refresh()
            }
        }
    }

    /** Find the bridge on this phone and select it. Safe to tap when offline. */
    fun reconnect() {
        connecting = false
        nextBridgeTry = 0L
        health = null
        error = null
        if (pollJob?.isActive != true) startPolling() else connectLocal(force = true)
    }

    fun connectLocal(force: Boolean = false) {
        if (connecting && !force) return
        connecting = true
        scope.launch {
            var url = withContext(Dispatchers.IO) { probeLocalBridge() }
            if (url == null && explicitBaseUrl.isNullOrBlank()) {
                error = "Starting the bridge…"
                startBridge()
                repeat(45) {
                    delay(1_000)
                    url = withContext(Dispatchers.IO) { probeLocalBridge() }
                    if (url != null) return@repeat
                }
            }
            connecting = false
            if (url == null) {
                health = null
                if (!explicitBaseUrl.isNullOrBlank()) {
                    sessions = emptyList()
                    archivedSessions = emptyList()
                    currentSession = null
                }
                nextBridgeTry = System.currentTimeMillis() + 30_000
                error = bridgeDownMessage()
                return@launch
            }
            nextBridgeTry = 0L
            val local = HostProfile(
                id = "local",
                name = "This phone",
                kind = "local",
                baseUrl = url,
                token = activeHost.token.ifBlank { loadLocalToken() },
            )
            persistHost(local)
            selectHost(local)
            error = null
        }
    }

    private fun bridgeDownMessage(): String {
        val installed = runCatching {
            @Suppress("DEPRECATION")
            appContext.packageManager.getPackageInfo("com.termux", 0)
        }.isSuccess
        startFailure?.let { return it }
        return if (!installed) {
            "Termux is not installed. Install it from F-Droid, not the Play Store."
        } else {
            "The bridge did not come up. In the Ubuntu guest, run scripts/install-host.sh. In Termux, set allow-external-apps to true and restart Termux."
        }
    }

    private var startFailure: String? = null

    private fun startBridge() {
        val now = System.currentTimeMillis()
        if (now - lastBridgeStart < 8_000) return
        lastBridgeStart = now
        startFailure = null
        val script = "export PATH=/data/data/com.termux/files/usr/bin:\$PATH; " +
            "mkdir -p /data/data/com.termux/files/usr/tmp; " +
            "if [ -x /data/data/com.termux/files/usr/bin/agentfold ]; then exec /data/data/com.termux/files/usr/bin/agentfold; fi; " +
            "command -v proot-distro >/dev/null 2>&1 || exit 1; " +
            "export AGENTFOLD_ADDR=127.0.0.1:8788; " +
            "nohup proot-distro login ubuntu --shared-tmp -- /bin/sh -lc 'export AGENTFOLD_ADDR=127.0.0.1:8788; exec \"\$HOME/.local/bin/agentfoldd-supervise.sh\"' " +
            ">/data/data/com.termux/files/usr/tmp/agentfoldd-outer.log 2>&1 &"
        val intent = Intent().apply {
            setClassName("com.termux", "com.termux.app.RunCommandService")
            action = "com.termux.RUN_COMMAND"
            putExtra("com.termux.RUN_COMMAND_PATH", "/data/data/com.termux/files/usr/bin/sh")
            putExtra("com.termux.RUN_COMMAND_ARGUMENTS", arrayOf("-c", script))
            putExtra("com.termux.RUN_COMMAND_WORKDIR", "/data/data/com.termux/files/home")
            putExtra("com.termux.RUN_COMMAND_BACKGROUND", true)
        }
        val launched = runCatching { appContext.startService(intent) }
        if (launched.isFailure) {
            startFailure = "Termux blocked the start. Set allow-external-apps to true in ~/.termux/termux.properties and restart Termux."
        }
    }

    private fun probeLocalBridge(): String? {
        val token = activeHost.token.ifBlank { loadLocalToken() }
        val urls = linkedSetOf<String>()
        val only = explicitBaseUrl?.trim()?.trimEnd('/')?.takeIf { it.isNotEmpty() }
        if (only != null) {
            urls.add(only)
        } else {
            val saved = activeHost.baseUrl.trim()
            if (saved.startsWith("http://127.0.0.1") || saved.startsWith("http://localhost")) {
                urls.add(saved.trimEnd('/'))
            }
            urls.add("http://127.0.0.1:8788")
            urls.add("http://127.0.0.1:8787")
        }
        for (url in urls) {
            if (bridgeUp(url, token)) return url
            if (token.isNotEmpty() && bridgeUp(url, "")) return url
        }
        return null
    }

    private fun bridgeUp(url: String, token: String): Boolean = runBlocking {
        runCatching { BridgeClient(url, token).health().ok }.getOrDefault(false)
    }

    fun selectHost(h: HostProfile) {
        hosts.setActive(h.id)
        activeHost = h
        refresh()
    }

    fun upsertHost(h: HostProfile) {
        persistHost(h)
        if (h.kind == "local") {
            val url = h.baseUrl.trim().trimEnd('/')
            if (url.isNotEmpty()) explicitBaseUrl = url
        }
    }

    private fun persistHost(h: HostProfile) {
        hosts.upsert(h)
        hostList = hosts.list()
        if (h.id == activeHost.id) activeHost = h
    }

    fun removeHost(id: String) {
        hosts.remove(id)
        hostList = hosts.list()
        activeHost = hosts.active()
    }

    fun closeTool() {
        sessionTool = ""
        watchShells(false)
    }

    fun openFiles() {
        sessionTool = "files"
        viewPath = ""
        viewText = ""
        viewError = null
        toolNote = null
        loadTree(currentSession?.cwd.orEmpty())
    }

    fun loadTree(path: String) {
        scope.launch {
            try {
                val list = client().listDirs(path)
                treePath = list.path
                treeParent = list.parent
                treeDirs = list.dirs
                treeFiles = list.files
                viewPath = ""
                viewError = null
            } catch (e: Exception) {
                viewError = e.message
            }
        }
    }

    fun openTreeFile(path: String) {
        scope.launch {
            try {
                val file = client().readFile(path)
                viewPath = file.path
                viewName = file.name
                viewText = file.text
                viewTruncated = file.truncated
                viewError = null
            } catch (e: Exception) {
                viewPath = path
                viewName = path.substringAfterLast('/')
                viewText = ""
                viewTruncated = false
                viewError = e.message
            }
        }
    }

    fun closeTreeFile() {
        viewPath = ""
        viewText = ""
        viewError = null
    }

    suspend fun reviewImage(path: String): ByteArray? = runCatching { client().readImage(path) }.getOrNull()

    fun openReview() {
        val id = currentSession?.id?.takeIf { it.isNotEmpty() } ?: return
        sessionTool = "review"
        toolNote = null
        scope.launch {
            val files = runCatching { client().diff(id) }.getOrElse {
                toolNote = it.message
                return@launch
            }
            rememberDiffs(id, files)
        }
    }

    private fun rememberDiffs(id: String, files: List<dev.agentfold.app.data.DiffFile>) {
        if (wantedId == id) diffs = files
        var added = 0
        var removed = 0
        for (file in files) {
            val (plus, minus) = file.changeCounts()
            added += plus
            removed += minus
        }
        val count = files.size
        sessions = sessions.map {
            if (it.id == id) it.copy(changes = count, added = added, removed = removed) else it
        }
    }

    fun openTerminal() {
        sessionTool = "terminal"
        toolNote = null
        scope.launch {
            try {
                if (shells.isEmpty()) newShellNow()
                watchShells(true)
            } catch (e: Exception) {
                toolNote = e.message
            }
        }
    }

    fun newShell() {
        scope.launch {
            try {
                newShellNow()
                watchShells(true)
            } catch (e: Exception) {
                toolNote = e.message
            }
        }
    }

    private suspend fun newShellNow() {
        val cwd = currentSession?.cwd?.takeIf { it.isNotBlank() } ?: treePath
        if (cwd.isBlank()) {
            toolNote = "Open a session before starting a terminal"
            return
        }
        val page = client().shellCreate(cwd)
        val tab = ShellTab(page.id, page.title.ifBlank { "Terminal" }, page.alive)
        shells = shells + tab
        activeShellId = tab.id
        toolNote = null
    }

    fun selectShell(id: String) {
        activeShellId = id
    }

    fun closeShell(id: String) {
        shells = shells.filterNot { it.id == id }
        shellScroll = shellScroll - id
        shellNext.remove(id)
        if (activeShellId == id) activeShellId = shells.lastOrNull()?.id.orEmpty()
        scope.launch {
            runCatching { client().shellClose(id) }
        }
    }

    fun writeShell(data: String) {
        val id = activeShellId
        if (id.isBlank() || data.isEmpty()) return
        scope.launch {
            shellIo.withLock {
                try {
                    client().shellWrite(id, data)
                } catch (e: Exception) {
                    if (!shellMissing(e.message)) {
                        toolNote = e.message
                        return@withLock
                    }
                    val fresh = reviveShell(id) ?: return@withLock
                    runCatching { client().shellWrite(fresh, data) }
                        .onFailure { toolNote = "This terminal closed. Tap + for a new one." }
                }
            }
        }
    }

    fun resizeShell(cols: Int, rows: Int) {
        val id = activeShellId
        if (id.isBlank() || cols < 2 || rows < 2) return
        shellCols = cols
        shellRows = rows
        val key = "$id:$cols:$rows"
        if (key == shellSizeKey) return
        shellSizeKey = key
        scope.launch {
            shellIo.withLock {
                runCatching { client().shellResize(id, cols, rows) }
            }
        }
    }

    private fun shellMissing(message: String?) = message?.contains("HTTP 404") == true

    /** The bridge keeps shells in memory. After it restarts, the open tab 404s and keystrokes go nowhere. */
    private suspend fun reviveShell(id: String): String? {
        if (id.isBlank() || System.currentTimeMillis() < shellReviveAt) return null
        return shellRevive.withLock {
            val current = shells.firstOrNull { it.id == id } ?: return@withLock null
            val cwd = currentSession?.cwd?.takeIf { it.isNotBlank() } ?: treePath
            if (cwd.isBlank()) return@withLock null
            try {
                val page = client().shellCreate(cwd)
                runCatching { client().shellResize(page.id, shellCols, shellRows) }
                shells = shells.map { if (it.id == id) ShellTab(page.id, current.title, true) else it }
                if (activeShellId == id) activeShellId = page.id
                shellScroll = shellScroll - id
                shellNext.remove(id)
                shellSizeKey = ""
                if (toolNote?.let { shellMissing(it) } == true) toolNote = null
                page.id
            } catch (e: Exception) {
                shellReviveAt = System.currentTimeMillis() + 5_000
                shells = shells.map { if (it.id == id) it.copy(alive = false) else it }
                toolNote = "This terminal closed. Tap + for a new one."
                null
            }
        }
    }

    fun watchShells(on: Boolean) {
        if (!on) {
            shellPoll?.cancel()
            shellPoll = null
            return
        }
        if (shellPoll?.isActive == true) return
        shellPoll = scope.launch {
            while (isActive) {
                pullShells()
                delay(100)
            }
        }
    }

    private suspend fun pullShells() {
        val snapshot = shells
        for (sh in snapshot) {
            val since = shellNext[sh.id] ?: 0
            val page = try {
                client().shellPoll(sh.id, since)
            } catch (e: Exception) {
                if (shellMissing(e.message)) reviveShell(sh.id)
                continue
            }
            val prev = shellScroll[sh.id].orEmpty()
            val next = prev + page.output
            shellScroll = shellScroll + (sh.id to if (next.length > 200_000) next.takeLast(200_000) else next)
            shellNext[sh.id] = page.next
            if (!page.alive) {
                shells = shells.map { if (it.id == sh.id) it.copy(alive = false) else it }
            }
        }
    }

    fun summarizeSession() {
        val id = currentSession?.id?.takeIf { it.isNotEmpty() } ?: return
        val text = "Summarize this session. Keep the recap short: decisions, paths, and unfinished work."
        currentSession?.copy(
            status = "running",
            events = currentSession?.events.orEmpty() + TranscriptEvent(type = "user", text = text),
        )?.let { showSession(it) }
        scope.launch {
            try {
                client().summarize(id)
                followSession(id)
            } catch (e: Exception) {
                error = e.message
            }
        }
    }

    fun setMultitask(on: Boolean) {
        val id = currentSession?.id?.takeIf { it.isNotEmpty() } ?: return
        currentSession?.copy(multitask = on)?.let { showSession(it) }
        scope.launch {
            try {
                adoptDetail(id, client().updateSettings(id, multitask = on))
            } catch (e: Exception) {
                error = e.message
            }
        }
    }

    fun beginAddFolder() {
        addingFolder = true
        loadDirs(currentSession?.cwd.orEmpty())
    }

    fun addFolder(path: String) {
        val id = currentSession?.id?.takeIf { it.isNotEmpty() } ?: return
        addingFolder = false
        scope.launch {
            try {
                adoptDetail(id, client().updateSettings(id, addDir = path))
            } catch (e: Exception) {
                error = e.message
            }
        }
    }

    fun createWorktree(name: String) {
        val id = currentSession?.id?.takeIf { it.isNotEmpty() } ?: return
        scope.launch {
            try {
                val created = client().worktree(id, name)
                refresh()
                openSession(created.id)
            } catch (e: Exception) {
                error = e.message
            }
        }
    }

    fun loadAccount() {
        scope.launch {
            accountText = runCatching { client().account() }.getOrElse { it.message ?: "Account status is unavailable" }
        }
    }

    fun loadDirs(path: String) {
        scope.launch {
            try {
                val list = client().listDirs(path)
                dirPath = list.path
                dirParent = list.parent
                dirs = list.dirs
                error = null
            } catch (e: Exception) {
                error = e.message
            }
        }
    }

    fun setControls(mode: String = "", model: String = "", approval: String = "") {
        val cur = currentSession ?: return
        if (cur.id.isEmpty()) return
        showSession(
            cur.copy(
                mode = mode.ifBlank { cur.mode },
                model = model.ifBlank { cur.model },
                approval = approval.ifBlank { cur.approval },
            ),
        )
        val id = cur.id
        scope.launch {
            try {
                adoptDetail(id, client().updateSettings(id, mode, model, approval))
            } catch (e: Exception) {
                error = e.message
            }
        }
    }

    fun deleteSession(id: String) {
        if (id.isEmpty()) return
        scope.launch {
            try {
                client().deleteSession(id)
                sessionCache.remove(id)
                if (wantedId == id || currentSession?.id == id) {
                    wantedId = null
                    openJob?.cancel()
                    followJobs[id]?.cancel()
                    currentSession = null
                }
                paintSig.remove(id)
                refresh()
            } catch (e: Exception) {
                error = e.message
            }
        }
    }

    fun setArchived(id: String, archived: Boolean) {
        if (id.isEmpty()) return
        scope.launch {
            try {
                client().setArchived(id, archived)
                if (archived && (wantedId == id || currentSession?.id == id)) {
                    wantedId = null
                    openJob?.cancel()
                    followJobs[id]?.cancel()
                    currentSession = null
                } else if (!archived && currentSession?.id == id) {
                    currentSession?.copy(archived = false)?.let { showSession(it) }
                }
                refresh()
            } catch (e: Exception) {
                error = e.message
            }
        }
    }

    fun forkSession() {
        val id = currentSession?.id?.takeIf { it.isNotEmpty() } ?: return
        scope.launch {
            try {
                val s = client().fork(id)
                refresh()
                openSession(s.id)
            } catch (e: Exception) {
                error = e.message
            }
        }
    }

    fun newSession(cwd: String, mode: String = "agent", onCreated: (String) -> Unit) {
        wantedId = null
        openJob?.cancel()
        currentSession = SessionDetail(id = "", title = "New chat", cwd = cwd, status = "running")
        scope.launch {
            try {
                val s = client().createSession(cwd, mode)
                refresh()
                openSession(s.id)
                onCreated(s.id)
            } catch (e: Exception) {
                error = e.message
            }
        }
    }

    /** Background timestamp refresh. Keeps the rows already on screen if the fetch fails. */
    fun refreshChildren(parentId: String) {
        if (parentId.isBlank()) return
        scope.launch {
            val children = try {
                client().getSession(parentId).takeIf { it.id == parentId }?.children
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                null
            }
            if (!isActive || children == null) return@launch
            sessions = sessions.map { if (it.id == parentId) it.copy(children = children) else it }
            archivedSessions = archivedSessions.map { if (it.id == parentId) it.copy(children = children) else it }
            sessionCache[parentId]?.takeIf { it.id == parentId }?.let { cached ->
                sessionCache[parentId] = cached.copy(children = children)
            }
            currentSession?.takeIf { it.id == parentId }?.let { open ->
                currentSession = open.copy(children = children)
            }
        }
    }

    fun openChild(childId: String, parentId: String = "") {
        val parent = parentId.ifBlank { currentSession?.id.orEmpty() }
        if (parent.isBlank() || childId.isBlank()) return
        scope.launch {
            try {
                val opened = client().openChild(parent, childId)
                refresh()
                openSession(opened.id)
            } catch (e: Exception) {
                error = e.message
            }
        }
    }

    fun openSession(id: String, tool: String = "") {
        if (wantedId != id) {
            sessionTool = tool
            viewPath = ""
            viewText = ""
            viewError = null
            diffs = emptyList()
            gitStatus = ""
            watchShells(false)
        } else if (tool.isNotEmpty()) {
            sessionTool = tool
        }
        val leaving = currentSession
        if (leaving != null && leaving.id != id) rememberIfRicher(leaving)
        wantedId = id
        openJob?.cancel()
        for ((other, job) in followJobs) {
            if (other == id) continue
            val cached = sessionCache[other]
            val busy = cached?.status == "running" || cached?.status == "needs_you"
            if (!busy && queueFor(other).isEmpty()) job.cancel()
        }
        val visible = currentSession
        if (visible?.id != id) {
            val cached = sessionCache[id]
            val known = sessions.firstOrNull { it.id == id } ?: archivedSessions.firstOrNull { it.id == id }
            currentSession = cached ?: if (known != null) sessionFromRow(known) else SessionDetail(id = id)
        }
        streamingText = ""
        openJob = scope.launch {
            try {
                val detail = client().getSession(id)
                if (!isActive || wantedId != id || detail.id != id) return@launch
                adoptDetail(id, detail)
                if (detail.children.isNotEmpty()) {
                    sessions = sessions.map { if (it.id == id) it.copy(children = detail.children) else it }
                    archivedSessions = archivedSessions.map { if (it.id == id) it.copy(children = detail.children) else it }
                    if (detail.children.any { it.updatedAt.isBlank() }) refreshChildren(id)
                }
                rememberDiffs(id, client().diff(id))
                if (!isActive || wantedId != id) return@launch
                gitStatus = client().git(id)
                followSession(id)
                notePerms(detail)
                notePrompts(detail)
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                if (isActive && wantedId == id) error = e.message
            }
        }
    }

    private fun rememberSession(detail: SessionDetail) {
        if (detail.id.isEmpty()) return
        sessionCache[detail.id] = detail
    }

    private fun rememberIfRicher(detail: SessionDetail) {
        if (detail.id.isEmpty()) return
        val prev = sessionCache[detail.id]
        if (prev == null || detail.events.size >= prev.events.size) rememberSession(detail)
    }

    private fun showSession(detail: SessionDetail) {
        rememberSession(detail)
        currentSession = detail
    }

    private val paintSig = HashMap<String, String>()

    private fun sessionPaintSig(d: SessionDetail): String {
        val last = d.events.lastOrNull()
        val pending = d.permissions.count { it.outcome.isEmpty() }
        val asks = d.prompts.count { it.outcome.isEmpty() }
        return "${d.status}|${d.events.size}|${last?.type}|${last?.text?.length}|${last?.output?.length}|${last?.status}|$pending|$asks"
    }

    private fun adoptDetail(id: String, detail: SessionDetail) {
        paintSig[id] = sessionPaintSig(detail)
        if (wantedId == id) {
            showSession(detail)
        } else {
            rememberIfRicher(detail)
        }
    }

    private fun sessionFromRow(known: SessionSummary): SessionDetail {
        val text = known.preview.trim()
        val events = if (text.isEmpty()) {
            emptyList()
        } else {
            listOf(TranscriptEvent(type = "assistant", text = text))
        }
        return SessionDetail(
            id = known.id,
            hostId = known.hostId,
            cwd = known.cwd,
            mode = known.mode,
            status = known.status,
            title = known.title,
            preview = known.preview,
            live = known.live,
            archived = known.archived,
            events = events,
            children = known.children,
        )
    }

    private fun followSession(id: String) {
        if (followJobs[id]?.isActive == true) return
        followJobs[id] = scope.launch {
            try {
                var ticks = 0
                while (isActive) {
                    delay(if (ticks < 4) 500 else 1500)
                    ticks++
                    val detail = try {
                        client().getSession(id)
                    } catch (e: CancellationException) {
                        throw e
                    } catch (e: Exception) {
                        if (isActive && wantedId == id) error = e.message
                        continue
                    }
                    if (!isActive || detail.id != id) return@launch
                    val changed = paintSig[id] != sessionPaintSig(detail)
                    if (changed) adoptDetail(id, detail)
                    if (wantedId == id && changed) {
                        notePerms(detail)
                        notePrompts(detail)
                    }
                    if (detail.status == "dropped" && wantedId != id) return@launch
                    val still = detail.status == "running" || detail.status == "needs_you"
                    if (wantedId == id && still && ticks % 4 == 0) {
                        runCatching { rememberDiffs(id, client().diff(id)) }
                    }
                    if (still) continue
                    val next = queues[id].orEmpty().firstOrNull()
                    if (next != null) {
                        try {
                            client().prompt(id, next.text, next.attachmentsJson, false)
                            dropQueued(id, next)
                            if (wantedId == id) currentSession?.copy(status = "running")?.let { showSession(it) }
                        } catch (e: CancellationException) {
                            throw e
                        } catch (e: Exception) {
                            if (isActive && wantedId == id) error = e.message
                            delay(1_000)
                        }
                        continue
                    }
                    return@launch
                }
            } finally {
                if (followJobs[id] == coroutineContext[Job]) followJobs.remove(id)
            }
        }
    }

    fun draftFor(id: String): ComposerDraft = drafts[id] ?: ComposerDraft(mode = currentSession?.mode ?: "agent")

    fun setDraft(id: String, draft: ComposerDraft) {
        if (id.isBlank()) return
        drafts = drafts + (id to draft)
        persistComposer()
    }

    fun queueFor(id: String): List<QueuedMessage> = queues[id].orEmpty()

    fun removeQueued(id: String, index: Int) {
        val left = queueFor(id).toMutableList()
        if (index !in left.indices) return
        left.removeAt(index)
        queues = queues + (id to left)
        persistComposer()
    }

    fun sendQueuedNow(index: Int) {
        val id = currentSession?.id?.takeIf { it.isNotEmpty() } ?: return
        val list = queueFor(id)
        if (index !in list.indices) return
        val msg = list[index]
        queues = queues + (id to list.filterIndexed { i, _ -> i != index })
        persistComposer()
        val busy = currentSession?.status == "running" || currentSession?.status == "needs_you"
        sendPrompt(msg.text, msg.attachmentsJson, force = busy)
    }

    fun sendPrompt(text: String, attachmentsJson: String? = null, force: Boolean = false) {
        val id = currentSession?.id?.takeIf { it.isNotEmpty() } ?: return
        val busy = currentSession?.status == "running" || currentSession?.status == "needs_you"
        if (!force && busy) {
            queues = queues + (id to (queueFor(id) + QueuedMessage(text, attachmentsJson)))
            persistComposer()
            followSession(id)
            return
        }
        wantedId = id
        currentSession?.let { cur ->
            if (cur.id == id) {
                showSession(
                    cur.copy(
                        status = "running",
                        events = cur.events + TranscriptEvent(type = "user", text = text),
                    ),
                )
            }
        }
        scope.launch {
            try {
                if (force) {
                    followJobs[id]?.cancel()
                    followJobs.remove(id)
                    runCatching { client().cancel(id) }
                }
                client().prompt(id, text, attachmentsJson, force)
                followSession(id)
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                if (wantedId == id) error = e.message
            }
        }
    }

    private fun dropQueued(id: String, msg: QueuedMessage) {
        val left = queues[id].orEmpty()
        val index = left.indexOfFirst { it.text == msg.text && it.attachmentsJson == msg.attachmentsJson }
        if (index < 0) return
        queues = queues + (id to left.filterIndexed { i, _ -> i != index })
        persistComposer()
    }

    private fun loadComposer() {
        val raw = composerPrefs.getString("state", null) ?: return
        runCatching {
            val root = JSONObject(raw)
            val draftObj = root.optJSONObject("drafts") ?: JSONObject()
            val loadedDrafts = mutableMapOf<String, ComposerDraft>()
            for (key in draftObj.keys()) {
                val o = draftObj.optJSONObject(key) ?: continue
                loadedDrafts[key] = ComposerDraft(
                    text = o.optString("text"),
                    mode = o.optString("mode").ifBlank { "agent" },
                    cursor = o.optInt("cursor", -1),
                )
            }
            val queueObj = root.optJSONObject("queues") ?: JSONObject()
            val loadedQueues = mutableMapOf<String, List<QueuedMessage>>()
            for (key in queueObj.keys()) {
                val arr = queueObj.optJSONArray(key) ?: continue
                loadedQueues[key] = buildList {
                    for (i in 0 until arr.length()) {
                        val item = arr.optJSONObject(i) ?: continue
                        val atts = item.optString("attachmentsJson").ifBlank { null }
                        add(QueuedMessage(item.optString("text"), atts))
                    }
                }
            }
            drafts = loadedDrafts
            queues = loadedQueues
        }
    }

    private fun persistComposer() {
        val root = JSONObject()
        val draftObj = JSONObject()
        drafts.forEach { (id, draft) ->
            if (draft.text.isBlank() && draft.mode == "agent") return@forEach
            draftObj.put(
                id,
                JSONObject()
                    .put("text", draft.text)
                    .put("mode", draft.mode)
                    .put("cursor", draft.cursor),
            )
        }
        val queueObj = JSONObject()
        queues.forEach { (id, items) ->
            if (items.isEmpty()) return@forEach
            val arr = JSONArray()
            items.forEach { item ->
                arr.put(
                    JSONObject()
                        .put("text", item.text)
                        .put("attachmentsJson", item.attachmentsJson ?: ""),
                )
            }
            queueObj.put(id, arr)
        }
        root.put("drafts", draftObj)
        root.put("queues", queueObj)
        composerPrefs.edit().putString("state", root.toString()).apply()
    }

    private fun noteStatuses(list: List<SessionSummary>) {
        for (s in list) {
            val prev = seenStatus[s.id]
            if (prev != null && prev != s.status) {
                val title = s.title.ifBlank { "Agentfold" }
                when {
                    s.status == "needs_you" -> AgentfoldService.alert(appContext, title, "Needs you")
                    (s.status == "done" || s.status == "ready_review") &&
                        (prev == "running" || prev == "needs_you") ->
                        AgentfoldService.alert(
                            appContext,
                            title,
                            if (s.status == "ready_review") "Ready to review" else "Finished",
                        )
                }
            }
            seenStatus[s.id] = s.status
        }
    }

    private fun notePerms(detail: SessionDetail?) {
        val session = detail ?: return
        val title = session.title.ifBlank { "Agentfold" }
        session.permissions.filter { it.outcome.isEmpty() }.forEach { p ->
            if (seenPerms.add(p.id)) {
                val allow = p.options.firstOrNull { it.id == "allow-once" }?.id
                    ?: if (p.options.isEmpty()) "allow-once" else ""
                if (allow.isNotEmpty()) {
                    AgentfoldService.alertPermission(appContext, session.id, p.id, allow, title, p.summary.ifBlank { "Permission needed" })
                } else {
                    AgentfoldService.alert(appContext, title, p.summary.ifBlank { "Permission needed" })
                }
            }
        }
        session.permissions.filter { it.timedOut }.forEach { p ->
            if (seenPerms.add("timeout:" + p.id)) {
                AgentfoldService.alert(appContext, title, "Permission timed out")
            }
        }
    }

    private fun notePrompts(detail: SessionDetail?) {
        val session = detail ?: return
        val title = session.title.ifBlank { "Agentfold" }
        session.prompts.filter { it.outcome.isEmpty() }.forEach { p ->
            if (seenPerms.add("prompt:" + p.id)) {
                val body = if (p.method == "create_plan") p.name.ifBlank { "Approve the plan" } else p.title.ifBlank { "A question is waiting" }
                AgentfoldService.alert(appContext, title, body)
            }
        }
        session.prompts.filter { it.timedOut }.forEach { p ->
            if (seenPerms.add("prompt-timeout:" + p.id)) {
                AgentfoldService.alert(appContext, title, if (p.method == "create_plan") "Plan timed out" else "Question timed out")
            }
        }
    }

    fun resolvePrompt(requestId: String, outcome: String, answers: List<dev.agentfold.app.data.AskAnswer> = emptyList(), plan: String = "") {
        val id = currentSession?.id ?: return
        scope.launch {
            try {
                client().resolvePrompt(id, requestId, outcome, answers, plan)
                openSession(id)
            } catch (e: Exception) {
                error = e.message
            }
        }
    }

    fun resolvePermission(requestId: String, outcome: String) {
        val id = currentSession?.id ?: return
        scope.launch {
            try {
                client().resolvePermission(id, requestId, outcome)
                openSession(id)
            } catch (e: Exception) {
                error = e.message
            }
        }
    }

    fun resumeDropped() {
        val id = currentSession?.id?.takeIf { it.isNotEmpty() } ?: return
        currentSession?.copy(status = "running")?.let { showSession(it) }
        scope.launch {
            try {
                client().resume(id)
                followSession(id)
            } catch (e: Exception) {
                error = e.message
            }
        }
    }

    fun cancelSession() {
        val id = currentSession?.id ?: return
        followJobs[id]?.cancel()
        followJobs.remove(id)
        scope.launch {
            runCatching { client().cancel(id) }
            openSession(id)
            refresh()
        }
    }
}
