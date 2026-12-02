package org.lifevault.app.core.network

import org.lifevault.app.core.model.Media
import org.json.JSONObject

object ApiDtos {
    fun data(httpStatus: Int, json: String): String {
        val root = parse(json, httpStatus)
        val code = root.opt("code") as? Number ?: invalid(httpStatus)
        val message = root.opt("message") as? String ?: invalid(httpStatus)
        if (httpStatus !in 200..299 || code.toInt() != 0) {
            throw ApiFailure(code.toInt(), httpStatus,
                if (httpStatus == 401) FailureKind.AUTHENTICATION else FailureKind.SERVER,
                message.ifBlank { "请求失败（HTTP $httpStatus）" })
        }
        val data = root.opt("data") as? JSONObject ?: invalid(httpStatus)
        return data.toString()
    }

    fun media(json: String): Media {
        val root = parse(json)
        return Media(root.long("id"), root.long("eventId"), root.optString("mediaType"),
            root.optString("processingStatus"), root.optString("originalName"),
            root.long("sizeBytes"), root.optString("createdAt"))
    }

    private fun JSONObject.long(key: String): Long {
        if (!has(key)) return 0
        return opt(key)?.toString()?.toLongOrNull() ?: invalid()
    }

    private fun parse(json: String, status: Int? = null): JSONObject = try {
        JSONObject(json)
    } catch (e: org.json.JSONException) {
        invalid(status)
    }

    private fun invalid(status: Int? = null): Nothing = throw ApiFailure(
        httpStatus = status, kind = FailureKind.INVALID_RESPONSE, message = "服务器返回了无效响应")
}
