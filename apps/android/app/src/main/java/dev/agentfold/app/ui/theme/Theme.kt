package dev.agentfold.app.ui.theme

import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color

/**
 * Near-black canvas, closer to the Claude app on this phone than the warmer desktop theme.
 * Sidebar sits one step under the chat. Text stays off-white, not pure white.
 */
object Af {
    val chromeBg = Color(0xFF101010)
    val chromePanel = Color(0xFF0C0C0C)
    val chromeSurface = Color(0xFF1C1C1C)
    val chromeSurfaceHi = Color(0xFF262626)
    val chromeBorder = Color(0xFF2A2A2A)
    val chromeText = Color(0xFFEDEDED)
    val chromeMuted = Color(0xFF8E8E8E)
    val chromeFaint = Color(0xFF5C5C5C)
    val statusOk = Color(0xFF3DDC97)
    val statusWarn = Color(0xFFE2B15A)
    val statusBad = Color(0xFFE06B5E)
    val accent = Color(0xFFD77655)

    val chatBg = Color(0xFF141414)
    val chatUser = Color(0xFF2A2A2A)
    val chatAssistant = Color(0xFF141414)
    val chatText = Color(0xFFEDEDED)
    val chatMuted = Color(0xFF8E8E8E)
    val chatBorder = Color(0xFF2A2A2A)
    val composer = Color(0xFF1E1E1E)
}

data class MotionPrefs(val reduced: Boolean)

val LocalMotionPrefs = staticCompositionLocalOf { MotionPrefs(false) }

@Composable
fun AgentfoldTheme(content: @Composable () -> Unit) {
    // Reduced-motion can be wired to AccessibilityManager later; default off for v1.
    CompositionLocalProvider(LocalMotionPrefs provides MotionPrefs(reduced = false)) {
        MaterialTheme(
            colorScheme = darkColorScheme(
                background = Af.chromeBg,
                surface = Af.chromeSurface,
                surfaceVariant = Af.chromeSurfaceHi,
                primary = Af.accent,
                onPrimary = Af.chromeBg,
                onBackground = Af.chromeText,
                onSurface = Af.chromeText,
                onSurfaceVariant = Af.chromeMuted,
                outline = Af.chromeBorder,
                error = Af.statusBad,
            ),
            typography = AfTypography,
            content = content,
        )
    }
}
