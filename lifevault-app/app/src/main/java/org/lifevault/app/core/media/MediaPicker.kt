package org.lifevault.app.core.media

import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts

object MediaPicker {
    const val MAX_SELECTION = 100
    fun contract() = ActivityResultContracts.PickMultipleVisualMedia(MAX_SELECTION)
    fun request() = PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageAndVideo)
}
