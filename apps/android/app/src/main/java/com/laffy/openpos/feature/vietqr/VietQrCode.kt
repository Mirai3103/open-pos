package com.laffy.openpos.feature.vietqr

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.laffy.openpos.ui.theme.OpenPosTheme
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.PosTheme
import io.nayuki.qrcodegen.QrCode
import kotlin.math.floor

/**
 * Draws a VietQR payload directly onto a Compose [Canvas] with zero offscreen
 * Bitmap allocation. Always renders black modules on a pure white 4-module
 * quiet zone (ISO/IEC 18004) regardless of Light/Dark theme.
 */
@Composable
fun VietQrCode(
    payload: String,
    size: Dp = 208.dp,
    modifier: Modifier = Modifier,
) {
    val qr = remember(payload) { QrCode.encodeText(payload, QrCode.Ecc.MEDIUM) }
    val fg = PosTheme.qr.foreground
    val bg = PosTheme.qr.background

    Canvas(
        modifier = modifier
            .size(size)
            .clip(MaterialTheme.shapes.medium)
            .semantics { contentDescription = "VietQR" },
    ) {
        drawRect(color = bg)
        val quietZone = 4
        val totalModules = qr.size + quietZone * 2
        val canvasMinDim = minOf(this.size.width, this.size.height)
        val rawModuleSize = canvasMinDim / totalModules
        // Snap module size to whole pixels when possible to prevent anti-aliased seams.
        val moduleSize = if (rawModuleSize >= 1f) floor(rawModuleSize) else rawModuleSize
        val drawnSize = moduleSize * totalModules
        val offsetX = if (rawModuleSize >= 1f) {
            floor((this.size.width - drawnSize) / 2f)
        } else {
            (this.size.width - drawnSize) / 2f
        }
        val offsetY = if (rawModuleSize >= 1f) {
            floor((this.size.height - drawnSize) / 2f)
        } else {
            (this.size.height - drawnSize) / 2f
        }
        val moduleRectSize = Size(moduleSize, moduleSize)
        for (y in 0 until qr.size) {
            for (x in 0 until qr.size) {
                if (qr.getModule(x, y)) {
                    drawRect(
                        color = fg,
                        topLeft = Offset(
                            x = offsetX + (x + quietZone) * moduleSize,
                            y = offsetY + (y + quietZone) * moduleSize,
                        ),
                        size = moduleRectSize,
                    )
                }
            }
        }
    }
}

@Preview(showBackground = true)
@Composable
private fun VietQrCodeLightPreview() {
    OpenPosTheme(darkTheme = false) {
        Box(modifier = Modifier.padding(PosSpacing.lg)) {
            VietQrCode(
                payload = buildVietQrPayload(
                    bin = "970422",
                    accountNumber = "0987654321",
                    amountVnd = 45_000L,
                    reference = "MAY7K3QX9",
                ),
            )
        }
    }
}

@Preview(showBackground = true)
@Composable
private fun VietQrCodeDarkPreview() {
    OpenPosTheme(darkTheme = true) {
        Box(modifier = Modifier.padding(PosSpacing.lg)) {
            VietQrCode(
                payload = buildVietQrPayload(
                    bin = "970422",
                    accountNumber = "0987654321",
                    amountVnd = 45_000L,
                    reference = "MAY7K3QX9",
                ),
            )
        }
    }
}
