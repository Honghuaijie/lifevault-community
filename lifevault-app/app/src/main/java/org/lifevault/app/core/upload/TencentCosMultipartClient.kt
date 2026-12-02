package org.lifevault.app.core.upload

import android.content.Context
import com.tencent.cos.xml.CosXmlBaseService
import com.tencent.cos.xml.CosXmlService
import com.tencent.cos.xml.CosXmlServiceConfig
import com.tencent.cos.xml.exception.CosXmlClientException
import com.tencent.cos.xml.exception.CosXmlServiceException
import com.tencent.cos.xml.listener.CosXmlResultListener
import com.tencent.cos.xml.model.CosXmlRequest
import com.tencent.cos.xml.model.CosXmlResult
import com.tencent.cos.xml.model.`object`.CompleteMultiUploadRequest
import com.tencent.cos.xml.model.`object`.InitMultipartUploadRequest
import com.tencent.cos.xml.model.`object`.InitMultipartUploadResult
import com.tencent.cos.xml.model.`object`.ListPartsRequest
import com.tencent.cos.xml.model.`object`.ListPartsResult
import com.tencent.cos.xml.model.`object`.UploadPartRequest
import com.tencent.cos.xml.model.`object`.UploadPartResult
import com.tencent.qcloud.core.auth.QCloudCredentialProvider
import com.tencent.qcloud.core.auth.QCloudCredentials
import com.tencent.qcloud.core.auth.SessionQCloudCredentials
import com.tencent.qcloud.core.task.RetryStrategy
import java.io.IOException
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException

class TencentCosMultipartClient(context: Context) : CosMultipartClient {
    private val context = context.applicationContext
    private fun client(scope: ObjectScope, credential: UploadCredential): CosXmlService {
        CosXmlBaseService.IS_CLOSE_REPORT = true
        val config = CosXmlServiceConfig.Builder().setRegion(scope.region).isHttps(true)
            .setDebuggable(false).setConnectionTimeout(15_000).setSocketTimeout(120_000)
            .setRetryStrategy(RetryStrategy.FAIL_FAST).builder()
        val provider = object : QCloudCredentialProvider {
            override fun getCredentials(): QCloudCredentials = SessionQCloudCredentials(credential.secretId,
                credential.secretKey, credential.token, System.currentTimeMillis() / 1000 - 60, credential.expiresAt / 1000)
            override fun refresh() = Unit
        }
        return CosXmlService(context, config, provider)
    }

    override suspend fun init(scope: ObjectScope, credential: UploadCredential, mimeType: String): String {
        val client = client(scope, credential)
        val request = InitMultipartUploadRequest(scope.bucket, scope.key).apply { setRequestHeaders("Content-Type", mimeType, false) }
        val result = await(client, request) { client.initMultipartUploadAsync(request, it) } as InitMultipartUploadResult
        return result.initMultipartUpload.uploadId ?: throw IOException("Missing multipart ID")
    }

    override suspend fun listParts(scope: ObjectScope, credential: UploadCredential, multipartId: String): List<RemotePart> {
        val client = client(scope, credential)
        val parts = mutableListOf<RemotePart>()
        var marker = 0
        do {
            val request = ListPartsRequest(scope.bucket, scope.key, multipartId).apply { setPartNumberMarker(marker) }
            val result = (await(client, request) { client.listPartsAsync(request, it) } as ListPartsResult).listParts
            result.parts.orEmpty().forEach { part ->
                val number = part.partNumber?.toIntOrNull() ?: throw IOException("Invalid part number")
                val size = part.size?.toLongOrNull() ?: throw IOException("Invalid part size")
                parts += RemotePart(number, part.eTag.orEmpty(), size)
            }
            if (!result.isTruncated) break
            val next = result.nextPartNumberMarker?.toIntOrNull() ?: throw IOException("Invalid part marker")
            if (next <= marker || next > 10_000) throw IOException("Non-advancing part marker")
            marker = next
        } while (true)
        return parts
    }

    override suspend fun uploadPart(scope: ObjectScope, credential: UploadCredential, multipartId: String,
        number: Int, bytes: ByteArray, progress: (Long) -> Unit): String {
        val client = client(scope, credential)
        val request = UploadPartRequest(scope.bucket, scope.key, number, bytes, multipartId)
        request.setProgressListener { completed, _ -> progress(completed) }
        val result = await(client, request) { client.uploadPartAsync(request, it) } as UploadPartResult
        return result.eTag ?: throw IOException("Missing ETag")
    }

    override suspend fun complete(scope: ObjectScope, credential: UploadCredential, multipartId: String, parts: List<RemotePart>) {
        val client = client(scope, credential)
        val request = CompleteMultiUploadRequest(scope.bucket, scope.key, multipartId,
            parts.associate { it.number to it.etag }.toSortedMap())
        await(client, request) { client.completeMultiUploadAsync(request, it) }
    }

    private suspend fun await(client: CosXmlService, request: CosXmlRequest,
        start: (CosXmlResultListener) -> Unit): CosXmlResult = suspendCancellableCoroutine { continuation ->
        continuation.invokeOnCancellation { client.cancel(request, true) }
        if (!continuation.isActive) return@suspendCancellableCoroutine
        val listener = object : CosXmlResultListener {
            override fun onSuccess(request: CosXmlRequest, result: CosXmlResult) { continuation.resume(result) }
            override fun onFail(request: CosXmlRequest, clientException: CosXmlClientException?, serviceException: CosXmlServiceException?) {
                continuation.resumeWithException(if (serviceException?.errorCode == "NoSuchUpload") MissingMultipart()
                    else IOException("COS request failed", serviceException ?: clientException))
            }
        }
        try { start(listener) } catch (error: Exception) { continuation.resumeWithException(error) }
        if (!continuation.isActive) client.cancel(request, true)
    }
}
