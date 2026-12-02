package org.lifevault.app.feature.events

import org.lifevault.app.core.model.Plan
import org.lifevault.app.core.network.ApiClient
import org.json.JSONObject
import java.time.LocalDate

data class EventDraft(val planId:Long,val name:String,val date:String,val location:String,val originalNote:String,val editedNote:NoteDocument?=null)
object EventValidation {
    fun errors(draft:EventDraft):Map<String,String> = buildMap {
        if(draft.planId<=0) put("planId","请选择所属计划")
        if(draft.name.isBlank() || draft.name.trim().codePointCount(0,draft.name.trim().length)>100) put("name","名称需填写，最多 100 字")
        if(!draft.date.matches(Regex("[0-9]{4}-[0-9]{2}-[0-9]{2}")) || runCatching {LocalDate.parse(draft.date)}.isFailure) put("date","请选择有效日期（YYYY-MM-DD）")
        if(draft.location.trim().codePointCount(0,draft.location.trim().length)>200) put("location","地点最多 200 字")
        if(draft.editedNote!=null && NoteCodec.decode(draft.editedNote.json).document==null) put("note","心得格式不支持或超过 200 KiB")
    }
}
class EventsRepository(private val request:suspend (String,String,String?)->String) {
    constructor(api:ApiClient):this(api::request)
    suspend fun saveEvent(id:Long?,draft:EventDraft):Long {
        require(EventValidation.errors(draft).isEmpty()) {EventValidation.errors(draft).values.first()}
        val body=JSONObject().put("name",draft.name.trim()).put("eventDate",draft.date).put("location",draft.location.trim())
            .put("noteJson",draft.editedNote?.let(NoteCodec::encode)?:draft.originalNote)
        if(id==null) body.put("planId",draft.planId) else {require(id>0);body.put("id",id)}
        return JSONObject(post("events/"+if(id==null) "create" else "update",body)).getJSONObject("event").getLong("id")
    }
    suspend fun savePlan(id:Long?,name:String,description:String):Long {
        require(name.isNotBlank() && name.trim().codePointCount(0,name.trim().length)<=100) {"名称需填写，最多 100 字"}
        require(description.codePointCount(0,description.length)<=500) {"简介最多 500 字"}
        val body=JSONObject().put("name",name.trim()).put("description",description.trim())
        if(id!=null) {require(id>0);body.put("id",id)}
        return JSONObject(post("plans/"+if(id==null) "create" else "update",body)).getJSONObject("plan").getLong("id")
    }
    suspend fun move(id:Long,targetPlanId:Long) {
        require(id>0 && targetPlanId>0)
        post("events/move",JSONObject().put("id",id).put("targetPlanId",targetPlanId))
    }
    suspend fun deleteEvent(id:Long) {require(id>0);post("events/delete",JSONObject().put("id",id))}
    suspend fun deletePlan(plan:Plan) {
        require(plan.id>0 && plan.eventCount==0) {"计划中仍有事件，请先移动或删除事件"}
        post("plans/delete",JSONObject().put("id",plan.id))
    }
    private suspend fun post(path:String,body:JSONObject)=request("POST","v1/user/$path",body.toString())
}
