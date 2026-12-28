package com.laffy.openpos.core.storage

import android.content.Context
import androidx.core.content.edit

interface AppPrefs {
    var serverUrl: String?
    var token: String?
    var lastLoginCode: String?
    var activeSessionId: String?
}

class SharedAppPrefs(context: Context) : AppPrefs {
    private val prefs = context.applicationContext.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)

    override var serverUrl: String?
        get() = prefs.getString(KEY_SERVER_URL, null)
        set(value) = prefs.edit { putOrRemove(KEY_SERVER_URL, value) }

    override var token: String?
        get() = prefs.getString(KEY_TOKEN, null)
        set(value) = prefs.edit { putOrRemove(KEY_TOKEN, value) }

    override var lastLoginCode: String?
        get() = prefs.getString(KEY_LAST_LOGIN_CODE, null)
        set(value) = prefs.edit { putOrRemove(KEY_LAST_LOGIN_CODE, value) }

    override var activeSessionId: String?
        get() = prefs.getString(KEY_ACTIVE_SESSION_ID, null)
        set(value) = prefs.edit { putOrRemove(KEY_ACTIVE_SESSION_ID, value) }

    private fun android.content.SharedPreferences.Editor.putOrRemove(key: String, value: String?) {
        if (value == null) remove(key) else putString(key, value)
    }

    private companion object {
        const val PREFS_NAME = "open_pos"
        const val KEY_SERVER_URL = "server_url"
        const val KEY_TOKEN = "token"
        const val KEY_LAST_LOGIN_CODE = "last_login_code"
        const val KEY_ACTIVE_SESSION_ID = "active_session_id"
    }
}
