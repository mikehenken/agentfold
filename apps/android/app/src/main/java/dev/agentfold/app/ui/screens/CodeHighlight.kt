package dev.agentfold.app.ui.screens

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.withStyle
import dev.agentfold.app.ui.theme.Af

private val plain = SpanStyle(color = Af.chatText)
private val keyword = SpanStyle(color = Af.accent)
private val stringStyle = SpanStyle(color = Color(0xFFE2B15A))
private val commentStyle = SpanStyle(color = Af.chromeFaint)
private val numberStyle = SpanStyle(color = Af.statusOk)

internal fun highlightSource(fileName: String, source: String): AnnotatedString {
    val name = fileName.substringAfterLast('/').lowercase()
    return buildAnnotatedString {
        when {
            name.endsWith(".md") || name.endsWith(".markdown") -> paintMarkdown(source)
            name.endsWith(".xml") || name.endsWith(".html") || name.endsWith(".htm") || name.endsWith(".svg") ->
                paintXml(source)
            else -> {
                val comments = commentFor(name)
                if (comments == Comments.Both) append(source)
                else paintCode(source, keywordsFor(name), comments)
            }
        }
    }
}

private enum class Comments { None, Slash, Hash, Both }

private fun commentFor(name: String): Comments = when {
    name.endsWith(".json") -> Comments.None
    name.endsWith(".py") || name.endsWith(".sh") || name.endsWith(".bash") || name.endsWith(".zsh") ||
        name.endsWith(".yml") || name.endsWith(".yaml") || name.endsWith(".toml") ||
        name.endsWith(".rb") || name == "dockerfile" || name == "makefile" -> Comments.Hash
    name.endsWith(".kt") || name.endsWith(".kts") || name.endsWith(".java") || name.endsWith(".go") ||
        name.endsWith(".js") || name.endsWith(".jsx") || name.endsWith(".mjs") || name.endsWith(".cjs") ||
        name.endsWith(".ts") || name.endsWith(".tsx") || name.endsWith(".css") || name.endsWith(".scss") ||
        name.endsWith(".c") || name.endsWith(".h") || name.endsWith(".cpp") || name.endsWith(".rs") ||
        name.endsWith(".gradle") -> Comments.Slash
    else -> Comments.Both
}

private fun keywordsFor(name: String): Set<String> = when {
    name.endsWith(".go") -> goKeys
    name.endsWith(".kt") || name.endsWith(".kts") -> ktKeys
    name.endsWith(".java") -> javaKeys
    name.endsWith(".py") -> pyKeys
    name.endsWith(".js") || name.endsWith(".jsx") || name.endsWith(".mjs") || name.endsWith(".cjs") ||
        name.endsWith(".ts") || name.endsWith(".tsx") -> jsKeys
    name.endsWith(".sh") || name.endsWith(".bash") || name.endsWith(".zsh") -> shKeys
    name.endsWith(".rs") -> rsKeys
    name.endsWith(".json") -> jsonKeys
    else -> emptySet()
}

private fun AnnotatedString.Builder.paintCode(source: String, keys: Set<String>, comments: Comments) {
    val n = source.length
    var i = 0
    while (i < n) {
        val c = source[i]
        if (comments != Comments.None && comments != Comments.Hash && source.startsWith("//", i)) {
            i = takeLine(source, i, commentStyle)
            continue
        }
        if (comments != Comments.None && comments != Comments.Hash && source.startsWith("/*", i)) {
            val end = source.indexOf("*/", i + 2).let { if (it < 0) n else it + 2 }
            withStyle(commentStyle) { append(source.substring(i, end)) }
            i = end
            continue
        }
        if ((comments == Comments.Hash || comments == Comments.Both) && c == '#') {
            i = takeLine(source, i, commentStyle)
            continue
        }
        if (source.startsWith("\"\"\"", i) || source.startsWith("'''", i)) {
            val q = source.substring(i, i + 3)
            val end = source.indexOf(q, i + 3).let { if (it < 0) n else it + 3 }
            withStyle(stringStyle) { append(source.substring(i, end)) }
            i = end
            continue
        }
        if (c == '"' || c == '\'' || c == '`') {
            i = takeString(source, i, c)
            continue
        }
        if (c.isDigit()) {
            var j = i + 1
            while (j < n && (source[j].isDigit() || source[j] == '.' || source[j] == 'x' || source[j] in 'a'..'f' || source[j] in 'A'..'F')) j++
            withStyle(numberStyle) { append(source.substring(i, j)) }
            i = j
            continue
        }
        if (c.isLetter() || c == '_') {
            var j = i + 1
            while (j < n && (source[j].isLetterOrDigit() || source[j] == '_')) j++
            val word = source.substring(i, j)
            withStyle(if (word in keys) keyword else plain) { append(word) }
            i = j
            continue
        }
        withStyle(plain) { append(c) }
        i++
    }
}

private fun AnnotatedString.Builder.paintMarkdown(source: String) {
    val n = source.length
    var i = 0
    var fence = false
    while (i < n) {
        if (source.startsWith("```", i)) {
            val end = source.indexOf('\n', i).let { if (it < 0) n else it + 1 }
            withStyle(commentStyle) { append(source.substring(i, end)) }
            fence = !fence
            i = end
            continue
        }
        if (!fence && (i == 0 || source[i - 1] == '\n') && source[i] == '#') {
            i = takeLine(source, i, keyword)
            continue
        }
        if (!fence && source.startsWith("`", i)) {
            val end = source.indexOf('`', i + 1).let { if (it < 0) i + 1 else it + 1 }
            withStyle(stringStyle) { append(source.substring(i, end)) }
            i = end
            continue
        }
        val end = if (fence) {
            source.indexOf("```", i).let { if (it < 0) n else it }
        } else {
            val nl = source.indexOf('\n', i).let { if (it < 0) n else it + 1 }
            val tick = source.indexOf('`', i).let { if (it < 0) n else it }
            minOf(nl, tick)
        }
        withStyle(plain) { append(source.substring(i, end)) }
        i = end
    }
}

private fun AnnotatedString.Builder.paintXml(source: String) {
    val n = source.length
    var i = 0
    while (i < n) {
        if (source.startsWith("<!--", i)) {
            val end = source.indexOf("-->", i + 4).let { if (it < 0) n else it + 3 }
            withStyle(commentStyle) { append(source.substring(i, end)) }
            i = end
            continue
        }
        if (source[i] == '"' || source[i] == '\'') {
            i = takeString(source, i, source[i])
            continue
        }
        if (source[i] == '<') {
            withStyle(plain) { append('<') }
            i++
            if (i < n && source[i] == '/') {
                withStyle(plain) { append('/') }
                i++
            }
            val start = i
            while (i < n && (source[i].isLetterOrDigit() || source[i] == ':' || source[i] == '-' || source[i] == '_')) i++
            if (i > start) withStyle(keyword) { append(source.substring(start, i)) }
            continue
        }
        withStyle(plain) { append(source[i]) }
        i++
    }
}

private fun AnnotatedString.Builder.takeLine(source: String, start: Int, style: SpanStyle): Int {
    val end = source.indexOf('\n', start).let { if (it < 0) source.length else it }
    withStyle(style) { append(source.substring(start, end)) }
    return end
}

private fun AnnotatedString.Builder.takeString(source: String, start: Int, quote: Char): Int {
    var j = start + 1
    while (j < source.length) {
        if (source[j] == '\\') {
            j += 2
            continue
        }
        if (source[j] == quote || source[j] == '\n') {
            if (source[j] == quote) j++
            break
        }
        j++
    }
    withStyle(stringStyle) { append(source.substring(start, j.coerceAtMost(source.length))) }
    return j.coerceAtMost(source.length)
}

private val goKeys = setOf(
    "break", "case", "chan", "const", "continue", "default", "defer", "else", "fallthrough", "for",
    "func", "go", "goto", "if", "import", "interface", "map", "package", "range", "return", "select",
    "struct", "switch", "type", "var", "true", "false", "nil",
)
private val ktKeys = setOf(
    "as", "break", "class", "continue", "do", "else", "false", "for", "fun", "if", "in", "interface",
    "is", "null", "object", "package", "return", "super", "this", "throw", "true", "try", "typealias",
    "typeof", "val", "var", "when", "while", "import", "override", "private", "internal", "data", "sealed",
)
private val javaKeys = setOf(
    "abstract", "assert", "boolean", "break", "byte", "case", "catch", "char", "class", "const",
    "continue", "default", "do", "double", "else", "enum", "extends", "final", "finally", "float",
    "for", "goto", "if", "implements", "import", "instanceof", "int", "interface", "long", "native",
    "new", "package", "private", "protected", "public", "return", "short", "static", "strictfp",
    "super", "switch", "synchronized", "this", "throw", "throws", "transient", "try", "void", "volatile",
    "while", "true", "false", "null",
)
private val pyKeys = setOf(
    "and", "as", "assert", "async", "await", "break", "class", "continue", "def", "del", "elif",
    "else", "except", "False", "finally", "for", "from", "global", "if", "import", "in", "is",
    "lambda", "None", "nonlocal", "not", "or", "pass", "raise", "return", "True", "try", "while",
    "with", "yield",
)
private val jsKeys = setOf(
    "as", "async", "await", "break", "case", "catch", "class", "const", "continue", "debugger",
    "default", "delete", "do", "else", "export", "extends", "false", "finally", "for", "from",
    "function", "if", "import", "in", "instanceof", "let", "new", "null", "of", "return", "static",
    "super", "switch", "this", "throw", "true", "try", "typeof", "undefined", "var", "void", "while",
    "with", "yield",
)
private val shKeys = setOf(
    "if", "then", "else", "elif", "fi", "for", "while", "until", "do", "done", "case", "esac",
    "in", "function", "return", "local", "export", "set",
)
private val rsKeys = setOf(
    "as", "async", "await", "break", "const", "continue", "crate", "else", "enum", "extern", "false",
    "fn", "for", "if", "impl", "in", "let", "loop", "match", "mod", "move", "mut", "pub", "ref",
    "return", "self", "Self", "static", "struct", "super", "trait", "true", "type", "unsafe", "use",
    "where", "while",
)
private val jsonKeys = setOf("true", "false", "null")
