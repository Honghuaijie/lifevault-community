package org.lifevault.app.core.upload

import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

enum class UploadPhase { AUTHORIZING, CHECKING_SOURCE, CHECKING_PARTS, READING_PART, SENDING_PART, MERGING, CONFIRMING, SAVED, WAITING_RETRY, WAITING_NETWORK, FAILED, CANCELLED }
data class UploadObservation(val phase: UploadPhase, val bytes: Long = 0, val total: Long = 0,
    val bytesPerSecond: Long = 0, val updatedAt: Long = 0)

class UploadTelemetry(private val now: () -> Long = { System.nanoTime() / 1_000_000 },
    private val reportSink: (String) -> Unit = {}, initialReport: String = "") {
    private val state = MutableStateFlow<Map<String, UploadObservation>>(emptyMap())
    val observations: StateFlow<Map<String, UploadObservation>> = state.asStateFlow()
    private val labels = mutableMapOf<String, Int>()
    private val phaseStarts = mutableMapOf<String, Long>()
    private val lines = (initialReport.lineSequence().filter { it.isNotBlank() }.take(200).toList() + "--- process started ---").toMutableList()
    @Synchronized fun phase(taskId: String, phase: UploadPhase, part: Int? = null) {
        val time = now()
        val previous = state.value[taskId]
        val elapsed = phaseStarts[taskId]?.let { (time - it).coerceAtLeast(0) } ?: 0
        val label = labels.getOrPut(taskId) { labels.size + 1 }
        // Deliberately exclude task IDs, filenames, URLs, account IDs and exception messages.
        lines += "task=$label phase=$phase part=${part ?: 0} previous=${previous?.phase ?: "NONE"} elapsedMs=$elapsed bytes=${previous?.bytes ?: 0} total=${previous?.total ?: 0}"
        while (lines.size > 200) lines.removeAt(0)
        phaseStarts[taskId] = time
        state.value = state.value + (taskId to (previous ?: UploadObservation(phase)).copy(phase = phase, bytesPerSecond = 0, updatedAt = time))
        try { reportSink(report()) } catch (_: Exception) { /* Diagnostics must not block an upload. */ }
    }
    @Synchronized fun progress(taskId: String, bytes: Long, total: Long) {
        val time = now()
        val previous = state.value[taskId] ?: UploadObservation(UploadPhase.SENDING_PART, updatedAt = time)
        val safeTotal = total.coerceAtLeast(0)
        val safeBytes = bytes.coerceIn(0, safeTotal)
        val elapsed = (time - previous.updatedAt).coerceAtLeast(0)
        if (previous.total > 0 && elapsed < 250 && safeBytes > previous.bytes && safeBytes != safeTotal) return
        val speed = if (elapsed > 0 && safeBytes >= previous.bytes) ((safeBytes - previous.bytes).toDouble() * 1000 / elapsed).toLong() else 0
        state.value = state.value + (taskId to previous.copy(bytes = safeBytes, total = safeTotal, bytesPerSecond = speed, updatedAt = time))
    }
    @Synchronized fun report(): String = buildString {
        append(lines.joinToString("\n"))
        val time = now()
        state.value.filterValues { it.phase !in setOf(UploadPhase.SAVED, UploadPhase.FAILED, UploadPhase.CANCELLED) }
            .entries.take(200).forEach { (id, observation) ->
                append("\ntask=${labels[id]} currentPhase=${observation.phase} durationMs=${(time - (phaseStarts[id] ?: time)).coerceAtLeast(0)}")
            }
    }
    @Synchronized fun failure(taskId: String, error: Exception) {
        val causes = generateSequence<Throwable>(error) { it.cause }.take(8).toList()
        val api = causes.filterIsInstance<org.lifevault.app.core.network.ApiFailure>().firstOrNull()
        val cos = causes.filterIsInstance<com.tencent.cos.xml.exception.CosXmlServiceException>().firstOrNull()
        val transport = when {
            causes.any { it is java.net.SocketTimeoutException } -> "TIMEOUT"
            causes.any { it is java.net.UnknownHostException } -> "DNS"
            causes.any { it is java.net.ConnectException } -> "CONNECTION"
            causes.any { it is javax.net.ssl.SSLException } -> "TLS"
            else -> "OTHER"
        }
        val category = when {
            api != null -> "API_${api.kind.name} http=${api.httpStatus ?: 0} code=${api.code ?: 0} transport=$transport"
            cos != null -> "COS_" + when (cos.errorCode) {
                "AccessDenied" -> "ACCESS_DENIED"
                "RequestTimeTooSkewed" -> "CLOCK_SKEW"
                "SignatureDoesNotMatch" -> "SIGNATURE_MISMATCH"
                "ExpiredToken", "InvalidToken" -> "TOKEN"
                "NoSuchUpload" -> "NO_SUCH_UPLOAD"
                else -> "SERVICE"
            }
            transport != "OTHER" -> transport
            causes.any { it is SecurityException } -> "PERMISSION"
            error is java.io.IOException -> "IO"
            error is IllegalArgumentException -> "INVALID_STATE"
            else -> "OTHER"
        }
        val label = labels.getOrPut(taskId) { labels.size + 1 }
        lines += "task=$label failure=$category"
        while (lines.size > 200) lines.removeAt(0)
        try { reportSink(report()) } catch (_: Exception) { /* Diagnostics must not block an upload. */ }
    }
}
