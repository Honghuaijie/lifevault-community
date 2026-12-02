package org.lifevault.app.core.upload

enum class UploadState {
    PREPARING, QUEUED, UPLOADING, CONFIRMING, SAVED, WAITING_NETWORK, WAITING_RETRY,
    PAUSED_AUTH, SOURCE_UNAVAILABLE, FAILED, EVENT_UNAVAILABLE;
    val stored get() = name.lowercase(java.util.Locale.ROOT)
    fun canTransitionTo(next: UploadState): Boolean {
        if (this == SAVED || this == next) return false
        if (next in setOf(PAUSED_AUTH, SOURCE_UNAVAILABLE, FAILED, EVENT_UNAVAILABLE)) return true
        return when (this) {
            PREPARING -> next == QUEUED
            QUEUED -> next in setOf(UPLOADING, WAITING_NETWORK)
            UPLOADING -> next in setOf(CONFIRMING, WAITING_NETWORK, WAITING_RETRY)
            CONFIRMING -> next in setOf(SAVED, WAITING_NETWORK, WAITING_RETRY)
            WAITING_NETWORK, WAITING_RETRY, PAUSED_AUTH, SOURCE_UNAVAILABLE, FAILED, EVENT_UNAVAILABLE -> next == PREPARING
            SAVED -> false
        }
    }
}
