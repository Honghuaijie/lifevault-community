package org.lifevault.app.core.upload

import kotlinx.coroutines.runBlocking
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.lifevault.app.core.database.UploadTaskEntity
import org.lifevault.app.core.network.*
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test

class ServerUploadApiTest {
    @Test fun `picker png with jpg display name uses consistent name for prepare and resume`() = runBlocking {
        val server = MockWebServer()
        server.start(java.net.InetAddress.getByName("127.0.0.1"), 0)
        try {
            val session = SessionCoordinator(server.url("/"), MemorySessionPersistence())
            server.enqueue(MockResponse().setBody("""{"code":0,"message":"ok","data":{"account":{"id":1,"username":"test"}}}"""))
            session.login("test", "password")
            server.takeRequest()
            val api = ServerUploadApi(ApiClient(session))
            val task = UploadTaskEntity("task", 1, 2, originalName="picker.jpg", mimeType="image/png", sizeBytes=146190,
                fingerprint="a".repeat(64), state="queued")
            for (sessionId in listOf(null, "session")) {
                server.enqueue(MockResponse().setBody("""{"code":0,"message":"ok","data":{"duplicate":{"mediaId":9}}}"""))
                api.prepare(task.copy(uploadSessionId=sessionId))
                val body = JSONObject(server.takeRequest().body.readUtf8())
                assertEquals("picker.png", body.getString("originalName"))
                assertEquals("image/png", body.getString("mimeType"))
                assertEquals("a".repeat(64), body.getString("fingerprint"))
                assertEquals(146190L, body.getLong("sizeBytes"))
            }
        } finally { server.shutdown() }
    }
}
