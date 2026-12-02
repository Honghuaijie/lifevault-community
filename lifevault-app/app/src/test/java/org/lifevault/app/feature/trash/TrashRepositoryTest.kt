package org.lifevault.app.feature.trash

import kotlinx.coroutines.runBlocking
import org.lifevault.app.core.model.*
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test

class TrashRepositoryTest {
    private val deleted = DeletedMedia(Media(9,2,"photo","ready","photo.jpg",10,""),"before-event","later")
    private val event = DeletedEvent(Event(2,1,"旅行","","",""),"event-delete","later")
    @Test fun restoreEventOnlyCallsEventEndpointAndDoesNotRestoreIndividuallyDeletedMedia() = runBlocking {
        val calls = mutableListOf<String>()
        val repository = TrashRepository { method,path,body ->
            calls += "$method $path"
            assertEquals(2, JSONObject(body!!).getInt("id")); "{}"
        }
        repository.restoreEvent(2)
        assertEquals(listOf("POST v1/user/events/restore"),calls)
    }
    @Test fun restoreMediaBlockedUntilParentEventRestored() = runBlocking {
        var calls = 0
        val repository = TrashRepository { _,_,_ -> calls++; "{}" }
        val error = runCatching { repository.restoreMedia(deleted,TrashSnapshot(listOf(event),listOf(deleted),emptyMap())) }.exceptionOrNull()
        assertEquals("请先恢复所属事件，再恢复影像",error?.message)
        assertEquals(0,calls)
        repository.restoreMedia(deleted,TrashSnapshot(emptyList(),listOf(deleted),emptyMap()))
        assertEquals(1,calls)
    }
    @Test fun listsAllPagesAndFindsDeletedMediaUnderActiveAndDeletedEvents() = runBlocking {
        val calls = mutableListOf<String>()
        val repository = TrashRepository { _,path,_ ->
            calls += path
            when {
                path.startsWith("v1/user/events/deletedList") && !path.contains("pageToken") -> """{"items":[{"id":2,"planId":1,"name":"已删","deletedAt":"d","purgeAt":"p"}],"nextPageToken":"a+b"}"""
                path.startsWith("v1/user/events/deletedList") -> """{"items":[]}"""
                path.startsWith("v1/user/plans/list") -> """{"items":[{"id":1,"name":"计划"}]}"""
                path.startsWith("v1/user/events/list") -> """{"items":[{"id":3,"planId":1,"name":"正常"}]}"""
                path.contains("eventId=2") -> """{"items":[{"id":9,"eventId":2,"mediaType":"photo","sizeBytes":"10","deletedAt":"d","purgeAt":"p"}]}"""
                else -> """{"items":[{"id":10,"eventId":3,"mediaType":"video","sizeBytes":"20","deletedAt":"d","purgeAt":"p"}]}"""
            }
        }
        val result=repository.load()
        assertEquals(setOf(9L,10L),result.media.map {it.media.id}.toSet())
        assertEquals("正常",result.eventNames[3])
        assertEquals("p",result.events.single().purgeAt)
        assertTrue(calls.any {it.contains("pageToken=a%2Bb")})
    }
    @Test fun sortsAllPagesAndParentGroupsByDeletionInstantNewestFirst() = runBlocking {
        val repository=TrashRepository { _,path,_ -> when {
            path.startsWith("v1/user/events/deletedList") && !path.contains("pageToken") ->
                """{"items":[{"id":2,"planId":1,"name":"older","deletedAt":"2026-10-14T12:00:00+08:00"}],"nextPageToken":"next"}"""
            path.startsWith("v1/user/events/deletedList") ->
                """{"items":[{"id":3,"planId":1,"name":"newer","deletedAt":"2026-10-14T05:00:00Z"},{"id":4,"planId":1,"name":"unknown","deletedAt":""}]}"""
            path.contains("eventId=2") ->
                """{"items":[{"id":9,"eventId":2,"deletedAt":"2026-10-14T12:00:00+08:00"}]}"""
            path.contains("eventId=3") ->
                """{"items":[{"id":10,"eventId":3,"deletedAt":"2026-10-14T05:00:00Z"},{"id":11,"eventId":3,"deletedAt":"2026-10-14T05:00:00Z"}]}"""
            else -> """{"items":[]}"""
        } }
        val snapshot=repository.load()
        assertEquals(listOf(3L,2L,4L),snapshot.events.map {it.event.id})
        assertEquals(listOf(11L,10L,9L),snapshot.media.map {it.media.id})
    }
    @Test fun failedChildListDoesNotBecomeEmptyTrash() = runBlocking {
        val repository=TrashRepository { _,path,_ -> when {
            path.contains("deletedList") -> """{"items":[]}"""
            path.contains("plans/list") -> """{"items":[{"id":1}]}"""
            else -> throw IllegalStateException("offline")
        } }
        assertEquals("offline",runCatching {repository.load()}.exceptionOrNull()?.message)
    }
    @Test fun repeatedPageTokenFailsInsteadOfSilentlyDroppingItems() = runBlocking {
        val repository=TrashRepository { _,_,_ -> """{"items":[],"nextPageToken":"same"}""" }
        assertTrue(runCatching {repository.load()}.exceptionOrNull() is IllegalStateException)
    }
    @Test fun permanentDeletionUsesCorrectEndpoint() = runBlocking {
        val calls=mutableListOf<String>()
        val repository=TrashRepository { method,path,body ->
            assertEquals("POST",method);assertEquals(9,JSONObject(body!!).getInt("id"));calls+=path;"{}"
        }
        repository.permanentlyDelete(false,9)
        assertEquals(listOf("v1/user/media/permanentlyDelete"),calls)
    }
}
