package dev.agentfold.app.data

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject
import java.io.BufferedReader
import java.io.InputStreamReader
import java.io.OutputStreamWriter
import java.net.HttpURLConnection
import java.net.URL

class BridgeClient(
    private val baseUrl: String,
    private val token: String,
) : SessionBackend {

    override suspend fun health(): Health = withContext(Dispatchers.IO) {
        val o = getJson("/v1/health")
        Health(
            ok = o.optBoolean("ok"),
            agentLoggedIn = o.optBoolean("agentLoggedIn"),
            agentLoginKnown = o.optBoolean("agentLoginKnown"),
            version = o.optString("version"),
            mock = o.optBoolean("mock"),
        )
    }

    override suspend fun listSessions(): List<SessionSummary> = withContext(Dispatchers.IO) {
        val arr = getArray("/v1/sessions")
        buildList {
            for (i in 0 until arr.length()) {
                add(parseSummary(arr.getJSONObject(i)))
            }
        }
    }

    override suspend fun fork(id: String): SessionSummary = withContext(Dispatchers.IO) {
        parseSummary(postJson("/v1/sessions/$id/fork", JSONObject()))
    }

    override suspend fun createSession(cwd: String, mode: String): SessionSummary = withContext(Dispatchers.IO) {
        val body = JSONObject().put("cwd", cwd).put("mode", mode).put("hostId", "local")
        parseSummary(postJson("/v1/sessions", body))
    }

    override suspend fun getSession(id: String): SessionDetail = withContext(Dispatchers.IO) {
        parseDetail(getJson("/v1/sessions/$id"))
    }

    override suspend fun prompt(id: String, text: String, attachmentsJson: String?, interrupt: Boolean) = withContext(Dispatchers.IO) {
        val body = JSONObject().put("text", text).put("interrupt", interrupt)
        if (attachmentsJson != null) {
            body.put("attachments", JSONArray(attachmentsJson))
        }
        postJson("/v1/sessions/$id/prompt", body)
        Unit
    }

    override suspend fun cancel(id: String) = withContext(Dispatchers.IO) {
        postJson("/v1/sessions/$id/cancel", JSONObject())
        Unit
    }

    override suspend fun resolvePermission(id: String, requestId: String, outcome: String) = withContext(Dispatchers.IO) {
        val body = JSONObject().put("requestId", requestId).put("outcome", outcome)
        postJson("/v1/sessions/$id/permission", body)
        Unit
    }

    suspend fun listDirs(path: String): DirList = withContext(Dispatchers.IO) {
        val o = getJson("/v1/fs?path=" + java.net.URLEncoder.encode(path, "UTF-8"))
        val arr = o.optJSONArray("dirs") ?: JSONArray()
        val files = o.optJSONArray("files") ?: JSONArray()
        DirList(
            path = o.optString("path"),
            parent = o.optString("parent"),
            dirs = buildList {
                for (i in 0 until arr.length()) {
                    val d = arr.optJSONObject(i) ?: continue
                    add(DirEntry(d.optString("name"), d.optString("path"), d.optBoolean("project"), d.optBoolean("file")))
                }
            },
            files = buildList {
                for (i in 0 until files.length()) {
                    val d = files.optJSONObject(i) ?: continue
                    add(DirEntry(d.optString("name"), d.optString("path"), d.optBoolean("project"), d.optBoolean("file")))
                }
            },
        )
    }

    suspend fun readImage(path: String): ByteArray = withContext(Dispatchers.IO) {
        val o = getJson("/v1/file?image=1&path=" + java.net.URLEncoder.encode(path, "UTF-8"))
        val data = o.optString("data")
        if (data.isBlank()) error("not an image")
        android.util.Base64.decode(data, android.util.Base64.DEFAULT)
    }

    suspend fun readFile(path: String): FileBody = withContext(Dispatchers.IO) {
        val o = getJson("/v1/file?path=" + java.net.URLEncoder.encode(path, "UTF-8"))
        FileBody(o.optString("path"), o.optString("name"), o.optString("text"), o.optBoolean("truncated"))
    }

    suspend fun account(): String = withContext(Dispatchers.IO) {
        getJson("/v1/account").optString("text")
    }

    suspend fun setArchived(id: String, archived: Boolean): SessionSummary = withContext(Dispatchers.IO) {
        parseSummary(postJson("/v1/sessions/$id/archive", JSONObject().put("archived", archived)))
    }

    suspend fun deleteSession(id: String) = withContext(Dispatchers.IO) {
        postJson("/v1/sessions/$id/delete", JSONObject())
        Unit
    }

    suspend fun summarize(id: String) = withContext(Dispatchers.IO) {
        postJson("/v1/sessions/$id/summarize", JSONObject())
        Unit
    }

    suspend fun openChild(parentId: String, childId: String): SessionSummary = withContext(Dispatchers.IO) {
        parseSummary(postJson("/v1/sessions/$parentId/child", JSONObject().put("id", childId)))
    }

    suspend fun worktree(id: String, name: String): SessionDetail = withContext(Dispatchers.IO) {
        parseDetail(postJson("/v1/sessions/$id/worktree", JSONObject().put("name", name)))
    }

    suspend fun shellCreate(cwd: String): ShellPage = withContext(Dispatchers.IO) {
        parseShell(postJson("/v1/shells", JSONObject().put("cwd", cwd)))
    }

    suspend fun shellPoll(id: String, since: Int): ShellPage = withContext(Dispatchers.IO) {
        parseShell(getJson("/v1/shells/$id?since=$since"))
    }

    suspend fun shellWrite(id: String, data: String) = withContext(Dispatchers.IO) {
        postJson("/v1/shells/$id", JSONObject().put("data", data))
        Unit
    }

    suspend fun shellResize(id: String, cols: Int, rows: Int) = withContext(Dispatchers.IO) {
        postJson("/v1/shells/$id", JSONObject().put("cols", cols).put("rows", rows))
        Unit
    }

    suspend fun shellClose(id: String) = withContext(Dispatchers.IO) {
        val c = open("/v1/shells/$id", "DELETE")
        try {
            val code = c.responseCode
            if (code !in 200..299) error("HTTP $code")
        } finally {
            c.disconnect()
        }
    }

    suspend fun resume(id: String) = withContext(Dispatchers.IO) {
        postJson("/v1/sessions/$id/resume", JSONObject())
        Unit
    }

    override suspend fun resolvePrompt(id: String, requestId: String, outcome: String, answers: List<AskAnswer>, plan: String) = withContext(Dispatchers.IO) {
        val body = JSONObject().put("requestId", requestId).put("outcome", outcome)
        if (plan.isNotBlank()) body.put("plan", plan)
        val arr = JSONArray()
        answers.forEach { a ->
            val row = JSONObject().put("questionId", a.questionId).put("selectedOptionIds", JSONArray(a.selectedOptionIds))
            if (a.text.isNotBlank()) row.put("text", a.text)
            arr.put(row)
        }
        if (answers.isNotEmpty()) body.put("answers", arr)
        postJson("/v1/sessions/$id/prompt-reply", body)
        Unit
    }

    override suspend fun diff(id: String): List<DiffFile> = withContext(Dispatchers.IO) {
        val o = getJson("/v1/sessions/$id/diff")
        val files = o.optJSONArray("files") ?: JSONArray()
        buildList {
            for (i in 0 until files.length()) {
                val f = files.getJSONObject(i)
                add(DiffFile(f.optString("path"), f.optString("patch"), f.optString("status"), f.optInt("added"), f.optInt("removed")))
            }
        }
    }

    suspend fun models(): List<ModelChoice> = withContext(Dispatchers.IO) {
        val arr = getJson("/v1/models").optJSONArray("models") ?: JSONArray()
        buildList {
            for (i in 0 until arr.length()) {
                val it = arr.getJSONObject(i)
                add(ModelChoice(it.optString("id"), it.optString("name")))
            }
        }
    }

    suspend fun updateSettings(
        id: String,
        mode: String = "",
        model: String = "",
        approval: String = "",
        multitask: Boolean? = null,
        addDir: String = "",
    ): SessionDetail = withContext(Dispatchers.IO) {
        val body = JSONObject()
        if (mode.isNotBlank()) body.put("mode", mode)
        if (model.isNotBlank()) body.put("model", model)
        if (approval.isNotBlank()) body.put("approval", approval)
        if (multitask != null) body.put("multitask", multitask)
        if (addDir.isNotBlank()) body.put("addDir", addDir)
        parseDetail(postJson("/v1/sessions/$id/settings", body))
    }

    suspend fun catalog(): Catalog = withContext(Dispatchers.IO) {
        val o = getJson("/v1/catalog")
        fun read(key: String) = buildList {
            val arr = o.optJSONArray(key) ?: JSONArray()
            for (i in 0 until arr.length()) {
                val it = arr.getJSONObject(i)
                add(
                    CatalogItem(
                        name = it.optString("name"),
                        description = it.optString("description"),
                        kind = it.optString("kind"),
                        server = it.optString("server"),
                        status = it.optString("status"),
                    ),
                )
            }
        }
        Catalog(read("skills"), read("subagents"), read("mcp"))
    }

    override suspend fun git(id: String): String = withContext(Dispatchers.IO) {
        getJson("/v1/sessions/$id/git").optString("status")
    }

    private fun parseSummary(o: JSONObject) = SessionSummary(
        id = o.getString("id"),
        hostId = o.optString("hostId", "local"),
        cwd = o.optString("cwd"),
        mode = o.optString("mode"),
        status = o.optString("status"),
        title = o.optString("title"),
        preview = o.optString("preview"),
        updatedAt = o.optString("updatedAt"),
        live = o.optBoolean("live"),
        archived = o.optBoolean("archived"),
        changes = o.optInt("changes"),
        added = o.optInt("added"),
        removed = o.optInt("removed"),
        children = parseChildren(o),
    )

    private fun parseChildren(o: JSONObject): List<ChildSession> = buildList {
        val kids = o.optJSONArray("children") ?: return@buildList
        for (i in 0 until kids.length()) {
            val c = kids.optJSONObject(i) ?: continue
            val id = c.optString("id")
            val title = c.optString("title")
            if (id.isBlank() && title.isBlank()) continue
            add(ChildSession(id, title, c.optString("type"), c.optString("updatedAt")))
        }
    }

    private fun parseDetail(o: JSONObject): SessionDetail {
        val events = o.optJSONArray("events") ?: JSONArray()
        val perms = o.optJSONArray("permissions") ?: JSONArray()
        val diffs = o.optJSONArray("diffFiles") ?: JSONArray()
        return SessionDetail(
            id = o.getString("id"),
            hostId = o.optString("hostId", "local"),
            cwd = o.optString("cwd"),
            mode = o.optString("mode"),
            model = o.optString("model"),
            approval = o.optString("approval"),
            status = o.optString("status"),
            title = o.optString("title"),
            preview = o.optString("preview"),
            live = o.optBoolean("live"),
            archived = o.optBoolean("archived"),
            events = buildList {
                for (i in 0 until events.length()) {
                    val e = events.getJSONObject(i)
                    val meta = e.optJSONArray("meta") ?: JSONArray()
                    val atts = buildList {
                        for (j in 0 until meta.length()) {
                            val a = meta.optJSONObject(j) ?: continue
                            add(Attachment(a.optString("name"), a.optString("mime"), a.optString("data")))
                        }
                    }
                    val edit = e.optJSONObject("edit")?.let { ed ->
                        val lines = ed.optJSONArray("lines") ?: JSONArray()
                        FileEdit(
                            path = ed.optString("path"),
                            status = ed.optString("status"),
                            added = ed.optInt("added"),
                            removed = ed.optInt("removed"),
                            lines = buildList {
                                for (k in 0 until lines.length()) {
                                    val ln = lines.optJSONObject(k) ?: continue
                                    add(DiffLine(ln.optString("kind"), ln.optString("text")))
                                }
                            },
                        )
                    }
                    val todos = e.optJSONArray("todos") ?: JSONArray()
                    add(
                        TranscriptEvent(
                            type = e.optString("type"),
                            text = e.optString("text"),
                            attachments = atts,
                            kind = e.optString("kind"),
                            edit = edit,
                            toolId = e.optString("toolId"),
                            status = e.optString("status"),
                            command = e.optString("command"),
                            output = e.optString("output"),
                            image = e.optString("image"),
                            childSession = e.optString("childSession"),
                            todos = buildList {
                                for (k in 0 until todos.length()) {
                                    val td = todos.optJSONObject(k) ?: continue
                                    add(TodoItem(td.optString("id"), td.optString("content"), td.optString("status")))
                                }
                            },
                        ),
                    )
                }
            },
            permissions = buildList {
                for (i in 0 until perms.length()) {
                    val p = perms.getJSONObject(i)
                    val opts = p.optJSONArray("options")
                    add(
                        PermissionReq(
                            p.optString("id"),
                            p.optString("summary"),
                            p.optString("outcome"),
                            buildList {
                                if (opts == null) return@buildList
                                for (j in 0 until opts.length()) {
                                    val o = opts.optJSONObject(j) ?: continue
                                    add(PermOption(o.optString("id"), o.optString("name").ifBlank { o.optString("id") }))
                                }
                            },
                            p.optBoolean("timedOut"),
                        ),
                    )
                }
            },
            diffFiles = buildList {
                for (i in 0 until diffs.length()) {
                    val f = diffs.getJSONObject(i)
                    add(DiffFile(f.optString("path"), f.optString("patch"), f.optString("status"), f.optInt("added"), f.optInt("removed")))
                }
            },
            gitStatus = o.optString("gitStatus"),
            children = parseChildren(o),
            multitask = o.optBoolean("multitask"),
            extraDirs = buildList {
                val extra = o.optJSONArray("extraDirs") ?: JSONArray()
                for (i in 0 until extra.length()) add(extra.optString(i))
            },
            prompts = buildList {
                val prompts = o.optJSONArray("prompts") ?: JSONArray()
                for (i in 0 until prompts.length()) {
                    val p = prompts.optJSONObject(i) ?: continue
                    val questions = p.optJSONArray("questions") ?: JSONArray()
                    val todos = p.optJSONArray("todos") ?: JSONArray()
                    add(
                        ClientPrompt(
                            id = p.optString("id"),
                            method = p.optString("method"),
                            title = p.optString("title"),
                            name = p.optString("name"),
                            overview = p.optString("overview"),
                            plan = p.optString("plan"),
                            outcome = p.optString("outcome"),
                            timedOut = p.optBoolean("timedOut"),
                            questions = buildList {
                                for (j in 0 until questions.length()) {
                                    val q = questions.optJSONObject(j) ?: continue
                                    val opts = q.optJSONArray("options") ?: JSONArray()
                                    add(
                                        AskQuestion(
                                            id = q.optString("id"),
                                            prompt = q.optString("prompt"),
                                            allowMultiple = q.optBoolean("allowMultiple"),
                                            options = buildList {
                                                for (k in 0 until opts.length()) {
                                                    val c = opts.optJSONObject(k) ?: continue
                                                    add(AskChoice(c.optString("id"), c.optString("label"), c.optString("description")))
                                                }
                                            },
                                        ),
                                    )
                                }
                            },
                            todos = buildList {
                                for (j in 0 until todos.length()) {
                                    val td = todos.optJSONObject(j) ?: continue
                                    add(TodoItem(td.optString("id"), td.optString("content"), td.optString("status")))
                                }
                            },
                        ),
                    )
                }
            },
        )
    }

    private fun parseShell(o: JSONObject) = ShellPage(
        id = o.optString("id"),
        title = o.optString("title"),
        output = o.optString("output"),
        next = o.optInt("next"),
        alive = o.optBoolean("alive", true),
    )

    private fun open(path: String, method: String): HttpURLConnection {
        val url = URL(baseUrl.trimEnd('/') + path)
        val c = (url.openConnection() as HttpURLConnection).apply {
            requestMethod = method
            connectTimeout = 8_000
            readTimeout = 30_000
            useCaches = false
            setRequestProperty("Cache-Control", "no-store")
            setRequestProperty("Authorization", "Bearer $token")
            setRequestProperty("Accept", "application/json")
            // Never set Origin — bridge refuses browser origins
        }
        return c
    }

    private fun getJson(path: String): JSONObject {
        val c = open(path, "GET")
        return try {
            val code = c.responseCode
            val stream = if (code in 200..299) c.inputStream else c.errorStream
            val text = stream.bufferedReader().readText()
            if (code !in 200..299) error("HTTP $code: $text")
            JSONObject(text)
        } finally {
            c.disconnect()
        }
    }

    private fun getArray(path: String): JSONArray {
        val c = open(path, "GET")
        return try {
            val code = c.responseCode
            val stream = if (code in 200..299) c.inputStream else c.errorStream
            val text = stream.bufferedReader().readText()
            if (code !in 200..299) error("HTTP $code: $text")
            JSONArray(text)
        } finally {
            c.disconnect()
        }
    }

    private fun postJson(path: String, body: JSONObject): JSONObject {
        val c = open(path, "POST").apply {
            doOutput = true
            setRequestProperty("Content-Type", "application/json")
        }
        return try {
            OutputStreamWriter(c.outputStream).use { it.write(body.toString()) }
            val code = c.responseCode
            val stream = if (code in 200..299) c.inputStream else c.errorStream
            val text = stream?.bufferedReader()?.readText().orEmpty()
            if (code !in 200..299) error("HTTP $code: $text")
            if (text.isBlank()) JSONObject() else JSONObject(text)
        } finally {
            c.disconnect()
        }
    }

    fun readEvents(sessionId: String, onEvent: (JSONObject) -> Unit) {
        val c = open("/v1/sessions/$sessionId/events", "GET").apply {
            setRequestProperty("Accept", "text/event-stream")
            readTimeout = 0
        }
        try {
            BufferedReader(InputStreamReader(c.inputStream)).use { reader ->
                val buf = StringBuilder()
                while (true) {
                    val line = reader.readLine() ?: break
                    if (line.startsWith("data:")) {
                        buf.append(line.removePrefix("data:").trim())
                    } else if (line.isEmpty() && buf.isNotEmpty()) {
                        runCatching { onEvent(JSONObject(buf.toString())) }
                        buf.clear()
                    }
                }
            }
        } finally {
            c.disconnect()
        }
    }
}
