package org.lifevault.app.core.media

data class UploadSource(
    val originalName: String,
    val mimeType: String,
    val sizeBytes: Long,
    val sourceUri: String? = null,
    val privatePath: String? = null,
    val persistedPermission: Boolean = false,
    val fingerprint: String? = null,
)
