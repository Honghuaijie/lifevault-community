package org.lifevault.app.feature.plans

import kotlinx.coroutines.sync.Semaphore
import kotlinx.coroutines.sync.withPermit
import org.lifevault.app.core.model.*
import org.lifevault.app.core.network.ApiClient
import org.json.JSONObject
import java.net.URLEncoder

class PlansRepository(private val request: suspend (String,String,String?) -> String) {
    constructor(api:ApiClient):this(api::request)
    private val signingSlots=Semaphore(4)
    suspend fun list(token:String?):Page<Plan> = page("v1/user/plans/list?pageSize=30",token,::plan)
    suspend fun events(planId:Long,token:String?):Page<Event> = page("v1/user/events/list?planId=$planId&pageSize=30",token,::event)
    suspend fun plan(id:Long):Plan = plan(JSONObject(request("GET","v1/user/plans/get/$id",null)).getJSONObject("plan"))
    suspend fun event(id:Long):Event = event(JSONObject(request("GET","v1/user/events/get/$id",null)).getJSONObject("event"))
    suspend fun setCover(eventId:Long,mediaId:Long):Event {
        require(eventId in 1..Int.MAX_VALUE.toLong() && mediaId in 0..Int.MAX_VALUE.toLong())
        val result=event(JSONObject(request("POST","v1/user/events/setCover",
            JSONObject().put("id",eventId).put("mediaId",mediaId).toString())).getJSONObject("event"))
        check(result.id==eventId && result.coverMediaId==mediaId) {"Invalid cover acknowledgement"}
        return result
    }
    suspend fun coverUrl(cover:EventCover):String = signingSlots.withPermit {
        require(cover.displayMediaId>0 && cover.displayUsage in setOf("thumbnail","cover"))
        JSONObject(request("POST","v1/user/media/createUrl",JSONObject().put("id",cover.displayMediaId).put("usage",cover.displayUsage).toString())).getString("url").also {
            require(it.startsWith("https://"))
        }
    }
    private suspend fun <T> page(path:String,token:String?,decode:(JSONObject)->T):Page<T> {
        val value=JSONObject(request("GET",path+(token?.let {"&pageToken="+URLEncoder.encode(it,"UTF-8")}?:""),null))
        val array=value.optJSONArray("items")
        return Page((0 until (array?.length()?:0)).map {decode(array!!.getJSONObject(it))},value.optInt("total"),
            value.optString("nextPageToken").takeIf {it.isNotBlank() && it!="null"})
    }
    private fun plan(value:JSONObject):Plan {
        val covers=value.optJSONArray("covers")
        return Plan(value.getLong("id"),value.getString("name"),value.optString("description"),value.optInt("eventCount"),
            mosaicCovers((0 until (covers?.length()?:0)).map {cover(covers!!.getJSONObject(it))}))
    }
    private fun event(value:JSONObject)=Event(value.getLong("id"),value.getLong("planId"),value.getString("name"),
        value.optString("eventDate"),value.optString("location"),value.optString("noteJson"),value.optJSONObject("cover")?.let(::cover),value.optLong("coverMediaId"))
    private fun cover(value:JSONObject)=EventCover(value.getLong("eventId"),value.optLong("latestMediaId"),value.optString("latestUploadedAt"),
        value.optString("latestProcessingStatus"),value.optLong("displayMediaId"),value.optString("displayMediaType"),value.optString("displayUsage"))
}
