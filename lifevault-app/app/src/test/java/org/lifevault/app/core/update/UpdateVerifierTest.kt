package org.lifevault.app.core.update

import java.io.File
import java.security.MessageDigest
import org.junit.Assert.*
import org.junit.Test

class UpdateVerifierTest {
    private val installed = ApkIdentity("example.app", 3, 26, setOf("certificate"))
    private val candidate = installed.copy(versionCode = 4)
    private fun fixture(block: (File, UpdateManifest) -> Unit) {
        val file = File.createTempFile("update", ".apk")
        try {
            file.writeBytes(ByteArray(2048) { it.toByte() })
            val hash = MessageDigest.getInstance("SHA-256").digest(file.readBytes()).joinToString("") { "%02x".format(it) }
            block(file, UpdateManifest(1, "example.app", 4, "test", 26, "", "https://example.com/app.apk", file.length(), hash))
        } finally { file.delete() }
    }
    @Test fun acceptsOnlyIntactCompatibleSameSignedUpgrade() = fixture { file, manifest ->
        assertTrue(UpdateVerifier(installed, 33) { candidate }.verify(file, manifest))
    }
    @Test fun rejectsManifestAndPayloadMismatch() = fixture { file, manifest ->
        val verifier = UpdateVerifier(installed, 33) { candidate }
        assertTrue(verifier.verify(file, manifest))
        listOf(manifest.copy(sha256 = "0".repeat(64)), manifest.copy(apkSize = 1),
            manifest.copy(applicationId = "other"), manifest.copy(versionCode = 3),
            manifest.copy(minSdk = 27), manifest.copy(schemaVersion = 2)).forEach {
            assertFalse(verifier.verify(file, it))
        }
        file.appendText("tampered")
        assertFalse(verifier.verify(file, manifest))
    }
    @Test fun rejectsWrongSignerPackageVersionSdkOrUnreadableArchive() = fixture { file, manifest ->
        assertTrue(UpdateVerifier(installed, 33) { candidate }.verify(file, manifest))
        listOf(candidate.copy(signers = setOf("other")), candidate.copy(signers = emptySet()),
            candidate.copy(applicationId = "other"), candidate.copy(versionCode = 5),
            candidate.copy(minSdk = 34), null).forEach { identity ->
            assertFalse(UpdateVerifier(installed, 33) { identity }.verify(file, manifest))
        }
        assertFalse(UpdateVerifier(installed, 25) { candidate }.verify(file, manifest))
    }
}
