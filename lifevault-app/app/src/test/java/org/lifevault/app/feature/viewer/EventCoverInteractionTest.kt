package org.lifevault.app.feature.viewer

import androidx.activity.ComponentActivity
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.Surface
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import coil.ImageLoader
import org.lifevault.app.core.design.LifeVaultTheme
import org.lifevault.app.core.media.MediaRepository
import org.lifevault.app.feature.plans.PlansRepository
import org.json.JSONArray
import org.json.JSONObject
import org.junit.After
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config
import java.io.IOException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.withContext

@RunWith(RobolectricTestRunner::class)
@Config(sdk=[28],qualifiers="w360dp-h800dp-xhdpi")
class EventCoverInteractionTest {
    @get:Rule val compose=createAndroidComposeRule<ComponentActivity>()
    private val loader=ImageLoader.Builder(RuntimeEnvironment.getApplication()).diskCache(null).build()
    private var preference=0L
    private var changed=0
    private var failWrite=false
    private var holdFirstRead=false
    private var failHeldRead=false
    private var heldReadReturned=false
    private val releaseRead=CompletableDeferred<Unit>()
    private val writes=mutableListOf<Long>()
    private fun event()=JSONObject().put("id",7).put("planId",2).put("name","天柱山")
        .put("coverMediaId",preference).put("cover",JSONObject().put("eventId",7)
            .put("displayMediaId",if(preference>0) preference else 3).put("displayMediaType","image").put("displayUsage","thumbnail"))
    private fun show(ready:Boolean=true) {
        val plans=PlansRepository {method,path,body->
            if(method=="GET" && holdFirstRead) {
                holdFirstRead=false
                val snapshot=JSONObject().put("event",event()).toString()
                withContext(NonCancellable) {releaseRead.await()}
                heldReadReturned=true
                if(failHeldRead) throw IOException("stale read failed")
                return@PlansRepository snapshot
            }
            if(method=="POST" && path=="v1/user/events/setCover") {
                val request=JSONObject(body!!)
                assertEquals(7,request.getInt("id"))
                writes+=request.getLong("mediaId")
                if(failWrite) throw IOException("fixture offline")
                preference=request.getLong("mediaId")
            }
            JSONObject().put("event",event()).toString()
        }
        val media=MediaRepository(1,{_,path,_->
            if(!path.startsWith("v1/user/media/list")) throw IOException("No image requests in this fixture")
            JSONObject().put("total",3).put("items",JSONArray().apply {
                (1..3).forEach {put(JSONObject().put("id",it).put("eventId",7).put("mediaType",if(it==1) "video" else "image")
                    .put("processingStatus",if(ready) "ready" else "pending").put("uploadStatus","confirmed").put("originalName","影像$it"))}
            }).toString()
        })
        compose.setContent {LifeVaultTheme {Surface(Modifier.fillMaxSize()) {
            EventMediaScreen(7,plans,media,loader,onChanged={changed++},onUpload={})
        }}}
        compose.waitForIdle()
    }
    @After fun close() {releaseRead.complete(Unit);loader.shutdown()}
    private fun selectFirst() {
        compose.onNodeWithText("选择").performClick()
        compose.onAllNodes(isToggleable())[0].performClick()
    }

    @Test fun selectingOneReadyVideoAllowsConfirmedCoverWriteAndRefreshesCards() {
        show();selectFirst()
        compose.onNodeWithText("设为封面").assertIsEnabled().performClick()
        assertTrue(writes.isEmpty())
        compose.onNodeWithText("确认设置").performClick()
        compose.waitForIdle()
        assertEquals(listOf(1L),writes)
        assertEquals(1,changed)
        compose.onNodeWithText("封面").assertExists()
        compose.onNodeWithText("恢复自动封面").assertIsDisplayed()
    }

    @Test fun pendingOrMultipleSelectedMediaCannotBeSetAsCover() {
        show(ready=false);selectFirst()
        compose.onNodeWithText("设为封面").assertIsNotEnabled()
        compose.onNodeWithText("全选已加载").performClick()
        compose.onNodeWithText("设为封面").assertIsNotEnabled()
        assertTrue(writes.isEmpty())
    }

    @Test fun failedWriteKeepsSelectionAndAllowsRetryWithoutFalseSuccess() {
        failWrite=true;show();selectFirst()
        compose.onNodeWithText("设为封面").performClick()
        compose.onNodeWithText("确认设置").performClick()
        compose.waitForIdle()
        assertEquals(0L,preference)
        assertEquals(0,changed)
        compose.onNodeWithText("封面设置失败，请重试。").assertIsDisplayed()
        compose.onNodeWithText("取消").performClick()
        compose.onNodeWithText("已选 1 项").assertIsDisplayed()
        failWrite=false
        compose.onNodeWithText("设为封面").performClick()
        compose.onNodeWithText("确认设置").performClick()
        compose.waitForIdle()
        assertEquals(listOf(1L,1L),writes)
        assertEquals(1,changed)
    }

    @Test fun automaticResetIsConfirmedAndPersisted() {
        preference=1L;show()
        compose.onNodeWithText("恢复自动封面").performClick()
        assertTrue(writes.isEmpty())
        compose.onNodeWithText("确认恢复").performClick()
        compose.waitForIdle()
        assertEquals(listOf(0L),writes)
        assertEquals(0L,preference)
        assertEquals(1,changed)
        compose.onNodeWithText("恢复自动封面").assertDoesNotExist()
    }

    private fun saveWhileReadIsHeld() {
        holdFirstRead=true;show();selectFirst()
        compose.onNodeWithText("设为封面").performClick()
        compose.onNodeWithText("确认设置").performClick()
        compose.waitForIdle()
        compose.onNodeWithText("恢复自动封面").assertIsDisplayed()
        compose.runOnIdle {releaseRead.complete(Unit)}
        compose.waitUntil {heldReadReturned}
        compose.waitForIdle()
    }
    @Test fun staleReadCannotOverwriteAnAcknowledgedCover() {
        saveWhileReadIsHeld()
        compose.onNodeWithText("恢复自动封面").assertIsDisplayed()
        assertEquals(1,changed)
    }
    @Test fun staleReadFailureCannotShowErrorAfterConfirmedCoverWrite() {
        failHeldRead=true;saveWhileReadIsHeld()
        compose.onNodeWithText("事件信息加载失败，重试").assertDoesNotExist()
    }
}
