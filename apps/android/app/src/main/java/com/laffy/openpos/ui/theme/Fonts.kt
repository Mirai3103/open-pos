package com.laffy.openpos.ui.theme

import androidx.compose.material3.Typography
import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import com.laffy.openpos.R

/** Bundled UI font (offline; OFL license in apps/android/licenses/). */
val BeVietnamPro = FontFamily(
    Font(R.font.be_vietnam_pro_regular, FontWeight.W400),
    Font(R.font.be_vietnam_pro_medium, FontWeight.W500),
    Font(R.font.be_vietnam_pro_semibold, FontWeight.W600),
    Font(R.font.be_vietnam_pro_bold, FontWeight.W700),
)

/** Bundled monospace family for money amounts and codes. */
val JetBrainsMono = FontFamily(
    Font(R.font.jetbrains_mono_regular, FontWeight.W400),
    Font(R.font.jetbrains_mono_medium, FontWeight.W500),
    Font(R.font.jetbrains_mono_semibold, FontWeight.W600),
    Font(R.font.jetbrains_mono_bold, FontWeight.W700),
)

/** Material 3 type scale with the UI family set to [BeVietnamPro] and POS title weights. */
val OpenPosTypography = Typography(fontFamily = BeVietnamPro).let { base ->
    base.copy(
        titleLarge = base.titleLarge.copy(fontWeight = FontWeight.SemiBold),
        headlineSmall = base.headlineSmall.copy(fontWeight = FontWeight.SemiBold),
    )
}
