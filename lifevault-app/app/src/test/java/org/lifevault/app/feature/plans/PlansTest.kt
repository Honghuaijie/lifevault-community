package org.lifevault.app.feature.plans

import kotlinx.coroutines.*
import org.lifevault.app.core.model.*
import org.junit.Assert.*
import org.junit.Test

class PlansTest {
    @Test fun refreshAfterMutationWaitsForEarlierPageRequest()=runBlocking {
        val gate=CompletableDeferred<Unit>();var requests=0
        val pager=PagedList<Long>({it}) {
            requests++
            if(requests==1) {gate.await();Page(listOf(1L),1,null)} else Page(listOf(2L),1,null)
        }
        val load=launch {pager.loadNext()};yield()
        val refresh=launch {pager.refresh()};yield()
        gate.complete(Unit);joinAll(load,refresh)
        assertEquals(listOf(2L),pager.state.value.items)
    }
    @Test fun refreshFailureCanRetryEvenWhenThereAreNoMorePages() = runBlocking {
        var fail=false
        var id=1L
        val pager=PagedList<Long>({it}) {if(fail) throw java.io.IOException("offline") else Page(listOf(id),1,null)}
        pager.loadNext()
        fail=true;pager.refresh()
        assertEquals(listOf(1L),pager.state.value.items)
        assertTrue(pager.state.value.error)
        fail=false;id=2L;pager.retry()
        assertEquals(listOf(2L),pager.state.value.items)
        assertFalse(pager.state.value.error)
        assertEquals(1,pager.state.value.refreshVersion)
    }
    @Test fun mosaicHasOnlyZeroOneTwoOrFourDistinctEvents() {
        val covers = (1L..5).map { EventCover(it,it,"","ready",it,"image","thumbnail") }
        listOf(0,1,2,2,4,4).forEachIndexed { count, expected -> assertEquals(expected,mosaicCovers(covers.take(count)).size) }
        assertEquals(listOf(1L,2L),mosaicCovers(listOf(covers[0],covers[0],covers[1],covers[2])).map { it.eventId })
    }
    @Test fun repeatedBottomTriggersOneRequestAndNextPageDeduplicatesRows() = runBlocking {
        val gate=CompletableDeferred<Unit>()
        val tokens=mutableListOf<String?>()
        val pager=PagedList<Long>({it}) { token ->
            tokens+=token
            if(token==null) {gate.await();Page(listOf(1L,2L),3,"next")}
            else Page(listOf(2L,3L),3,null)
        }
        val first=launch {pager.loadNext()}
        yield()
        val second=launch {pager.loadNext()}
        yield(); gate.complete(Unit)
        joinAll(first,second)
        assertEquals(listOf<String?>(null),tokens)
        pager.loadNext();pager.loadNext()
        assertEquals(listOf(null,"next"),tokens)
        assertEquals(listOf(1L,2L,3L),pager.state.value.items)
    }
    @Test fun failedPageKeepsRowsAndRetryUsesSameCursor() = runBlocking {
        var fail=true
        val pager=PagedList<Long>({it}) { token ->
            if(token==null) Page(listOf(1L),2,"next") else {
                if(fail) throw java.io.IOException("offline")
                Page(listOf(2L),2,null)
            }
        }
        pager.loadNext();pager.loadNext()
        assertEquals(listOf(1L),pager.state.value.items)
        assertTrue(pager.state.value.error)
        fail=false;pager.loadNext()
        assertEquals(listOf(1L,2L),pager.state.value.items)
        assertFalse(pager.state.value.error)
    }
}
