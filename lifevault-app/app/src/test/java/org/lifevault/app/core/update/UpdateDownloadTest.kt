package org.lifevault.app.core.update
import java.io.ByteArrayInputStream
import java.io.File
import org.junit.Assert.*
import org.junit.Test
class UpdateDownloadTest {
    private val manifest = UpdateManifest(1,"app",5,"0.6",26,"notes","https://example.com/a.apk",6,"a".repeat(64))
    @Test fun rejectsMalformedAndUnsafeManifestBeforeOfferingUpdate() {
        for (bad in listOf(manifest.copy(apkUrl="http://example.com/a"), manifest.copy(apkSize=0),
            manifest.copy(sha256="bad"),manifest.copy(applicationId=""),manifest.copy(versionCode=0))) {
            assertTrue(runCatching { validateUpdateManifest(bad) }.isFailure)
        }
    }
    @Test fun resumesOnlyWithMatchingStrongEtagAndCorrectRange() = fixture {file,etag->
        file.writeText("abc");etag.writeText("\"v1\"")
        UpdateDownloader { _, offset, validator ->
            assertEquals(3L,offset);assertEquals("\"v1\"",validator)
            response(206,"def","bytes 3-5/6")
        }.download(manifest,file,etag) {}
        assertEquals("abcdef",file.readText())
    }
    @Test fun serverIgnoringRangeReplacesPartialInsteadOfAppending() = fixture {file,etag->
        file.writeText("old");etag.writeText("\"v1\"")
        UpdateDownloader {_,_,_->response(200,"abcdef")}.download(manifest,file,etag) {}
        assertEquals("abcdef",file.readText())
    }
    @Test fun wrongRangeDoesNotCorruptExistingPartial() = fixture {file,etag->
        file.writeText("abc");etag.writeText("\"v1\"")
        assertTrue(runCatching {
            UpdateDownloader {_,_,_->response(206,"bad","bytes 0-2/6")}.download(manifest,file,etag) {}
        }.isFailure)
        assertEquals("abc",file.readText())
    }
    @Test fun interruptedDownloadKeepsBytesAndValidatorForRetry() = fixture {file,etag->
        assertTrue(runCatching {
            UpdateDownloader {_,_,_->response(200,"abc")}.download(manifest,file,etag) {}
        }.isFailure)
        assertEquals("abc",file.readText());assertEquals("\"v1\"",etag.readText())
    }
    private fun response(code:Int,text:String,range:String?=null)=
        DownloadResponse(code,"\"v1\"",range,ByteArrayInputStream(text.toByteArray()))
    private fun fixture(block:(File,File)->Unit) {
        val dir=kotlin.io.path.createTempDirectory().toFile()
        try {block(File(dir,"partial"),File(dir,"etag"))} finally {dir.deleteRecursively()}
    }
}
