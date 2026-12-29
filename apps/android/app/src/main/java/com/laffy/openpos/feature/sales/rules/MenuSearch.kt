package com.laffy.openpos.feature.sales.rules

import com.laffy.openpos.core.network.MenuCategory
import com.laffy.openpos.core.network.MenuItem
import java.text.Normalizer
import java.util.Locale

private val DIACRITICS = Regex("[\\u0300-\\u036f]")
private val WHITESPACE = Regex("\\s+")
private val NON_ALNUM = Regex("[^a-z0-9]+")
private val NON_ALNUM_OR_SPACE = Regex("[^a-z0-9\\s]")

fun normalizeVietnamese(text: String): String {
    if (text.isEmpty()) return ""
    return Normalizer.normalize(text.lowercase(Locale.ROOT), Normalizer.Form.NFD)
        .replace(DIACRITICS, "")
        .replace('đ', 'd')
        .replace('Đ', 'd')
        .replace(WHITESPACE, " ")
        .trim()
}

fun getAcronym(text: String): String {
    if (text.isEmpty()) return ""
    val normalized = normalizeVietnamese(text)
    val words = normalized.split(NON_ALNUM).filter { it.isNotEmpty() }
    if (words.isEmpty()) return ""

    if (words.size >= 2 && words[0] == "ca" && words[1] == "phe") {
        return "cf" + words.drop(2).joinToString("") { it.first().toString() }
    }

    return words.joinToString("") { it.first().toString() }
}

fun matchesSearch(query: String, itemName: String, categoryName: String? = null): Boolean {
    val q = normalizeVietnamese(query)
    if (q.isEmpty()) return true

    val normalizedName = normalizeVietnamese(itemName)
    if (normalizedName.contains(q)) return true

    val qAcronym = q.replace(WHITESPACE, "")
    val cafeAcronym = getAcronym(itemName)
    if (cafeAcronym.isNotEmpty() && cafeAcronym.contains(qAcronym)) return true

    val words = normalizedName.split(NON_ALNUM).filter { it.isNotEmpty() }
    val directAcronym = words.joinToString("") { it.first().toString() }
    if (directAcronym.isNotEmpty() && directAcronym.contains(qAcronym)) return true

    val cleanName = normalizedName.replace(NON_ALNUM_OR_SPACE, " ").replace(WHITESPACE, " ").trim()
    val cleanQuery = q.replace(NON_ALNUM_OR_SPACE, " ").replace(WHITESPACE, " ").trim()
    if (cleanName.isNotEmpty() && cleanQuery.isNotEmpty() && cleanName.contains(cleanQuery)) return true

    if (!categoryName.isNullOrEmpty()) {
        val normalizedCategory = normalizeVietnamese(categoryName)
        if (normalizedCategory.contains(q)) return true

        val catAcronym = getAcronym(categoryName)
        if (catAcronym.isNotEmpty() && catAcronym.contains(qAcronym)) return true
    }

    return false
}

fun visibleItems(menu: List<MenuCategory>, categoryId: String?, query: String): List<MenuItem> {
    if (menu.isEmpty()) return emptyList()

    if (normalizeVietnamese(query).isNotEmpty()) {
        return menu.flatMap { category ->
            category.items.filter { item ->
                item.name.isNotEmpty() && matchesSearch(query, item.name, category.name)
            }
        }
    }

    val selected = menu.firstOrNull { it.id == categoryId } ?: menu.first()
    return selected.items.filter { it.name.isNotEmpty() }
}

fun startingPrice(item: MenuItem): Long {
    if (item.sizes.isNotEmpty()) {
        val minPositive = item.sizes.asSequence()
            .map { it.priceVnd }
            .filter { it > 0L }
            .minOrNull()
        if (minPositive != null) return minPositive
    }
    return item.priceVnd ?: 0L
}
