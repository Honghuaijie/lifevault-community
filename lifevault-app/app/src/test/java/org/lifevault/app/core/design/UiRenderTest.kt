package org.lifevault.app.core.design

import android.graphics.Bitmap
import android.graphics.Canvas
import androidx.activity.ComponentActivity
import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.Density
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.compose.ui.unit.dp
import coil.ImageLoader
import org.lifevault.app.core.model.*
import org.lifevault.app.feature.plans.*
import org.lifevault.app.feature.settings.*
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode
import java.io.File

/** Actual Compose renders with local fixtures; no production account or network. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [28], qualifiers = "w360dp-h800dp-xhdpi")
@GraphicsMode(GraphicsMode.Mode.NATIVE)
class UiRenderTest {
    @get:Rule val compose = createAndroidComposeRule<ComponentActivity>()
    private fun save(name: String) {
        val bitmap = compose.runOnIdle {
            val view = compose.activity.window.decorView
            Bitmap.createBitmap(view.width,view.height,Bitmap.Config.ARGB_8888).also { view.draw(Canvas(it)) }
        }
        val output = File("build/reports/ui-render/$name.png")
        requireNotNull(output.parentFile).mkdirs()
        output.outputStream().use { bitmap.compress(Bitmap.CompressFormat.PNG,100,it) }
    }
    @Test fun refreshRemainsUsableWithLargeText() {
        val loader=ImageLoader(RuntimeEnvironment.getApplication())
        val model=PlansViewModel(PlansRepository {_,_,_-> """{"items":[],"total":12345}""" })
        try {
            compose.setContent {
                val density=LocalDensity.current
                CompositionLocalProvider(LocalDensity provides Density(density.density,1.8f)) {
                    LifeVaultTheme { Surface(Modifier.width(320.dp)) { PlansScreen(model,BrowseState(),loader) } }
                }
            }
            compose.waitForIdle()
            compose.onNodeWithText("刷新").assertWidthIsAtLeast(48.dp).assertIsDisplayed().performClick()
            save("plans-large-font")
        } finally { loader.shutdown() }
    }
    @Test fun profileEntriesRemainReachable() {
        var opened = ""
        compose.setContent { LifeVaultTheme { Surface { MyScreen("owner",{opened="account"},{opened="trash"},{opened="uploads"},{opened="update"}) } } }
        save("profile")
        compose.onNodeWithText("上传任务").performScrollTo().performClick()
        compose.runOnIdle { org.junit.Assert.assertEquals("uploads",opened) }
        compose.onNodeWithText("回收站").performScrollTo().performClick()
        compose.runOnIdle { org.junit.Assert.assertEquals("trash",opened) }
        compose.onNodeWithText("账号设置").performScrollTo().performClick()
        compose.runOnIdle { org.junit.Assert.assertEquals("account",opened) }
        compose.onNodeWithText("检查更新").performScrollTo().performClick()
        compose.runOnIdle { org.junit.Assert.assertEquals("update",opened) }
    }
    @Test fun browseCardsRenderWithLongNames() {
        val loader=ImageLoader(RuntimeEnvironment.getApplication())
        val repository=PlansRepository {_,_,_->error("No network in render fixture")}
        try {
            compose.setContent { LifeVaultTheme { Surface { Column(Modifier.padding(16.dp),verticalArrangement=Arrangement.spacedBy(16.dp)) {
                PlanCard(Plan(1,"山海之间，一个很长的计划名称","走慢一点，把沿途的风景留下来。",4),repository,loader) {}
                PlanCard(Plan(2,"周末散步","城市里的小小出走",3),repository,loader) {}
                EventCard(Event(3,1,"秋天，去山里走走","2026-09-28","云南 · 玉龙雪山",""),repository,loader) {}
            } } } }
            save("browse-cards")
        } finally { loader.shutdown() }
    }
    @Test fun accountFormRendersAndScrolls() {
        val repo=AccountRepository {_,_,_->"""{"account":{"id":1,"username":"owner","createdAt":"2026-09-05T08:43:00Z"}}"""}
        compose.setContent { LifeVaultTheme { Surface { AccountScreen(repo,{}, {_,_->},{}) } } }
        compose.waitForIdle()
        save("account")
        compose.onNodeWithText("退出所有设备").performScrollTo().assertIsDisplayed()
        save("account-bottom")
    }
}
