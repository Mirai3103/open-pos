package com.laffy.openpos.feature.sales.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.grid.rememberLazyGridState
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import coil3.ImageLoader
import coil3.compose.AsyncImage
import coil3.compose.AsyncImagePainter
import coil3.request.ImageRequest
import coil3.request.allowRgb565
import coil3.request.crossfade
import coil3.size.Size
import com.laffy.openpos.R
import com.laffy.openpos.core.format.formatVnd
import com.laffy.openpos.core.image.resolveMenuImageUrl
import com.laffy.openpos.core.network.MenuCategory
import com.laffy.openpos.core.network.MenuItem
import com.laffy.openpos.feature.sales.rules.normalizeVietnamese
import com.laffy.openpos.feature.sales.rules.startingPrice
import com.laffy.openpos.feature.sales.rules.visibleItems
import com.laffy.openpos.ui.components.PosSearchField
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.PosTheme
import com.laffy.openpos.ui.theme.monoBodyMedium
import com.laffy.openpos.ui.theme.monoLabelLarge

private val CATEGORY_COLUMN_WIDTH = 176.dp
private val THUMBNAIL_SIZE = 96.dp

@Composable
fun MenuPane(
    menu: List<MenuCategory>?,
    selectedCategoryId: String?,
    searchQuery: String,
    quantitiesByItemId: Map<String, Int>,
    canSell: Boolean,
    connected: Boolean,
    onSelectCategory: (String) -> Unit,
    onSearchChange: (String) -> Unit,
    onItemClick: (MenuItem) -> Unit,
    modifier: Modifier = Modifier,
    imageLoader: ImageLoader? = null,
    serverUrl: String? = null,
) {
    val isSearching = normalizeVietnamese(searchQuery).isNotEmpty()
    val effectiveCategoryId = when {
        isSearching -> null
        menu.isNullOrEmpty() -> null
        menu.any { it.id == selectedCategoryId } -> selectedCategoryId
        else -> menu.first().id
    }
    val items = remember(menu, effectiveCategoryId, searchQuery) {
        if (menu == null) emptyList() else visibleItems(menu, effectiveCategoryId, searchQuery)
    }

    Row(modifier = modifier) {
        CategoryColumn(
            categories = menu.orEmpty(),
            selectedCategoryId = effectiveCategoryId,
            onSelectCategory = onSelectCategory,
            modifier = Modifier
                .width(CATEGORY_COLUMN_WIDTH)
                .fillMaxHeight(),
        )

        Column(
            modifier = Modifier
                .weight(1f)
                .fillMaxHeight(),
        ) {
            PosSearchField(
                value = searchQuery,
                onValueChange = onSearchChange,
                placeholder = stringResource(R.string.sales_search_placeholder),
                clearContentDescription = stringResource(R.string.sales_search_clear),
                modifier = Modifier.padding(
                    start = PosSpacing.lg,
                    end = PosSpacing.lg,
                    top = PosSpacing.md,
                ),
            )

            when {
                menu == null -> {
                    Box(
                        modifier = Modifier.fillMaxSize(),
                        contentAlignment = Alignment.Center,
                    ) {
                        if (connected) {
                            Column(
                                horizontalAlignment = Alignment.CenterHorizontally,
                                verticalArrangement = Arrangement.spacedBy(PosSpacing.md),
                            ) {
                                CircularProgressIndicator()
                                Text(
                                    text = stringResource(R.string.sales_menu_loading),
                                    style = MaterialTheme.typography.bodyMedium,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }
                        }
                    }
                }

                items.isEmpty() -> {
                    Box(
                        modifier = Modifier
                            .fillMaxSize()
                            .padding(PosSpacing.xl),
                        contentAlignment = Alignment.Center,
                    ) {
                        Text(
                            text = stringResource(
                                if (isSearching) R.string.sales_search_empty else R.string.sales_menu_empty,
                            ),
                            style = MaterialTheme.typography.bodyLarge,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }

                else -> {
                    val gridState = rememberLazyGridState()
                    LaunchedEffect(effectiveCategoryId, searchQuery) {
                        gridState.scrollToItem(0)
                    }
                    LazyVerticalGrid(
                        state = gridState,
                        columns = GridCells.Fixed(2),
                        contentPadding = PaddingValues(
                            start = PosSpacing.lg,
                            end = PosSpacing.lg,
                            top = PosSpacing.md,
                            bottom = PosSpacing.lg,
                        ),
                        horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
                        verticalArrangement = Arrangement.spacedBy(PosSpacing.md),
                        modifier = Modifier.fillMaxSize(),
                    ) {
                        items(items = items, key = { it.id }) { item ->
                            MenuItemCard(
                                item = item,
                                quantityInDraft = quantitiesByItemId[item.id] ?: 0,
                                enabled = canSell,
                                imageLoader = imageLoader,
                                serverUrl = serverUrl,
                                onClick = { onItemClick(item) },
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun CategoryColumn(
    categories: List<MenuCategory>,
    selectedCategoryId: String?,
    onSelectCategory: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    Surface(
        modifier = modifier,
        color = MaterialTheme.colorScheme.surfaceContainerLow,
    ) {
        LazyColumn(
            contentPadding = PaddingValues(horizontal = PosSpacing.sm, vertical = PosSpacing.md),
            verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
            modifier = Modifier.fillMaxSize(),
        ) {
            items(items = categories, key = { it.id }) { category ->
                val isSelected = category.id == selectedCategoryId
                Surface(
                    color = if (isSelected) {
                        MaterialTheme.colorScheme.secondaryContainer
                    } else {
                        MaterialTheme.colorScheme.surfaceContainerLow
                    },
                    shape = MaterialTheme.shapes.large,
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(min = 56.dp)
                        .selectable(
                            selected = isSelected,
                            role = Role.Tab,
                            onClick = { onSelectCategory(category.id) },
                        ),
                ) {
                    Box(
                        contentAlignment = Alignment.CenterStart,
                        modifier = Modifier.padding(horizontal = 14.dp, vertical = 10.dp),
                    ) {
                        Text(
                            text = category.name,
                            style = MaterialTheme.typography.titleSmall,
                            color = if (isSelected) {
                                MaterialTheme.colorScheme.onSecondaryContainer
                            } else {
                                MaterialTheme.colorScheme.onSurfaceVariant
                            },
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun MenuItemCard(
    item: MenuItem,
    quantityInDraft: Int,
    enabled: Boolean,
    imageLoader: ImageLoader?,
    serverUrl: String?,
    onClick: () -> Unit,
) {
    val contentColor = if (enabled) {
        MaterialTheme.colorScheme.onSurface
    } else {
        PosTheme.state.disabledContent
    }
    val supportingColor = if (enabled) {
        MaterialTheme.colorScheme.onSurfaceVariant
    } else {
        PosTheme.state.disabledContent
    }
    val priceFormatted = formatVnd(startingPrice(item))
    val priceText = if (item.sizes.isNotEmpty()) {
        stringResource(R.string.sales_price_from, priceFormatted)
    } else {
        priceFormatted
    }
    val badgeDesc = stringResource(R.string.sales_item_quantity_badge, quantityInDraft)

    Surface(
        shape = MaterialTheme.shapes.medium,
        color = MaterialTheme.colorScheme.surfaceContainerLow,
        modifier = Modifier
            .fillMaxWidth()
            .heightIn(min = THUMBNAIL_SIZE)
            .clickable(enabled = enabled, onClick = onClick),
    ) {
        Box(modifier = Modifier.fillMaxWidth()) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                modifier = Modifier.fillMaxWidth(),
            ) {
                Box(
                    modifier = Modifier
                        .size(THUMBNAIL_SIZE)
                        .background(MaterialTheme.colorScheme.surfaceContainerHigh),
                    contentAlignment = Alignment.Center,
                ) {
                    MenuItemThumbnail(
                        itemName = item.name,
                        imageUrl = item.imageUrl,
                        imageLoader = imageLoader,
                        serverUrl = serverUrl,
                    )
                }

                Column(
                    verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
                    modifier = Modifier
                        .weight(1f)
                        .padding(
                            start = 14.dp,
                            end = if (quantityInDraft > 0) 44.dp else PosSpacing.md,
                            top = PosSpacing.sm,
                            bottom = PosSpacing.sm,
                        ),
                ) {
                    Text(
                        text = item.name,
                        style = MaterialTheme.typography.titleSmall,
                        color = contentColor,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis,
                    )
                    Text(
                        text = priceText,
                        style = MaterialTheme.typography.monoBodyMedium,
                        color = supportingColor,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            }

            if (quantityInDraft > 0) {
                Surface(
                    color = MaterialTheme.colorScheme.primary,
                    contentColor = MaterialTheme.colorScheme.onPrimary,
                    shape = CircleShape,
                    modifier = Modifier
                        .align(Alignment.TopEnd)
                        .padding(PosSpacing.sm)
                        .semantics { contentDescription = badgeDesc },
                ) {
                    Text(
                        text = quantityInDraft.toString(),
                        style = MaterialTheme.typography.monoLabelLarge,
                        modifier = Modifier.padding(horizontal = PosSpacing.sm, vertical = 2.dp),
                    )
                }
            }
        }
    }
}

@Composable
private fun MenuItemThumbnail(
    itemName: String,
    imageUrl: String?,
    imageLoader: ImageLoader?,
    serverUrl: String?,
) {
    val resolvedUrl = remember(serverUrl, imageUrl) {
        resolveMenuImageUrl(serverUrl, imageUrl)
    }
    val cupPainter = painterResource(R.drawable.ic_cup)

    if (imageLoader == null || resolvedUrl == null) {
        Icon(
            painter = cupPainter,
            contentDescription = null,
            tint = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.size(32.dp),
        )
        return
    }

    val context = LocalContext.current
    val sizePx = with(LocalDensity.current) { THUMBNAIL_SIZE.roundToPx() }
    val request = remember(context, resolvedUrl, sizePx) {
        ImageRequest.Builder(context)
            .data(resolvedUrl)
            .size(Size(sizePx, sizePx))
            .allowRgb565(true)
            .crossfade(false)
            .build()
    }
    var loaded by remember(resolvedUrl) { mutableStateOf(false) }

    Box(
        contentAlignment = Alignment.Center,
        modifier = Modifier.fillMaxSize(),
    ) {
        if (!loaded) {
            Icon(
                painter = cupPainter,
                contentDescription = null,
                tint = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.size(32.dp),
            )
        }
        AsyncImage(
            model = request,
            imageLoader = imageLoader,
            contentDescription = stringResource(R.string.sales_item_thumbnail_desc, itemName),
            contentScale = ContentScale.Crop,
            onState = { state ->
                loaded = state is AsyncImagePainter.State.Success
            },
            modifier = Modifier.fillMaxSize(),
        )
    }
}
