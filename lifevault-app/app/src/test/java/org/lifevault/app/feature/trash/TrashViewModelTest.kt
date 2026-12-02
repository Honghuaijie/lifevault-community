package org.lifevault.app.feature.trash

import kotlinx.coroutines.runBlocking
import org.lifevault.app.core.model.Event
import org.junit.Assert.*
import org.junit.Test
class TrashViewModelTest {
    private val item = DeletedEvent(Event(2,1,"事件","","",""),"d","p")
    @Test fun failedRefreshRetainsPreviousContentAndMarksItStale() = runBlocking {
        var fail = false
        val vm=TrashViewModel(TrashRepository { _,path,_ ->
            if(fail) throw IllegalStateException("offline")
            if(path.contains("events/deletedList")) """{"items":[{"id":2,"planId":1,"name":"事件"}]}""" else """{"items":[]}"""
        })
        vm.refresh();assertEquals(1,vm.state.value.snapshot?.events?.size)
        fail=true;vm.refresh()
        assertEquals(1,vm.state.value.snapshot?.events?.size)
        assertTrue(vm.state.value.stale);assertNotNull(vm.state.value.error)
    }
    @Test fun successfulMutationWithFailedReloadIsNotReportedAsMutationFailure() = runBlocking {
        var mutated=false
        val vm=TrashViewModel(TrashRepository { method,_,_ ->
            if(method=="POST") {mutated=true;"{}"} else {
                if(mutated) throw IllegalStateException("offline")
                """{"items":[]}"""
            }
        })
        vm.refresh()
        assertTrue(vm.restore(item))
        assertEquals("事件已恢复",vm.state.value.message)
        assertTrue(vm.state.value.stale)
        assertFalse(vm.restore(item))
    }
    @Test fun failedMutationRetainsListAndDoesNotReportSuccess() = runBlocking {
        val vm=TrashViewModel(TrashRepository { method,_,_ ->
            if(method=="POST") throw IllegalStateException("failed")
            """{"items":[]}"""
        })
        vm.refresh()
        assertFalse(vm.restore(item));assertNull(vm.state.value.message);assertNotNull(vm.state.value.error)
    }
}
