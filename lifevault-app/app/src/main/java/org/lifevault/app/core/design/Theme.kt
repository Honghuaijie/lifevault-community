package org.lifevault.app.core.design

import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.*
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

// Approved design rounds 1–3. Specify every surface role to avoid default purple dialogs.
private val LifeVaultColors = lightColorScheme(
    primary = Color(0xFF256653), onPrimary = Color.White,
    primaryContainer = Color(0xFFE3EDE4), onPrimaryContainer = Color(0xFF173F34),
    secondary = Color(0xFF45685A), onSecondary = Color.White,
    secondaryContainer = Color(0xFFE7F0E8), onSecondaryContainer = Color(0xFF173F34),
    tertiary = Color(0xFF626D68), onTertiary = Color.White,
    tertiaryContainer = Color(0xFFE8EFE9), onTertiaryContainer = Color(0xFF202B29),
    background = Color(0xFFF6F7F5), onBackground = Color(0xFF202B29),
    surface = Color(0xFFF6F7F5), onSurface = Color(0xFF202B29),
    surfaceVariant = Color(0xFFEDF1EC), onSurfaceVariant = Color(0xFF626D68),
    surfaceDim = Color(0xFFE5E9E5), surfaceBright = Color.White,
    surfaceContainerLowest = Color.White, surfaceContainerLow = Color.White,
    surfaceContainer = Color.White, surfaceContainerHigh = Color.White,
    surfaceContainerHighest = Color(0xFFE8EDE7), surfaceTint = Color(0xFF256653),
    outline = Color(0xFF849088), outlineVariant = Color(0xFFE5E9E5),
    inverseSurface = Color(0xFF202B29), inverseOnSurface = Color(0xFFF6F7F5),
    inversePrimary = Color(0xFFA9D5BC),
)
private val VaultTypography = Typography(
    headlineLarge = TextStyle(fontSize = 28.sp, lineHeight = 38.sp, fontWeight = FontWeight.SemiBold),
    headlineMedium = TextStyle(fontSize = 26.sp, lineHeight = 36.sp, fontWeight = FontWeight.SemiBold),
    headlineSmall = TextStyle(fontSize = 24.sp, lineHeight = 34.sp, fontWeight = FontWeight.SemiBold),
    titleLarge = TextStyle(fontSize = 20.sp, lineHeight = 28.sp, fontWeight = FontWeight.SemiBold),
    titleMedium = TextStyle(fontSize = 17.sp, lineHeight = 25.sp, fontWeight = FontWeight.SemiBold),
    titleSmall = TextStyle(fontSize = 14.sp, lineHeight = 22.sp, fontWeight = FontWeight.SemiBold),
    bodyLarge = TextStyle(fontSize = 16.sp, lineHeight = 26.sp),
    bodyMedium = TextStyle(fontSize = 14.sp, lineHeight = 22.sp),
    bodySmall = TextStyle(fontSize = 12.sp, lineHeight = 19.sp),
    labelLarge = TextStyle(fontSize = 14.sp, lineHeight = 20.sp, fontWeight = FontWeight.Medium),
    labelMedium = TextStyle(fontSize = 12.sp, lineHeight = 18.sp, fontWeight = FontWeight.Medium),
    labelSmall = TextStyle(fontSize = 11.sp, lineHeight = 16.sp, fontWeight = FontWeight.Medium),
)
@Composable
fun LifeVaultTheme(content: @Composable () -> Unit) {
    MaterialTheme(colorScheme = LifeVaultColors, typography = VaultTypography,
        shapes = Shapes(extraSmall = RoundedCornerShape(8.dp), small = RoundedCornerShape(12.dp),
            medium = RoundedCornerShape(16.dp), large = RoundedCornerShape(20.dp), extraLarge = RoundedCornerShape(24.dp)),
        content = content)
}
