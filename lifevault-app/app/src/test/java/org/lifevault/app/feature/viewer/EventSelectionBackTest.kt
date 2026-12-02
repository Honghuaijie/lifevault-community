package org.lifevault.app.feature.viewer

import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.Surface
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import coil.ImageLoader
import org.lifevault.app.core.design.LifeVaultTheme
import org.lifevault.app.core.media.MediaRepository
import org.lifevault.app.feature.plans.PlansRepository
import org.json.JSONArray
import org.json.JSONObject
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk=[28],qualifiers="w360dp-h800dp-xhdpi")
class EventSelectionBackTest {
    @get:Rule val compose=createAndroidComposeRule<ComponentActivity>()
    private val loader=ImageLoader.Builder(RuntimeEnvironment.getApplication()).diskCache(null).build()
    private var navigatedBack=0

    private fun show() {
        val plans=PlansRepository {_,_,_->JSONObject().put("event",JSONObject().put("id",7)
            .put("planId",2).put("name","测试事件").put("eventDate","2026-10-26")).toString()}
        val media=MediaRepository(1,{_,_,_->JSONObject().put("total",60).put("items",JSONArray().apply {
            (1..60).forEach {put(JSONObject().put("id",it).put("eventId",7).put("mediaType","image")
                .put("processingStatus","pending").put("originalName","照片$it.jpg"))}
        }).toString()})
        compose.setContent {
            // Same ordering as AppNavigation: page state gets priority over parent navigation.
            BackHandler {navigatedBack++}
            LifeVaultTheme {Surface(Modifier.fillMaxSize()) {
                EventMediaScreen(7,plans,media,loader,onChanged={},onUpload={})
            }}
        }
        compose.waitForIdle()
    }
    @After fun close() {loader.shutdown()}
    private fun back() {
        compose.runOnIdle {compose.activity.onBackPressedDispatcher.onBackPressed()}
        compose.waitForIdle()
    }
    private fun longPressFirst() {
        compose.onAllNodes(SemanticsMatcher.keyIsDefined(SemanticsActions.OnLongClick))[0]
            .performTouchInput {longClick()}
        compose.onNodeWithText("已选 1 项").assertIsDisplayed()
    }
    private fun scrollPosition()=compose.onNode(hasScrollToIndexAction()).fetchSemanticsNode()
        .config[SemanticsProperties.VerticalScrollAxisRange].value()

    @Test fun backAfterLongPressExitsSelectionKeepsScrollAndNextBackNavigates() {
        show();longPressFirst()
        compose.onNode(hasScrollToIndexAction()).performScrollToIndex(30)
        val before=scrollPosition()
        back()
        assertEquals(0,navigatedBack)
        compose.onNodeWithText("选择").assertIsDisplayed()
        compose.onNodeWithText("取消选择").assertDoesNotExist()
        assertEquals(before,scrollPosition(),0.001f)
        back()
        assertEquals(1,navigatedBack)
    }

    @Test fun backAlsoExitsSelectionWhenNoItemsAreChecked() {
        show()
        compose.onNodeWithText("选择").performClick()
        compose.onNodeWithText("已选 0 项").assertIsDisplayed()
        back()
        assertEquals(0,navigatedBack)
        compose.onNodeWithText("选择").assertIsDisplayed()
        back()
        assertEquals(1,navigatedBack)
    }

    @Test fun reenteringSelectionAfterBackDoesNotRestoreOldChecks() {
        show();longPressFirst();back()
        assertEquals(0,navigatedBack)
        compose.onNodeWithText("选择").performClick()
        compose.onNodeWithText("已选 0 项").assertIsDisplayed()
        compose.onNode(hasScrollToIndexAction()).performScrollToIndex(0)
        compose.onNodeWithContentDescription("选择影像：照片1.jpg").assertIsDisplayed()
        compose.onNodeWithContentDescription("选择影像：照片1.jpg").assertIsOff()
    }
}
