package org.lifevault.app.feature.settings

import kotlinx.coroutines.*
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.lifevault.app.core.network.MemorySessionPersistence
import org.lifevault.app.core.network.SessionCoordinator
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test

class AccountActionsTest {
    private fun ok(data: String = "{}") = MockResponse().setBody("""{"code":0,"message":"ok","data":$data}""")
    @Test fun passwordChangePausesFirstAndClearsSessionOnlyOnSuccess() = runBlocking {
        MockWebServer().use { server ->
            server.start(java.net.InetAddress.getByName("127.0.0.1"),0)
            val persistence=MemorySessionPersistence()
            val session=SessionCoordinator(server.url("/").newBuilder().host("127.0.0.1").build(),persistence)
            server.enqueue(ok("""{"account":{"id":1,"username":"alice"}}"""))
            session.login("alice","old");server.takeRequest()
            var paused=false
            val actions=AccountActions(session) { id -> assertEquals(1L,id);paused=true }
            server.enqueue(MockResponse().setResponseCode(500).setBody("""{"code":500,"message":"failed"}"""))
            assertTrue(runCatching {actions.changePassword("old","new-password")}.isFailure)
            assertTrue(paused);assertNotNull(persistence.read())
            assertEquals("/v1/user/account/changePassword",server.takeRequest().path)
            server.enqueue(ok())
            actions.changePassword("old","new-password")
            val request=server.takeRequest()
            val body=JSONObject(request.body.readUtf8())
            assertEquals("old",body.getString("currentPassword"))
            assertEquals("new-password",body.getString("newPassword"))
            assertNull(persistence.read());assertNull(session.session.value.account)
            assertEquals(3,server.requestCount)
        }
    }
    @Test fun wrongPasswordIsReportedWithoutClaimingUploadsRemainPaused() = runBlocking {
        MockWebServer().use { server ->
            server.start(java.net.InetAddress.getByName("127.0.0.1"),0)
            val session=SessionCoordinator(server.url("/"),MemorySessionPersistence())
            server.enqueue(ok("""{"account":{"id":1,"username":"alice"}}"""))
            session.login("alice","old")
            server.enqueue(MockResponse().setResponseCode(403).setBody("""{"code":40302,"message":"当前密码错误"}"""))
            var paused = false
            var resumed = false
            val actions = AccountActions(session, resume = { id, generation ->
                assertTrue(paused)
                assertEquals(1L, id)
                assertEquals(session.session.value.generation, generation)
                resumed = true
            }) { paused = true }
            val failure=runCatching {actions.changePassword("wrong","new-password")}.exceptionOrNull()
            assertTrue(resumed)
            assertTrue(failure is org.lifevault.app.core.network.ApiFailure)
            assertEquals("当前密码错误",failure?.message)
            assertNotNull(session.session.value.account)
        }
    }
    @Test fun doesNotResumePreviouslyHeldUploadsOrUncertainPasswordChanges() = runBlocking {
        for ((previouslyHeld, code) in listOf(true to 40302, false to 500)) {
            MockWebServer().use { server ->
                server.start(java.net.InetAddress.getByName("127.0.0.1"),0)
                val session=SessionCoordinator(server.url("/"),MemorySessionPersistence())
                server.enqueue(ok("""{"account":{"id":1,"username":"alice"}}"""))
                session.login("alice","old")
                server.enqueue(MockResponse().setResponseCode(if(code == 40302) 403 else 500)
                    .setBody("""{"code":$code,"message":"rejected"}"""))
                var resumed = false
                val actions = AccountActions(session, isHeld = { previouslyHeld }, resume = { _, _ -> resumed = true }) {}
                val failure=runCatching {actions.changePassword("wrong","new-password")}.exceptionOrNull()
                assertTrue(failure is AccountActionFailure)
                assertTrue((failure as AccountActionFailure).uploadsPaused)
                assertFalse(resumed)
                assertNotNull(session.session.value.account)
            }
        }
    }
    @Test fun failedResumeStillReportsPausedAndRetainsPasswordError() = runBlocking {
        MockWebServer().use { server ->
            server.start(java.net.InetAddress.getByName("127.0.0.1"),0)
            val session=SessionCoordinator(server.url("/"),MemorySessionPersistence())
            server.enqueue(ok("""{"account":{"id":1,"username":"alice"}}"""))
            session.login("alice","old")
            server.enqueue(MockResponse().setResponseCode(403).setBody("""{"code":40302,"message":"当前密码错误"}"""))
            val actions=AccountActions(session, resume={_,_->error("resume failed")}) {}
            val failure=runCatching {actions.changePassword("wrong","new-password")}.exceptionOrNull() as AccountActionFailure
            assertTrue(failure.uploadsPaused)
            assertEquals("当前密码错误",failure.message)
        }
    }
    @Test fun pauseFailureNeverSendsLogoutOrClearsCredentials() = runBlocking {
        MockWebServer().use { server ->
            server.start(java.net.InetAddress.getByName("127.0.0.1"),0)
            val persistence=MemorySessionPersistence()
            val session=SessionCoordinator(server.url("/").newBuilder().host("127.0.0.1").build(),persistence)
            server.enqueue(ok("""{"account":{"id":1,"username":"alice"}}"""))
            session.login("alice","old")
            val actions=AccountActions(session) { throw IllegalStateException("pause failed") }
            val failure=runCatching {actions.logout(false)}.exceptionOrNull() as AccountActionFailure
            assertFalse(failure.uploadsPaused)
            assertNotNull(persistence.read());assertEquals(1,server.requestCount)
        }
    }
    @Test fun recreatedAccountPageCannotStartAnotherOperationWhilePauseIsInFlight() = runBlocking {
        MockWebServer().use { server ->
            server.start(java.net.InetAddress.getByName("127.0.0.1"),0)
            val session=SessionCoordinator(server.url("/").newBuilder().host("127.0.0.1").build(),MemorySessionPersistence())
            server.enqueue(ok("""{"account":{"id":1,"username":"alice"}}"""))
            session.login("alice","old")
            val entered=CompletableDeferred<Unit>();val release=CompletableDeferred<Unit>()
            server.enqueue(MockResponse().setResponseCode(500).setBody("""{"code":500,"message":"failed"}"""))
            val first=async {runCatching {AccountActions(session) { entered.complete(Unit);release.await() }.logout(false)}}
            entered.await()
            var duplicatePaused=false
            try {
                val failure=runCatching {AccountActions(session) {duplicatePaused=true;error("duplicate")}.logout(true)}
                assertTrue(failure.isFailure)
                assertFalse(duplicatePaused)
            } finally {release.complete(Unit);first.await()}
        }
    }

}
