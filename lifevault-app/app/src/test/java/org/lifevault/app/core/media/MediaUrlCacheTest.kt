package org.lifevault.app.core.media

import kotlinx.coroutines.*
import org.junit.Assert.*
import org.junit.Test

class MediaUrlCacheTest {
    private val key=MediaUrlKey(1,2,"thumbnail","v1")
    @Test fun keysIsolateAccountUsageAndResourceVersionAndExpireEarly()=runBlocking {
        var time=0L;var requests=0;val cache=MediaUrlCache {time}
        suspend fun get(k:MediaUrlKey)=cache.get(k) {requests++;SignedMediaUrl("https://example.test/$requests",time+60_000)}
        assertEquals(get(key),get(key));assertEquals(1,requests)
        get(key.copy(accountId=2));get(key.copy(usage="original"));get(key.copy(version="v2"));assertEquals(4,requests)
        time=31_000;get(key);assertEquals(5,requests)
        cache.invalidate(key);get(key);assertEquals(6,requests)
    }
    @Test fun simultaneousRequestsShareOneSignature()=runBlocking {
        val gate=CompletableDeferred<Unit>();var requests=0;val cache=MediaUrlCache {0L}
        val results=(1..3).map {async {cache.get(key) {requests++;gate.await();SignedMediaUrl("https://example.test/a",60_000)}}}
        yield();gate.complete(Unit);results.awaitAll();assertEquals(1,requests)
    }
    @Test fun logoutRejectsInflightAndLaterResults()=runBlocking {
        val gate=CompletableDeferred<Unit>();val cache=MediaUrlCache {0L}
        val result=async {runCatching {cache.get(key) {gate.await();SignedMediaUrl("https://example.test/a",60_000)}}}
        yield();cache.close();gate.complete(Unit);assertTrue(result.await().isFailure)
        assertTrue(runCatching {cache.get(key) {error("must not request")}}.isFailure)
    }
    @Test fun failedLoadOnlyRenewsOncePerAttempt() {
        val budget=MediaRetryBudget();assertTrue(budget.renew());repeat(5) {assertFalse(budget.renew())}
    }
}
