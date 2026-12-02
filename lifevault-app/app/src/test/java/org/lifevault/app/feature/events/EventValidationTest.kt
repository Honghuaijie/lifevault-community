package org.lifevault.app.feature.events

import kotlinx.coroutines.runBlocking
import org.lifevault.app.core.model.Plan
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test

class EventValidationTest {
    private fun draft()=EventDraft(7,"旅程","2026-10-06","","  {\"type\":\"doc\",\"content\":[]}  ")
    @Test fun calendarAndUnicodeLimitsMatchServer() {
        assertTrue(EventValidation.errors(draft()).isEmpty())
        assertTrue(EventValidation.errors(draft().copy(date="2026-02-29")).containsKey("date"))
        assertTrue(EventValidation.errors(draft().copy(date="2024-02-29")).isEmpty())
        assertTrue(EventValidation.errors(draft().copy(name="😀".repeat(100))).isEmpty())
        assertTrue(EventValidation.errors(draft().copy(name="😀".repeat(101))).containsKey("name"))
        assertTrue(EventValidation.errors(draft().copy(planId=0)).containsKey("planId"))
    }
    @Test fun titleOnlyUpdateKeepsRawNoteAndCannotChangePlan()=runBlocking {
        var path="";var body=JSONObject()
        val repository=EventsRepository {_,p,b->path=p;body=JSONObject(b!!);"""{"event":{"id":9}}"""}
        repository.saveEvent(9,draft().copy(name="新的标题"))
        assertEquals("v1/user/events/update",path)
        assertEquals(draft().originalNote,body.getString("noteJson"))
        assertFalse(body.has("planId"))
        repository.saveEvent(null,draft())
        assertEquals("v1/user/events/create",path)
        assertEquals(7,body.getInt("planId"))
    }
    @Test fun failedSaveDoesNotModifyDraftOrSilentlyRetryWrites()=runBlocking {
        val input=draft();var calls=0
        val repository=EventsRepository {_,_,_->calls++;throw java.io.IOException("offline")}
        try {repository.saveEvent(9,input);fail("must fail")} catch(_:java.io.IOException) {}
        assertEquals(1,calls)
        assertEquals(draft(),input)
    }
    @Test fun unknownAndDamagedOriginalNotesArePreservedForMetadataEdits()=runBlocking {
        var sent=""
        val repository=EventsRepository {_,_,b->sent=JSONObject(b!!).getString("noteJson");"""{"event":{"id":9}}"""}
        listOf("broken","""{"type":"doc","content":[{"type":"image"}]}""").forEach {raw ->
            repository.saveEvent(9,draft().copy(originalNote=raw))
            assertEquals(raw,sent)
        }
    }
    @Test fun nonemptyPlanIsBlockedAndMoveUsesDedicatedEndpoint()=runBlocking {
        val calls=mutableListOf<Pair<String,JSONObject>>()
        val repository=EventsRepository {_,p,b->calls+=p to JSONObject(b!!);"{}"}
        try {repository.deletePlan(Plan(7,"trip","",1));fail("nonempty")} catch(_:IllegalArgumentException) {}
        assertTrue(calls.isEmpty())
        repository.move(9,8)
        assertEquals("v1/user/events/move",calls.single().first)
        assertEquals(8,calls.single().second.getInt("targetPlanId"))
        repository.deletePlan(Plan(7,"trip","",0))
        assertEquals("v1/user/plans/delete",calls.last().first)
    }
}
