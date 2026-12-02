package org.lifevault.app.core.upload

import java.time.Instant
import org.lifevault.app.core.database.UploadTaskEntity
import org.lifevault.app.core.network.ApiClient
import org.lifevault.app.core.network.ApiDtos
import org.json.JSONObject

class ServerUploadApi(private val api: ApiClient) : UploadApi {
    override suspend fun prepare(task: UploadTaskEntity): PreparedUpload {
        val body = JSONObject().put("eventId", task.eventId).put("originalName", uploadName(task))
            .put("mimeType", task.mimeType).put("sizeBytes", task.sizeBytes.toString()).put("fingerprint", requireNotNull(task.fingerprint))
        task.uploadSessionId?.let { body.put("uploadId", it) }
        val data = JSONObject(api.request("POST", "v1/user/media/prepareUpload", body.toString()))
        val duplicate = data.optJSONObject("duplicate")
        val raw = data.optJSONObject("credential")
        val scope = data.optString("objectKey").takeIf { it.isNotBlank() }?.let { key ->
            ObjectScope(raw?.optString("bucket") ?: task.bucket.orEmpty(), raw?.optString("region") ?: task.region.orEmpty(), key)
        }
        val credential = raw?.let { UploadCredential(it.getString("temporarySecretId"), it.getString("temporarySecretKey"),
            it.getString("sessionToken"), Instant.parse(it.getString("expiredAt")).toEpochMilli()) }
        return PreparedUpload(data.optString("uploadId").takeIf { it.isNotBlank() }, scope, credential,
            data.optBoolean("uploaded"), duplicate?.optLong("mediaId")?.takeIf { it > 0 }, duplicate?.optBoolean("deleted") ?: false)
    }
    override suspend fun confirm(uploadId: String) = ApiDtos.media(JSONObject(api.request("POST", "v1/user/media/confirmUpload",
        JSONObject().put("uploadId", uploadId).toString())).getJSONObject("media").toString())
    override suspend fun getMedia(id: Long) = ApiDtos.media(JSONObject(api.request("GET", "v1/user/media/get/$id"))
        .getJSONObject("media").toString())

    private fun uploadName(task: UploadTaskEntity): String {
        // Some photo pickers expose a synthetic .jpg name even for a PNG source.
        // Keep the content and fingerprint unchanged, and use the same name on resume.
        val extensions = when (task.mimeType.trim().lowercase(java.util.Locale.ROOT)) {
            "image/jpeg" -> listOf("jpg", "jpeg")
            "image/png" -> listOf("png")
            "image/webp" -> listOf("webp")
            "image/heic" -> listOf("heic")
            "image/heif" -> listOf("heif", "heic")
            "video/mp4" -> listOf("mp4")
            "video/quicktime" -> listOf("mov")
            else -> return task.originalName
        }
        val extension = task.originalName.substringAfterLast('.', "").lowercase(java.util.Locale.ROOT)
        return if (extension in extensions) task.originalName
        else task.originalName.substringBeforeLast('.', task.originalName) + "." + extensions.first()
    }
}
