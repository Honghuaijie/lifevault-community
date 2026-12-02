package org.lifevault.app.core.update

/** A receipt owns only pauses made for this installation, never an earlier account pause. */
class InstallUploadGuard(
    private val holdInstall: () -> Unit,
    private val releaseInstall: () -> Unit,
    private val pause: suspend () -> Unit,
    private val resume: () -> Unit,
) {
    private var held = false
    suspend fun prepare() {
        check(!held)
        holdInstall()
        held = true
        try { pause() } catch (e: Exception) { finish(); throw e }
    }
    fun finish() {
        if (!held) return
        held = false
        releaseInstall()
        resume()
    }
}
