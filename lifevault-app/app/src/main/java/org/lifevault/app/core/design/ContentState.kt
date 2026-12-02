package org.lifevault.app.core.design

import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import org.lifevault.app.core.network.ApiFailure

@Composable
fun ContentState(message: String, loading: Boolean = false, onRetry: (() -> Unit)? = null) {
    Column(Modifier.fillMaxWidth().padding(horizontal = 20.dp, vertical = 32.dp), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(12.dp)) {
        if (loading) CircularProgressIndicator()
        Text(message, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant, textAlign = TextAlign.Center)
        onRetry?.let { TextButton(onClick = it) { Text("重试") } }
    }
}

fun actionError(error: Exception, fallback: String): String = when (error) {
    is ApiFailure -> error.message
    is IllegalStateException -> error.message ?: fallback
    else -> fallback
}
