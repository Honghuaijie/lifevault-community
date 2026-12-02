package org.lifevault.app

import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.platform.LocalContext
import org.lifevault.app.core.background.UploadScheduler

@Composable
fun AppEntry() {
    AppNavigation { runtime ->
        val context = LocalContext.current
        val session by runtime.session.session.collectAsState()
        val scheduler = remember { UploadScheduler(context.applicationContext) }
        UpdateProbe(runtime, session.account?.id, scheduler)
    }
}