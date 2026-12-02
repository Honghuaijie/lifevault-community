package org.lifevault.app.core.network

import okhttp3.OkHttpClient
import okhttp3.CookieJar
import okhttp3.Dispatcher
import java.util.concurrent.TimeUnit

object NetworkClients {
    private fun builder() = OkHttpClient.Builder()
        .cookieJar(CookieJar.NO_COOKIES)
        .followRedirects(false)
        .followSslRedirects(false)
        .retryOnConnectionFailure(false)
        .connectTimeout(15, TimeUnit.SECONDS)
        .callTimeout(60, TimeUnit.SECONDS)

    internal val api: OkHttpClient = builder().dispatcher(Dispatcher().apply {
        maxRequestsPerHost = 16
    }).build()
    val media: OkHttpClient = builder().callTimeout(0, TimeUnit.SECONDS).build()
}
