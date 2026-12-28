package com.laffy.openpos.ui.components

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.selection.selectable
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.laffy.openpos.ui.theme.OpenPosTheme
import com.laffy.openpos.ui.theme.PosSpacing

/**
 * Shared selectable option tile used for sizes, modifiers, and quick cash tenders.
 * Renders white (`surfaceContainerLowest`) with an `outline` stroke when unselected,
 * and solid `primary` fill when selected.
 */
@Composable
fun PosChoiceTile(
    selected: Boolean,
    enabled: Boolean,
    role: Role,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    minHeight: Dp = 56.dp,
    content: @Composable () -> Unit,
) {
    Surface(
        shape = MaterialTheme.shapes.medium,
        color = if (selected) {
            MaterialTheme.colorScheme.primary
        } else {
            MaterialTheme.colorScheme.surfaceContainerLowest
        },
        contentColor = if (selected) {
            MaterialTheme.colorScheme.onPrimary
        } else {
            MaterialTheme.colorScheme.onSurface
        },
        border = if (selected) {
            null
        } else {
            BorderStroke(1.dp, MaterialTheme.colorScheme.outline)
        },
        modifier = modifier
            .heightIn(min = minHeight)
            .semantics(mergeDescendants = true) {}
            .selectable(
                selected = selected,
                enabled = enabled,
                role = role,
                onClick = onClick,
            ),
    ) {
        Box(
            contentAlignment = Alignment.Center,
            modifier = Modifier.padding(horizontal = PosSpacing.md, vertical = PosSpacing.sm),
        ) {
            content()
        }
    }
}

@Preview(showBackground = true, widthDp = 320)
@Composable
private fun PosChoiceTilePreview() {
    OpenPosTheme {
        Row(
            horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
            modifier = Modifier.padding(PosSpacing.lg),
        ) {
            PosChoiceTile(
                selected = true,
                enabled = true,
                role = Role.RadioButton,
                onClick = {},
                modifier = Modifier.weight(1f),
            ) {
                Text(text = "Size M", style = MaterialTheme.typography.titleSmall)
            }
            PosChoiceTile(
                selected = false,
                enabled = true,
                role = Role.RadioButton,
                onClick = {},
                modifier = Modifier.weight(1f),
            ) {
                Text(text = "Size L", style = MaterialTheme.typography.titleSmall)
            }
        }
    }
}
