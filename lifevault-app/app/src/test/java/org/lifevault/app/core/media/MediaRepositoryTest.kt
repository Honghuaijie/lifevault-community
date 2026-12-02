package org.lifevault.app.core.media

import kotlinx.coroutines.runBlocking
import org.lifevault.app.core.model.Media
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test

class MediaRepositoryTest {
    private val media=Media(2,7,"video","ready","a.mp4",50,"now",updatedAt="v2")
    @Test fun listPreservesLargeSizesAndEscapesCursor()=runBlocking {
        var path=""
        val repo=MediaRepository(1,{_,p,_->path=p;"""{"items":[{"id":2,"eventId":7,"mediaType":"video","sizeBytes":"5368709121","updatedAt":"v2"}],"total":3,"nextPageToken":"next"}"""})
        val page=repo.list(7,"a+b/=")
        assertTrue(path.contains("eventId=7"));assertTrue(path.contains("a%2Bb%2F%3D"))
        assertEquals(5368709121L,page.items.single().sizeBytes);assertEquals("next",page.nextPageToken)
    }
    @Test fun originalUrlIsSignedAndInsecureUrlsAreRejected()=runBlocking {
        var usage="";var secure=true
        val repo=MediaRepository(1,{_,_,body->usage=JSONObject(body!!).getString("usage");"""{"url":"${if(secure) "https" else "http"}://example.test/media","expiredAt":"2099-01-01T00:00:00Z"}"""})
        assertTrue(repo.url(media,"original").url.startsWith("https://"));assertEquals("original",usage)
        secure=false;assertTrue(runCatching {repo.url(media,"cover")}.isFailure)
    }
    @Test fun deleteReportsOnlyAcknowledgedIds()=runBlocking {
        var path="";var ids=emptySet<Long>()
        val repo=MediaRepository(1,{_,p,body->path=p;val array=JSONObject(body!!).getJSONArray("ids");ids=(0 until array.length()).map {array.getLong(it)}.toSet();"""{"items":[{"id":2}],"total":1}"""})
        assertEquals(setOf(2L),repo.delete(setOf(2,3)))
        assertEquals(setOf(2L,3L),ids);assertEquals("v1/user/media/batchDelete",path)
    }
}
