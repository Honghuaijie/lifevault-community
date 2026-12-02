package org.lifevault.app.core.network

class ApiClient(private val coordinator: SessionCoordinator) {
    suspend fun request(method: String, path: String, body: String? = null): String =
        coordinator.request(method, path.removePrefix("/"), body)
}
