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
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.ui.theme.OpenPosTheme
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.PosTheme
import com.laffy.openpos.ui.theme.monoTitleMedium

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
        disabledContainerColor = PosTheme.state.disabledContainerOf(buttonContainerColor),
        disabledContentColor = PosTheme.state.disabledContent,
    )

    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(PosSpacing.xs),
        modifier = modifier,
    ) {
        FilledIconButton(
            onClick = onDecrease,
            enabled = enabled && quantity > minQuantity,
            shape = CircleShape,
            colors = buttonColors,
            modifier = Modifier.sizeIn(
                minWidth = PosSpacing.touchTarget,
                minHeight = PosSpacing.touchTarget,
            ),
        ) {
            Icon(
                painter = painterResource(R.drawable.ic_remove),
                contentDescription = stringResource(R.string.sales_stepper_decrease),
            )
        }
        Text(
            text = quantity.toString(),
            style = MaterialTheme.typography.monoTitleMedium,
            color = MaterialTheme.colorScheme.onSurface,
            textAlign = TextAlign.Center,
            modifier = Modifier.widthIn(min = 36.dp),
        )
        FilledIconButton(
            onClick = onIncrease,
            enabled = enabled && quantity < maxQuantity,
            shape = CircleShape,
            colors = buttonColors,
            modifier = Modifier.sizeIn(
                minWidth = PosSpacing.touchTarget,
                minHeight = PosSpacing.touchTarget,
            ),
        ) {
            Icon(
                painter = painterResource(R.drawable.ic_add),
                contentDescription = stringResource(R.string.sales_stepper_increase),
            )
        }
    }
}

@Preview(showBackground = true, widthDp = 200)
@Composable
private fun PosQuantityStepperPreview() {
    OpenPosTheme {
        PosQuantityStepper(quantity = 2, onDecrease = {}, onIncrease = {})
    }
}
