package org.lifevault.app.feature.settings

import org.json.JSONObject

data class AccountDetails(val id: Long, val username: String, val createdAt: String)
class AccountRepository(private val request: suspend (String,String,String?) -> String) {
    suspend fun get(): AccountDetails {
        val value = JSONObject(request("GET", "v1/user/account/get", null)).getJSONObject("account")
        return AccountDetails(value.getLong("id"), value.getString("username"), value.optString("createdAt"))
    }
}
fun passwordError(current: String, new: String, confirmation: String): String? = when {
    current.isEmpty() -> "请输入当前密码"
    new.codePointCount(0, new.length) < 8 -> "新密码至少需要 8 个字符"
    new != confirmation -> "两次输入的新密码不一致"
    else -> null
}
