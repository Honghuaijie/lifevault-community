package org.lifevault.app.core.background

import org.junit.Assert.*
import org.junit.Test

class UploadSchedulerTest {
    @Test fun `reopening bypasses stale retry chain but preserves a live transfer`() {
        assertEquals(QueueAction.RESTART, UploadSchedulePolicy.action(ScheduleReason.APP_VISIBLE, false))
        assertEquals(QueueAction.KEEP_RUNNING, UploadSchedulePolicy.action(ScheduleReason.APP_VISIBLE, true))
        assertEquals(QueueAction.APPEND, UploadSchedulePolicy.action(ScheduleReason.USER_UPLOAD, true))
    }
    @Test fun `Android 13 uses foreground worker and 14 uses user initiated job`() {
        assertEquals(UploadExecutor.FOREGROUND_WORKER, UploadSchedulePolicy.forAccount(33, 1).executor)
        assertEquals(UploadExecutor.USER_INITIATED_JOB, UploadSchedulePolicy.forAccount(34, 1).executor)
        assertEquals(UploadExecutor.USER_INITIATED_JOB, UploadSchedulePolicy.forAccount(35, 1).executor)
    }
    @Test fun `account name is stable unique and both networks are permitted`() {
        val first = UploadSchedulePolicy.forAccount(33, 1)
        assertEquals(first.uniqueName, UploadSchedulePolicy.forAccount(34, 1).uniqueName)
        assertNotEquals(first.uniqueName, UploadSchedulePolicy.forAccount(33, 2).uniqueName)
        assertTrue(first.allowMetered)
        assertTrue(UploadSchedulePolicy.forAccount(34, 1).allowMetered)
    }
}
