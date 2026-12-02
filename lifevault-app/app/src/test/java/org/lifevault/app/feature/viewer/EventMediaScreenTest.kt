package org.lifevault.app.feature.viewer

import android.graphics.Bitmap
import android.graphics.Canvas
import androidx.activity.ComponentActivity
import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.dp
import coil.ImageLoader
import org.lifevault.app.core.design.LifeVaultTheme
import org.lifevault.app.core.media.MediaRepository
import org.lifevault.app.feature.plans.PlansRepository
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode
import java.io.File

@RunWith(RobolectricTestRunner::class)
@Config(sdk=[28],qualifiers="w360dp-h800dp-xhdpi")
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@OptIn(ExperimentalMaterial3Api::class)
class EventMediaScreenTest {
    @get:Rule val compose=createAndroidComposeRule<ComponentActivity>()
    private val loader=ImageLoader.Builder(RuntimeEnvironment.getApplication()).diskCache(null).build()
    private val note=JSONObject().put("type","doc").put("content",JSONArray().apply {
        repeat(25) {i -> put(JSONObject().put("type","paragraph").put("content",JSONArray().put(
            JSONObject().put("type","text").put("text","心得第${i+1}段")))) }
    }).toString()
    private fun show(fontScale:Float=1f,longMetadata:Boolean=false,manualCover:Long=0) {
        val plans=PlansRepository {_,_,_->JSONObject().put("event",JSONObject().put("id",7).put("planId",2)
            .put("name",if(longMetadata) "天柱山，一个关于秋天与山野的漫长故事" else "天柱山")
            .put("eventDate","2026-09-13").put("location",if(longMetadata) "安徽安庆，山间的一段很长很长的旅程" else "安徽安庆")
            .put("coverMediaId",manualCover).put("noteJson",note)).toString()}
        val media=MediaRepository(1,{_,_,_->JSONObject().put("total",60).put("items",JSONArray().apply {
            (1..60).forEach {put(JSONObject().put("id",it).put("eventId",7).put("mediaType","image")
                .put("processingStatus","pending").put("originalName","照片$it.jpg"))}
        }).toString()})
        compose.setContent {
            val density=LocalDensity.current
            CompositionLocalProvider(LocalDensity provides Density(density.density,fontScale)) {
                LifeVaultTheme {
                    Scaffold(topBar={CenterAlignedTopAppBar(title={Text("事件详情")},
                        navigationIcon={TextButton(onClick={}) {Text("返回")}},actions={TextButton(onClick={}) {Text("编辑")}})}) {padding ->
                        Surface(Modifier.fillMaxSize().padding(padding)) {EventMediaScreen(7,plans,media,loader,onChanged={},onUpload={})}
                    }
                }
            }
        }
        compose.waitForIdle()
    }
    @org.junit.After fun close() {loader.shutdown()}
    private fun save(name:String) {
        val bitmap=compose.runOnIdle {
            val view=compose.activity.window.decorView
            Bitmap.createBitmap(view.width,view.height,Bitmap.Config.ARGB_8888).also {view.draw(Canvas(it))}
        }
        val file=File("build/reports/ui-render/$name.png")
        file.parentFile!!.mkdirs()
        file.outputStream().use {bitmap.compress(Bitmap.CompressFormat.PNG,100,it)}
    }

    @Test fun eventInformationAndActionsStayVisibleAfterScrollingFarDown() {
        show()
        val before=compose.onNodeWithText("天柱山").fetchSemanticsNode().boundsInRoot.top
        compose.onNode(hasScrollToIndexAction()).performScrollToIndex(45)
        save("event-fixed-header-scroll")
        compose.onNodeWithText("天柱山").assertIsDisplayed()
        assertEquals(before,compose.onNodeWithText("天柱山").fetchSemanticsNode().boundsInRoot.top,0.1f)
        compose.onNodeWithText("2026-09-13 · 安徽安庆").assertIsDisplayed()
        compose.onNodeWithText("选择").assertIsDisplayed()
        compose.onNodeWithText("刷新").assertIsDisplayed()
        compose.onNodeWithText("＋ 上传照片 / 视频").assertIsDisplayed()
    }

    @Test fun selectionControlsStayVisibleWhenTheGridScrolls() {
        show()
        compose.onNodeWithText("选择").performClick()
        compose.onNode(hasScrollToIndexAction()).performScrollToIndex(6)
        compose.onNodeWithContentDescription("选择影像：照片7.jpg").assertIsDisplayed().performClick()
        compose.onNodeWithContentDescription("选择影像：照片7.jpg").assertIsOn()
        save("event-selection-before-scroll")
        compose.onNodeWithText("已选 1 项").assertIsDisplayed()
        compose.onNode(hasScrollToIndexAction()).performScrollToIndex(45)
        save("event-selection-after-scroll")
        compose.onNodeWithText("已选 1 项").assertIsDisplayed()
        compose.onNodeWithText("取消选择").assertIsDisplayed()
        compose.onNodeWithText("全选已加载").assertIsDisplayed()
        compose.onNodeWithText("删除").assertIsDisplayed()
    }

    @Test fun longNoteUsesIndependentScrollableDialogAndReturnsToFixedControls() {
        show()
        compose.onNodeWithText("展开心得").performClick()
        compose.onNodeWithText("心得第25段").performScrollTo().assertIsDisplayed()
        compose.onNodeWithText("关闭").assertIsDisplayed().performClick()
        compose.onNodeWithText("选择").assertIsDisplayed()
        compose.onNode(hasScrollToIndexAction()).performScrollToIndex(45)
        compose.onNodeWithText("展开心得").assertIsDisplayed()
    }

    @Test fun largeFontStillLeavesScrollableGridAndReachableActions() {
        show(1.8f)
        compose.onNodeWithText("选择").performClick()
        compose.onNodeWithText("全选已加载").assertIsDisplayed()
        compose.onNodeWithText("删除").assertIsDisplayed()
        compose.onNodeWithText("＋ 上传照片 / 视频").assertIsDisplayed()
        compose.onNode(hasScrollToIndexAction()).assertHeightIsAtLeast(100.dp).performScrollToIndex(45)
        save("event-fixed-header-large-font")
        compose.onNodeWithText("取消选择").assertIsDisplayed()
    }
    @Test fun longMetadataAndManualCoverAtLargeFontKeepGridAndAllControlsReachable() {
        show(1.8f,longMetadata=true,manualCover=1)
        compose.onNodeWithText("选择").performClick()
        compose.onNodeWithText("恢复自动封面").assertIsDisplayed()
        compose.onNodeWithText("全选已加载").assertIsDisplayed()
        compose.onNodeWithText("设为封面").assertIsDisplayed()
        compose.onNodeWithText("删除").assertIsDisplayed()
        save("event-fixed-header-large-font-long-metadata")
        compose.onNode(hasScrollToIndexAction()).assertHeightIsAtLeast(100.dp).performScrollToIndex(45)
        compose.onNodeWithText("取消选择").assertIsDisplayed()
    }
}
