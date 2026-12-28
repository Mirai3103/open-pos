package com.laffy.openpos.ui.components

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.sizeIn
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.FilledIconButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButtonDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.ui.theme.JetBrainsMono

/**
 * Circular +/- quantity stepper with 48dp touch targets and tabular monospace count.
 */
@Composable
fun PosQuantityStepper(
    quantity: Int,
    onDecrease: () -> Unit,
    onIncrease: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    minQuantity: Int = 1,
    maxQuantity: Int = 9999,
    buttonContainerColor: Color = MaterialTheme.colorScheme.surfaceContainerHigh,
) {
    val buttonColors = IconButtonDefaults.filledIconButtonColors(
        containerColor = buttonContainerColor,
        contentColor = MaterialTheme.colorScheme.onSurface,
        disabledContainerColor = buttonContainerColor.copy(alpha = 0.6f),
        disabledContentColor = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.38f),
    )

    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(4.dp),
        modifier = modifier,
    ) {
        FilledIconButton(
            onClick = onDecrease,
            enabled = enabled && quantity > minQuantity,
            shape = CircleShape,
            colors = buttonColors,
            modifier = Modifier.sizeIn(minWidth = 48.dp, minHeight = 48.dp),
        ) {
            Icon(
                painter = painterResource(R.drawable.ic_remove),
                contentDescription = stringResource(R.string.sales_stepper_decrease),
            )
        }
        Text(
            text = quantity.toString(),
            style = MaterialTheme.typography.titleMedium.copy(fontFamily = JetBrainsMono),
            fontWeight = FontWeight.Medium,
            color = MaterialTheme.colorScheme.onSurface,
            textAlign = TextAlign.Center,
            modifier = Modifier.widthIn(min = 36.dp),
        )
        FilledIconButton(
            onClick = onIncrease,
            enabled = enabled && quantity < maxQuantity,
            shape = CircleShape,
            colors = buttonColors,
            modifier = Modifier.sizeIn(minWidth = 48.dp, minHeight = 48.dp),
        ) {
            Icon(
                painter = painterResource(R.drawable.ic_add),
                contentDescription = stringResource(R.string.sales_stepper_increase),
            )
        }
    }
}
