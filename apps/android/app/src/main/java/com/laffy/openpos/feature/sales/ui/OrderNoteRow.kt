package com.laffy.openpos.feature.sales.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.PosTheme

/**
 * Compact amber banner rendered at the top of the order list whenever the active
 * session carries a saved order note. Tapping anywhere opens [OrderNoteDialog].
 */
@Composable
fun OrderNoteRow(
    note: String?,
    enabled: Boolean,
    onEditClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val trimmed = note?.trim().orEmpty()
    if (trimmed.isEmpty()) return

    Surface(
        shape = MaterialTheme.shapes.small,
        color = PosTheme.status.warningContainer,
        contentColor = PosTheme.status.onWarningContainer,
        modifier = modifier
            .fillMaxWidth()
            .padding(horizontal = PosSpacing.md, vertical = PosSpacing.xs)
            .clip(MaterialTheme.shapes.small)
            .clickable(
                enabled = enabled,
                role = Role.Button,
                onClick = onEditClick,
            ),
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = PosSpacing.sm, vertical = 6.dp),
        ) {
            Column(
                verticalArrangement = Arrangement.spacedBy(2.dp),
                modifier = Modifier.weight(1f),
            ) {
                Text(
                    text = stringResource(R.string.order_note_title),
                    style = MaterialTheme.typography.labelSmall,
                    color = PosTheme.status.onWarningContainer,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                Text(
                    text = trimmed,
                    style = MaterialTheme.typography.bodySmall,
                    color = PosTheme.status.onWarningContainer,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            Text(
                text = stringResource(R.string.order_note_edit),
                style = MaterialTheme.typography.labelLarge,
                color = PosTheme.status.onWarningContainer,
                maxLines = 1,
            )
        }
    }
}
