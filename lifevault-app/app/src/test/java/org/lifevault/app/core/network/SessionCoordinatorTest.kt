package org.lifevault.app.core.network

import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.runBlocking
import okhttp3.mockwebserver.Dispatcher
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import okhttp3.mockwebserver.RecordedRequest
import org.junit.After
import org.junit.Before
import org.junit.Assert.*
import org.junit.Test

class SessionCoordinatorTest {
    private val server = MockWebServer()
    private val store = MemorySessionPersistence()
    private val session by lazy { SessionCoordinator(server.url("/api/lifevault/").newBuilder().host("127.0.0.1").build(), store) }
    @Before fun start() { server.start(java.net.InetAddress.getByName("127.0.0.1"), 0) }
    private fun ok(data: String = "{}") = MockResponse().setBody("""{"code":0,"message":"ok","data":$data}""")
    private fun loginResponse() = ok("""{"account":{"id":1,"username":"alice"}}""")
        .addHeader("Set-Cookie", "lv_access=old; Path=/; HttpOnly")
        .addHeader("Set-Cookie", "lv_refresh=refresh; Path=/; HttpOnly")
    private fun unauthorized() = MockResponse().setResponseCode(401)
        .setBody("""{"code":40103,"message":"expired"}""")

    @After fun close() { server.shutdown() }

    @Test fun concurrent401_refreshesOnce() = runBlocking {
        val arrivals = CountDownLatch(10)
        val refreshes = AtomicInteger()
        server.dispatcher = object : Dispatcher() {
            override fun dispatch(request: RecordedRequest): MockResponse = when {
                request.path!!.endsWith("/login") -> loginResponse()
                request.path!!.endsWith("/refresh") -> {
                    refreshes.incrementAndGet()
                    ok().addHeader("Set-Cookie", "lv_access=new; Path=/; HttpOnly")
                }
                request.getHeader("Cookie")?.contains("lv_access=new") == true -> ok("""{"value":1}""")
                else -> { arrivals.countDown(); check(arrivals.await(10, TimeUnit.SECONDS)); unauthorized() }
            }
        }
        session.login("alice", "test")
        (1..10).map { async(Dispatchers.IO) { session.request("GET", "v1/user/test") } }.awaitAll()
        assertEquals(1, refreshes.get())
    }

    @Test fun refreshNetworkError_retainsSession() = runBlocking {
        server.enqueue(loginResponse())
        session.login("alice", "test")
        server.shutdown()
        val error = runCatching { session.refresh() }.exceptionOrNull() as ApiFailure
        assertEquals(FailureKind.NETWORK, error.kind)
        assertEquals(1L, session.session.value.account?.id)
        assertNotNull(store.read())
    }

    @Test fun oldGeneration_dropsLateCookies() = runBlocking {
        val started = CountDownLatch(1)
        val release = CountDownLatch(1)
        server.dispatcher = object : Dispatcher() {
            override fun dispatch(request: RecordedRequest): MockResponse {
                started.countDown()
                check(release.await(10, TimeUnit.SECONDS))
                return loginResponse()
            }
        }
        val login = async(Dispatchers.IO) { runCatching { session.login("alice", "test") } }
        assertTrue(started.await(10, TimeUnit.SECONDS))
        session.clearLocalSession()
        release.countDown()
        assertEquals(FailureKind.SESSION_CHANGED, (login.await().exceptionOrNull() as ApiFailure).kind)
        assertNull(session.session.value.account)
        assertNull(store.read())
    }

    @Test fun cosClient_neverReceivesApiCookies() = runBlocking {
        server.enqueue(loginResponse())
        session.login("alice", "test")
        server.takeRequest()
        server.enqueue(MockResponse().setBody("file"))
        NetworkClients.media.newCall(okhttp3.Request.Builder().url(server.url("/cos")).build()).execute().close()
        assertNull(server.takeRequest().getHeader("Cookie"))
    }

    @Test fun refreshRejected_clearsSession() = runBlocking {
        server.enqueue(loginResponse())
        session.login("alice", "test")
        server.enqueue(unauthorized())
        assertFalse(session.refresh())
        assertNull(session.session.value.account)
        assertNull(store.read())
    }

    @Test fun basePathIsPreservedAndExternalUrlRejected() = runBlocking {
        server.enqueue(loginResponse())
        session.login("alice", "test")
        assertEquals("/api/lifevault/v1/public/auth/login", server.takeRequest().path)
        assertTrue(runCatching { session.request("GET", "https://example.com/") }.isFailure)
    }

    @Test fun logoutAllRefreshesExpiredAccessWithoutRestoringLocalSession() = runBlocking {
        server.enqueue(loginResponse())
        session.login("alice", "test")
        server.takeRequest()
        server.enqueue(unauthorized())
        server.enqueue(ok().addHeader("Set-Cookie", "lv_access=new; Path=/; HttpOnly"))
        server.enqueue(ok())
        session.logout(all = true)
        assertEquals("/api/lifevault/v1/user/auth/logoutAll", server.takeRequest().path)
        assertEquals("/api/lifevault/v1/public/auth/refresh", server.takeRequest().path)
        assertTrue(server.takeRequest().getHeader("Cookie")!!.contains("lv_access=new"))
        assertNull(store.read())
        assertNull(session.session.value.account)
    }

    @Test fun restoredSessionSendsSavedCookies() = runBlocking {
        server.enqueue(loginResponse())
        session.login("alice", "test")
        server.takeRequest()
        val restored = SessionCoordinator(server.url("/api/lifevault/").newBuilder().host("127.0.0.1").build(), store)
        server.enqueue(ok())
        restored.request("GET", "v1/user/account/get")
        assertTrue(server.takeRequest().getHeader("Cookie")!!.contains("lv_refresh=refresh"))
        assertEquals(1L, restored.session.value.account?.id)
    }
    @Test fun failedLogoutRetainsCredentialsForRetry() = runBlocking {
        server.enqueue(loginResponse())
        session.login("alice", "test")
        server.enqueue(MockResponse().setResponseCode(500).setBody("""{"code":50000,"message":"failed"}"""))
        assertTrue(runCatching { session.logout() }.isFailure)
        assertEquals(1L, session.session.value.account?.id)
        assertNotNull(store.read())
    }

    @Test fun lateLogoutCannotClearAnotherLogin() = runBlocking {
        val started = CountDownLatch(1)
        val release = CountDownLatch(1)
        server.dispatcher = object : Dispatcher() {
            override fun dispatch(request: RecordedRequest): MockResponse {
                if (request.path!!.endsWith("/logout")) {
                    started.countDown()
                    check(release.await(10, TimeUnit.SECONDS))
                    return ok()
                }
                return loginResponse()
            }
        }
        session.login("alice", "test")
        val logout = async(Dispatchers.IO) { runCatching { session.logout() } }
        assertTrue(started.await(10, TimeUnit.SECONDS))
        session.login("alice", "test")
        release.countDown()
        assertEquals(FailureKind.SESSION_CHANGED, (logout.await().exceptionOrNull() as? ApiFailure)?.kind)
        assertNotNull(store.read())
    }

}
