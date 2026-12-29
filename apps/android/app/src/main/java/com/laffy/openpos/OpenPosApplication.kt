package com.laffy.openpos

import android.app.Application
import com.laffy.openpos.app.AppContainer

/**
 * Application subclass that owns [AppContainer] for the process lifetime so
 * Activity recreations (e.g., locale or font-scale configuration changes) do
 * not cancel in-flight POS commands or tear down shared HTTP/Coil pools.
 */
class OpenPosApplication : Application() {
    val container: AppContainer by lazy { AppContainer(this) }
}
