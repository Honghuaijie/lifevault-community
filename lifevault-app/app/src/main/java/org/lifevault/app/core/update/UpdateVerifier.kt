package org.lifevault.app.core.update

import java.io.File
import java.security.MessageDigest

data class UpdateManifest(val schemaVersion: Int, val applicationId: String, val versionCode: Long,
    val versionName: String, val minSdk: Int, val releaseNotes: String, val apkUrl: String,
    val apkSize: Long, val sha256: String)
data class ApkIdentity(val applicationId: String, val versionCode: Long, val minSdk: Int, val signers: Set<String>)
class UpdateVerifier(private val installed: ApkIdentity, private val sdk: Int,
    private val inspect: (File) -> ApkIdentity?) {
    fun verify(apk: File, manifest: UpdateManifest): Boolean = runCatching {
        require(manifest.schemaVersion == 1 && manifest.applicationId == installed.applicationId)
        require(manifest.versionCode > installed.versionCode && manifest.minSdk in 1..sdk)
        require(manifest.apkSize > 0 && apk.isFile && apk.length() == manifest.apkSize)
        require(manifest.sha256.matches(Regex("[a-fA-F0-9]{64}")))
        val digest = MessageDigest.getInstance("SHA-256")
        apk.inputStream().use { input ->
            val buffer = ByteArray(64 * 1024)
            while (true) { val size = input.read(buffer); if (size < 0) break; digest.update(buffer, 0, size) }
        }
        require(digest.digest().joinToString("") { "%02x".format(it) }.equals(manifest.sha256, true))
        val identity = requireNotNull(inspect(apk))
        require(identity.applicationId == manifest.applicationId && identity.versionCode == manifest.versionCode)
        require(identity.minSdk == manifest.minSdk && identity.signers.isNotEmpty() && identity.signers == installed.signers)
        true
    }.getOrDefault(false)
}
