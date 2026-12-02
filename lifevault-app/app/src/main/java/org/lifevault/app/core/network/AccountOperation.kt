package org.lifevault.app.core.network

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.withContext

/** 会话级操作门闩，不能随 Activity 重建而丢失。 */
class AccountOperation {
    private val mutex = Mutex()
    private val mutable = MutableStateFlow(false)
    val busy = mutable.asStateFlow()

    suspend fun run(action: suspend () -> Unit) = withContext(Dispatchers.IO + NonCancellable) {
        check(mutex.tryLock()) { "账号操作正在处理中，请稍候" }
        mutable.value = true
        try { action() }
        finally { mutable.value = false; mutex.unlock() }
    }
}
