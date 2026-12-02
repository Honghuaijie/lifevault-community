package org.lifevault.app.feature.auth

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import org.lifevault.app.core.design.vaultFieldColors
import androidx.compose.ui.Modifier
import androidx.compose.ui.autofill.ContentType
import androidx.compose.ui.semantics.contentType
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.*
import org.lifevault.app.core.background.UploadRuntime

@Composable
fun LoginScreen(runtime:UploadRuntime) {
    var username by rememberSaveable {mutableStateOf("")}
    var password by remember {mutableStateOf("")}
    var busy by remember {mutableStateOf(false)}
    var error by remember {mutableStateOf(false)}
    val scope=rememberCoroutineScope()
    Column(Modifier.fillMaxSize().imePadding().verticalScroll(rememberScrollState()).padding(28.dp),verticalArrangement=Arrangement.spacedBy(20.dp)) {
        Spacer(Modifier.height(38.dp))
        Text("LIFEVAULT",color=MaterialTheme.colorScheme.primary,style=MaterialTheme.typography.labelLarge)
        Text("生活值得被记住。",style=MaterialTheme.typography.headlineLarge)
        Text("登录，回到你的影像档案。",color=MaterialTheme.colorScheme.onSurfaceVariant)
        Spacer(Modifier.height(12.dp))
        OutlinedTextField(username,{username=it},colors=vaultFieldColors(),shape=MaterialTheme.shapes.small,label={Text("账号")},singleLine=true,enabled=!busy,modifier=Modifier.fillMaxWidth().semantics { contentType=ContentType.Username })
        OutlinedTextField(password,{password=it},colors=vaultFieldColors(),shape=MaterialTheme.shapes.small,label={Text("密码")},singleLine=true,enabled=!busy,visualTransformation=PasswordVisualTransformation(),keyboardOptions=KeyboardOptions(keyboardType=KeyboardType.Password),modifier=Modifier.fillMaxWidth().semantics { contentType=ContentType.Password })
        Button(shape=MaterialTheme.shapes.medium,enabled=!busy && username.isNotBlank() && password.isNotEmpty(),modifier=Modifier.fillMaxWidth().heightIn(min=52.dp),onClick={
            busy=true;error=false
            scope.launch {
                try {withContext(Dispatchers.IO) {runtime.session.login(username.trim(),password)};password=""}
                catch(e:CancellationException) {throw e}
                catch(_:Exception) {error=true}
                finally {busy=false}
            }
        }) {Text(if(busy) "正在登录…" else "登录")}
        if(error) Text("登录失败，请检查账号、密码和网络",color=MaterialTheme.colorScheme.error)
    }
}
