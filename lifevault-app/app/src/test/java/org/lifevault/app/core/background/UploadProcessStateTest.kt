package org.lifevault.app.core.background

import org.junit.Assert.*
import org.junit.Test

class UploadProcessStateTest {
    @Test fun installHoldPreventsNewRunsUntilCancelledOrFinished() {
        UploadProcessState.holdForInstall()
        try {
            assertTrue(UploadProcessState.installing)
            assertNull(UploadProcessState.begin(903))
        } finally { UploadProcessState.releaseInstall() }
        val token = requireNotNull(UploadProcessState.begin(903))
        UploadProcessState.end(903, token)
    }
    @Test fun `only live owner may release account execution`() {
        val token = requireNotNull(UploadProcessState.begin(901))
        try {
            assertTrue(UploadProcessState.isRunning(901))
            assertNull(UploadProcessState.begin(901))
            UploadProcessState.end(901, "not-the-owner")
            assertTrue(UploadProcessState.isRunning(901))
            assertFalse(UploadProcessState.isRunning(902))
        } finally { UploadProcessState.end(901, token) }
        assertFalse(UploadProcessState.isRunning(901))
    }
    @Test fun heldAccountCannotRestartButOtherAccountsCan() {
        UploadProcessState.holdAccount(904)
        try {
            assertTrue(UploadProcessState.isHeld(904))
            assertNull(UploadProcessState.begin(904))
            val other = requireNotNull(UploadProcessState.begin(905))
            UploadProcessState.end(905, other)
        } finally { UploadProcessState.releaseAccount(904) }
        val token = requireNotNull(UploadProcessState.begin(904))
        UploadProcessState.end(904, token)
    }

    @Test fun recreatedScreenCannotReleaseHoldWithoutANewSession() {
        UploadProcessState.holdAccount(906, 7)
        try {
            UploadProcessState.resumeAccountForSession(906, 7)
            assertTrue(UploadProcessState.isHeld(906))
            assertNull(UploadProcessState.begin(906))
            UploadProcessState.resumeAccountForSession(906, 8)
            assertFalse(UploadProcessState.isHeld(906))
        } finally { UploadProcessState.releaseAccount(906) }
    }

}
