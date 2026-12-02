package org.lifevault.app.core.upload

import org.lifevault.app.core.database.UploadTaskEntity

/** Snapshot-local labels allow comparison without exporting database or media identities. */
fun uploadTaskDiagnostics(tasks: List<UploadTaskEntity>, now: Long): String {
    val events = tasks.map { it.eventId }.distinct().withIndex().associate { it.value to it.index + 1 }
    val media = tasks.mapNotNull { it.mediaId }.distinct().withIndex().associate { it.value to it.index + 1 }
    val saved = tasks.filter { it.state == "saved" }
    return buildString {
        appendLine("savedTasks=${saved.size} distinctSavedMedia=${saved.mapNotNull { it.mediaId }.distinct().size}")
        appendLine("Snapshot labels are local to this section; no database IDs are exported.")
        tasks.forEachIndexed { index, task ->
            appendLine("task=${index + 1} state=${task.state} event=${events[task.eventId]} media=${task.mediaId?.let { media[it] } ?: 0}" +
                " retryCount=${task.retryCount} retryInMs=${(task.nextAttemptAt - now).coerceAtLeast(0)}" +
                " ageMs=${(now - task.createdAt).coerceAtLeast(0)} sourceRetained=${task.sourceUri != null || task.privatePath != null}" +
                " hasSession=${task.uploadSessionId != null} hasMultipart=${task.multipartId != null}" +
                " confirmedBytes=${task.confirmedBytes} sizeBytes=${task.sizeBytes}")
        }
    }
}
