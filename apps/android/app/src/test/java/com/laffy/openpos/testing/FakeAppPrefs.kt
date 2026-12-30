package com.laffy.openpos.testing

import com.laffy.openpos.core.storage.AppPrefs

/** Shared in-memory [AppPrefs] test double with empty defaults. */
class FakeAppPrefs(
    override var serverUrl: String? = null,
    override var token: String? = null,
    override var lastLoginCode: String? = null,
    override var activeSessionId: String? = null,
) : AppPrefs
