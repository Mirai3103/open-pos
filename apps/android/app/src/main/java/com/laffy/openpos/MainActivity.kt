package com.laffy.openpos

import android.os.Bundle
import android.view.MotionEvent
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import com.laffy.openpos.app.AppContainer
import com.laffy.openpos.app.OpenPosApp
import com.laffy.openpos.ui.components.hideSystemBars
import com.laffy.openpos.ui.theme.OpenPosTheme

class MainActivity : ComponentActivity() {
    private lateinit var container: AppContainer

    override fun onCreate(savedInstanceState: Bundle?) {
        enableEdgeToEdge()
        super.onCreate(savedInstanceState)
        window.hideSystemBars()
        container = AppContainer(applicationContext)
        setContent {
            OpenPosTheme {
                OpenPosApp(container = container)
            }
        }
    }

    override fun onWindowFocusChanged(hasFocus: Boolean) {
        super.onWindowFocusChanged(hasFocus)
        if (hasFocus) {
            window.hideSystemBars()
        }
    }

    override fun dispatchTouchEvent(ev: MotionEvent?): Boolean {
        if (::container.isInitialized && ev?.actionMasked == MotionEvent.ACTION_DOWN) {
            container.sessionManager.onUserTouch()
        }
        return super.dispatchTouchEvent(ev)
    }

    override fun onDestroy() {
        if (::container.isInitialized) {
            container.close()
        }
        super.onDestroy()
    }
}
