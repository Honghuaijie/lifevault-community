package org.lifevault.app.core.upload

import org.junit.Assert.*
import org.junit.Test

class UploadTelemetryTest {
    @Test fun `api wrapper retains underlying network category without private details`() {
        listOf(java.net.SocketTimeoutException("private-host") to "TIMEOUT",
            java.net.UnknownHostException("private-host") to "DNS").forEach { (cause, expected) ->
            val telemetry = UploadTelemetry()
            telemetry.failure("private-task", org.lifevault.app.core.network.ApiFailure(
                kind=org.lifevault.app.core.network.FailureKind.NETWORK,
                message="private-token", cause=cause))
            val report = telemetry.report()
            assertTrue(report.contains("failure=API_NETWORK"))
            assertTrue(report.contains("transport=$expected"))
            listOf("private-task", "private-host", "private-token").forEach { assertFalse(report.contains(it)) }
        }
    }
    @Test fun `report shows elapsed time while a phase is still blocked`() {
        var time = 0L
        val telemetry = UploadTelemetry({ time })
        telemetry.phase("private-task", UploadPhase.AUTHORIZING)
        time = 60_000
        assertTrue(telemetry.report().contains("currentPhase=AUTHORIZING durationMs=60000"))
        assertFalse(telemetry.report().contains("private-task"))
    }
    @Test fun `failure report records category without private exception text`() {
        val telemetry = UploadTelemetry()
        telemetry.failure("private-task", java.io.IOException("private-url", java.net.SocketTimeoutException("private-token")))
        assertTrue(telemetry.report().contains("failure=TIMEOUT"))
        listOf("private-task", "private-url", "private-token").forEach { assertFalse(telemetry.report().contains(it)) }
    }
    @Test fun `inflight bytes and speed are visible before a part completes`() {
        var time = 0L
        val telemetry = UploadTelemetry({ time })
        telemetry.phase("task", UploadPhase.SENDING_PART, 1)
        telemetry.progress("task", 0, 8_388_608)
        time = 1000
        telemetry.progress("task", 4_194_304, 8_388_608)
        val observation = telemetry.observations.value.getValue("task")
        assertEquals(4_194_304L, observation.bytes)
        assertEquals(4_194_304L, observation.bytesPerSecond)
        assertEquals(UploadPhase.SENDING_PART, observation.phase)
    }
    @Test fun `retry rollback is not reported as negative speed or completion`() {
        var time = 0L
        val telemetry = UploadTelemetry({ time })
        telemetry.phase("task", UploadPhase.SENDING_PART)
        telemetry.progress("task", 6_000, 8_000)
        time = 1000
        telemetry.progress("task", 2_000, 8_000)
        assertEquals(2_000L, telemetry.observations.value.getValue("task").bytes)
        assertEquals(0L, telemetry.observations.value.getValue("task").bytesPerSecond)
        telemetry.phase("task", UploadPhase.CANCELLED)
        assertEquals(0L, telemetry.observations.value.getValue("task").bytesPerSecond)
    }
    @Test fun `diagnostic report uses anonymous labels and contains phase timings`() {
        var time = 0L
        var persisted = ""
        val telemetry = UploadTelemetry({ time }, { persisted = it })
        val privateId = "private-host/video-name/token"
        telemetry.phase(privateId, UploadPhase.AUTHORIZING)
        time = 340
        telemetry.phase(privateId, UploadPhase.CHECKING_SOURCE)
        assertTrue(telemetry.report().contains("AUTHORIZING"))
        assertTrue(telemetry.report().contains("340"))
        assertFalse(telemetry.report().contains(privateId))
        assertEquals(telemetry.report(), persisted)
    }
}
