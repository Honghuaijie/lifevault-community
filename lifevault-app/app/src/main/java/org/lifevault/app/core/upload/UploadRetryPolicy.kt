package org.lifevault.app.core.upload

object UploadRetryPolicy {
    fun delayMillis(attempt: Int, jitter: Double): Long {
        require(attempt >= 0 && jitter in 0.0..1.0)
        val base = longArrayOf(5_000, 15_000, 45_000, 120_000, 300_000)[attempt.coerceAtMost(4)]
        return (base * (1 + jitter * 0.2)).toLong()
    }
}
