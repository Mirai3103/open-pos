package com.laffy.openpos.feature.sales.rules

import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.MenuItem

data class DraftLineEdit(
    val stored: PickerConfig,
    val prefill: PickerConfig,
    val gone: List<String>,
    val temporary: List<String>,
)

fun openDraftLine(item: MenuItem, line: DraftItem): DraftLineEdit {
    val stored = PickerConfig(
        sizeId = line.sizeId?.takeIf { it.isNotEmpty() },
        optionIds = line.selectedOptions.map { it.id }.filter { it.isNotEmpty() },
        note = line.preparationNote.orEmpty(),
        quantity = if (line.quantity > 0) line.quantity else 1,
    )

    val gone = mutableListOf<String>()
    val temporary = mutableListOf<String>()
    fun drop(name: String?, isTemporary: Boolean) {
        (if (isTemporary) temporary else gone).add(name.orEmpty())
    }

    val sizeDropped = stored.sizeId != null && item.sizes.none { it.id == stored.sizeId }
    if (sizeDropped) {
        drop(line.sizeName, line.sizeTemporarilyUnavailable)
    }

    val offered = item.modifierGroups.flatMap { group -> group.options.map { it.id } }.toSet()
    for (option in line.selectedOptions) {
        if (option.id.isNotEmpty() && option.id !in offered) {
            drop(option.name, option.temporarilyUnavailable)
        }
    }

    val prefill = stored.copy(
        sizeId = if (sizeDropped) null else stored.sizeId,
        optionIds = stored.optionIds.filter { it in offered },
    )

    return DraftLineEdit(
        stored = stored,
        prefill = prefill,
        gone = gone,
        temporary = temporary,
    )
}

sealed interface LineChange {
    data class Quantity(val value: Int) : LineChange
    data class Modifiers(val ids: List<String>) : LineChange
    data class Note(val text: String) : LineChange
    data class Size(val id: String?) : LineChange
}

fun lineChanges(stored: PickerConfig, config: PickerConfig): List<LineChange> {
    val changes = mutableListOf<LineChange>()

    if (config.quantity != stored.quantity) {
        changes.add(LineChange.Quantity(config.quantity))
    }
    if (config.optionIds.sorted() != stored.optionIds.sorted()) {
        changes.add(LineChange.Modifiers(config.optionIds))
    }
    if (config.note != stored.note) {
        changes.add(LineChange.Note(config.note))
    }
    val nextSizeId = config.sizeId?.takeIf { it.isNotEmpty() }
    val prevSizeId = stored.sizeId?.takeIf { it.isNotEmpty() }
    // Size always goes last to avoid the backend merge-deletion race.
    if (nextSizeId != prevSizeId) {
        changes.add(LineChange.Size(nextSizeId))
    }

    return changes
}
