package org.lifevault.app.core.upload

import org.lifevault.app.core.database.UploadTaskEntity
import org.junit.Assert.*
import org.junit.Test

class UploadDiagnosticsTest {
    @Test fun `saved tasks expose distinct media and event groups without actual ids`() {
        val tasks = listOf(
            UploadTaskEntity("one", 987, 654, state="saved", mediaId=7654321),
            UploadTaskEntity("two", 987, 654, state="saved", mediaId=7654321),
            UploadTaskEntity("three", 987, 655, state="saved", mediaId=7654322))
        val report = uploadTaskDiagnostics(tasks, 1000)
        assertTrue(report.contains("savedTasks=3 distinctSavedMedia=2"))
        assertTrue(report.contains("task=1 state=saved event=1 media=1"))
        assertTrue(report.contains("task=2 state=saved event=1 media=1"))
        assertTrue(report.contains("task=3 state=saved event=2 media=2"))
        listOf("987", "654", "655", "7654321", "7654322").forEach { assertFalse(report.contains(it)) }
    }
    @Test fun `snapshot reports queue and cleanup without source or identity`() {
        val tasks = listOf(
            UploadTaskEntity("private-id", 987, 654, originalName="secret.jpg", state="queued", sourceUri="content://private", nextAttemptAt=5000),
            UploadTaskEntity("other", 987, 654, state="saved", privatePath="/private/file"))
        val report = uploadTaskDiagnostics(tasks, 1000)
        assertTrue(report.contains("task=1 state=queued"))
        assertTrue(report.contains("retryInMs=4000"))
        assertTrue(report.contains("state=saved"))
        assertTrue(report.contains("sourceRetained=true"))
        listOf("private-id", "987", "654", "secret.jpg", "content://", "/private/file").forEach { assertFalse(report.contains(it)) }
    }
}
