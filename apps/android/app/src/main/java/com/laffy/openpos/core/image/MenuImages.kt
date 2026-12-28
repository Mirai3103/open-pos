package com.laffy.openpos.core.image

import android.content.Context
import androidx.compose.runtime.staticCompositionLocalOf
import coil3.ImageLoader
import coil3.disk.DiskCache
import coil3.disk.directory
import coil3.memory.MemoryCache
import coil3.network.ConnectivityChecker
import coil3.network.okhttp.OkHttpNetworkFetcherFactory
import coil3.request.allowRgb565
import coil3.request.crossfade
import okhttp3.OkHttpClient

const val MENU_IMAGE_MEMORY_CACHE_BYTES: Long = 24L * 1024L * 1024L
const val MENU_IMAGE_DISK_CACHE_BYTES: Long = 50L * 1024L * 1024L
private const val MENU_IMAGE_CACHE_DIR = "menu_images"

val LocalMenuImageLoader = staticCompositionLocalOf<ImageLoader?> { null }
val LocalMenuServerUrl = staticCompositionLocalOf<String?> { null }

/**
 * Thumbnail [ImageLoader] sharing the app's unauthenticated [OkHttpClient]
 * connection pool with bounded memory/disk caches tuned for low-RAM POS devices.
 */
fun menuImageLoader(context: Context, httpClient: OkHttpClient): ImageLoader {
    val appContext = context.applicationContext
    return ImageLoader.Builder(appContext)
        .components {
            add(
                OkHttpNetworkFetcherFactory(
                    callFactory = { httpClient },
                    // The POS runs on a staff LAN with no Internet: Coil's default checker
                    // asks whether the network is validated online, treats the LAN as offline
                    // and answers every image request with a synthetic "only-if-cached" 504.
                    connectivityChecker = { ConnectivityChecker.ONLINE },
                ),
            )
        }
        .memoryCache {
            MemoryCache.Builder()
                .maxSizeBytes(MENU_IMAGE_MEMORY_CACHE_BYTES)
                .build()
        }
        .diskCache {
            DiskCache.Builder()
                .directory(appContext.cacheDir.resolve(MENU_IMAGE_CACHE_DIR))
                .maxSizeBytes(MENU_IMAGE_DISK_CACHE_BYTES)
                .build()
        }
        .allowRgb565(true)
        .crossfade(false)
        .build()
}

/** Resolves a server-relative `/media/...` image URL against [serverUrl]. */
fun resolveMenuImageUrl(serverUrl: String?, imageUrl: String?): String? {
    val raw = imageUrl?.trim().orEmpty()
    if (raw.isEmpty()) return null
    if (raw.startsWith("http://", ignoreCase = true) ||
        raw.startsWith("https://", ignoreCase = true)
    ) {
        return raw
    }
    val base = serverUrl?.trim()?.trimEnd('/').orEmpty()
    if (base.isEmpty()) return null
    return if (raw.startsWith("/")) "$base$raw" else "$base/$raw"
}
