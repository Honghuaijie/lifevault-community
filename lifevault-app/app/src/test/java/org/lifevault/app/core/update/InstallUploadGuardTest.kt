package org.lifevault.app.core.update
import kotlinx.coroutines.runBlocking
import org.junit.Assert.*
import org.junit.Test
class InstallUploadGuardTest {
    @Test fun cancelledInstallerResumesOnceAndOnlyAfterPause() = runBlocking {
        val events=mutableListOf<String>()
        val guard=InstallUploadGuard({events+="hold"},{events+="release"},{events+="pause"},{events+="resume"})
        guard.prepare()
        assertEquals(listOf("hold","pause"),events)
        guard.finish();guard.finish()
        assertEquals(listOf("hold","pause","release","resume"),events)
    }
    @Test fun failedPauseReleasesInstallGate() = runBlocking {
        var held=false;var resumed=false
        val guard=InstallUploadGuard({held=true},{held=false},{error("failed")},{resumed=true})
        assertTrue(runCatching {guard.prepare()}.isFailure)
        assertFalse(held);assertTrue(resumed)
    }
}
