package org.lifevault.app.core.network

import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import okhttp3.Call
import okhttp3.Callback
import okhttp3.Cookie
import okhttp3.Headers
import okhttp3.HttpUrl
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import org.lifevault.app.core.model.Account
import org.json.JSONObject
import java.io.IOException
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException

data class SessionState(val account: Account? = null, val generation: Long = 0)
data class StoredSession(val account: Account, val cookies: List<String>)
interface SessionPersistence {
    fun read(): StoredSession?
    fun write(value: StoredSession?)
}

class SessionCoordinator(private val baseUrl: HttpUrl, private val persistence: SessionPersistence) {
    val accountOperation = AccountOperation()
    private val guard = Any()
    private val refreshMutex = Mutex()
    private val restored = persistence.read()
    private val state = MutableStateFlow(SessionState(restored?.account))
    val session: StateFlow<SessionState> = state.asStateFlow()
    private var cookies = restored?.cookies.orEmpty().mapNotNull { Cookie.parse(baseUrl, it) }
    private var revision = 0L

    init {
        require(baseUrl.isHttps || baseUrl.host == "localhost" || baseUrl.host == "127.0.0.1")
        require(baseUrl.encodedPath.endsWith("/"))
    }

    private data class Snapshot(val state: SessionState, val cookies: List<Cookie>, val revision: Long)
    private data class Reply(val status: Int, val body: String, val headers: Headers)
    private fun snapshot() = synchronized(guard) { Snapshot(state.value, cookies.toList(), revision) }

    suspend fun login(username: String, password: String): Account {
        clearLocalSession()
        val before = snapshot()
        val body = JSONObject().put("username", username).put("password", password).toString()
        val reply = exchange(before, "POST", "v1/public/auth/login", body)
        val payload = JSONObject(ApiDtos.data(reply.status, reply.body)).getJSONObject("account")
        val account = Account(payload.getLong("id"), payload.getString("username"))
        require(account.id > 0)
        synchronized(guard) {
            checkGeneration(before)
            acceptCookies(reply)
            persistence.write(StoredSession(account, cookies.map { it.toString() }))
            state.value = state.value.copy(account = account)
        }
        return account
    }

    suspend fun refresh(): Boolean = refresh(snapshot())

    private suspend fun refresh(before: Snapshot): Boolean = refreshMutex.withLock {
        val current = snapshot()
        checkGeneration(before)
        if (current.state.account == null) return@withLock false
        if (current.revision != before.revision) return@withLock true
        val reply = exchange(current, "POST", "v1/public/auth/refresh", "{}")
        synchronized(guard) {
            checkGeneration(before)
            if (reply.status == 401) {
                clearLocalSession()
                return@withLock false
            }
            ApiDtos.data(reply.status, reply.body)
            acceptCookies(reply)
            persistence.write(StoredSession(requireNotNull(state.value.account), cookies.map { it.toString() }))
            revision++
        }
        true
    }

    suspend fun request(method: String, path: String, body: String? = null): String {
        val before = snapshot()
        if (before.state.account == null) throw ApiFailure(kind = FailureKind.AUTHENTICATION, message = "请先登录")
        var reply = exchange(before, method, path, body)
        if (reply.status == 401 && refresh(before)) {
            val after = snapshot()
            checkGeneration(before)
            reply = exchange(after, method, path, body)
        }
        synchronized(guard) {
            checkGeneration(before)
            return ApiDtos.data(reply.status, reply.body)
        }
    }

    suspend fun logout(all: Boolean = false) {
        val before = snapshot()
        if (before.state.account == null) return
        request("POST", if (all) "v1/user/auth/logoutAll" else "v1/user/auth/logout", "{}")
        synchronized(guard) {
            // 服务端确认成功后才清凭证，旧请求不能清除新登录的会话。
            checkGeneration(before)
            clearLocalSession()
        }
    }

    suspend fun changePassword(current: String, replacement: String) {
        val before = snapshot()
        request("POST", "v1/user/account/changePassword", JSONObject()
            .put("currentPassword", current).put("newPassword", replacement).toString())
        synchronized(guard) {
            checkGeneration(before)
            // 后端修改密码已撤销所有会话，无需再请求 logoutAll。
            clearLocalSession()
        }
    }

    fun clearLocalSession() = synchronized(guard) {
        persistence.write(null)
        cookies = emptyList()
        revision = 0
        state.value = SessionState(generation = state.value.generation + 1)
    }

    private fun checkGeneration(before: Snapshot) {
        if (before.state.generation != state.value.generation) {
            throw ApiFailure(kind = FailureKind.SESSION_CHANGED, message = "登录账号已变化，请重试")
        }
    }

    private fun acceptCookies(reply: Reply) {
        val incoming = Cookie.parseAll(baseUrl, reply.headers)
            .filter { it.name in setOf("lv_access", "lv_refresh") && it.matches(baseUrl) }
        cookies = (cookies.filter { old -> incoming.none { it.name == old.name } } + incoming)
            .filter { it.expiresAt > System.currentTimeMillis() }
    }

    private suspend fun exchange(before: Snapshot, method: String, path: String, body: String?): Reply {
        require(path.startsWith("v1/") && !path.contains('\\')) { "Only relative API paths are allowed" }
        val url = requireNotNull(baseUrl.resolve(path))
        require(url.host == baseUrl.host && url.port == baseUrl.port &&
            url.scheme == baseUrl.scheme && url.encodedPath.startsWith(baseUrl.encodedPath))
        val request = Request.Builder().url(url).header("Accept", "application/json")
        val header = before.cookies.filter { it.matches(url) && it.expiresAt > System.currentTimeMillis() }
            .joinToString("; ") { "${it.name}=${it.value}" }
        if (header.isNotEmpty()) request.header("Cookie", header)
        request.method(method, body?.toRequestBody("application/json; charset=utf-8".toMediaType()))
        return suspendCancellableCoroutine { continuation ->
            val call = NetworkClients.api.newCall(request.build())
            continuation.invokeOnCancellation { call.cancel() }
            call.enqueue(object : Callback {
                override fun onFailure(call: Call, e: IOException) {
                    continuation.resumeWithException(ApiFailure(kind = FailureKind.NETWORK,
                        message = "网络请求失败，请稍后重试", cause = e))
                }
                override fun onResponse(call: Call, response: Response) {
                    try {
                        response.use { continuation.resume(Reply(it.code, it.body?.string().orEmpty(), it.headers)) }
                    } catch (e: IOException) {
                        continuation.resumeWithException(ApiFailure(kind = FailureKind.NETWORK,
                            message = "网络响应读取失败，请稍后重试", cause = e))
                    }
                }
            })
        }
    }
}
