package org.lifevault.app.feature.plans

import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow

data class ScrollAnchor(val index:Int=0,val offset:Int=0)
class BrowseState {
    private val current=MutableStateFlow("plans")
    val route=current.asStateFlow()
    private val anchors=mutableMapOf<String,ScrollAnchor>()
    private var uploadOrigin="mine"
    fun openPlan(id:Long) {require(id>0);go("events:$id")}
    fun openEvent(planId:Long,eventId:Long) {require(planId>0 && eventId>0);go("event:$planId:$eventId")}
    fun go(route:String) {
        require(route.matches(Regex("plans|mine|account|trash|uploads|events:[1-9][0-9]*|event:[1-9][0-9]*:[1-9][0-9]*")))
        if(route=="uploads" && current.value!="uploads") uploadOrigin=current.value
        current.value=route
    }
    fun back():Boolean {
        val previous=when {
            current.value=="plans" -> return false
            current.value=="uploads" -> uploadOrigin
            current.value=="account" || current.value=="trash" -> "mine"
            current.value.startsWith("event:") -> "events:"+current.value.split(':')[1]
            else -> "plans"
        }
        current.value=previous
        return true
    }
    fun saveAnchor(key:String,index:Int,offset:Int) {anchors[key]=ScrollAnchor(index.coerceAtLeast(0),offset.coerceAtLeast(0))}
    fun anchor(key:String):ScrollAnchor = anchors[key]?:ScrollAnchor()
    fun uploadTarget():Pair<Long,Long>? = if(uploadOrigin.startsWith("event:")) uploadOrigin.split(':').let {it[1].toLong() to it[2].toLong()} else null
    fun save():ArrayList<String> = arrayListOf(current.value,uploadOrigin).apply {
        anchors.forEach {(key,value)->add("$key|${value.index}|${value.offset}")}
    }
    companion object {
        fun restore(values:ArrayList<String>) = BrowseState().apply {
            runCatching {
                go(values[0]); uploadOrigin=values[1]
                values.drop(2).forEach {val fields=it.split('|');saveAnchor(fields[0],fields[1].toInt(),fields[2].toInt())}
            }.onFailure {current.value="plans";uploadOrigin="mine";anchors.clear()}
        }
    }
}
