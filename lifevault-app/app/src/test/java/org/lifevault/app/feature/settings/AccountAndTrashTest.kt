package org.lifevault.app.feature.settings

import androidx.compose.material3.MaterialTheme
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.createComposeRule
import coil.ImageLoader
import org.lifevault.app.core.media.MediaRepository
import org.lifevault.app.feature.trash.*
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [28])
class AccountAndTrashTest {
    @get:Rule val compose = createComposeRule()
    @Test fun shortPasswordCannotOpenConfirmationAndLogoutCanBeCancelled() {
        var logoutCalls = 0
        val repository=AccountRepository { _,_,_ -> """{"account":{"id":1,"username":"alice","createdAt":"2026-01-01T00:00:00Z"}}""" }
        compose.setContent { MaterialTheme { AccountScreen(repository,{logoutCalls++},{_,_->},{}) } }
        compose.onNode(hasText("修改密码") and hasClickAction()).assertExists()
        compose.onNode(hasText("修改密码") and hasClickAction()).performScrollTo().performClick()
        compose.onNodeWithText("请输入当前密码").assertExists()
        compose.onNodeWithText("退出当前设备").performScrollTo().performClick()
        compose.onNodeWithText("取消").performClick()
        compose.runOnIdle { assertEquals(0,logoutCalls) }
    }
    @Test fun wrongPasswordRetainsInputAndDoesNotReportSuccess() {
        val repository=AccountRepository { _,_,_ -> """{"account":{"id":1,"username":"alice"}}""" }
        compose.setContent { MaterialTheme { AccountScreen(repository,{}, {_,_-> throw IllegalStateException("当前密码不正确")},{}) } }
        compose.onNodeWithText("当前密码").performTextInput("wrong-old")
        compose.onNodeWithText("新密码（至少 8 个字符）").performTextInput("new-password")
        compose.onNodeWithText("再次输入新密码").performTextInput("new-password")
        compose.onNode(hasText("修改密码") and hasClickAction()).performScrollTo().performClick()
        compose.onNodeWithText("确认",useUnmergedTree = true).performClick()
        compose.onNodeWithText("当前密码不正确",substring = true).assertExists()
        compose.onNodeWithText("当前密码").assertTextContains("wrong-old")
    }
    @Test fun deletedParentBlocksMediaRestoreAndPermanentDeleteRequiresConfirmation() {
        var mutations = 0
        val repository=TrashRepository { method,path,_ ->
            if(method == "POST") { mutations++; "{}" } else when {
                path.contains("events/deletedList") -> """{"items":[{"id":2,"planId":1,"name":"已删事件"}]}"""
                path.contains("media/deletedList") -> """{"items":[{"id":9,"eventId":2,"mediaType":"photo","processingStatus":"pending","originalName":"photo.jpg"}]}"""
                else -> """{"items":[]}"""
            }
        }
        val media=MediaRepository(1,{_,_,_-> error("预览不应发出请求")})
        val loader=ImageLoader(RuntimeEnvironment.getApplication())
        try {
            compose.setContent { MaterialTheme { TrashScreen(TrashViewModel(repository),media,loader,{}) } }
            compose.onNodeWithText("影像",useUnmergedTree = true).performClick()
            compose.onNodeWithText("恢复").performScrollTo().assertIsNotEnabled()
            compose.onNodeWithText("永久删除").performScrollTo().performClick()
            compose.runOnIdle { assertEquals(0,mutations) }
            compose.onNodeWithText("取消").performClick()
            compose.runOnIdle { assertEquals(0,mutations) }
        } finally { loader.shutdown();media.urls.close() }
    }
}
