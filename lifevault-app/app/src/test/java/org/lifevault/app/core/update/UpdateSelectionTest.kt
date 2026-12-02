package org.lifevault.app.core.update

import android.content.Context
import androidx.work.Configuration
import androidx.work.WorkManager
import org.junit.Assert.*
import org.junit.Before
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [28])
class UpdateSelectionTest {
    private val context get() = RuntimeEnvironment.getApplication()
    private val old = UpdateManifest(1,"app",15,"0.6.1",26,"notes","https://example.com/app.apk",6,"a".repeat(64))
    @Before fun setup() {
        try { WorkManager.getInstance(context) }
        catch (_: IllegalStateException) { WorkManager.initialize(context, Configuration.Builder().build()) }
        context.getSharedPreferences("app-updates",Context.MODE_PRIVATE).edit().clear()
            .putString("manifest", old.toJson()).putString("work",java.util.UUID.randomUUID().toString()).commit()
    }
    @Test fun successfulNoUpdateCheckSurvivesReopeningAndClearsOldWorkAssociation() {
        val downloads=UpdateDownloads(context)
        assertEquals(old,downloads.selected())
        downloads.recordCheck(null)
        val reopened=UpdateDownloads(context)
        assertNull(reopened.selected())
        assertNull(reopened.workId())
    }
    @Test fun newlyFoundVersionSurvivesReopeningWithoutStartingDownload() {
        val next=old.copy(versionCode=16,sha256="b".repeat(64))
        UpdateDownloads(context).recordCheck(next)
        val reopened=UpdateDownloads(context)
        assertEquals(next,reopened.selected())
        assertNull(reopened.workId())
    }
    @Test fun unchangedCheckedVersionKeepsVerifiedDownloadAssociation() {
        val downloads=UpdateDownloads(context)
        val before=downloads.workId()
        downloads.recordCheck(old)
        assertEquals(before,UpdateDownloads(context).workId())
    }
}
