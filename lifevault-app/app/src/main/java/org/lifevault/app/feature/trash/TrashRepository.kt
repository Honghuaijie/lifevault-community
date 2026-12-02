package org.lifevault.app.feature.trash

import org.lifevault.app.core.model.Event
import org.lifevault.app.core.model.Media

data class DeletedEvent(val event: Event, val deletedAt: String, val purgeAt: String)
data class DeletedMedia(val media: Media, val deletedAt: String, val purgeAt: String)
data class TrashSnapshot(val events: List<DeletedEvent>, val media: List<DeletedMedia>, val eventNames: Map<Long,String>)
class TrashRepository(private val request: suspend (String,String,String?) -> String) {
    suspend fun load(): TrashSnapshot {
        val events = all("v1/user/events/deletedList").map { value ->
            DeletedEvent(Event(value.getLong("id"), value.getLong("planId"), value.getString("name"),
                value.optString("eventDate"), value.optString("location"), value.optString("noteJson")),
                value.optString("deletedAt"), value.optString("purgeAt"))
        }
        val names = events.associate { it.event.id to it.event.name }.toMutableMap()
        for (plan in all("v1/user/plans/list")) {
            for (event in all("v1/user/events/list?planId=${plan.getLong("id")}")) {
                names[event.getLong("id")] = event.getString("name")
            }
        }
        // 服务端回收站媒体按事件查询；任何分支失败都不能伪装成空列表。
        val media = names.keys.flatMap { id ->
            all("v1/user/media/deletedList?eventId=$id").map { value ->
                DeletedMedia(Media(value.getLong("id"), value.getLong("eventId"), value.optString("mediaType"),
                    value.optString("processingStatus"), value.optString("originalName"), value.optLong("sizeBytes"),
                    value.optString("createdAt"), value.optString("mimeType"), value.optString("updatedAt"),
                    value.optString("processedAt"), value.optString("uploadStatus", "uploaded")),
                    value.optString("deletedAt"), value.optString("purgeAt"))
            }
        }.distinctBy { it.media.id }
        return TrashSnapshot(
            events.distinctBy { it.event.id }.sortedWith(
                compareByDescending<DeletedEvent> { deletionInstant(it.deletedAt) }.thenByDescending { it.event.id }),
            media.sortedWith(
                compareByDescending<DeletedMedia> { deletionInstant(it.deletedAt) }.thenByDescending { it.media.id }),
            names,
        )
    }
    private fun deletionInstant(value: String): java.time.Instant =
        runCatching { java.time.OffsetDateTime.parse(value).toInstant() }.getOrDefault(java.time.Instant.MIN)

    suspend fun restoreEvent(id: Long) { mutate("events/restore", id) }
    suspend fun restoreMedia(item: DeletedMedia, snapshot: TrashSnapshot) {
        check(snapshot.events.none { it.event.id == item.media.eventId }) { "请先恢复所属事件，再恢复影像" }
        mutate("media/restore", item.media.id)
    }
    suspend fun permanentlyDelete(event: Boolean, id: Long) {
        mutate((if (event) "events" else "media") + "/permanentlyDelete", id)
    }
    private suspend fun mutate(path: String, id: Long) {
        require(id > 0)
        request("POST", "v1/user/$path", org.json.JSONObject().put("id",id).toString())
    }
    private suspend fun all(path: String): List<org.json.JSONObject> {
        val result = mutableListOf<org.json.JSONObject>()
        val seen = mutableSetOf<String>()
        var token: String? = null
        do {
            val url = path + (if ('?' in path) "&" else "?") + "pageSize=100" +
                (token?.let { "&pageToken=" + java.net.URLEncoder.encode(it,"UTF-8") } ?: "")
            val value = org.json.JSONObject(request("GET",url,null))
            val items = value.optJSONArray("items")
            for (i in 0 until (items?.length() ?: 0)) result += items!!.getJSONObject(i)
            token = value.optString("nextPageToken").takeIf { it.isNotBlank() && it != "null" }
            check(token == null || seen.add(token)) { "回收站分页异常，请刷新重试" }
        } while (token != null)
        return result
    }
}
