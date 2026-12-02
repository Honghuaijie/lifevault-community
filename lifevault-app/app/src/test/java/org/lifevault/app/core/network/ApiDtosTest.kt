package org.lifevault.app.core.network

import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Test

class ApiDtosTest {
    @Test fun protobufLongStringPreservesLargeVideoSize() {
        val media = ApiDtos.media("""{"id":7,"eventId":9,"sizeBytes":"5368709123","mediaType":"video"}""")
        assertEquals(5368709123L, media.sizeBytes)
        assertEquals(9L, media.eventId)
        assertEquals("", media.originalName)
    }

    @Test fun serverErrorPreservesCodeAndMessage() {
        val error = assertThrows(ApiFailure::class.java) {
            ApiDtos.data(409, """{"code":40902,"message":"计划下仍有事件，无法删除"}""")
        }
        assertEquals(40902, error.code)
        assertEquals(409, error.httpStatus)
        assertEquals("计划下仍有事件，无法删除", error.message)
    }

    @Test fun invalidEnvelopeIsNotSuccess() {
        listOf("{}", "[]", "<html>error</html>", """{"code":0,"message":"ok"}""").forEach {
            assertThrows(ApiFailure::class.java) { ApiDtos.data(200, it) }
        }
    }

    @Test fun numericLongAlsoWorks() {
        assertEquals(5368709123L, ApiDtos.media("""{"sizeBytes":5368709123}""").sizeBytes)
    }
}
