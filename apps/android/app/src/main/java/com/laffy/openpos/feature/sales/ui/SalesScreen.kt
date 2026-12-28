package com.laffy.openpos.feature.sales.ui

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.image.LocalMenuImageLoader
import com.laffy.openpos.core.image.LocalMenuServerUrl
import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.MenuCategory
import com.laffy.openpos.core.network.MenuItem
import com.laffy.openpos.feature.sales.SaleState
import com.laffy.openpos.feature.sales.rules.DraftLineEdit
import com.laffy.openpos.feature.sales.rules.PickerConfig
import com.laffy.openpos.feature.sales.rules.PosPhase
import com.laffy.openpos.feature.sales.rules.initialConfig
import com.laffy.openpos.feature.sales.rules.needsPicker
import com.laffy.openpos.feature.sales.rules.openDraftLine
import kotlinx.coroutines.launch

class SalesActions(
    val onAddItem: suspend (MenuItem, PickerConfig) -> Boolean = { _, _ -> false },
    val onEditLine: suspend (DraftItem, DraftLineEdit, PickerConfig) -> Boolean = { _, _, _ -> false },
    val onSetQuantity: (DraftItem, Int) -> Unit = { _, _ -> },
    val onRemoveLine: (DraftItem) -> Unit = {},
    val onHold: () -> Unit = {},
    val onAbandon: () -> Unit = {},
    val onCheckout: () -> Unit = {},
    val onOpenPending: () -> Unit = {},
    val onSubmit: () -> Unit = {},
    val onClose: () -> Unit = {},
    val onLock: () -> Unit = {},
    val onDismissNotice: () -> Unit = {},
)

private sealed interface PickerTarget {
    val opened: MenuItem

    data class Add(override val opened: MenuItem) : PickerTarget

    data class Edit(
        val line: DraftItem,
        override val opened: MenuItem,
        val edit: DraftLineEdit,
    ) : PickerTarget
}

@Composable
fun SalesScreen(
    state: SaleState,
    staffName: String,
    actions: SalesActions,
    modifier: Modifier = Modifier,
) {
    val scope = rememberCoroutineScope()
    var selectedCategoryId by remember { mutableStateOf<String?>(null) }
    var searchQuery by remember { mutableStateOf("") }
    var pickerTarget by remember { mutableStateOf<PickerTarget?>(null) }
    var pickerSubmitting by remember { mutableStateOf(false) }
    var confirmAbandonOpen by remember { mutableStateOf(false) }

    val imageLoader = LocalMenuImageLoader.current
    val serverUrl = LocalMenuServerUrl.current

    val canPickFromMenu = state.canSell &&
        (state.phase == PosPhase.NO_SESSION || state.phase == PosPhase.DRAFTING)

    val quantitiesByItemId = remember(state.phase, state.session?.draft?.items) {
        val counts = HashMap<String, Int>()
        if (state.phase == PosPhase.DRAFTING) {
            state.session?.draft?.items.orEmpty().forEach { line ->
                counts[line.menuItemId] = (counts[line.menuItemId] ?: 0) + maxOf(1, line.quantity)
            }
        }
        counts
    }

    Box(modifier = modifier.fillMaxSize()) {
        Scaffold(modifier = Modifier.fillMaxSize()) { innerPadding ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(innerPadding),
        ) {
            // Top bar
            Surface(
                color = MaterialTheme.colorScheme.surfaceContainer,
                modifier = Modifier
                    .fillMaxWidth()
                    .height(64.dp),
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    modifier = Modifier
                        .fillMaxSize()
                        .padding(horizontal = 16.dp),
                ) {
                    Text(
                        text = stringResource(R.string.app_name),
                        style = MaterialTheme.typography.titleLarge,
                        color = MaterialTheme.colorScheme.primary,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                    )
                    Spacer(modifier = Modifier.weight(1f))
                    OutlinedButton(
                        onClick = actions.onOpenPending,
                        modifier = Modifier.heightIn(min = 48.dp),
                    ) {
                        Text(
                            text = stringResource(R.string.sales_pending_button, state.pending.size),
                            maxLines = 1,
                        )
                    }
                    Spacer(modifier = Modifier.width(12.dp))
                    Text(
                        text = staffName,
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    Spacer(modifier = Modifier.width(8.dp))
                    TextButton(
                        onClick = actions.onLock,
                        modifier = Modifier.heightIn(min = 48.dp),
                    ) {
                        Text(
                            text = stringResource(R.string.auth_lock_button),
                            maxLines = 1,
                        )
                    }
                }
            }

            // Disconnected persistent banner
            if (!state.connected) {
                Surface(
                    color = MaterialTheme.colorScheme.errorContainer,
                    contentColor = MaterialTheme.colorScheme.onErrorContainer,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        modifier = Modifier.padding(horizontal = 16.dp, vertical = 8.dp),
                    ) {
                        Icon(
                            painter = painterResource(R.drawable.ic_warning),
                            contentDescription = null,
                            modifier = Modifier.size(20.dp),
                        )
                        Text(
                            text = stringResource(R.string.sales_disconnected_banner),
                            style = MaterialTheme.typography.bodyMedium,
                            fontWeight = FontWeight.Medium,
                        )
                    }
                }
            }

            // Main workspace row: categories + menu grid | order panel
            Row(
                modifier = Modifier
                    .weight(1f)
                    .fillMaxWidth(),
            ) {
                MenuPane(
                    menu = state.menu,
                    selectedCategoryId = selectedCategoryId,
                    searchQuery = searchQuery,
                    quantitiesByItemId = quantitiesByItemId,
                    canSell = canPickFromMenu,
                    connected = state.connected,
                    onSelectCategory = { categoryId ->
                        selectedCategoryId = categoryId
                        searchQuery = ""
                    },
                    onSearchChange = { query ->
                        searchQuery = query
                    },
                    onItemClick = { item ->
                        if (!canPickFromMenu) return@MenuPane
                        actions.onDismissNotice()
                        if (needsPicker(item)) {
                            pickerTarget = PickerTarget.Add(opened = item)
                        } else {
                            scope.launch {
                                if (!actions.onAddItem(item, initialConfig(item))) {
                                    // Failure is surfaced through state.notice by SaleStore.
                                    return@launch
                                }
                            }
                        }
                    },
                    imageLoader = imageLoader,
                    serverUrl = serverUrl,
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxSize(),
                )

                OrderPanel(
                    state = state,
                    showInlineNotice = pickerTarget == null,
                    onLineClick = { line ->
                        if (!state.canSell) return@OrderPanel
                        actions.onDismissNotice()
                        val liveItem = findMenuItem(state.menu, line.menuItemId)
                        if (liveItem != null) {
                            pickerTarget = PickerTarget.Edit(
                                line = line,
                                opened = liveItem,
                                edit = openDraftLine(liveItem, line),
                            )
                        } else {
                            val fallback = MenuItem(
                                id = line.menuItemId,
                                name = line.name,
                                priceVnd = line.priceVnd,
                            )
                            pickerTarget = PickerTarget.Edit(
                                line = line,
                                opened = fallback,
                                edit = openDraftLine(fallback, line),
                            )
                        }
                    },
                    onSetQuantity = actions.onSetQuantity,
                    onRemoveLine = actions.onRemoveLine,
                    onHold = actions.onHold,
                    onAbandonClick = { confirmAbandonOpen = true },
                    onCheckout = actions.onCheckout,
                    onSubmit = actions.onSubmit,
                    onClose = actions.onClose,
                    onDismissNotice = actions.onDismissNotice,
                )
            }
        }
    }

    val activeTarget = pickerTarget
    if (activeTarget != null) {
        val liveItem = findMenuItem(state.menu, activeTarget.opened.id)
        ItemPickerDialog(
            opened = activeTarget.opened,
            live = liveItem,
            edit = (activeTarget as? PickerTarget.Edit)?.edit,
            enabled = state.canSell && !pickerSubmitting,
            submitting = pickerSubmitting,
            errorMessageRes = state.notice,
            onConfirm = { config ->
                if (pickerSubmitting || !state.canSell) return@ItemPickerDialog
                pickerSubmitting = true
                scope.launch {
                    val ok = try {
                        when (activeTarget) {
                            is PickerTarget.Add ->
                                actions.onAddItem(liveItem ?: activeTarget.opened, config)
                            is PickerTarget.Edit ->
                                actions.onEditLine(activeTarget.line, activeTarget.edit, config)
                        }
                    } finally {
                        pickerSubmitting = false
                    }
                    if (ok) {
                        pickerTarget = null
                    }
                }
            },
            onDismiss = {
                if (!pickerSubmitting) {
                    pickerTarget = null
                    actions.onDismissNotice()
                }
            },
        )
    }

    if (confirmAbandonOpen) {
        val serviceNumber = state.session?.serviceNumber
        val titleText = if (!serviceNumber.isNullOrBlank()) {
            stringResource(R.string.sales_abandon_confirm_title, serviceNumber)
        } else {
            stringResource(R.string.sales_abandon_confirm_title_plain)
        }
        BackHandler(enabled = true) { confirmAbandonOpen = false }
        Box(modifier = Modifier.fillMaxSize()) {
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .background(MaterialTheme.colorScheme.scrim.copy(alpha = 0.32f))
                    .clickable(
                        interactionSource = remember { MutableInteractionSource() },
                        indication = null,
                        onClick = { confirmAbandonOpen = false },
                    ),
            )
            Box(
                contentAlignment = Alignment.Center,
                modifier = Modifier
                    .fillMaxSize()
                    .windowInsetsPadding(WindowInsets.safeDrawing)
                    .padding(24.dp),
            ) {
                Surface(
                    shape = MaterialTheme.shapes.extraLarge,
                    color = MaterialTheme.colorScheme.surfaceContainerHigh,
                    tonalElevation = 6.dp,
                    shadowElevation = 6.dp,
                    modifier = Modifier
                        .widthIn(min = 280.dp, max = 420.dp)
                        .fillMaxWidth()
                        .pointerInput(Unit) { detectTapGestures {} },
                ) {
                    Column(
                        verticalArrangement = Arrangement.spacedBy(20.dp),
                        modifier = Modifier.padding(24.dp),
                    ) {
                        Text(
                            text = titleText,
                            style = MaterialTheme.typography.headlineSmall,
                            color = MaterialTheme.colorScheme.onSurface,
                        )
                        Row(
                            horizontalArrangement = Arrangement.spacedBy(12.dp, Alignment.End),
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            TextButton(
                                onClick = { confirmAbandonOpen = false },
                                modifier = Modifier.heightIn(min = 48.dp),
                            ) {
                                Text(stringResource(R.string.sales_abandon_keep))
                            }
                            Button(
                                onClick = {
                                    confirmAbandonOpen = false
                                    actions.onAbandon()
                                },
                                colors = ButtonDefaults.buttonColors(
                                    containerColor = MaterialTheme.colorScheme.error,
                                    contentColor = MaterialTheme.colorScheme.onError,
                                ),
                                modifier = Modifier.heightIn(min = 48.dp),
                            ) {
                                Text(stringResource(R.string.sales_action_abandon))
                            }
                        }
                    }
                }
            }
        }
    }
    }
}

private fun findMenuItem(menu: List<MenuCategory>?, id: String): MenuItem? {
    if (menu == null) return null
    for (category in menu) {
        for (item in category.items) {
            if (item.id == id) return item
        }
    }
    return null
}
