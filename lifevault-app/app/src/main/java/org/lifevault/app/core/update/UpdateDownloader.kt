package org.lifevault.app.core.update

import java.io.File
import java.io.InputStream
import java.io.IOException
import java.io.FilterInputStream
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.CookieJar
import okhttp3.OkHttpClient
import okhttp3.Request
import java.util.concurrent.TimeUnit

data class DownloadResponse(val code: Int, val etag: String?, val range: String?, val body: InputStream) : java.io.Closeable {
    override fun close() = body.close()
}

fun validateUpdateManifest(manifest: UpdateManifest) {
    require(manifest.schemaVersion == 1 && manifest.applicationId.isNotBlank())
    require(manifest.versionCode > 0 && manifest.versionName.length in 1..100 && manifest.minSdk > 0)
    require(manifest.releaseNotes.length <= 2000 && manifest.apkSize in 1..536_870_912)
    require(manifest.sha256.matches(Regex("[a-fA-F0-9]{64}")))
    val url = requireNotNull(manifest.apkUrl.toHttpUrlOrNull())
    require(url.isHttps && url.username.isEmpty() && url.password.isEmpty() && url.fragment == null)
    require(manifest.apkUrl.length <= 2048)
}

/** No session client, cookies, authorization headers or redirect forwarding. */
fun anonymousUpdateHttpClient(): OkHttpClient = OkHttpClient.Builder().cookieJar(CookieJar.NO_COOKIES)
    .followRedirects(false).followSslRedirects(false).connectTimeout(20, TimeUnit.SECONDS)
    .readTimeout(30, TimeUnit.SECONDS).callTimeout(10, TimeUnit.MINUTES).build()

fun httpUpdateDownloader(): UpdateDownloader {
    val client = anonymousUpdateHttpClient()
    return UpdateDownloader { url, offset, etag ->
        val request = Request.Builder().url(url).header("Accept-Encoding", "identity").apply {
            if (offset > 0 && etag != null) {
                header("Range", "bytes=$offset-")
                header("If-Range", etag)
            }
        }.build()
        val response = client.newCall(request).execute()
        val body = response.body
        if (body == null) { response.close(); throw IOException("Empty update body") }
        DownloadResponse(response.code, response.header("ETag"), response.header("Content-Range"),
            object : FilterInputStream(body.byteStream()) {
                override fun close() { response.close() }
            })
    }
}

class UpdateDownloader(private val fetch: (String, Long, String?) -> DownloadResponse) {
    fun download(manifest: UpdateManifest, file: File, etagFile: File, progress: (Long) -> Unit) {
        validateUpdateManifest(manifest)
        file.parentFile?.mkdirs()
        if (file.length() == manifest.apkSize) return // Worker must still verify the completed bytes.
        val validator = etagFile.takeIf { it.isFile }?.readText()?.takeIf {
            it.startsWith('"') && it.endsWith('"') && !it.contains('\n') && !it.contains('\r')
        }
        val offset = if (validator != null && file.length() in 1 until manifest.apkSize) file.length() else 0L
        fetch(manifest.apkUrl, offset, if (offset > 0) validator else null).use { response ->
            if (response.code == 416) {
                file.delete(); etagFile.delete()
                throw IOException("Range rejected; retry from beginning")
            }
            if (response.code != 200 && response.code != 206) throw IOException("Update HTTP ${response.code}")
            val append = response.code == 206
            if (append) {
                val match = Regex("bytes ([0-9]+)-([0-9]+)/([0-9]+)").matchEntire(response.range.orEmpty())
                require(offset > 0 && response.etag == validator && match != null &&
                    match.groupValues[1].toLongOrNull() == offset &&
                    match.groupValues[2].toLongOrNull() == manifest.apkSize - 1 &&
                    match.groupValues[3].toLongOrNull() == manifest.apkSize) { "Invalid update range" }
            }
            // Truncate before replacing the validator so crashes cannot append new bytes to old content.
            java.io.FileOutputStream(file, append).use { output ->
                val strong = response.etag?.takeIf { it.startsWith('"') && it.endsWith('"') }
                if (strong != null) etagFile.writeText(strong) else etagFile.delete()
                var done = if (append) offset else 0
                val buffer = ByteArray(64 * 1024)
                progress(done)
                while (true) {
                    val count = response.body.read(buffer)
                    if (count < 0) break
                    require(done + count <= manifest.apkSize) { "Update exceeds declared size" }
                    output.write(buffer, 0, count)
                    done += count
                    progress(done)
                }
                output.fd.sync()
                if (done != manifest.apkSize) throw IOException("Update download interrupted")
            }
        }
    }
}
