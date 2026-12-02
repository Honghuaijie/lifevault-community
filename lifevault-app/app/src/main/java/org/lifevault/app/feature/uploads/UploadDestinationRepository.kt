package org.lifevault.app.feature.uploads

import org.lifevault.app.core.model.Event
import org.lifevault.app.core.model.Plan
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

data class UploadDestination(val eventName:String,val planName:String)

/** Scoped to one signed-in upload screen; never share names across accounts. */
class UploadDestinationRepository(private val event:suspend (Long)->Event,private val plan:suspend (Long)->Plan) {
    private val lock=Mutex()
    private val events=mutableMapOf<Long,UploadDestination>()
    private val plans=mutableMapOf<Long,Plan>()
    suspend fun get(eventId:Long):UploadDestination = lock.withLock {
        events[eventId] ?: run {
            val target=event(eventId)
            check(target.id==eventId)
            val parent=plans[target.planId] ?: plan(target.planId).also {
                check(it.id==target.planId)
                plans[it.id]=it
            }
            UploadDestination(target.name,parent.name).also {events[eventId]=it}
        }
    }
}
