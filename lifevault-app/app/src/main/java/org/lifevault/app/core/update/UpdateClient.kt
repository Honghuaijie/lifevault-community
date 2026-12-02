package org.lifevault.app.core.update

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.CookieJar
import okhttp3.HttpUrl
import okhttp3.OkHttpClient
import okhttp3.Request
import org.json.JSONObject

fun parseUpdateManifest(text: String): UpdateManifest = JSONObject(text).let {
    UpdateManifest(it.getInt("schemaVersion"), it.getString("applicationId"), it.getLong("versionCode"),
        it.getString("versionName"), it.getInt("minSdk"), it.getString("releaseNotes"), it.getString("apkUrl"),
        it.getLong("apkSize"), it.getString("sha256")).also(::validateUpdateManifest)
}

/** Dedicated anonymous client. Deployment supplies the trusted HTTPS manifest URL. */
class UpdateClient(private val url: HttpUrl, private val currentVersion: Long) {
    private val client = anonymousUpdateHttpClient()
    suspend fun check(): UpdateManifest? = withContext(Dispatchers.IO) {
        require(url.isHttps && url.username.isEmpty() && url.password.isEmpty())
        client.newCall(Request.Builder().url(url).build()).execute().use { response ->
            check(response.isSuccessful)
            val body = requireNotNull(response.body)
            require(body.contentLength() <= 65536)
            val bytes = body.byteStream().use { input ->
                val output = java.io.ByteArrayOutputStream()
                val buffer = ByteArray(4096)
                while (output.size() <= 65536) {
                    val count = input.read(buffer, 0, minOf(buffer.size, 65537 - output.size()))
                    if (count < 0) break
                    output.write(buffer, 0, count)
                }
                output.toByteArray()
            }
            require(bytes.size <= 65536)
            val manifest = parseUpdateManifest(bytes.toString(Charsets.UTF_8))
            require(manifest.schemaVersion == 1)
            manifest.takeIf { it.versionCode > currentVersion }
        }
    }
}


fun UpdateManifest.toJson(): String = JSONObject().put("schemaVersion", schemaVersion)
    .put("applicationId", applicationId).put("versionCode", versionCode).put("versionName", versionName)
    .put("minSdk", minSdk).put("releaseNotes", releaseNotes).put("apkUrl", apkUrl)
    .put("apkSize", apkSize).put("sha256", sha256).toString()
