package dev.agentfold.app.ui.screens

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import dev.agentfold.app.ui.theme.Af

/**
 * A small xterm-style screen. Enough for an interactive bash: cursor
 * movement, erase, SGR color, alternate screen, and the modes readline uses.
 */
internal class TermEmulator(cols: Int, rows: Int) {
    var cols = cols.coerceIn(2, 500)
        private set
    var rows = rows.coerceIn(2, 200)
        private set
    var generation by mutableStateOf(0)
        private set
    var appCursor = false
        private set
    var bracketedPaste = false
        private set

    private var mainGrid = blank(this.rows, this.cols)
    private var altGrid = blank(this.rows, this.cols)
    private var grid = mainGrid
    private var onAlt = false
    private val scrollback = ArrayDeque<Array<Cell>>()
    private var cursorX = 0
    private var cursorY = 0
    private var savedX = 0
    private var savedY = 0
    private var altX = 0
    private var altY = 0
    private var scrollTop = 0
    private var scrollBottom = this.rows - 1
    private var penFg = -1
    private var penBg = -1
    private var penBold = false
    private var autowrap = true
    private var cursorOn = true
    private var reply = ""
    private val pending = StringBuilder()

    fun resize(nextCols: Int, nextRows: Int) {
        val c = nextCols.coerceIn(2, 500)
        val r = nextRows.coerceIn(2, 200)
        if (c == cols && r == rows) return
        mainGrid = refit(mainGrid, r, c)
        altGrid = refit(altGrid, r, c)
        grid = if (onAlt) altGrid else mainGrid
        cols = c
        rows = r
        scrollTop = 0
        scrollBottom = r - 1
        cursorX = cursorX.coerceIn(0, c - 1)
        cursorY = cursorY.coerceIn(0, r - 1)
        generation++
    }

    fun reset() {
        mainGrid = blank(rows, cols)
        altGrid = blank(rows, cols)
        grid = mainGrid
        onAlt = false
        scrollback.clear()
        cursorX = 0
        cursorY = 0
        scrollTop = 0
        scrollBottom = rows - 1
        penFg = -1
        penBg = -1
        penBold = false
        autowrap = true
        cursorOn = true
        appCursor = false
        bracketedPaste = false
        reply = ""
        pending.clear()
        generation++
    }

    fun feed(chunk: String) {
        if (chunk.isEmpty() && pending.isEmpty()) return
        val s = pending.toString() + chunk
        pending.clear()
        var i = 0
        while (i < s.length) {
            val c = s[i]
            if (c == ESC) {
                val used = consumeEsc(s, i)
                if (used < 0) {
                    pending.append(s.substring(i))
                    break
                }
                i += used
                continue
            }
            if (c.isHighSurrogate() && i + 1 < s.length && s[i + 1].isLowSurrogate()) {
                putChar(c)
                putChar(s[i + 1])
                i += 2
                continue
            }
            putChar(c)
            i++
        }
        if (pending.length > 4096) pending.delete(0, pending.length - 64)
        generation++
    }

    fun takeReply(): String {
        val out = reply
        reply = ""
        return out
    }

    fun snapshot(): AnnotatedString {
        val fgDefault = Af.chatText
        val bgDefault = Color.Transparent
        return buildAnnotatedString {
            scrollback.forEach { line ->
                appendLine(this, line, cols, fgDefault, bgDefault, cursorAt = -1)
                append('\n')
            }
            for (y in 0 until rows) {
                val cursorAt = if (cursorOn && y == cursorY) cursorX else -1
                appendLine(this, grid[y], cols, fgDefault, bgDefault, cursorAt)
                if (y != rows - 1) append('\n')
            }
        }
    }

    private fun putChar(c: Char) {
        when (c) {
            '\r' -> cursorX = 0
            '\n' -> {
                cursorX = 0
                moveDown()
            }
            '\b' -> if (cursorX > 0) cursorX--
            '\t' -> cursorX = ((cursorX / 8) + 1) * 8
            '\u0007' -> Unit
            else -> {
                if (c.code < 32) return
                if (cursorX >= cols) {
                    if (autowrap) {
                        cursorX = 0
                        moveDown()
                    } else {
                        cursorX = cols - 1
                    }
                }
                if (cursorX >= cols) cursorX = cols - 1
                val cell = grid[cursorY][cursorX]
                cell.ch = c
                cell.fg = penFg
                cell.bg = penBg
                cell.bold = penBold
                cursorX++
            }
        }
        if (cursorX > cols) cursorX = cols
    }

    private fun moveDown() {
        if (cursorY == scrollBottom) scrollUp()
        else if (cursorY < rows - 1) cursorY++
    }

    private fun scrollUp() {
        if (!onAlt && scrollTop == 0) {
            scrollback.addLast(Array(cols) { grid[0][it].copy() })
            while (scrollback.size > 400) scrollback.removeFirst()
        }
        for (y in scrollTop until scrollBottom) {
            for (x in 0 until cols) grid[y][x].take(grid[y + 1][x])
        }
        clearRange(scrollBottom, 0, cols)
    }

    private fun scrollDown() {
        for (y in scrollBottom downTo scrollTop + 1) {
            for (x in 0 until cols) grid[y][x].take(grid[y - 1][x])
        }
        clearRange(scrollTop, 0, cols)
    }

    private fun consumeEsc(s: String, start: Int): Int {
        if (start + 1 >= s.length) return -1
        when (s[start + 1]) {
            '[' -> return consumeCsi(s, start)
            ']' -> return consumeOsc(s, start)
            '7' -> {
                savedX = cursorX
                savedY = cursorY
                return 2
            }
            '8' -> {
                cursorX = savedX.coerceIn(0, cols - 1)
                cursorY = savedY.coerceIn(0, rows - 1)
                return 2
            }
            'D' -> {
                moveDown()
                return 2
            }
            'M' -> {
                if (cursorY == scrollTop) scrollDown() else if (cursorY > 0) cursorY--
                return 2
            }
            'E' -> {
                cursorX = 0
                moveDown()
                return 2
            }
            'c' -> {
                reset()
                return 2
            }
            '(', ')' -> return if (start + 2 < s.length) 3 else -1
            else -> return 2
        }
    }

    private fun consumeOsc(s: String, start: Int): Int {
        var i = start + 2
        while (i < s.length) {
            if (s[i] == '\u0007') return i - start + 1
            if (s[i] == ESC && i + 1 < s.length && s[i + 1] == '\\') return i - start + 2
            if (s[i] == ESC) return -1
            i++
        }
        return -1
    }

    private fun consumeCsi(s: String, start: Int): Int {
        var i = start + 2
        if (i >= s.length) return -1
        var priv = false
        if (s[i] == '?') {
            priv = true
            i++
        }
        val params = ArrayList<Int>(4)
        var cur = -1
        var any = false
        while (i < s.length) {
            val ch = s[i]
            when {
                ch in '0'..'9' -> {
                    cur = (if (cur < 0) 0 else cur) * 10 + (ch.code - 48)
                    any = true
                    if (cur > 9999) cur = 9999
                }
                ch == ';' -> {
                    params.add(if (cur < 0) 0 else cur)
                    cur = -1
                    any = true
                }
                ch in ' '..'/' || ch == '>' || ch == '!' -> Unit
                ch in '@'..'~' -> {
                    if (any || cur >= 0) params.add(if (cur < 0) 0 else cur)
                    runCsi(priv, ch, params)
                    return i - start + 1
                }
                else -> return i - start + 1
            }
            i++
        }
        return -1
    }

    private fun runCsi(priv: Boolean, final: Char, p: List<Int>) {
        fun one(default: Int = 1): Int {
            val v = p.firstOrNull() ?: 0
            return if (v <= 0) default else v
        }
        when (final) {
            'A' -> cursorY = (cursorY - one()).coerceAtLeast(0)
            'B' -> cursorY = (cursorY + one()).coerceAtMost(rows - 1)
            'C' -> cursorX = (cursorX + one()).coerceAtMost(cols - 1)
            'D' -> cursorX = (cursorX - one()).coerceAtLeast(0)
            'G' -> cursorX = (one() - 1).coerceIn(0, cols - 1)
            'd' -> cursorY = (one() - 1).coerceIn(0, rows - 1)
            'H', 'f' -> {
                val row = ((p.getOrNull(0) ?: 0).let { if (it <= 0) 1 else it }) - 1
                val col = ((p.getOrNull(1) ?: 0).let { if (it <= 0) 1 else it }) - 1
                cursorY = row.coerceIn(0, rows - 1)
                cursorX = col.coerceIn(0, cols - 1)
            }
            'J' -> eraseDisplay(p.firstOrNull() ?: 0)
            'K' -> eraseLine(p.firstOrNull() ?: 0)
            'm' -> sgr(if (p.isEmpty()) listOf(0) else p)
            'h' -> if (priv) decMode(p, true)
            'l' -> if (priv) decMode(p, false)
            'r' -> {
                val top = ((p.getOrNull(0) ?: 1).let { if (it <= 0) 1 else it }) - 1
                val bot = ((p.getOrNull(1) ?: rows).let { if (it <= 0) rows else it }) - 1
                if (top in 0 until rows && bot in 0 until rows && top < bot) {
                    scrollTop = top
                    scrollBottom = bot
                }
                cursorX = 0
                cursorY = 0
            }
            'L' -> insertLines(one())
            'M' -> deleteLines(one())
            '@' -> insertChars(one())
            'P' -> deleteChars(one())
            'X' -> repeat(one().coerceAtMost(cols)) {
                if (cursorX + it < cols) grid[cursorY][cursorX + it].clear()
            }
            'S' -> repeat(one()) { scrollUp() }
            'T' -> repeat(one()) { scrollDown() }
            'n' -> if ((p.firstOrNull() ?: 0) == 6) reply = "$ESC[${cursorY + 1};${cursorX + 1}R"
            's' -> {
                savedX = cursorX
                savedY = cursorY
            }
            'u' -> {
                cursorX = savedX.coerceIn(0, cols - 1)
                cursorY = savedY.coerceIn(0, rows - 1)
            }
        }
    }

    private fun decMode(p: List<Int>, on: Boolean) {
        for (mode in p) {
            when (mode) {
                1 -> appCursor = on
                7 -> autowrap = on
                25 -> cursorOn = on
                47, 1047, 1049 -> if (on) enterAlt() else leaveAlt()
                2004 -> bracketedPaste = on
            }
        }
    }

    private fun enterAlt() {
        if (onAlt) return
        onAlt = true
        altX = cursorX
        altY = cursorY
        clearGrid(altGrid)
        grid = altGrid
        cursorX = 0
        cursorY = 0
    }

    private fun leaveAlt() {
        if (!onAlt) return
        onAlt = false
        grid = mainGrid
        cursorX = altX.coerceIn(0, cols - 1)
        cursorY = altY.coerceIn(0, rows - 1)
    }

    private fun sgr(p: List<Int>) {
        var i = 0
        while (i < p.size) {
            when (val v = p[i]) {
                0 -> {
                    penFg = -1
                    penBg = -1
                    penBold = false
                }
                1 -> penBold = true
                22 -> penBold = false
                in 30..37 -> penFg = v - 30
                in 40..47 -> penBg = v - 40
                in 90..97 -> penFg = v - 90 + 8
                in 100..107 -> penBg = v - 100 + 8
                39 -> penFg = -1
                49 -> penBg = -1
                38, 48 -> {
                    val fg = v == 38
                    if (i + 2 < p.size && p[i + 1] == 5) {
                        if (fg) penFg = p[i + 2] else penBg = p[i + 2]
                        i += 2
                    } else if (i + 4 < p.size && p[i + 1] == 2) {
                        val packed = 0x1000000 or (p[i + 2] shl 16) or (p[i + 3] shl 8) or p[i + 4]
                        if (fg) penFg = packed else penBg = packed
                        i += 4
                    }
                }
            }
            i++
        }
    }

    private fun eraseDisplay(mode: Int) {
        when (mode) {
            1 -> {
                clearRange(cursorY, 0, cursorX + 1)
                for (y in 0 until cursorY) clearRange(y, 0, cols)
            }
            2, 3 -> {
                clearGrid(grid)
                if (mode == 3) scrollback.clear()
            }
            else -> {
                clearRange(cursorY, cursorX, cols)
                for (y in cursorY + 1 until rows) clearRange(y, 0, cols)
            }
        }
    }

    private fun eraseLine(mode: Int) {
        when (mode) {
            1 -> clearRange(cursorY, 0, cursorX + 1)
            2 -> clearRange(cursorY, 0, cols)
            else -> clearRange(cursorY, cursorX, cols)
        }
    }

    private fun insertLines(n: Int) {
        val count = n.coerceAtMost(rows)
        for (y in scrollBottom downTo cursorY + count) {
            for (x in 0 until cols) grid[y][x].take(grid[y - count][x])
        }
        for (y in cursorY until (cursorY + count).coerceAtMost(scrollBottom + 1)) clearRange(y, 0, cols)
    }

    private fun deleteLines(n: Int) {
        val count = n.coerceAtMost(rows)
        for (y in cursorY..scrollBottom - count) {
            for (x in 0 until cols) grid[y][x].take(grid[y + count][x])
        }
        for (y in (scrollBottom - count + 1).coerceAtLeast(cursorY)..scrollBottom) clearRange(y, 0, cols)
    }

    private fun insertChars(n: Int) {
        val count = n.coerceAtMost(cols)
        val line = grid[cursorY]
        for (x in cols - 1 downTo cursorX + count) line[x].take(line[x - count])
        for (x in cursorX until (cursorX + count).coerceAtMost(cols)) line[x].clear()
    }

    private fun deleteChars(n: Int) {
        val count = n.coerceAtMost(cols)
        val line = grid[cursorY]
        for (x in cursorX until cols - count) line[x].take(line[x + count])
        for (x in (cols - count).coerceAtLeast(cursorX) until cols) line[x].clear()
    }

    private fun clearRange(y: Int, from: Int, until: Int) {
        if (y !in 0 until rows) return
        for (x in from.coerceAtLeast(0) until until.coerceAtMost(cols)) grid[y][x].clear()
    }
}

private const val ESC = '\u001b'

private class Cell(
    var ch: Char = ' ',
    var fg: Int = -1,
    var bg: Int = -1,
    var bold: Boolean = false,
) {
    fun copy() = Cell(ch, fg, bg, bold)
    fun take(other: Cell) {
        ch = other.ch
        fg = other.fg
        bg = other.bg
        bold = other.bold
    }
    fun clear() {
        ch = ' '
        fg = -1
        bg = -1
        bold = false
    }
}

private fun blank(rows: Int, cols: Int) = Array(rows) { Array(cols) { Cell() } }

private fun clearGrid(grid: Array<Array<Cell>>) {
    for (row in grid) for (cell in row) cell.clear()
}

private fun refit(src: Array<Array<Cell>>, rows: Int, cols: Int): Array<Array<Cell>> {
    val next = blank(rows, cols)
    for (y in 0 until minOf(rows, src.size)) {
        for (x in 0 until minOf(cols, src[y].size)) next[y][x].take(src[y][x])
    }
    return next
}

private fun appendLine(
    out: AnnotatedString.Builder,
    line: Array<Cell>,
    cols: Int,
    fgDefault: Color,
    bgDefault: Color,
    cursorAt: Int,
) {
    var x = 0
    while (x < cols) {
        val cell = if (x < line.size) line[x] else Cell()
        val cursor = x == cursorAt
        var y = x + 1
        while (y < cols) {
            val other = line[y]
            if ((y == cursorAt) != cursor) break
            if (other.fg != cell.fg || other.bg != cell.bg || other.bold != cell.bold) break
            y++
        }
        val text = buildString(y - x) {
            for (i in x until y) append(if (i < line.size) line[i].ch else ' ')
        }
        val fg = if (cursor) Af.chromeBg else termColor(cell.fg, fgDefault)
        val bg = if (cursor) Af.chatText else termColor(cell.bg, bgDefault)
        out.pushStyle(SpanStyle(color = fg, background = bg, fontWeight = if (cell.bold && !cursor) FontWeight.Bold else null))
        out.append(text)
        out.pop()
        x = y
    }
}

private fun termColor(value: Int, fallback: Color): Color {
    if (value < 0) return fallback
    if (value and 0x1000000 != 0) return Color(0xFF000000.toInt() or (value and 0xFFFFFF))
    return Color(ansi256(value and 0xFF))
}

private fun ansi256(n: Int): Int {
    if (n < 16) return ANSI[n]
    if (n >= 232) {
        val v = (8 + (n - 232) * 10).coerceIn(0, 255)
        return 0xFF000000.toInt() or (v shl 16) or (v shl 8) or v
    }
    val i = n - 16
    val steps = intArrayOf(0, 95, 135, 175, 215, 255)
    val r = steps[i / 36]
    val g = steps[(i % 36) / 6]
    val b = steps[i % 6]
    return 0xFF000000.toInt() or (r shl 16) or (g shl 8) or b
}

private val ANSI = intArrayOf(
    0xFF3A3A3A.toInt(),
    0xFFE06B5E.toInt(),
    0xFF3DDC97.toInt(),
    0xFFE2B15A.toInt(),
    0xFF7AA2F7.toInt(),
    0xFFD77655.toInt(),
    0xFF7DCFFF.toInt(),
    0xFFEDEDED.toInt(),
    0xFF5C5C5C.toInt(),
    0xFFFF8B7A.toInt(),
    0xFF5CFFB0.toInt(),
    0xFFFFD27A.toInt(),
    0xFF9BC1FF.toInt(),
    0xFFFF9A7A.toInt(),
    0xFFA6E3FF.toInt(),
    0xFFFFFFFF.toInt(),
)

internal fun encodeTerminalInput(text: String, ctrl: Boolean, bracketed: Boolean): String {
    val mapped = buildString(text.length) {
        for (ch in text) {
            when {
                ctrl && ch in 'a'..'z' -> append((ch.code - 96).toChar())
                ctrl && ch in 'A'..'Z' -> append((ch.code - 64).toChar())
                ch == '\n' -> append('\r')
                else -> append(ch)
            }
        }
    }
    if (bracketed && mapped.length > 1 && mapped.any { it != '\r' }) {
        return "$ESC[200~$mapped$ESC[201~"
    }
    return mapped
}
