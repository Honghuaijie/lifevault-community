package org.lifevault.app.core.update

import android.content.Context
import android.content.Intent
import android.content.pm.PackageInfo
import android.content.pm.PackageManager
import android.os.Build
import androidx.core.content.FileProvider
import java.io.File
import java.security.MessageDigest

class UpdateInstaller(private val context: Context) {
    @Suppress("DEPRECATION")
    private val flags get() = if (Build.VERSION.SDK_INT >= 28) PackageManager.GET_SIGNING_CERTIFICATES else PackageManager.GET_SIGNATURES
    @Suppress("DEPRECATION")
    private fun identity(info: PackageInfo): ApkIdentity {
        val signatures = if (Build.VERSION.SDK_INT >= 28) info.signingInfo?.apkContentsSigners else info.signatures
        val hashes = signatures.orEmpty().map { signature ->
            MessageDigest.getInstance("SHA-256").digest(signature.toByteArray()).joinToString("") { "%02x".format(it) }
        }.toSet()
        val version = if (Build.VERSION.SDK_INT >= 28) info.longVersionCode else info.versionCode.toLong()
        return ApkIdentity(info.packageName, version, requireNotNull(info.applicationInfo).minSdkVersion, hashes)
    }
    @Suppress("DEPRECATION")
    fun verify(file: File, manifest: UpdateManifest): Boolean {
        val pm = context.packageManager
        val installed = identity(pm.getPackageInfo(context.packageName, flags))
        return UpdateVerifier(installed, Build.VERSION.SDK_INT) { apk ->
            pm.getPackageArchiveInfo(apk.absolutePath, flags)?.let(::identity)
        }.verify(file, manifest)
    }
    /** Recheck immediately before granting the installer access. Call from IO. */
    @Suppress("DEPRECATION")
    fun intent(file: File, manifest: UpdateManifest): Intent {
        check(verify(file, manifest))
        check(context.packageManager.canRequestPackageInstalls())
        val uri = FileProvider.getUriForFile(context, "${context.packageName}.updates", file)
        return Intent(Intent.ACTION_INSTALL_PACKAGE).setData(uri)
            .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION).putExtra(Intent.EXTRA_RETURN_RESULT, true)
    }
}
