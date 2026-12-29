package com.laffy.openpos.feature.sales.rules

import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.MenuItem
import com.laffy.openpos.core.network.ModifierGroup
import com.laffy.openpos.core.network.ModifierOption

const val MAX_PREPARATION_NOTE_LENGTH = 200

data class PickerConfig(
    val sizeId: String?,
    val optionIds: List<String>,
    val note: String,
    val quantity: Int,
)

fun needsPicker(item: MenuItem): Boolean {
    return item.sizes.isNotEmpty() || item.modifierGroups.isNotEmpty()
}

fun initialConfig(item: MenuItem): PickerConfig {
    return PickerConfig(
        sizeId = item.sizes.firstOrNull()?.id,
        optionIds = item.modifierGroups.flatMap { it.defaultOptionIds },
        note = "",
        quantity = 1,
    )
}

fun toggleOption(group: ModifierGroup, optionId: String, selected: List<String>): List<String> {
    val groupOptionIds = group.options.map { it.id }.toSet()
    if (group.maxSelections == 1) {
        return selected.filterNot { it in groupOptionIds } + optionId
    }

    if (optionId in selected) {
        return selected.filterNot { it == optionId }
    }

    val currentCountInGroup = selected.count { it in groupOptionIds }
    if (currentCountInGroup >= group.maxSelections) {
        return selected
    }

    return selected + optionId
}

fun isSelectionValid(item: MenuItem, config: PickerConfig): Boolean {
    if (item.sizes.isNotEmpty() && config.sizeId.isNullOrEmpty()) {
        return false
    }

    for (group in item.modifierGroups) {
        if (group.minSelections > 0) {
            val groupOptionIds = group.options.map { it.id }.toSet()
            val selectedCountInGroup = config.optionIds.count { it in groupOptionIds }
            if (selectedCountInGroup < group.minSelections) {
                return false
            }
        }
    }

    return true
}

fun normalizeNote(note: String): String {
    val trimmed = note.trim()
    val codePointCount = trimmed.codePointCount(0, trimmed.length)
    return if (codePointCount > MAX_PREPARATION_NOTE_LENGTH) {
        trimmed.substring(0, trimmed.offsetByCodePoints(0, MAX_PREPARATION_NOTE_LENGTH))
    } else {
        trimmed
    }
}

fun unitPrice(item: MenuItem, config: PickerConfig): Long {
    val selectedSize = item.sizes.firstOrNull { it.id == config.sizeId }
    val basePrice = selectedSize?.priceVnd ?: item.priceVnd ?: 0L
    val selectedIds = config.optionIds.toSet()
    val surcharges = item.modifierGroups.sumOf { group ->
        group.options.filter { it.id in selectedIds }.sumOf { it.surchargeVnd }
    }
    return basePrice + surcharges
}

data class LostSelection(
    val sizeName: String?,
    val options: List<ModifierOption>,
) {
    val isEmpty: Boolean get() = sizeName == null && options.isEmpty()
}

fun findLostSelection(opened: MenuItem, live: MenuItem, config: PickerConfig): LostSelection {
    val liveOptionIds = live.modifierGroups.flatMap { g -> g.options.map { it.id } }.toSet()
    val selectedIds = config.optionIds.toSet()
    val lostOptions = LinkedHashMap<String, ModifierOption>()
    for (group in opened.modifierGroups) {
        for (option in group.options) {
            if (option.id in selectedIds && option.id !in liveOptionIds) {
                lostOptions[option.id] = option
            }
        }
    }

    val sizeName = if (!config.sizeId.isNullOrEmpty() && live.sizes.none { it.id == config.sizeId }) {
        opened.sizes.firstOrNull { it.id == config.sizeId }?.name
    } else {
        null
    }

    return LostSelection(sizeName = sizeName, options = lostOptions.values.toList())
}

fun matchesDraftItem(line: DraftItem, menuItemId: String, config: PickerConfig): Boolean {
    if (line.manualDiscount != null) return false
    if (line.menuItemId != menuItemId) return false

    val itemSizeId = line.sizeId?.takeIf { it.isNotEmpty() }
    val configSizeId = config.sizeId?.takeIf { it.isNotEmpty() }
    if (itemSizeId != configSizeId) return false

    val itemNote = line.preparationNote.orEmpty()
    if (itemNote != config.note) return false

    val itemOptionIds = line.selectedOptions.map { it.id }.filter { it.isNotEmpty() }.sorted()
    val configOptionIds = config.optionIds.sorted()
    return itemOptionIds == configOptionIds
}
