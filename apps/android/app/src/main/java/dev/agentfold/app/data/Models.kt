package dev.agentfold.app.data

data class Health(
    val ok: Boolean = false,
    val agentLoggedIn: Boolean = false,
    val agentLoginKnown: Boolean = false,
    val version: String = "",
    val mock: Boolean = false,
)

data class SessionSummary(
    val id: String,
    val hostId: String = "local",
    val cwd: String = "",
    val mode: String = "agent",
    val status: String = "running",
    val title: String = "New agent",
    val preview: String = "",
    val updatedAt: String = "",
    val live: Boolean = false,
    val archived: Boolean = false,
    val changes: Int = 0,
    val added: Int = 0,
    val removed: Int = 0,
    val children: List<ChildSession> = emptyList(),
)

data class Attachment(
    val name: String = "",
    val mime: String = "",
    val data: String = "",
)

data class DiffLine(
    val kind: String = "",
    val text: String = "",
)

data class FileEdit(
    val path: String = "",
    val status: String = "",
    val added: Int = 0,
    val removed: Int = 0,
    val lines: List<DiffLine> = emptyList(),
)

data class TodoItem(
    val id: String = "",
    val content: String = "",
    val status: String = "pending",
)

data class TranscriptEvent(
    val type: String,
    val text: String = "",
    val attachments: List<Attachment> = emptyList(),
    val kind: String = "",
    val edit: FileEdit? = null,
    val toolId: String = "",
    val status: String = "",
    val command: String = "",
    val output: String = "",
    val image: String = "",
    val todos: List<TodoItem> = emptyList(),
    val childSession: String = "",
)

data class SessionDetail(
    val id: String,
    val hostId: String = "local",
    val cwd: String = "",
    val mode: String = "agent",
    val model: String = "",
    val approval: String = "",
    val extraDirs: List<String> = emptyList(),
    val multitask: Boolean = false,
    val status: String = "running",
    val title: String = "",
    val preview: String = "",
    val live: Boolean = false,
    val archived: Boolean = false,
    val events: List<TranscriptEvent> = emptyList(),
    val permissions: List<PermissionReq> = emptyList(),
    val prompts: List<ClientPrompt> = emptyList(),
    val diffFiles: List<DiffFile> = emptyList(),
    val gitStatus: String = "",
    val children: List<ChildSession> = emptyList(),
)

data class ChildSession(
    val id: String,
    val title: String = "",
    val type: String = "",
    val updatedAt: String = "",
)

data class PermOption(
    val id: String,
    val name: String,
)

data class PermissionReq(
    val id: String,
    val summary: String,
    val outcome: String = "",
    val options: List<PermOption> = emptyList(),
    val timedOut: Boolean = false,
)

data class AskChoice(val id: String, val label: String, val description: String = "")

data class AskQuestion(
    val id: String,
    val prompt: String,
    val allowMultiple: Boolean = false,
    val options: List<AskChoice> = emptyList(),
)

data class AskAnswer(val questionId: String, val selectedOptionIds: List<String>, val text: String = "")

data class ClientPrompt(
    val id: String,
    val method: String,
    val title: String = "",
    val questions: List<AskQuestion> = emptyList(),
    val name: String = "",
    val overview: String = "",
    val plan: String = "",
    val todos: List<TodoItem> = emptyList(),
    val outcome: String = "",
    val timedOut: Boolean = false,
)

data class DiffFile(
    val path: String,
    val patch: String = "",
    val status: String = "",
    val added: Int = 0,
    val removed: Int = 0,
) {
    fun changeCounts(): Pair<Int, Int> {
        if (added != 0 || removed != 0) return added to removed
        var plus = 0
        var minus = 0
        for (line in patch.lineSequence()) {
            when {
                line.startsWith("+++") || line.startsWith("---") -> Unit
                line.startsWith("+") -> plus++
                line.startsWith("-") -> minus++
            }
        }
        return plus to minus
    }
}

data class DirEntry(
    val name: String,
    val path: String,
    val project: Boolean = false,
    val file: Boolean = false,
)

data class DirList(
    val path: String,
    val parent: String = "",
    val dirs: List<DirEntry> = emptyList(),
    val files: List<DirEntry> = emptyList(),
)

data class FileBody(
    val path: String,
    val name: String,
    val text: String,
    val truncated: Boolean = false,
)

data class ShellTab(
    val id: String,
    val title: String,
    val alive: Boolean = true,
)

data class ShellPage(
    val id: String,
    val title: String,
    val output: String = "",
    val next: Int = 0,
    val alive: Boolean = true,
)

data class ModelChoice(
    val id: String,
    val name: String = "",
)

data class CatalogItem(
    val name: String,
    val description: String = "",
    val kind: String = "",
    val server: String = "",
    val status: String = "",
)

data class Catalog(
    val skills: List<CatalogItem> = emptyList(),
    val subagents: List<CatalogItem> = emptyList(),
    val mcp: List<CatalogItem> = emptyList(),
)

data class ComposerDraft(
    val text: String = "",
    val attachments: List<Attachment> = emptyList(),
    val mode: String = "agent",
    val cursor: Int = -1,
)

data class QueuedMessage(
    val text: String,
    val attachmentsJson: String? = null,
)

data class HostProfile(
    val id: String,
    val name: String,
    val kind: String, // local | ssh
    val baseUrl: String,
    val token: String = "",
    val sshHost: String = "",
    val sshUser: String = "",
)

/** Backend abstraction — LocalAcp now; Cloud in Phase 2 */
interface SessionBackend {
    suspend fun health(): Health
    suspend fun listSessions(): List<SessionSummary>
    suspend fun createSession(cwd: String, mode: String): SessionSummary
    suspend fun fork(id: String): SessionSummary
    suspend fun getSession(id: String): SessionDetail
    suspend fun prompt(id: String, text: String, attachmentsJson: String? = null, interrupt: Boolean = false)
    suspend fun cancel(id: String)
    suspend fun resolvePermission(id: String, requestId: String, outcome: String)
    suspend fun resolvePrompt(id: String, requestId: String, outcome: String, answers: List<AskAnswer> = emptyList(), plan: String = "")
    suspend fun diff(id: String): List<DiffFile>
    suspend fun git(id: String): String
}
