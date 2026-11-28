package top.onemolchuan.code

import android.app.Application
import androidx.fragment.app.FragmentActivity
import top.onemolchuan.code.auth.Account
import top.onemolchuan.code.auth.DeviceKey
import top.onemolchuan.code.auth.SecureStore

class MolchuanApp : Application() {
    /** The activity on screen, which the fingerprint prompt needs. */
    var activity: FragmentActivity? = null

    val account by lazy { Account(SecureStore(this), DeviceKey { activity }) }
}
