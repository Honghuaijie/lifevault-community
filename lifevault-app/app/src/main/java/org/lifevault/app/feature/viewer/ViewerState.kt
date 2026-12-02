package org.lifevault.app.feature.viewer

import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import org.lifevault.app.core.model.Media

data class Viewing(val id:Long?=null,val isVideo:Boolean=false,val playing:Boolean=false,val scale:Float=1f) {
    val canSwipe:Boolean get()=scale<=1.01f
}
class ViewerState {
    private val mutable=MutableStateFlow(Viewing())
    val state=mutable.asStateFlow()
    fun open(media:Media) {mutable.value=Viewing(media.id,media.mediaType=="video")}
    fun play() {if(mutable.value.isVideo) mutable.value=mutable.value.copy(playing=true)}
    fun stop() {mutable.value=mutable.value.copy(playing=false)}
    fun zoom(scale:Float) {if(scale.isFinite()) mutable.value=mutable.value.copy(scale=scale.coerceIn(1f,5f))}
    fun close() {mutable.value=Viewing()}
}
// A missing next index means load another page (if any); never wrap to the first item.
fun nextMediaIndex(current:Int,loaded:Int,hasMore:Boolean):Int? = (current+1).takeIf {current>=0 && it<loaded}
