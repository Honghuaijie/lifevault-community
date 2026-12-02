package org.lifevault.app.feature.uploads

import kotlinx.coroutines.*
import org.lifevault.app.core.model.*
import org.junit.Assert.*
import org.junit.Test
import java.io.IOException

class UploadDestinationRepositoryTest {
    private fun event(id:Long)=Event(id,7,"事件$id","","","")
    @Test fun simultaneousRowsShareLookupButKeepTheirOwnEvent()=runBlocking {
        var eventCalls=0;var planCalls=0
        val repo=UploadDestinationRepository({eventCalls++;delay(10);event(it)},{planCalls++;Plan(it,"旅行","",2)})
        val results=listOf(1L,1L,2L).map {async {repo.get(it)}}.awaitAll()
        assertEquals(listOf("事件1","事件1","事件2"),results.map {it.eventName})
        assertTrue(results.all {it.planName=="旅行"})
        assertEquals(2,eventCalls);assertEquals(1,planCalls)
    }
    @Test fun failedLookupCanBeRetriedWithoutCachingAnIncorrectDestination()=runBlocking {
        var fail=true
        val repo=UploadDestinationRepository({if(fail) throw IOException();event(it)},{Plan(it,"旅行","",1)})
        assertTrue(runCatching {repo.get(4)}.isFailure)
        fail=false
        assertEquals("事件4",repo.get(4).eventName)
    }
    @Test fun separateAccountInstancesNeverReuseNames()=runBlocking {
        val first=UploadDestinationRepository({event(it)},{Plan(it,"账号一","",1)})
        val second=UploadDestinationRepository({event(it)},{Plan(it,"账号二","",1)})
        assertEquals("账号一",first.get(1).planName)
        assertEquals("账号二",second.get(1).planName)
    }
}
