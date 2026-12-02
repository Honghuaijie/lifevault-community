package org.lifevault.app.core.network

class MemorySessionPersistence : SessionPersistence {
    private var value: StoredSession? = null
    override fun read() = value
    override fun write(value: StoredSession?) { this.value = value }
}
