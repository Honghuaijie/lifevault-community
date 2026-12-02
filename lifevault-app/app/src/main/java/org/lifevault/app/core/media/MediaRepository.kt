package org.lifevault.app.core.media

import org.lifevault.app.core.model.*
import org.lifevault.app.core.network.ApiClient
import org.json.JSONObject
import org.json.JSONArray
import java.net.URI
import java.net.URLEncoder
import java.time.Instant

class MediaRepository(val accountId:Long,private val request:suspend (String,String,String?)->String,
    val urls:MediaUrlCache=MediaUrlCache()) {
    constructor(accountId:Long,api:ApiClient):this(accountId,api::request)
    init {require(accountId>0)}
    suspend fun list(eventId:Long,token:String?):Page<Media> {
        require(eventId>0)
        val path="v1/user/media/list?eventId=$eventId&pageSize=60"+(token?.let {"&pageToken="+URLEncoder.encode(it,"UTF-8")}?:"")
        val json=JSONObject(request("GET",path,null));val array=json.optJSONArray("items")?:JSONArray()
        return Page((0 until array.length()).map {
            val item=array.getJSONObject(it)
            Media(item.getLong("id"),item.getLong("eventId"),item.getString("mediaType"),item.optString("processingStatus"),
                item.optString("originalName"),item.optLong("sizeBytes"),item.optString("createdAt"),item.optString("mimeType"),
                item.optString("updatedAt"),item.optString("processedAt"),item.optString("uploadStatus","uploaded"))
        },json.optInt("total"),json.optString("nextPageToken").takeIf {it.isNotBlank() && it!="null"})
    }
    private fun key(media:Media,usage:String)=MediaUrlKey(accountId,media.id,usage,media.resourceVersion)
    fun imageKey(media:Media,usage:String)="$accountId:${media.id}:$usage:${media.resourceVersion}"
    suspend fun url(media:Media,usage:String):SignedMediaUrl {
        require(usage in setOf("thumbnail","cover","original"))
        return urls.get(key(media,usage)) {
            val json=JSONObject(request("POST","v1/user/media/createUrl",JSONObject().put("id",media.id).put("usage",usage).toString()))
            val value=json.getString("url");val uri=URI(value)
            require(uri.scheme=="https" && !uri.host.isNullOrBlank() && uri.rawUserInfo==null) {"无效的影像访问地址"}
            SignedMediaUrl(value,Instant.parse(json.getString("expiredAt")).toEpochMilli())
        }
    }
    fun invalidate(media:Media,usage:String) {urls.invalidate(key(media,usage))}
    suspend fun delete(ids:Set<Long>):Set<Long> {
        if(ids.isEmpty()) return emptySet()
        require(ids.all {it>0})
        val result=JSONObject(request("POST","v1/user/media/batchDelete",JSONObject().put("ids",JSONArray(ids.toList())).toString()))
        val items=result.optJSONArray("items")?:JSONArray()
        return (0 until items.length()).map {items.getJSONObject(it).getLong("id")}.toSet().intersect(ids)
    }
}
