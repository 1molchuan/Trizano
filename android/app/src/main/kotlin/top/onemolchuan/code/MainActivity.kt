package top.onemolchuan.code

import android.graphics.Color
import android.os.Bundle
import androidx.activity.SystemBarStyle
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.foundation.background
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.fragment.app.FragmentActivity
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import top.onemolchuan.code.auth.Standing
import top.onemolchuan.code.ui.LockedScreen
import top.onemolchuan.code.ui.MolchuanTheme
import top.onemolchuan.code.ui.SetupScreen
import top.onemolchuan.code.ui.SignedInApp

class MainActivity : FragmentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val app = application as MolchuanApp
        app.activity = this
        setContent {
            // The activity handles theme changes itself, so the system bars follow the theme here.
            val dark = isSystemInDarkTheme()
            LaunchedEffect(dark) {
                val style = SystemBarStyle.auto(Color.TRANSPARENT, Color.TRANSPARENT) { dark }
                enableEdgeToEdge(style, style)
            }
            MolchuanTheme {
                Box(Modifier.fillMaxSize().background(MaterialTheme.colorScheme.background)) {
                    val standing by app.account.standing.collectAsStateWithLifecycle()
                    when (val s = standing) {
                        Standing.Unpaired -> SetupScreen(app.account)
                        is Standing.Locked -> LockedScreen(app.account, s.hubUrl)
                        is Standing.SignedIn -> SignedInApp(app.account, s)
                    }
                }
            }
        }
    }

    override fun onDestroy() {
        val app = application as MolchuanApp
        if (app.activity === this) app.activity = null
        super.onDestroy()
    }
}
