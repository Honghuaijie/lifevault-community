package org.lifevault.app.feature.plans

import kotlinx.coroutines.runBlocking
import org.junit.Assert.*
import org.junit.Test
import org.json.JSONObject
import java.io.IOException

class PlansRepositoryTest {
    @Test fun olderBackendWithoutCoverFieldsRemainsReadable()=runBlocking {
        val repository=PlansRepository {_,_,_->"""{"items":[{"id":1,"name":"旅程","eventCount":2}],"total":1}"""}
        assertTrue(repository.list(null).items.single().covers.isEmpty())
    }
    @Test fun coverIdentifiersAndPagingCursorArePreserved()=runBlocking {
        var requested=""
        val repository=PlansRepository {_,path,_->
            requested=path
            """{"items":[{"id":1,"planId":8,"name":"事件","cover":{"eventId":1,"latestMediaId":10,"displayMediaId":7,"displayMediaType":"video","displayUsage":"cover"}}],"total":2,"nextPageToken":"next"}"""
        }
        val page=repository.events(8,"a+b/c=")
        assertTrue(requested.contains("planId=8"))
        assertTrue(requested.contains("pageToken=a%2Bb%2Fc%3D"))
        assertEquals(7L,page.items.single().cover!!.displayMediaId)
        assertEquals("cover",page.items.single().cover!!.displayUsage)
        assertEquals("next",page.nextPageToken)
    }
    @Test fun coverPreferenceRoundTripsAndZeroRestoresAutomaticMode()=runBlocking {
        val calls=mutableListOf<Long>()
        val repository=PlansRepository {method,path,body->
            assertEquals("POST",method);assertEquals("v1/user/events/setCover",path)
            val request=JSONObject(body!!)
            assertEquals(7L,request.getLong("id"))
            calls+=request.getLong("mediaId")
            """{"event":{"id":7,"planId":2,"name":"旅程","coverMediaId":${calls.last()}}}"""
        }
        assertEquals(19L,repository.setCover(7,19).coverMediaId)
        assertEquals(0L,repository.setCover(7,0).coverMediaId)
        assertEquals(listOf(19L,0L),calls)
    }
    @Test fun invalidCoverIdsAreRejectedWithoutSendingRequests()=runBlocking {
        var calls=0
        val repository=PlansRepository {_,_,_->calls++;error("must not send")}
        for((event,media) in listOf(0L to 1L,1L to -1L,Long.MAX_VALUE to 1L,1L to Long.MAX_VALUE)) {
            assertTrue(runCatching {repository.setCover(event,media)}.exceptionOrNull() is IllegalArgumentException)
        }
        assertEquals(0,calls)
    }
    @Test fun failedOrMismatchedAcknowledgementsDoNotSilentlySucceedOrRetry()=runBlocking {
        var calls=0
        var response:String?=null
        val repository=PlansRepository {_,_,_->calls++;response?:throw IOException("offline")}
        assertTrue(runCatching {repository.setCover(7,19)}.exceptionOrNull() is IOException)
        response="""{"event":{"id":7,"planId":2,"name":"旅程","coverMediaId":18}}"""
        assertTrue(runCatching {repository.setCover(7,19)}.isFailure)
        response="""{"event":{"id":8,"planId":2,"name":"旅程","coverMediaId":19}}"""
        assertTrue(runCatching {repository.setCover(7,19)}.isFailure)
        assertEquals(3,calls)
    }
    @Test fun eventFromOlderBackendDefaultsToAutomaticCover()=runBlocking {
        val repository=PlansRepository {_,_,_->"""{"event":{"id":7,"planId":2,"name":"旅程"}}"""}
        assertEquals(0L,repository.event(7).coverMediaId)
    }
}
