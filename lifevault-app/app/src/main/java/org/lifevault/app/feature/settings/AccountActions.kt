package org.lifevault.app.feature.settings

import org.lifevault.app.core.network.ApiFailure
import org.lifevault.app.core.network.SessionCoordinator

class AccountActionFailure(val uploadsPaused: Boolean, cause: Exception) : Exception(cause.message, cause)

class AccountActions(
    private val session: SessionCoordinator,
    private val isHeld: (Long) -> Boolean = { false },
    private val resume: suspend (Long, Long) -> Unit = { _, _ -> },
    private val pause: suspend (Long) -> Unit,
) {
    private val identity = session.session.value
    suspend fun logout(all: Boolean) = perform { session.logout(all) }
    suspend fun changePassword(current: String, replacement: String) =
        perform(resumeOnPasswordMismatch = true) { session.changePassword(current, replacement) }

    private suspend fun perform(
        resumeOnPasswordMismatch: Boolean = false,
        action: suspend () -> Unit,
    ) = session.accountOperation.run {
        var paused = false
        var previouslyHeld = false
        try {
            check(session.session.value == identity) { "登录账号已变化，请重新进入账号设置" }
            val accountId = requireNotNull(identity.account).id
            previouslyHeld = isHeld(accountId)
            pause(accountId)
            paused = true
            check(session.session.value == identity) { "登录账号已变化，请重新进入账号设置" }
            action()
        } catch (e: Exception) {
            // 只有明确拒绝改密才可恢复；超时/5xx 可能已经修改了服务端密码。
            if (resumeOnPasswordMismatch && paused && !previouslyHeld &&
                e is ApiFailure && e.code == 40302 && session.session.value == identity) {
                try {
                    resume(requireNotNull(identity.account).id, identity.generation)
                } catch (resumeError: Exception) {
                    e.addSuppressed(resumeError)
                    throw AccountActionFailure(true, e)
                }
                throw e
            }
            throw AccountActionFailure(paused, e)
        }
    }
}
